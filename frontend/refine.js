'use strict'
/* Tidying up a novel: its chapters, title, cover and summary, lines that
   websites added, and translations that are not wanted. */
const novelItems = id => [
  ['Edit details…', () => shelfDetails(id)], ['Cover…', () => bookCover(id)], ['Update novel…', () => updateBox(id)], ['Paste chapters…', () => pasteBox(id)], book?.id === id && ['Replace this chapter…', () => pasteBox(id, 'replace', ch)], ['Refine…', () => refineBox(id)], ['Remove watermarks…', () => cutBox({}, id)], ['Remove translation…', () => dropBox(id)], '',
  ...webOf(id) ? [['Check for new chapters', () => webGet(id)], ['Change the link…', () => webMove(id)], ''] : [],
  ['Export as EPUB…', () => exportBook(id)], '',
  ['Remove from library', run(async () => { if (book || nv) { await flush(); await library() } await api('remove', { b: id }); await refreshShelf(); toast('Removed from the shelf. Opening the novel again brings everything back.') })]
]
// novelChanged shows a change wherever the novel is on screen.
async function novelChanged (id, v) {
  if (book?.id === id) {
    v ||= await api('open', { id }); names = v; book = { ...v.book, web: v.web, shift: v.shift, progress: book.progress }; toc = orig ? v.raw : v.toc; fixes = v.fixes; edited = new Set(v.edited)
    changed(); await reload(); await refreshToc(); if (panel) drawPanel()
  } else if (nv?.book.id === id) novelPage(v || await api('open', { id }), nvOrig)
  else if (!$('#library').hidden) await refreshShelf()
}

// aboutField is a text box for the summary, with help from the AI.
function aboutField (id, val, on = () => {}) {
  const t = h('textarea', { value: val, style: 'min-height:220px', 'aria-label': 'Summary', oninput: () => on(t.value) }); let old = null
  const put = x => { t.value = x; on(x) }
  const undo = h('button', { type: 'button', hidden: true, onclick: () => { put(old); undo.hidden = true } }, 'Undo')
  const go = h('button', { type: 'button', onclick: run(async () => {
    let s = 0; go.disabled = true; go.textContent = 'Writing…'; const tick = setInterval(() => { go.textContent = `Writing… ${++s} s` }, 1000)
    try {
      const v = await api('about?b=' + id, {})
      if (v.prompt) { await copy(v.prompt); toast('Copied. Paste it into your AI chat, then paste the answer here.'); return }
      old = t.value; put(v.text); undo.hidden = !old
    } finally { clearInterval(tick); go.disabled = false; go.textContent = 'Generate with AI' }
  }) }, 'Generate with AI')
  const d = h('div', {}, h('div', { className: 'f' }, t), h('div', { className: 'acts' }, go, undo), h('p', { className: 'note' }, 'Generate sends only the opening chapters to your AI tool, so it uses little of your plan and does not give away the ending.'))
  d.text = () => t.value; d.focus = () => t.focus(); return d
}

