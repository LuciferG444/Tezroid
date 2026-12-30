'use strict'
/* The page of one novel: cover, summary, chapters. It stands between the
   library and the text. */
let nv = null // what the server said about the novel on this page
let nvOrig = false // show the chapter names of the file

// arrive shows whatever was opened: a novel, or the choice inside a ZIP.
function arrive (v) { return v.choose ? choose(v) : novelPage(v) }
function novelPage (v, was) {
  narStop(); nvOrig = !!was; if (book) { closePanel(); book = null }
  nv = v; hideSel()
  $('#library').hidden = $('#reader').hidden = true; $('#novel').hidden = false
  setChrome(false); drawNovel(); $('#n-body').scrollTop = 0;
  // Translated headings are read from the chapters, so they come a moment later.
  if (v.edited.length) run(async () => { const t = await api('toc?b=' + v.book.id); if (nv === v) { v.toc = t.toc; v.raw = t.raw; v.edited = t.edited; drawNovel() } })()
}
// From the text back to its novel page.
const toNovel = run(async () => { if (!book) return; if (editing) await stopEdit(false); await flush(); const was = orig; novelPage(await api('open', { id: book.id }), was) })
const readAt = to => show(nv, { ...to, orig: nvOrig })

function drawNovel () {
  const v = nv; const b = v.book; const p = pctOf(b); const started = b.progress.ch > 0 || b.progress.frac > 0
  const names = nvOrig ? v.raw : v.toc; const toc = names.length ? names : Array.from({ length: b.chapters }, (_, i) => ({ title: 'Section ' + (i + 1), ch: i, level: 0 }))
  const many = toc.length > b.chapters // several chapters in one file
  let now = -1; if (started) toc.forEach((t, i) => { if (t.ch < b.progress.ch || t.ch === b.progress.ch && (t.block || 0) <= b.progress.block) now = i })
  const cover = h('div', { className: 'cover' }, b.title)
  if (b.cover) { const load = again => cover.replaceChildren(h('img', { src: `/cover/${b.id}${coverV || '?'}${again ? '&again' : ''}`, alt: 'Cover of ' + b.title, onerror: () => { cover.replaceChildren(b.title); if (!again) setTimeout(() => load(true), 900) } })); load() } // a new cover takes a moment to make
  const st = statusOf(b)
  $('#n-title').textContent = b.title
  const both = v.raw.some((t, i) => t.title !== v.toc[i]?.title); const sw = (on, text) => h('button', { type: 'button', 'aria-pressed': String(nvOrig === on), onclick: () => { nvOrig = on; drawNovel() } }, text)
  $('#n-orig').replaceChildren(both ? h('span', { className: 'switch', role: 'group', 'aria-label': 'Chapter names and text' }, sw(true, 'Original'), sw(false, v.edited.length ? 'Translated' : 'Edited')) : '')
  $('#n-body').replaceChildren(h('div', { className: 'n-top' }, h('div', { className: 'n-cover' }, cover, h('button', { onclick: () => bookCover(b.id) }, b.cover ? 'Change cover' : 'Add a cover')), h('div', { className: 'n-about' }, h('h1', {}, b.title), b.author && h('p', { className: 'n-by' }, b.author),
    h('p', { className: 'n-facts' }, h('span', { className: 'st ' + st }, STATUS.find(s => s[0] === st)[1]), h('span', {}, started ? `Chapter ${(many ? Math.max(now, 0) + 1 : b.progress.ch + 1).toLocaleString()} of ${(many ? toc.length : b.chapters).toLocaleString()}, ${p}%` : plural(many ? toc.length : b.chapters, 'chapter')), b.rating > 0 && stars(b.rating)),
    started && h('span', { className: 'bar2' }, h('i', { style: `width:${p}%` })),
    h('div', { className: 'acts' }, h('button', { id: 'n-go', className: 'main', onclick: () => readAt() }, started ? 'Continue reading' : 'Start reading'), started && h('button', { onclick: () => readAt({ ch: 0 }) }, 'Read from the start'), h('button', { onclick: () => shelfDetails(b.id) }, 'Edit details'), h('button', { onclick: () => refineBox(b.id) }, 'Refine'), h('button', { onclick: () => updateBox(b.id) }, 'Update novel'), h('button', { onclick: () => pasteBox(b.id) }, 'Paste chapters')),
    v.gap && (ui.gaps || {})[b.id] !== v.gap && h('div', { className: 'n-gap' }, h('span', {}, v.gap + '.'), h('button', { onclick: () => updateBox(b.id) }, 'Add them'), h('button', { onclick: () => pasteBox(b.id) }, 'Paste them'), h('button', { className: 'quiet', title: 'Do not show this again', 'aria-label': 'Do not show this again', onclick: e => { ui.gaps = { ...ui.gaps, [b.id]: v.gap }; saveUI(); e.currentTarget.parentNode.remove() } }, '×')),
    v.web && h('div', { id: 'n-web' }), summaryBox(v), b.note && h('div', { className: 'n-note' }, h('h2', {}, 'Your notes'), h('p', {}, b.note)))), chapterList(v, toc, now))
  drawWebLine()
}
function summaryBox (v) {
  const text = h('div', { className: 'n-sum' }, (v.summary || '').split(/\n+/).filter(Boolean).map(t => h('p', {}, t))); const more = h('button', { className: 'link', hidden: true, 'aria-expanded': 'false', onclick: () => { const all = text.classList.toggle('all'); more.textContent = all ? 'Show less' : 'Show all'; more.setAttribute('aria-expanded', all) } }, 'Show all')
  if (!v.summary) return h('div', { className: 'n-box' }, h('h2', {}, 'Summary'), h('p', { className: 'note' }, 'This book file has no summary.'), h('div', { className: 'acts' }, h('button', { onclick: editSummary }, 'Write or generate one')))
  requestAnimationFrame(() => { more.hidden = text.scrollHeight <= text.clientHeight + 4 })
  return h('div', { className: 'n-box' }, h('h2', {}, 'Summary'), text, h('div', { className: 'acts' }, more, h('button', { className: 'link', onclick: editSummary }, 'Edit')))
}
function editSummary () {
  const v = nv; const f = aboutField(v.book.id, v.summary)
  const save = about => run(async () => { const o = await api('refine', { b: v.book.id, about }); $('#dlg').close(); await novelChanged(v.book.id, o) })
  dialog(true, h('h2', {}, 'Summary'), f, h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => save(f.text())() }, 'Save'), v.ownSummary && h('button', { onclick: save('') }, "Use the file's own"), h('button', { onclick: () => $('#dlg').close() }, 'Cancel'))); f.focus()
}
const shelfDetails = run(async id => {
  [shelfList, cols] = await Promise.all([api('library'), api('collections')]); details(id)
  if (nv || book) $('#dlg').addEventListener('close', run(async () => { if (!(await api('library')).some(x => x.id === id)) return library(); if (nv) await novelChanged(id) }), { once: true })
})
function chapterList (v, toc, now) {
  const done = v.book.progress.frac >= 0.995; const edited = new Set(v.edited); const list = h('div', { className: 'n-list' })
  const row = (t, i) => {
    const here = i === now && !done; const read = done || i < now
    const r = h('button', { className: 'n-ch' + (here ? ' here' : read ? ' read' : ''), onclick: () => readAt({ ch: t.ch, frag: t.frag, block: t.block }) }, h('span', {}, t.title), edited.has(t.ch) && toc[i - 1]?.ch !== t.ch && toc[i + 1]?.ch !== t.ch && h('small', {}, 'Edited'), (here || read) && h('small', { className: 'mark' }, here ? 'You are here' : 'Read')); r.style.paddingLeft = 12 + t.level * 16 + 'px'; return r
  }
  let q = ''
  const draw = () => { const l = toc.map((t, i) => [t, i]).filter(([t]) => !q || t.title.toLowerCase().includes(q)); if (ui.lastFirst) l.reverse(); list.replaceChildren(...(l.length ? l.map(([t, i]) => row(t, i)) : [h('p', { className: 'note' }, 'No chapter has this in its title.')])) }
  draw()
  return h('section', { className: 'n-toc', 'aria-label': 'Chapters' }, v.noToc && v.book.chapters > 0 && h('p', { className: 'n-hint' }, 'This file has no table of contents, so the parts have no names. ', h('button', { className: 'link', onclick: () => refineBox(v.book.id) }, 'Find the chapters')), h('div', { className: 'n-head' }, h('h2', {}, 'Chapters'), toc.length > 12 && h('input', { type: 'search', placeholder: 'Find a chapter', 'aria-label': 'Find a chapter', oninput: e => { q = e.target.value.trim().toLowerCase(); draw() } }), toc.length > 12 && h('button', { 'aria-pressed': String(!!ui.lastFirst), onclick: e => { ui.lastFirst = !ui.lastFirst; saveUI(); e.target.setAttribute('aria-pressed', ui.lastFirst); draw() } }, 'Last chapter first')), list)
}
