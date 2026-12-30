'use strict'
/* Update novel: adds the chapters that a newer file or a website has. */
const nameFor = id => ((nv?.book.id === id && nv.book) || (book?.id === id && book) || shelfList.find(b => b.id === id))?.title || 'this novel'
const sentence = t => t ? t[0].toUpperCase() + t.slice(1) + (/[.!?]$/.test(t) ? '' : '.') : ''

let newerFor = null // the novel that the chosen file is for
const updateBox = run(async (id, was) => {
  const back = await api('update?b=' + id); const w = webOf(id)
  const err = h('p', { className: 'err', role: 'alert', hidden: true }); const out = h('div'); let busy = false; let path = ''
  const url = h('input', { type: 'text', inputMode: 'url', value: '', placeholder: 'https://…', 'aria-label': 'Link', spellcheck: false, autocomplete: 'off' })
  const file = h('button', { type: 'button', className: 'main' }, 'Choose a newer file'); const go = h('button', {}, 'Look')
  // ask runs one comparison and shows what it found.
  const ask = async (b, text, f) => {
    if (busy) return
    busy = true; err.hidden = true; out.replaceChildren(); file.disabled = go.disabled = true; const t0 = b.textContent; b.textContent = text
    try { const v = await f(); if (v && $('#dlg').contains(out)) v.choose ? several(v) : found(v) } catch (e) { err.textContent = sentence(e.message); err.hidden = false } finally { busy = false; file.disabled = go.disabled = false; b.textContent = t0 }
  }
  const compare = p => { path = p; return api('update/file', { b: id, path: p }) }
  const several = v => out.replaceChildren(h('p', {}, 'This ZIP holds several novels. Which one is newer?'), h('div', { className: 'u-list' }, v.choose.map(n => h('button', { type: 'button', className: 'hitrow', onclick: () => ask(file, 'Comparing…', () => compare(v.path + '|' + n)) }, n.split('/').pop().replace(/\.(epub|pdf)$/i, '')))))
  file.addEventListener('click', () => { if (busy) return; try { localStorage.newer = id } catch {} newerFor = id; A.pickNewer() }) // phoneNewer gets the file
  const found = v => {
    const link = !!v.host; const pickd = new Set(); const fresh = []; const extra = []; let changed = 0; let replace = false
    v.list.forEach((l, i) => { if (l.state === 'new') { fresh.push(i); if (!v.doubt) pickd.add(i) } else if (l.state === 'extra') extra.push(i); else if (l.state === 'changed') changed++ })
    const add = h('button', { type: 'button', className: 'main' }); const boxes = []
    const count = () => {
      const n = pickd.size; add.textContent = v.walk ? 'Get the missing chapters' : n ? `Add ${plural(n, 'chapter')}` : replace ? `Replace ${plural(changed, 'chapter')}` : link && !fresh.length ? 'Get later chapters from this link' : 'Add chapters'
      add.disabled = !v.walk && !n && !replace && !(link && !fresh.length && v.have)
    }
    const row = i => { const c = h('input', { type: 'checkbox', checked: pickd.has(i), onchange: e => { e.target.checked ? pickd.add(i) : pickd.delete(i); count() } }); boxes.push([i, c]); return h('label', {}, c, h('span', {}, v.list[i].title)) }
    const all = on => { for (const [i, c] of boxes) if (v.list[i].state === 'new') { c.checked = on; on ? pickd.add(i) : pickd.delete(i) } count() }
    const where = link ? 'on ' + v.host : 'in this file'
    const say = v.walk ? `${v.host} does not show a full list, so the chapters are followed one by one from this one. The ones you have already are skipped, and the others go to their place.` : fresh.length ? `${plural(fresh.length, 'new chapter')} ${where}. You have ${v.have.toLocaleString()} of its ${v.chapters.toLocaleString()} already.` : v.chapters ? `Your novel already has every chapter ${where}.` : `No chapters were found ${where}.`
    out.replaceChildren(...[h('h3', {}, v.walk ? 'From ' + v.host : v.title), h('p', { className: 'u-say' }, say), v.doubt && h('p', { className: 'u-warn' }, v.doubt), v.gap && h('p', { className: 'u-warn' }, v.gap),
      fresh.length > 0 && !v.walk && h('div', { className: 'u-list' }, fresh.map(row)),
      fresh.length > 3 && !v.walk && h('p', {}, h('button', { type: 'button', className: 'link', onclick: () => all(true) }, 'Select all'), ' ', h('button', { type: 'button', className: 'link', onclick: () => all(false) }, 'Select none')),
      extra.length > 0 && h('details', {}, h('summary', {}, `${plural(extra.length, 'other page')}, such as a cover or a contents page`), h('div', { className: 'u-list' }, extra.map(row))),
      changed > 0 && [check(`Also replace ${plural(changed, 'chapter')} whose text is different ${where}`, false, on => { replace = on; count() }), h('p', { className: 'note' }, 'Chapters in which you made notes, changes or a translation stay as they are.')],
      h('div', { className: 'acts' }, add)].flat().filter(Boolean))
    add.addEventListener('click', async () => {
      add.disabled = true; err.hidden = true
      try {
        await flush(); const r = await api('update/apply', { b: id, add: [...pickd], replace }); $('#dlg').close()
        if (link) { if (!r.added) toast('Later chapters will come from this link.'); await updated(id); await webLook() } else { await updated(id); toast([r.added && `Added ${plural(r.added, 'chapter')}.`, r.replaced && `Replaced ${plural(r.replaced, 'chapter')}.`, r.kept && `${plural(r.kept, 'chapter')} stayed because of your notes or changes.`].filter(Boolean).join(' ')) }
      } catch (e) { err.textContent = sentence(e.message); err.hidden = false; count() }
    })
    count(); out.scrollIntoView({ block: 'start' })
  }
  const undo = back.undo && h('div', { className: 'u-back' }, h('p', {}, `The last update from a file ${[back.added && 'added ' + plural(back.added, 'chapter'), back.replaced && 'replaced ' + plural(back.replaced, 'chapter')].filter(Boolean).join(' and ')}.`), h('button', { type: 'button', onclick: () => undoBox(id) }, 'Put the old version back'))
  dialog(true, h('h2', {}, 'Update ' + nameFor(id) + ' ', h('button', { type: 'button', className: 'link how', onclick: () => guideBox('Update novel') }, 'How this works')), h('p', {}, 'Add the chapters you do not have yet, from a newer file or from a website. Your place, notes, name fixes and translations stay.'),
    h('div', { className: 'u-from' }, h('section', {}, h('h3', {}, 'From a file'), h('p', { className: 'note' }, 'An EPUB, PDF or ZIP with more chapters. It can hold the whole novel or only the new part.'), file),
      h('section', {}, h('h3', {}, 'From a link'), h('p', { className: 'note' }, w ? `This novel already gets its chapters from ${w.host}. You can check that site, or give another link.` : "The page of the novel that lists its chapters, or the first chapter you need. Later ones are then added by themselves."), w && h('p', {}, h('button', { type: 'button', onclick: () => { $('#dlg').close(); webGet(id) } }, 'Check ' + w.host)),
        h('form', { className: 'k-link', onsubmit: e => { e.preventDefault(); if (url.value.trim()) ask(go, 'Looking…', () => api('update/link', { b: id, url: url.value.trim() })) } }, url, go))),
    err, out, undo, h('div', { className: 'acts' }, h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Close')))
  if (was) ask(file, 'Comparing…', () => compare(was))
})
// phoneNewer gets the file from Android. The page can have been loaded again
// while the phone's file list was open, so the novel is remembered.
const phoneNewer = run(async (paths, bad) => {
  let id = newerFor; try { id ||= localStorage.newer; localStorage.removeItem('newer') } catch {} newerFor = null
  if (bad || !paths.length) throw new Error('That file could not be read. Choose it again.')
  if (!id) return phoneOpen(paths, 0)
  if ($('#dlg').open) $('#dlg').close()
  closeMenu(); await updateBox(id, paths[0])
})
// updated shows the longer novel on its own page, or the library as it is now.
async function updated (id) {
  if (book?.id === id || nv?.book.id === id) novelPage(await api('open', { id }), nvOrig)
  else await refreshShelf()
}
const undoBox = id => dialog(false, h('h2', {}, 'Put the old version back?'), h('p', {}, 'The novel goes back to how its file was before the last update. Notes, changes and translations you made in the added chapters are deleted. The rest stays.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { $('#dlg').close(); await flush(); await api('update/undo', { b: id }); await updated(id); toast('The old version is back.') }) }, 'Put it back'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
// placeLost runs when chapters came in before the one being read.
const placeLost = wait(run(async () => { if (!book) return; const id = book.id; pend = null; const v = await api('open', { id }); if (book?.id === id) { show(v, { orig, ch: Math.min(v.book.progress.ch, v.book.chapters - 1), block: v.book.progress.block }) } }), 50)