const refineBox = run(async id => {
  let v = await api('refine?b=' + id); const found = v.none
  if (found) { toast('Looking for chapters…'); v = await api('refine?find&b=' + id); $('#toast').hidden = true }
  const [op, pics] = await Promise.all([api('open', { id }), api('refine/pictures?b=' + id)])
  const r = { title: v.title, author: v.author, about: op.summary, toc: v.toc, tab: 'toc', cover: null, dirty: found, tocNew: found, aboutNew: false }
  const body = h('div'); let last = 0
  const touch = () => { r.dirty = true }
  const tocTab = () => {
    const list = h('div', { className: 'r-list' })
    const row = t => {
      const e = h('div', { className: 'r-row' }, h('button', { type: 'button', className: 'quiet', title: t.level ? 'Move left' : 'Put it under the chapter above', 'aria-label': t.level ? 'Move left' : 'Move right', onclick: () => { t.level = t.level ? 0 : 1; touch(); r.tocNew = true; e.replaceWith(row(t)) } }, t.level ? '‹' : '›'),
        h('input', { type: 'text', value: t.title, 'aria-label': 'Chapter name', oninput: x => { t.title = x.target.value; r.tocNew = true; touch() } }), h('small', { title: t.peek }, t.peek),
        h('button', { type: 'button', className: 'quiet', 'aria-label': 'Take out ' + t.title, title: 'Take out of the list. The text stays.', onclick: () => { r.toc.splice(r.toc.indexOf(t), 1); touch(); r.tocNew = true; e.remove(); count() } }, '×'))
      e.style.paddingLeft = t.level * 26 + 'px'; return e
    }
    const n = h('p', { className: 'note' }); const count = () => { n.textContent = `${plural(r.toc.length, 'chapter')} in the list. Change a name, or take out a line that is not a chapter. Beside each name you see how it starts.` }
    const fill = () => { list.replaceChildren(...r.toc.map(row)); count() }
    const hits = h('div', { className: 'r-hits' })
    const add = h('input', { type: 'search', placeholder: 'Words at the start of the missing chapter', 'aria-label': 'Find a missing chapter', oninput: wait(run(async () => {
      const q = add.value.trim(); if (!q) return hits.replaceChildren()
      const f = await api(`search?b=${id}&q=${encodeURIComponent(q)}`); if (add.value.trim() !== q) return
      hits.replaceChildren(...f.hits.slice(0, 30).map(x => h('button', { type: 'button', className: 'hitrow', onclick: () => {
        if (r.toc.some(t => t.ch === x.ch && (t.block || 0) === x.block)) return toast('This place is already in the list.')
        const line = (x.pre + x.hit + x.post).trim(); const t = { title: line.length <= 90 ? line : x.hit, ch: x.ch, block: x.block, level: 0, peek: line.length <= 90 ? '' : line }
        const at = r.toc.findIndex(o => o.ch > t.ch || o.ch === t.ch && (o.block || 0) > t.block); r.toc.splice(at < 0 ? r.toc.length : at, 0, t)
        r.tocNew = true; touch(); add.value = ''; hits.replaceChildren(); fill(); const e = list.children[r.toc.indexOf(t)]; e.scrollIntoView({ block: 'center' }); e.querySelector('input').focus()
      } }, '…' + x.pre, h('mark', {}, x.hit), x.post)), !f.hits.length && h('p', { className: 'note' }, 'Not in this novel.') || '')
    }), 250) })
    const load = q => run(async e => { e.target.disabled = true; try { const x = await api(`refine?${q}&b=${id}`); r.toc = x.toc; r.tocNew = true; touch(); fill() } finally { e.target.disabled = false } })
    fill()
    return [found && !last++ && h('p', {}, r.toc.length > 1 ? 'This file has no table of contents, so these chapters were found in its text. Check them, then save.' : 'No chapter headings were found in the text. You can add chapters yourself below.'), n,
      h('div', { className: 'acts' }, h('button', { type: 'button', onclick: load('find') }, 'Find chapters in the text'), !v.noToc && h('button', { type: 'button', onclick: load('file') }, "Use the file's own list")), list, h('div', { className: 'f r-add' }, h('span', {}, 'Add a missing chapter'), add), hits]
  }
  const coverTab = () => {
    const src = r.cover ? r.cover.data ? 'data:image/*;base64,' + r.cover.data : r.cover.path ? resURL(id, r.cover.path) : '' : op.book.cover ? `/cover/${id}${coverV || '?'}` : ''
    const set = c => { r.cover = c; touch(); draw() }
    const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: run(async e => { const f = e.target.files[0]; if (f) set({ data: await readFile(f) }) }) })
    return [h('div', { className: 'r-cover' }, h('div', {}, h('div', { className: 'cover' }, src ? h('img', { src, alt: 'Cover' }) : r.cover ? "The file's own cover" : r.title), h('div', { className: 'acts' }, h('button', { type: 'button', onclick: () => file.click() }, 'Choose picture'), file, pics.own && h('button', { type: 'button', onclick: () => set({}) }, "Use the file's own"))),
      h('div', {}, field('Title', h('input', { type: 'text', value: r.title, oninput: e => { r.title = e.target.value; touch() } })), field('Author', h('input', { type: 'text', value: r.author, oninput: e => { r.author = e.target.value; touch() } })),
        pics.pictures.length > 0 && h('div', { className: 'f' }, h('span', {}, 'Pictures at the start of the book'), h('div', { className: 'r-pics' }, pics.pictures.map(p => h('button', { type: 'button', 'aria-pressed': String(r.cover?.path === p), 'aria-label': 'Use this picture as the cover', onclick: () => set({ path: p }) }, h('img', { src: resURL(id, p), alt: '' }))))),
        ''))]
  }
  const draw = () => {
    const a = document.activeElement?.textContent
    body.replaceChildren(...{ toc: tocTab, cover: coverTab, about: () => [aboutField(id, r.about, x => { r.about = x; r.aboutNew = true; touch() })] }[r.tab]().filter(Boolean)); if (a && !body.contains(document.activeElement)) [...body.querySelectorAll('button')].find(b => b.textContent === a)?.focus()
  }
  const err = h('p', { className: 'err', hidden: true })
  const save = async e => {
    e.target.disabled = true; err.hidden = true
    try {
      let o
      if (r.cover) { o = await api('refine/cover', { b: id, ...r.cover }); coverV = '?v=' + Date.now() }
      const q = { b: id, title: r.title, author: r.author }; if (r.aboutNew) q.about = r.about; if (r.tocNew) q.toc = r.toc.map(({ peek, ...t }) => t)
      o = await api('refine', q); r.dirty = false; $('#dlg').close(); await novelChanged(id, o); toast('Saved. The original file is unchanged. Export writes this into a new EPUB.')
    } catch (x) { err.textContent = x.message; err.hidden = false; e.target.disabled = false }
  }
  const d = dialog(true, h('h2', {}, 'Refine this novel ', h('button', { type: 'button', className: 'link how', onclick: () => guideBox('Refine') }, 'How this works')), seg([['toc', 'Chapters'], ['cover', 'Title and cover'], ['about', 'Summary']], r.tab, t => { r.tab = t; draw() }), body, err, h('div', { className: 'acts r-end' }, h('button', { className: 'main', onclick: save }, 'Save'), h('button', { onclick: () => d.close() }, 'Cancel')))
  d.classList.add('big'); draw()
  // The first Esc warns, so that a long list of corrections is not lost.
  const paste = run(async e => { const f = [...e.clipboardData.files].find(x => x.type.startsWith('image/')); if (f && r.tab === 'cover') { e.preventDefault(); r.cover = { data: await readFile(f) }; touch(); draw() } })
  let warned = false; const esc = e => { if (r.dirty && !warned) { e.preventDefault(); warned = true; err.textContent = 'Not saved yet. Press Esc again to close without saving.'; err.hidden = false } }
  d.addEventListener('cancel', esc); d.addEventListener('paste', paste); d.addEventListener('close', () => { d.removeEventListener('cancel', esc); d.removeEventListener('paste', paste) }, { once: true })
})
const resURL = (id, p) => `/res/${id}/` + p.split('/').map(encodeURIComponent).join('/')

