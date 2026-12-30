'use strict'
/* Add chapters by pasting them, or give one chapter other text. After each new
   chapter the next missing number comes by itself. */
const nextMissing = (v, n) => { for (const [a, b] of v.missing) if (b > n) return Math.max(a, n + 1); return Math.max(v.next, n + 1) }
const runName = ([a, b]) => a === b ? String(a) : `${a} to ${b}`

const pasteBox = run(async (id, how, at = 0) => {
  await flush(); let v = await api('chapters?b=' + id); let busy = false; let dirty = false; let mode = how === 'replace' ? 'replace' : 'add'
  const err = h('p', { className: 'err', role: 'alert', hidden: true }); const done = h('p', { className: 'p-done', role: 'status', hidden: true }); const body = h('div')
  const fail = m => { err.textContent = sentence(m); err.hidden = !m }
  const title = h('input', { type: 'text', 'aria-label': 'Title', autocomplete: 'off' }); const num = h('input', { type: 'number', min: 0, step: 'any', className: 'p-num', 'aria-label': 'Chapter number', oninput: () => named() })
  const box = h('div', { className: 'p-box', contentEditable: 'true', role: 'textbox', 'aria-multiline': 'true', 'aria-label': 'Text of the chapter', spellcheck: false })
  const go = h('button', { type: 'button', className: 'main', onclick: () => send() }); const after = h('select', { 'aria-label': 'Where it goes' }); const which = h('select', { 'aria-label': 'Chapter to replace', onchange: () => named() }); const sure = h('input', { type: 'checkbox' }); const extra = h('div')
  const row = () => v.list.find(c => c.ch === +which.value)
  const named = () => {
    fail('')
    if (mode === 'add') {
      const n = num.value; const has = v.numbered && n !== '' && v.list.find(c => c.hasNum && c.num === +n && !c.empty)
      go.textContent = n === '' ? 'Add this chapter' : `Add chapter ${+n}`; title.placeholder = n === '' ? 'Name of the chapter' : `Chapter ${+n}`; box.dataset.hint = n === '' ? 'Paste the text of the chapter here' : `Paste the text of chapter ${+n} here`
      const prev = v.numbered && n !== '' && [...v.list].reverse().find(c => c.hasNum && c.num < +n)
      extra.replaceChildren(...[has && h('p', { className: 'u-warn' }, `The novel already has chapter ${+n}. `, h('button', { type: 'button', className: 'link', onclick: () => { mode = 'replace'; draw(has.ch) } }, 'Replace its text')), !has && prev && h('p', { className: 'note' }, `It goes after “${prev.title}”.`), (!v.numbered || n === '') && field('Goes after', after)].filter(Boolean))
      go.disabled = !!has
    } else {
      const c = row(); go.textContent = 'Replace this chapter'; title.placeholder = c?.title || ''; box.dataset.hint = 'Paste the new text of the chapter here'; sure.checked = false
      extra.replaceChildren(...[c?.no && h('p', { className: 'u-warn' }, c.no), c?.made && !c.no && h('label', { className: 'f in p-sure' }, sure, 'You made notes or changes in this chapter. Changes and translations are deleted, and notes stay as notes on the whole chapter.')].filter(Boolean)); go.disabled = !c || !!c.no
    }
  }
  const lists = to => {
    after.replaceChildren(h('option', { value: -1 }, 'The start of the novel'), ...v.list.map(c => h('option', { value: c.ch }, c.title))); after.value = to ?? (v.list.at(-1)?.ch ?? -1)
    which.replaceChildren(...v.list.map(c => h('option', { value: c.ch }, c.title)))
  }
  const draw = ch => {
    const add = mode === 'add'; fail('')
    if (add && num.value === '' && v.numbered) num.value = nextMissing(v, 0)
    if (!add) which.value = ([...v.list].reverse().find(c => c.ch <= ch) || v.list[0])?.ch
    const chip = (n, text) => h('button', { type: 'button', className: 'chip', onclick: () => { num.value = n; named() } }, text)
    body.replaceChildren(...[seg([['add', 'Add a new chapter'], ['replace', 'Replace a chapter']], mode, m => { mode = m; done.hidden = true; title.value = ''; draw(at) }),
      add && v.numbered && h('div', { className: 'p-miss' }, v.missing.length ? 'Missing:' : 'No chapter is missing.', v.missing.slice(0, 12).map(r => chip(r[0], runName(r))), v.missing.length > 12 && `and ${v.missing.length - 12} more`, chip(v.next, `After the last: ${v.next}`)),
      add ? h('div', { className: 'p-top' }, field('Number', num), field('Title, if it has one', title)) : h('div', { className: 'p-top two' }, field('Chapter', which), field('New title, if it changes', title)),
      extra, h('div', { className: 'p-tools' }, h('button', { type: 'button', onclick: () => { fail(''); const c = JSON.parse(A.paste() || '{}'); take(c.html || '', c.text || '') } }, 'Paste'), h('button', { type: 'button', className: 'link', onclick: () => { box.replaceChildren(); title.value = ''; named() } }, 'Clear')), box].flat().filter(Boolean)); named()
  }
  box.addEventListener('paste', e => { e.preventDefault(); const d = e.clipboardData; take(d.getData('text/html'), d.getData('text/plain')) })
  const take = (html, text) => {
    if (busy) return
    if (!html && !text) return fail('There was no text to paste. Copy the chapter first.')
    busy = true; go.disabled = true
    run(async () => {
      let r
      try { r = await api('chapters/read', { html, text }) } catch (x) { fail(x.message); return } finally { busy = false; go.disabled = false }
      const first = !box.textContent.trim(); const t = document.createElement('template'); t.innerHTML = r.html
      if (first) {
        box.replaceChildren(t.content); box.scrollTop = 0; const c = mode === 'replace' && row(); const other = c && r.hasNum && c.hasNum && c.num !== r.num
        if (!other) title.value = r.title
        if (mode === 'add' && r.hasNum) num.value = r.num // the text knows best which chapter it is
        if (other) { named(); fail(`This text says it is chapter ${r.num}, but you are replacing chapter ${c.num}.`); return }
      } else {
        const s = getSelection(); const l = [...t.content.childNodes]; if (r.title) l.unshift(h('p', {}, r.title))
        const at = s.rangeCount && box.contains(s.anchorNode) && [...box.children].find(x => x.contains(s.anchorNode)); at ? at.after(...l) : box.append(...l)
      }
      named()
    })()
  }
  box.addEventListener('keydown', e => { if (e.key === 'Enter' && ctrl(e)) { e.preventDefault(); if (!go.disabled) send() } })
  const send = run(async () => {
    if (busy) return
    if (!box.textContent.trim()) { fail('Paste the text of the chapter first.'); return }
    busy = true; go.disabled = true; done.hidden = true; const html = [...box.childNodes].map(n => n.nodeType === 3 ? h('p', {}, n.data).outerHTML : n.outerHTML || '').join('')
    try {
      if (mode === 'add') {
        const n = num.value === '' ? null : +num.value; const name = title.value.trim() || `Chapter ${n}`
        v = await api('chapters/add', { b: id, num: n, title: title.value, html, after: +after.value }, v.shift); dirty = true
        lists(v.at); num.value = n === null ? '' : nextMissing(v, Math.floor(n)); say(`Added “${name}”.` + (n === null ? '' : ` Next is chapter ${num.value}.`))
      } else {
        const c = row(); if (c.made && !sure.checked) { fail('Tick the box first, because you made notes or changes in this chapter.'); return }
        v = await api('chapters/replace', { b: id, ch: c.ch, title: title.value, html, force: sure.checked }, v.shift); dirty = true; lists(); which.value = c.ch; say(`Replaced “${c.title}”.`)
      }
      title.value = ''; box.replaceChildren(); const k = +which.value; draw(k); $('#dlg').scrollTop = 0
    } catch (e) {
      const now = await api('chapters?b=' + id).catch(() => null)
      if (now && now.shift !== v.shift) { const k = +which.value; v = now; lists(); if (mode === 'replace') draw(k) }
      fail(e.message)
    } finally { busy = false; go.disabled = false; if (err.hidden) named() }
  })
  const say = t => { done.replaceChildren(t + ' ', h('button', { type: 'button', className: 'link', onclick: back }, 'Undo')); done.hidden = false }
  const back = run(async () => { if (busy) return; const n = num.value; await api('update/undo', { b: id }); v = await api('chapters?b=' + id); lists(); if (mode === 'add' && v.numbered) num.value = nextMissing(v, 0); done.textContent = 'Taken back.'; draw(+which.value); if (n === '') num.value = ''; named() })
  lists(); draw(at)
  dialog(true, h('h2', {}, `Paste chapters into ${nameFor(id)} `, h('button', { type: 'button', className: 'link how', onclick: () => { $('#dlg').close(); guideBox('Add or replace a chapter by pasting') } }, 'How this works')), h('p', {}, 'Copy a chapter from a website or a document and tap Paste here. It goes to its place by its number, and then the next missing number comes by itself.'),
    done, body, err, h('div', { className: 'acts' }, go, h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Close')))
  $('#dlg').addEventListener('close', () => { if (dirty) book?.id === id ? placeLost() : run(updated)(id) }, { once: true })
})