// cutBox takes out lines that do not belong to the story.
function cutBox (r, id = book?.id || nv?.book.id || '') {
  r = { id: '', find: '', near: true, line: true, global: !id, ...r }; const keep = new Set(r.keep || [])
  const list = () => r.find.split('\n').map(x => x.trim()).filter(Boolean)
  const out = h('div', { className: 'r-hits' }); const info = h('p', { className: 'note' }); const err = h('p', { className: 'err', hidden: true }); const more = h('div'); let n = 0
  const rule = find => ({ id: r.id, find, cut: true, near: r.near, line: r.line, global: r.global, whole: false, case: false, keep: [...keep] })
  const prev = wait(run(async () => {
    const my = ++n; const l = list(); more.hidden = l.length > 0
    if (!l.length || !id) { out.replaceChildren(); info.textContent = !id && l.length ? 'Open a novel to see what would be removed there.' : ''; return }
    const v = await api('cut/preview', { b: id, rules: l.map(rule) }); if (my !== n) return
    info.textContent = v.total ? `Found in ${plural(v.total, 'paragraph')} of ${plural(v.chapters, 'chapter')}. The marked words go. Untick a line that belongs to the story.` + (v.kinds > v.hits.length ? ` The first ${v.hits.length} different lines are shown.` : '') : 'This text is not in this novel.'
    out.replaceChildren(...v.hits.map(x => h('label', { className: 'r-hit' }, h('input', { type: 'checkbox', checked: !keep.has(x.para), onchange: e => { e.target.checked ? keep.delete(x.para) : keep.add(x.para) } }), h('span', {}, x.pre, h('mark', {}, x.hit), x.post, x.count > 1 && h('small', {}, `  ${x.count.toLocaleString()} times`)))))
  }), 220)
  const text = h('textarea', { value: r.find, placeholder: 'For example: Read it on', 'aria-label': 'Text to remove', oninput: () => { r.find = text.value; prev() } })
  const save = run(async () => {
    err.hidden = true; const l = list(); if (!l.length) { err.textContent = 'Type or choose the text to remove.'; err.hidden = false; return }
    try { for (const [i, f] of l.entries()) await api('rules', { b: id, rule: { ...rule(f), id: i ? '' : r.id } }) } catch (e) { err.textContent = e.message; err.hidden = false; return }
    $('#dlg').close(); if (id) await novelChanged(id); toast('Removed. To bring it back, open Names and turn it off there.')
  })
  dialog(true, h('h2', {}, r.id ? 'Edit removed text' : 'Remove watermarks'), h('p', { className: 'note' }, 'Lines such as “read it on …” disappear from the text, the narrator, translation and Export. The original file is unchanged.'),
    h('div', { className: 'f' }, h('span', {}, 'Text to remove, one line each'), text), h('div', { className: 'f' }, h('span', {}, 'What goes')), seg([[true, 'The whole paragraph it is in'], [false, 'Only these words']], r.line, v => { r.line = v; prev() }),
    h('div', { className: 'f' }, h('span', {}, 'Where')), id ? seg([[false, 'This novel only'], [true, 'All novels']], r.global, v => { r.global = v }) : h('p', { className: 'note' }, 'All novels'),
    check('Also match lines that differ a little', r.near, v => { r.near = v; prev() }), info, out, more, err, h('div', { className: 'acts r-end' }, h('button', { className: 'main', onclick: save }, r.id ? 'Save' : 'Remove'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
  text.focus(); prev()
  if (id && !r.id) {
    more.replaceChildren(h('p', { className: 'note' }, 'Looking for lines that repeat…'))
    run(async () => {
      const l = await api('repeats?b=' + id)
      more.replaceChildren(...l.length ? [h('h3', {}, 'Lines that look like watermarks'), h('p', { className: 'note' }, 'They name a website or repeat across chapters. Tap one to see it first.'), h('div', { className: 'r-hits' }, l.map(x => h('button', { type: 'button', className: 'hitrow', onclick: () => { text.value = r.find = x.text; prev(); text.focus() } }, x.text, h('small', {}, `In ${plural(x.count, 'chapter')}`))))] : [h('p', { className: 'note' }, 'No lines in this novel look like watermarks. You can still type one above.')])
    })()
  }
}

// dropBox takes a translation out of a chapter, some chapters or all of them.
const dropBox = run(async id => {
  const b = book?.id === id ? book : nv?.book.id === id ? nv.book : (await api('library')).find(x => x.id === id)
  const s = { scope: book ? 'ch' : 'all', from: 1, to: b.chapters, hand: false }; const box = h('div'); let my = 0
  const req = o => { const [f, t] = s.scope === 'ch' ? [ch, ch] : s.scope === 'all' ? [0, b.chapters] : [s.from - 1, s.to - 1]; return api('translation', { b: id, from: f, to: t, hand: s.hand, ...o }) }
  const num = k => h('input', { type: 'number', min: 1, max: b.chapters, value: s[k], 'aria-label': k === 'from' ? 'First chapter' : 'Last chapter', oninput: e => { s[k] = Math.max(1, Math.min(b.chapters, +e.target.value || 1)); draw() } })
  const range = h('div', { className: 'f in' }, num('from'), h('span', { style: 'margin:0 8px' }, 'to'), num('to'))
  const finish = async t => { $('#dlg').close(); await novelChanged(id); toast(t) }
  const draw = run(async () => {
    const n = ++my; range.hidden = s.scope !== 'range'; const v = await req({}); if (n !== my) return
    const all = v.paras + (s.hand ? v.hand : 0)
    box.replaceChildren(...[h('p', {}, v.paras ? `${plural(v.paras, 'translated paragraph')} in ${plural(v.chapters, 'chapter')}. They go back to the original text.` : v.hand ? 'Only paragraphs that you corrected by hand are still translated.' : 'There is no translation here.'),
      v.hand > 0 && check(`Also remove ${plural(v.hand, 'translated paragraph')} that you corrected by hand`, s.hand, x => { s.hand = x; draw() }), h('p', { className: 'note' }, 'Your other hand edits, word fixes and notes stay. The last translation you remove can be put back from here.'),
      h('div', { className: 'acts' }, h('button', { className: 'main', disabled: !all, onclick: run(async () => { await req({ do: true }); await finish('Translation removed.') }) }, all ? `Remove from ${plural(v.chapters, 'chapter')}` : 'Remove'), v.back && h('button', { onclick: run(async () => { await api('translation/back', { b: id }); await finish('The translation is back.') }) }, 'Put back the last removed'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel'))].filter(Boolean))
  })
  dialog(false, h('h2', {}, 'Remove translation'), h('p', { className: 'path' }, b.title), seg([book && ['ch', 'This chapter'], ['range', 'Some chapters'], ['all', 'Whole novel']].filter(Boolean), s.scope, x => { s.scope = x; draw() }), range, box); draw()
})
