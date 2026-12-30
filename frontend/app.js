'use strict'
const LANGS = ['English', 'Hindi', 'Hinglish (Hindi in Latin letters)', 'Spanish', 'French', 'German', 'Portuguese', 'Indonesian', 'Vietnamese', 'Bengali', 'Tamil', 'Telugu', 'Marathi', 'Urdu', 'Arabic', 'Russian', 'Japanese', 'Korean', 'Chinese']
const THEMES = [['light', 'Light'], ['sepia', 'Sepia'], ['gray', 'Gray'], ['dark', 'Dark'], ['black', 'Black']]
const COLORS = [['blue', 'Blue'], ['green', 'Green'], ['red', 'Red']]
const PAPERS = { White: '#ffffff', Cream: '#fbf5e6', Sepia: '#f0e2c4', Green: '#dcebdc', 'Light gray': '#d9dbda', Gray: '#4a4d4c', 'Dark blue': '#17202e', Black: '#000000' }
const INKS = { Black: '#000000', 'Dark gray': '#3a3d3c', Brown: '#4b3520', 'Dark blue': '#1d3557', 'Light gray': '#c4c8c6', White: '#ffffff', Amber: '#f0c27a', 'Light green': '#a8d5a2' }
const ui = { theme: 'light', color: 'blue', paper: '', ink: '', size: 18, lead: 1.6, width: 42, side: 22, font: 'Literata', weight: 400, space: 0, para: 0.85, indent: 0, align: 'start', mode: 'scroll', cols: 1, hideBars: true, keepOn: true, volume: false, slide: true, marks: true, lang: 'English', task: 'translate', extra: '', voice: '', voiceM: '', voiceF: '', voiceBy: {}, cast: true, rate: 1, asked: false, autoNext: true }
let S = {}, book = null, toc = [], edited = new Set(), ch = 0, orig = false, cache = new Map(), panel = '', tools = null, sel = [], editing = null, token = 0, loadedAt = 0, marks = [], fixes = 0, shownSrc = ''

/* ---------- look ---------- */
const saveUI = wait(run(() => api('settings', { ui })), 400)
function look () {
  const r = document.documentElement.style
  tint()
  r.setProperty('--size', ui.size + 'px'); r.setProperty('--lead', ui.lead); r.setProperty('--width', ui.width + 'rem'); r.setProperty('--font', fontOf(ui.font))
  r.setProperty('--weight', ui.weight); r.setProperty('--space', ui.space + 'em'); r.setProperty('--para', ui.para + 'em'); r.setProperty('--indent', ui.indent + 'em'); r.setProperty('--align', ui.align)
  $('#view').classList.toggle('pages', ui.mode === 'pages')
  $('#page').classList.toggle('marks', ui.marks)
  r.setProperty('--side', ui.side + 'px')
  const v = $('#view'); v.classList.toggle('ownink', !!ui.ink)
  for (const [k, c] of [['--paper', ui.paper], ['--ink', ui.ink]]) c ? v.style.setProperty(k, c) : v.style.removeProperty(k)
  for (const [k, c] of [['--page', ui.paper], ['--pageink', ui.ink]]) c ? r.setProperty(k, c) : r.removeProperty(k) // for the strip above the page in full screen
  try { localStorage.theme = ui.theme; localStorage.color = ui.color } catch {}
}
function tint () { document.body.dataset.theme = ui.theme; document.body.dataset.color = ui.color; phoneLook() }
// The app's color and shade, the same on every screen.
function setTint (k, v) { ui[k] = v; if (k === 'theme') ui.paper = ui.ink = ''; relook(); if (panel === 'look') drawPanel() }
const tdot = (color, theme, shade) => { const i = h('i', { className: 'tdot' + (shade ? ' shade' : '') }); i.dataset.color = color; i.dataset.theme = theme; return i }
const tintSegs = again => [h('div', { className: 'f' }, h('span', {}, 'App color')), seg(COLORS.map(([v, t]) => [v, h('span', {}, tdot(v, ui.theme), t)]), ui.color, v => { setTint('color', v); again() }),
  h('div', { className: 'f' }, h('span', {}, 'Light or dark')), seg(THEMES, ui.theme, v => { setTint('theme', v); again() })]
const tintItems = more => ['App color', ...COLORS.map(([v, t]) => [t, () => setTint('color', v), '', tdot(v, ui.theme), ui.color === v]), '',
  'Light or dark', ...THEMES.map(([v, t]) => [t, () => setTint('theme', v), '', tdot(ui.color, v, true), ui.theme === v]), '', ['Fonts and more…', more]]
const tintBtn = () => h('button', { className: 'quiet tintb', 'aria-label': 'Theme', title: 'App color, light or dark', 'aria-haspopup': 'menu', onclick: e => popMenu(e.currentTarget, tintItems(appearance)) }, h('i', { className: 'disc' }))
function relook () { if (!book) { look(); sample(); saveUI(); return } const p = place(); look(); layout(); goBlock(p.block); saveUI() }

/* ---------- library ---------- */
const bookName = b => h('div', { className: 'cover' }, b.cover ? h('img', { src: '/cover/' + b.id + coverV, alt: '', onerror (e) { e.target.parentNode.textContent = b.title } }) : b.title)
const STATUS = [['reading', 'Reading'], ['plan', 'Not started'], ['finished', 'Finished'], ['hold', 'On hold'], ['dropped', 'Dropped']]
const SORTS = { opened: ['Last opened', (a, b) => b.opened - a.opened], title: ['Title', (a, b) => a.title.localeCompare(b.title, undefined, { numeric: true })], author: ['Author', (a, b) => (a.author || '\uffff').localeCompare(b.author || '\uffff')], progress: ['Progress', (a, b) => b.progress.frac - a.progress.frac], rating: ['Rating', (a, b) => b.rating - a.rating || b.opened - a.opened] }
const dots3 = () => { const s = icon('M7 2.2a1 1 0 1 0 0 .01M7 7a1 1 0 1 0 0 .01M7 11.8a1 1 0 1 0 0 .01'); return s }
let coverV = '' // changes with a new cover, so the old picture is not reused
let shelfList = []; let cols = []; let shelfQ = ''; let shelfView = ['all', '']
// Without a chosen status, the reading position decides.
const statusOf = b => b.status || (b.progress.frac >= 0.995 ? 'finished' : b.progress.frac > 0 || b.progress.ch > 0 ? 'reading' : 'plan')
const inView = (b, [k, v]) => k === 'all' || (k === 'status' ? statusOf(b) === v : (b.collections || []).includes(v))
const pctOf = b => b.progress.frac >= 0.995 ? 100 : Math.floor(b.progress.frac * 100)
async function library () {
  await leaveWriter()
  await flush()
  narStop()
  await refreshShelf() // first, so the old progress never shows
  book = null; nv = null; closePanel(); $('#reader').hidden = $('#novel').hidden = true; $('#library').hidden = false; hideSel()
}
async function refreshShelf () { [shelfList, cols] = await Promise.all([api('library'), api('collections')]); if (shelfView[0] === 'col' && !cols.includes(shelfView[1])) shelfView = ['all', '']; drawViews(); drawTools(); drawShelf() }
function drawViews () {
  const row = (v, t) => h('button', { className: 'vrow', 'aria-pressed': String(v[0] === shelfView[0] && v[1] === shelfView[1]), onclick: () => { shelfView = v; drawViews(); drawTools(); drawShelf() } }, h('span', {}, t), h('small', {}, shelfList.filter(b => inView(b, v)).length))
  $('#views').replaceChildren(row(['all', ''], 'All novels'), ...STATUS.map(([k, t]) => row(['status', k], t)), ...cols.map(c => row(['col', c], c)), h('button', { className: 'vrow new', onclick: () => nameCollection('') }, '+ Collection'))
  $('#views [aria-pressed=true]')?.scrollIntoView({ block: 'nearest', inline: 'nearest' })
}
function nameCollection (old, then) {
  const i = h('input', { type: 'text', value: old, maxLength: 60, 'aria-label': 'Collection name' }); const err = h('p', { className: 'err', hidden: true })
  dialog(false, h('form', { onsubmit: async e => { e.preventDefault(); try { await api('collections', { old, name: i.value }); $('#dlg').close(); if (old) shelfView = ['col', i.value.trim().replace(/\s+/g, ' ')]; await refreshShelf(); then?.() } catch (x) { err.textContent = x.message; err.hidden = false } } }, h('h2', {}, old ? 'Rename collection' : 'New collection'), h('div', { className: 'f' }, i), err, h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Save'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel'))))
  i.focus()
}
function drawTools () {
  const t = $('#tools')
  const col = shelfView[0] === 'col' && shelfView[1]
  t.replaceChildren(...[h('input', { type: 'search', placeholder: 'Find a novel or author', value: shelfQ, oninput: e => { shelfQ = e.target.value; drawShelf() } }),
    h('select', { 'aria-label': 'Sort by', onchange: e => { ui.sort = e.target.value; saveUI(); drawShelf() } }, Object.entries(SORTS).map(([k, v]) => h('option', { value: k, selected: k === (ui.sort || 'opened') }, v[0]))),
    h('span', { className: 'grow' }),
    col && h('button', { onclick: () => shelfList.length ? pickBooks(col) : pick() }, 'Add novels'), col && h('button', { onclick: () => nameCollection(col) }, 'Rename'),
    col && h('button', { onclick: () => dialog(false, h('h2', {}, `Delete "${col}"?`), h('p', { className: 'note' }, 'The novels in it stay in your library.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { await api('collections', { old: col, name: '' }); $('#dlg').close(); await refreshShelf() }) }, 'Delete collection'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel'))) }, 'Delete')].filter(Boolean))
}
function pickBooks (col) {
  const want = new Set(shelfList.filter(b => (b.collections || []).includes(col)).map(b => b.id))
  dialog(false, h('h2', {}, `Novels in "${col}"`), h('div', { style: 'max-height:55vh;overflow:auto;margin-bottom:12px' }, [...shelfList].sort(SORTS.title[1]).map(b => check(b.title, want.has(b.id), v => { v ? want.add(b.id) : want.delete(b.id) }))), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => {
    for (const b of shelfList) { const c = b.collections || []; if (c.includes(col) !== want.has(b.id)) await api('book', { b: b.id, collections: want.has(b.id) ? [...c, col] : c.filter(x => x !== col) }) }
    $('#dlg').close(); await refreshShelf()
  }) }, 'Save'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
}
function stars (n, on) {
  if (!on) return h('span', { className: 'stars', role: 'img', 'aria-label': n + ' of 5 stars' }, '★'.repeat(n), h('i', {}, '★'.repeat(5 - n)))
  const d = h('div', { className: 'stars set', role: 'group', 'aria-label': 'Rating' })
  const draw = () => d.replaceChildren(...[1, 2, 3, 4, 5].map(i => h('button', { type: 'button', className: i <= n ? 'on' : '', 'aria-label': plural(i, 'star'), 'aria-pressed': String(i === n), onclick: () => { n = i === n ? 0 : i; draw(); on(n) } }, '★')), h('small', {}, n ? 'Tap again to clear' : 'Not rated'))
  draw(); return d
}
function drawShelf () {
  const shelf = $('#shelf')
  if (!shelfList.length) {
    shelf.replaceChildren(h('div', { className: 'empty' }, h('h2', {}, 'Open your first novel'), h('p', {}, 'Scan this phone for EPUB and PDF files, choose a file yourself, or get a novel from its page on a website. Your original files are never changed.'), h('div', { className: 'acts', style: 'justify-content:center' }, h('button', { className: 'main', onclick: () => scanPhone() }, 'Scan the phone'), h('button', { onclick: pick }, 'Open a file'), h('button', { onclick: () => linkBox() }, 'Novel from a link')), h('p', { style: 'margin-top:26px' }, 'Do you have a library on your PC? ', h('button', { className: 'link', onclick: backupBox }, 'Bring it over'))))
    return
  }
  const q = shelfQ.trim().toLowerCase()
  const list = shelfList.filter(b => inView(b, shelfView) && (!q || (b.title + ' ' + b.author).toLowerCase().includes(q))).sort((SORTS[ui.sort] || SORTS.opened)[1])
  if (!list.length) { shelf.replaceChildren(h('p', { className: 'none' }, q ? 'No novel here matches your search.' : shelfView[0] === 'col' ? 'This collection is empty. Use Add novels to fill it.' : 'No novels here yet.')); return }
  shelf.replaceChildren(...list.map(b => {
    const st = statusOf(b); const p = pctOf(b)
    return h('div', { className: 'cell', oncontextmenu: e => { e.preventDefault(); popMenu(e.currentTarget.querySelector('.dots3'), novelItems(b.id)) } },
      h('button', { className: 'book', title: b.title, onclick: run(() => openBook({ id: b.id })) }, bookName(b), h('b', {}, b.title), b.author && h('small', { className: 'by' }, b.author),
        h('span', { className: 'bar2' }, h('i', { style: `width:${p}%` })), h('small', {}, st === 'plan' && !p ? plural(b.chapters, 'chapter') : `${(b.progress.ch + 1).toLocaleString()} of ${b.chapters.toLocaleString()}, ${p}%`)),
      h('div', { className: 'meta' }, b.web?.fresh > 0 || b.web?.wait > 0 && !b.web.err && !b.web.paused && !b.web.going && !b.web.walk ? h('small', { className: 'fresh' }, `${(b.web.fresh || b.web.wait).toLocaleString()} new`) : h('small', { className: 'st ' + st }, STATUS.find(s => s[0] === st)[1]), b.rating > 0 && stars(b.rating)),
      h('button', { className: 'dots3', 'aria-label': 'Options for ' + b.title, title: 'Options', 'aria-haspopup': 'menu', onclick: e => popMenu(e.currentTarget, novelItems(b.id)) }, dots3()))
  }))
}
function details (id) {
  const b = shelfList.find(x => x.id === id); const mine = new Set(b.collections || [])
  const set = o => run(async () => { await api('book', { b: id, ...o }); Object.assign(b, o); drawViews(); drawShelf() })()
  const fresh = h('input', { type: 'text', placeholder: 'New collection name', maxLength: 60 }); const box = h('div')
  const drawCols = () => box.replaceChildren(...cols.map(c => check(c, mine.has(c), v => { v ? mine.add(c) : mine.delete(c); set({ collections: [...mine] }) })))
  const addCol = run(async () => { const n = fresh.value.trim().replace(/\s+/g, ' '); if (!n) return; if (!cols.some(c => c.toLowerCase() === n.toLowerCase())) await api('collections', { old: '', name: n }); cols = await api('collections'); mine.add(cols.find(c => c.toLowerCase() === n.toLowerCase())); fresh.value = ''; await set({ collections: [...mine] }); drawCols() })
  drawCols()
  const d = dialog(false, h('h2', {}, b.title), h('div', { className: 'f' }, h('span', {}, 'Reading status')), seg([['', 'Automatic'], ...STATUS], b.status, v => set({ status: v })), h('div', { className: 'f' }, h('span', {}, 'Rating'), stars(b.rating, n => set({ rating: n }))),
    h('div', { className: 'f' }, h('span', {}, 'Collections')), box, h('form', { className: 'f in', onsubmit: e => { e.preventDefault(); addCol() } }, fresh, h('button', { style: 'margin-left:8px' }, 'Add')),
    field('Your notes about this novel', h('textarea', { value: b.note, onchange: e => set({ note: e.target.value }) })), 
    h('div', { className: 'acts', style: 'margin-top:14px' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done'), h('button', { onclick: run(async () => { await api('remove', { b: id }); $('#dlg').close(); await refreshShelf(); toast('Removed from the shelf. Opening the novel again brings everything back.') }) }, 'Remove from library')))
  d.focus()
}
// Turning a long PDF into text takes a few seconds, so the page count is shown.
async function opening (what) {
  let shown = false; const total = async () => { const o = await api('opening'); if (busy && (o.total < 0 || o.done < o.total)) { shown = true; toast(o.total < 0 ? 'Starting the PDF reader. This takes longest the first time.' : `Reading the PDF: page ${o.done.toLocaleString()} of ${o.total.toLocaleString()}`) } }
  let busy = true; const t = setInterval(() => total().catch(() => {}), 500)
  try { return await what } finally { busy = false; clearInterval(t); if (shown) $('#toast').hidden = true }
}
const pick = () => A.pick() // phoneOpen gets the files
async function openBook (q) { const v = await opening(api('open', q)); await leaveWriter(); arrive(v) }
function choose (v) {
  const base = n => n.split('/').pop().replace(/\.(epub|pdf)$/i, '')
  const list = h('div')
  const fill = q => list.replaceChildren(...v.choose.filter(n => n.toLowerCase().includes(q)).map(n => h('button', { className: 'hitrow', onclick: run(async () => { $('#dlg').close(); await openBook({ path: v.path + '|' + n }) }) }, base(n))))
  fill('')
  const all = run(async e => {
    e.target.disabled = true; let bad = 0
    for (const [i, n] of v.choose.entries()) { e.target.textContent = `Adding ${i + 1} of ${v.choose.length}`; try { await api('open', { path: v.path + '|' + n }) } catch { bad++ } }
    $('#dlg').close(); await library(); toast(`Added ${plural(v.choose.length - bad, 'novel')}.` + (bad ? ` ${bad} could not be read.` : ''))
  })
  dialog(false, h('h2', {}, `${v.choose.length} novels in this ZIP`), v.choose.length > 8 && h('div', { className: 'f' }, h('input', { type: 'search', placeholder: 'Find a novel', oninput: e => fill(e.target.value.toLowerCase()) })), h('div', { style: 'max-height:50vh;overflow:auto;margin-bottom:12px' }, list), h('div', { className: 'acts' }, h('button', { onclick: all }, 'Add all to library'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
}
// show opens the text, where the reader stopped or at a chapter.
function show (v, to) {
  narStop(); nv = null; $('#novel').hidden = true
  book = { ...v.book, bold: v.bold, web: v.web, shift: v.shift }; names = v; marks = v.marks; edited = new Set(v.edited); cache.clear(); orig = !!to?.orig; toc = orig ? v.raw : v.toc; sel = []; fixes = v.fixes; shownSrc = ''; voiceLang = ''; artOpen(); drawOrig()
  $('#library').hidden = true; $('#reader').hidden = false; $('#toc').hidden = true; closePanel()
  if (to?.ch != null) load(to.ch, { frag: to.frag, block: to.block }); else load(Math.min(book.progress.ch, book.chapters - 1), { block: book.progress.block })
  if (edited.size) refreshToc()
  if (v.scan && !book.progress.ch) toast('This PDF holds pictures of its pages, not text. You can read it, but translation, word fixes and the narrator need text.')
}
const refreshToc = run(async () => { const id = book.id; const v = await api('toc?b=' + id); if (book?.id !== id) return; names = v; toc = orig ? v.raw : v.toc; edited = new Set(v.edited); fixes = v.fixes; drawOrig(); if (!$('#toc').hidden) drawToc(); header() })
let names = { toc: [], raw: [] } // chapter names, now and in the file

/* ---------- reading ---------- */
function fetchCh (i) {
  if (i < 0 || i >= book.chapters) return null
  const k = i + (orig ? 'o' : '')
  if (!cache.has(k)) {
    const p = api(`chapter?b=${book.id}&ch=${i}${orig ? '&orig=1' : ''}`)
    p.catch(() => cache.delete(k)); cache.set(k, p)
    if (cache.size > 12) cache.delete(cache.keys().next().value)
  }
  return cache.get(k)
}
async function load (i, to = {}) {
  if (!book || i < 0 || i >= book.chapters) return
  if (editing) stopEdit(false)
  const my = ++token; hideSel()
  let c
  try { c = await fetchCh(i) } catch (e) { if (my === token) $('#page').replaceChildren(h('p', { className: 'err' }, e.message)); return }
  if (my !== token) return
  ch = i; loadedAt = Date.now()
  const page = $('#page')
  page.classList.toggle('long', c.blocks > 400 && ui.mode === 'scroll')
  page.innerHTML = c.html
  if (c.src) { shownSrc = c.src; drawOrig() }
  if (paged()) page.style.transform = ''
  if (ui.mode === 'scroll') page.append(h('div', { className: 'endnav' }, h('button', { className: 'main', onclick: () => onward() }, 'Next chapter')))
  parts = partsOf(i); part = to.end ? parts.length - 1 : partAt(to.block || +document.getElementById('x-' + to.frag)?.closest('[data-b]')?.dataset.b || 0)
  drawMarks(); drawPics(); layout()
  if (to.end) goEnd()
  else if (to.frag) { const t = document.getElementById('x-' + to.frag); t ? goEl(t) : goTop() } else if (to.block) goBlock(to.block, to.mark)
  else goTop()
  header(); moved(); markToc(); narLoaded(i, to)
  $('#view').focus({ preventScroll: true })
  setTimeout(() => { if (my === token && book) { fetchCh(i + 1)?.catch(() => {}); fetchCh(i - 1)?.catch(() => {}) } }, 60)
}
/* A file can hold several chapters. Only one of them is shown at a time, so that
   each starts on a page of its own. parts holds the first paragraph of each. */
let parts = [0]; let part = 0
function partsOf (i) {
  const l = [...new Set(toc.filter(t => t.ch === i).map(t => t.block || 0))].sort((a, b) => a - b).filter(b => $(`#page [data-b="${b}"]`))
  if (l[0] > 0 && l[0] <= 4) l[0] = 0 // only a line or two above the first chapter, such as the title of the book
  return l[0] === 0 ? l : [0, ...l]
}
const partAt = n => Math.max(0, parts.findLastIndex(b => b <= n))
function drawPart () {
  const page = $('#page'); const from = parts[part] || 0; const to = parts[part + 1] ?? Infinity; let b = 0
  if (parts.length > 1) {
    const see = e => {
      let on = false
      if (e.dataset.b != null) b = +e.dataset.b
      if (e.dataset.b == null && e.querySelector('[data-b]')) for (const c of e.children) on = see(c) || on
      else on = b >= from && b < to
      e.classList.toggle('apart', !on); return on
    }
    for (const e of page.children) if (!/\b(endnav|chnote)\b/.test(e.className)) see(e)
  }
  page.querySelector('.chnote')?.classList.toggle('apart', part > 0)
  page.querySelector('.endnav')?.classList.toggle('apart', ch >= book.chapters - 1 && part >= parts.length - 1)
}
function showPart (k) { if (k === part || k < 0 || k >= parts.length) return; hideSel(); part = k; drawPart(); layout() }
function onward () { if (part < parts.length - 1) { showPart(part + 1); goTop(); moved() } else load(ch + 1) }
function back () { if (part > 0) { showPart(part - 1); goEnd(); moved() } else load(ch - 1, { end: true }) }
const reload = async () => { const p = place(); await load(ch, { block: p.block }) }
function changed (chapters) { nar.stale = nar.on; if (chapters) for (const c of chapters) cache.delete(String(c)); else cache.clear() }

const view = $('#view')
const paged = () => ui.mode === 'pages'
const step = () => view.clientWidth || 1
const stageSize = () => { const s = $('#stage'); return s.clientWidth + 'x' + s.clientHeight }; let laidOut = ''
function layout () {
  laidOut = stageSize()
  // A width of 411.4 pixels would push page after page a little out of place.
  const w = $('#stage').getBoundingClientRect().width; if (w) view.style.width = Math.floor(w) + 'px'
  const r = document.documentElement.style; r.setProperty('--gap', (paged() ? ui.side * 2 : 0) + 'px'); r.setProperty('--cols', ui.cols === 2 && w >= 600 ? 2 : 1)
}
const blocks = () => $('#page').querySelectorAll('[data-b]:not([hidden]):not(.apart)')
// The margin after the last page does not count when a browser measures how far
// it can move, so a small mark stands at the end of it.
function tail () {
  let e = paged() && $('#page').lastElementChild; while (e && !e.getClientRects().length) e = e.previousElementSibling
  if (!e) return
  const n = Math.max(1, Math.ceil((e.getBoundingClientRect().right - view.getBoundingClientRect().left + view.scrollLeft - 2) / step())); const l = n * step() - 1 + 'px'; const t = $('#tail'); if (t.style.left !== l) t.style.left = l
}
function place () {
  tail()
  const l = blocks(); if (!l.length) return { block: 0, frac: 0 }
  const v = view.getBoundingClientRect()
  const past = e => { const r = e.getBoundingClientRect(); return paged() ? r.right <= v.left + 4 : r.bottom <= v.top + 8 }
  let a = 0; let b = l.length - 1
  while (a < b) { const m = (a + b) >> 1; past(l[m]) ? a = m + 1 : b = m }
  // A paragraph that began on the page before would lead back to that page, so
  // the first one that begins on this page stands for it.
  if (paged() && l[a + 1] && l[a].getClientRects()[0]?.left < v.left - 4) { const r = l[a + 1].getClientRects()[0]; if (r && r.left < v.right - 4) a++ }
  const max = paged() ? view.scrollWidth - view.clientWidth : view.scrollHeight - view.clientHeight
  let frac = max > 4 ? Math.min(1, (paged() ? view.scrollLeft : view.scrollTop) / max) : 1
  if (parts.length > 1) { const all = $('#page').querySelectorAll('[data-b]').length; frac = Math.min(1, ((parts[part] || 0) + frac * ((parts[part + 1] ?? all) - (parts[part] || 0))) / Math.max(1, all)) }
  return { block: +l[a].dataset.b, frac }
}
function goEl (e) {
  slideStop()
  if (paged()) { const x = e.getBoundingClientRect().left - view.getBoundingClientRect().left + view.scrollLeft; view.scrollLeft = Math.floor((x + 2) / step()) * step() } else e.scrollIntoView({ block: 'start' })
}
function goBlock (n, mark) {
  const e = $(`#page [data-b="${n}"]`); if (!e) return goTop()
  showPart(partAt(n)); if (n === parts[part] && !mark) return goTop()
  goEl(e)
  if (!paged() && n > 0) view.scrollTop -= mark ? 120 : 12
  if (mark) { e.classList.add('hit'); setTimeout(() => e.classList.remove('hit'), 2500) }
}
function goTop () { slideStop(); view.scrollTop = 0; view.scrollLeft = 0 }
function goEnd () { slideStop(); tail(); if (paged()) view.scrollLeft = Math.floor((view.scrollWidth - 2) / step()) * step(); else view.scrollTop = view.scrollHeight }
function turn (d) {
  nar.hold = Date.now() + 8000
  if (paged()) {
    tail(); const at = slideAt(); const x = at + d * step()
    if (d > 0 && x >= view.scrollWidth - 4) onward(); else if (d < 0 && at < 4) back(); else slideTo(Math.round(x / step()) * step())
  } else if (d > 0 && view.scrollTop + view.clientHeight >= view.scrollHeight - 4) onward()
  else if (d < 0 && view.scrollTop < 4) back()
  else view.scrollTop += d * (view.clientHeight - 60)
}
let pend = null; let shownToc = null
const saveP = wait(() => flush(), 600)
async function flush () { if (pend) { const p = pend; pend = null; try { await api('progress', p) } catch {} } }
function moved () {
  if (!book || paged() && laidOut !== stageSize()) return // the screen was turned, and the page is not laid out for it yet
  const p = place(); const f = (ch + p.frac) / book.chapters
  $('#track i').style.width = f * 100 + '%'
  const many = parts.length > 1 && toc.length > book.chapters
  $('#pct').textContent = $('#s-pct').textContent = `${many ? tocAt(ch, p.block) + 1 || 1 : ch + 1} / ${many ? toc.length : book.chapters}  ·  ${(f * 100).toFixed(1)}%`
  pend = { b: book.id, ch, block: p.block, frac: f, shift: book.shift }; saveP()
  $('#b-mark').setAttribute('aria-pressed', !!here())
  const t = current(); if (t !== shownToc) { shownToc = t; header(); markToc() }
}
let raf; view.addEventListener('scroll', () => { if (getSelection().isCollapsed) hideSel(); cancelAnimationFrame(raf); raf = requestAnimationFrame(moved) }, { passive: true })
// Turning the phone back and forth keeps the same words until the reader moves on.
let held = null; const spot = () => [ch, part, view.scrollLeft] + ''
let rs; new ResizeObserver(() => { if (!book) return; const b = held?.at === spot() ? held.b : pend?.block ?? place().block; const was = loadedAt; cancelAnimationFrame(rs); rs = requestAnimationFrame(() => { layout(); if (paged()) { const n = was === loadedAt ? b : pend?.block ?? place().block; goBlock(n); held = { at: spot(), b: n } } }) }).observe($('#stage'))
// Several chapters can stand in one file, so the paragraph counts as well.
function tocAt (c, b) { let r = -1; for (let i = 0; i < toc.length; i++) { if (toc[i].ch < c || toc[i].ch === c && (toc[i].block || 0) <= b) r = i; else if (toc[i].ch > c) break } return r }
function current () { return toc[tocAt(ch, pend?.block ?? place().block)] }
// step to the next or previous chapter, which may be in the same file.
function chapterBy (d) {
  const i = tocAt(ch, place().block); const t = toc[i + d]
  if (t && t.ch === ch && (t.block || i >= 0 && toc[i].block)) { goBlock(t.block || 0); moved() } else if (d < 0 && toc[i]?.block) { goBlock(0); moved() } else load(ch + d)
}
function header () { if (!book) return; const t = current(); $('#where').replaceChildren(h('b', {}, book.title), h('span', {}, t ? t.title : '')); $('#s-ch').textContent = t ? t.title : book.title; if (nar.on) narTell(); const i = tocAt(ch, pend?.block ?? 0); $('#prev').disabled = ch === 0 && i < 1; $('#next').disabled = ch >= book.chapters - 1 && (i < 0 || !toc[i + 1]) }

function drawToc () {
  const box = $('#toc'); const old = box.querySelector('input')?.value || ''
  const list = h('div')
  const twice = new Set(toc.filter((t, i) => i && toc[i - 1].ch === t.ch).map(t => t.ch)) // files with several chapters
  const fill = q => {
    q = q.toLowerCase()
    list.replaceChildren(...toc.filter(t => !q || t.title.toLowerCase().includes(q)).map(t => { const r = h('button', { className: 'row' + (edited.has(t.ch) && !twice.has(t.ch) ? ' ed' : ''), title: t.title, onclick: () => { toggleToc(); setChrome(false); t.ch === ch && t.block ? (goBlock(t.block), moved()) : load(t.ch, { frag: t.frag, block: t.block }) } }, t.title); r.style.paddingLeft = 14 + t.level * 14 + 'px'; r.dataset.c = t.ch + ':' + (t.block || 0); return r }))
    markToc()
  }
  box.replaceChildren(h('input', { type: 'text', placeholder: 'Find a chapter', value: old, oninput: e => fill(e.target.value) }), list)
  fill(old)
}
function markToc () {
  if ($('#toc').hidden) return
  $('#toc .row.on')?.classList.remove('on')
  const c = current(); const e = c && $(`#toc .row[data-c="${c.ch}:${c.block || 0}"]`)
  if (e) { e.classList.add('on'); e.scrollIntoView({ block: 'nearest' }) }
}
function toggleToc () { const t = $('#toc'); t.hidden = !t.hidden; if (!t.hidden) { setChrome(false); closePanel(); drawToc(); $('#toc .row.on')?.scrollIntoView({ block: 'center' }) } }

$('#page').addEventListener('click', e => {
  const n = e.target.closest('mark.nt'); const m = n && marks.find(x => x.id === n.dataset.note)
  if (m && !editing && !e.target.closest('a') && getSelection().isCollapsed) { setTimeout(() => showNote(m, n)); return }
  const f = e.target.closest('figure.pic'); if (f && !editing) { picBox(f.dataset.pic); return }
  const a = e.target.closest('a'); if (!a || editing) return
  e.preventDefault()
  if (a.dataset.ext) A.browse(a.dataset.ext)
  else if (a.dataset.ch) load(+a.dataset.ch, { frag: a.dataset.frag })
})

/* ---------- selection ---------- */
function selected () {
  const s = getSelection(); if (!s.rangeCount || s.isCollapsed) return null
  const r = s.getRangeAt(0); if (!$('#page').contains(r.commonAncestorContainer)) return null
  const l = [...blocks()].filter(b => r.intersectsNode(b)).map(b => +b.dataset.b)
  if (!l.length) return null
  // Where the words start, in characters from the start of their paragraph.
  let at = { block: l[0], at: 0 }
  const e = $(`#page [data-b="${l[0]}"]`)
  if (e.contains(r.startContainer)) {
    const q = document.createRange(); q.setStart(e, 0); q.setEnd(r.startContainer, r.startOffset); at.at = flat(q.toString()).trimStart().length
    if (l.length > 1 && at.at >= flat(e.textContent).trim().length) { l.shift(); at = { block: l[0], at: 0 } }
  }
  return { text: s.toString().trim(), blocks: l, at, rect: r.getBoundingClientRect() }
}
/* Bold and italic by hand. The words are read as they look, so the text that is
   saved says all about them. */
function runsOf (e) {
  const base = +getComputedStyle($('#page')).fontWeight || 400; const l = []; let at = 0
  const walk = (n, tags) => {
    for (const c of n.childNodes) {
      if (c.nodeType === 3) {
        if (!c.data) continue
        const s = getComputedStyle(c.parentNode); l.push({ n: c, at, text: c.data, b: +s.fontWeight >= 600 && +s.fontWeight > base, i: s.fontStyle === 'italic', tags }); at += c.data.length
      } else if (c.nodeType === 1) {
        const t = c.tagName.toLowerCase()
        if (t === 'br') l.push({ br: true }); else if (t !== 'rt' && t !== 'rp') walk(c, /^(sup|sub|u|s)$/.test(t) ? [...tags, t] : tags)
      }
    }
  }
  walk(e, []); return l
}
const spanIn = (e, r) => { // where a selection starts and ends in a paragraph, in characters
  const q = document.createRange(); q.selectNodeContents(e); const all = q.toString().length; const a = e.contains(r.startContainer) ? (q.setEnd(r.startContainer, r.startOffset), q.toString().length) : 0
  q.selectNodeContents(e); return [a, e.contains(r.endContainer) ? (q.setEnd(r.endContainer, r.endOffset), q.toString().length) : all]
}
const pickedText = () => { const s = getSelection(); if (!s.rangeCount || s.isCollapsed) return []; const r = s.getRangeAt(0); return [...blocks()].filter(e => r.intersectsNode(e)).map(e => ({ e, n: +e.dataset.b, span: spanIn(e, r) })).filter(x => x.span[1] > x.span[0]) }
const isAll = k => { let any = false; for (const x of pickedText()) for (const r of runsOf(x.e)) if (!r.br && r.at < x.span[1] && r.at + r.text.length > x.span[0] && r.text.trim()) { if (!r[k]) return false; any = true } return any }
const format = run(async k => {
  if (!book || orig || editing) return
  const l = pickedText(); if (!l.length) return
  const on = !isAll(k)
  const items = l.map(x => {
    const out = []
    for (const r of runsOf(x.e)) {
      if (r.br) { out.push({ br: true }); continue }
      const cut = [0, Math.min(Math.max(x.span[0] - r.at, 0), r.text.length), Math.min(Math.max(x.span[1] - r.at, 0), r.text.length), r.text.length]
      for (let j = 0; j < 3; j++) if (cut[j + 1] > cut[j]) { const p = { ...r, text: r.text.slice(cut[j], cut[j + 1]) }; if (j === 1) p[k] = on; const o = out.at(-1); if (o && !o.br && o.b === p.b && o.i === p.i && o.tags.join() === p.tags.join()) o.text += p.text; else out.push(p) }
    }
    return { block: x.n, text: out.map(p => { if (p.br) return '<br>'; const t = p.text.replace(/[ \n\t\r]+/g, ' '); const w = [p.b && 'b', p.i && 'i', ...p.tags].filter(Boolean); return t.trim() ? w.map(z => `<${z}>`).join('') + t + w.reverse().map(z => `</${z}>`).join('') : t }).join('') }
  })
  await api('format', { b: book.id, ch, items }); const y = view.scrollTop; edited.add(ch); changed([ch]); await reload(); if (!paged()) view.scrollTop = y
  // The same words stay selected, so that one can go on.
  const spot = (n, at) => { let c = at; const w = document.createTreeWalker($(`#page [data-b="${n}"]`), 4); let t; let last; while ((t = w.nextNode())) { last = t; if (c <= t.length) return [t, c]; c -= t.length } return [last, last?.length || 0] }
  const a = spot(l[0].n, l[0].span[0]); const z = spot(l.at(-1).n, l.at(-1).span[1]); if (a[0] && z[0]) { getSelection().setBaseAndExtent(...a, ...z); showSel() }
  refreshToc()
})
function hideSel () { $('#seltools').hidden = true }
const endSel = () => { hideSel(); getSelection().removeAllRanges() }
/* Selected words get a strip of choices at the bottom. The strip shows up when
   the fingers rest, because the handles are dragged while selecting. */
let selKey = ''
const showSel = wait(() => {
    if (inWriter) return
    const s = book && !$('#dlg').open && !panel && selected(); const t = $('#seltools')
    if (!s || !s.text) { if (t.dataset.kind === 'sel') hideSel(); selKey = ''; return }
    if (selKey === s.text && !t.hidden) return
    selKey = s.text; setChrome(false); t.dataset.kind = 'sel'
    const short = s.text.length <= 80 && !s.text.includes('\n')
    const go = (mode) => () => { sel = s.blocks; endSel(); if (mode) { ui.task = mode; saveUI() } aiScope = 'sel'; openPanel('ai') }
    t.replaceChildren(...[h('button', { onclick: () => { endSel(); A.copy(s.text, ''); toast('Copied.') } }, 'Copy'), ...orig ? [] : [short && h('button', { onclick: () => { endSel(); fixWord({ find: s.text }) } }, 'Fix word'), h('button', { onclick: () => { endSel(); startEdit(s.blocks[0]) } }, 'Edit'), ...[['b', 'B', 'Bold'], ['i', 'I', 'Italic']].map(([k, t, n]) => { const on = isAll(k); return h('button', { className: 'fmt-' + k, 'aria-label': on ? 'Take off ' + n.toLowerCase() : n, 'aria-pressed': String(on), onclick: () => format(k) }, t) }), h('button', { title: 'Take these words out everywhere, such as a line that a website added', onclick: () => { endSel(); const p = $(`#page [data-b="${s.blocks[0]}"]`).textContent.trim().length; cutBox({ find: s.text.replace(/\n+/g, '\n'), line: s.text.length >= p * 0.8 }) } }, 'Remove'), h('button', { onclick: () => { endSel(); editNote({ ch, ...s.at, quote: s.text.replace(/\s+/g, ' ') }) } }, 'Note'), h('button', { title: 'Read aloud from here', onclick: () => { endSel(); narStart(ch, s.blocks[0]) } }, 'Listen'), ui.cast && h('button', { title: 'Choose who says this line', onclick: () => { endSel(); speakerOf(s.blocks) } }, 'Speaker'), h('button', { onclick: go('translate') }, 'Translate'), h('button', { title: 'Make a picture of this scene', onclick: () => { endSel(); artScene(s.blocks) } }, 'Picture'), h('button', { onclick: go('fix') }, 'Improve with AI'), edited.has(ch) && h('button', { onclick: run(async () => { endSel(); for (const b of s.blocks) await api('revert', { b: book.id, ch, block: b }); changed([ch]); await reload(); refreshToc() }) }, 'Undo changes')]].filter(Boolean))
    t.hidden = false; t.scrollLeft = 0
    if (paged() && view.scrollLeft % step()) view.scrollLeft = Math.round(view.scrollLeft / step()) * step() // dragging a handle to the edge moves the page
}, 260)
document.addEventListener('selectionchange', showSel)

/* ---------- edit a paragraph ---------- */
function inline (n) {
  let o = ''
  for (const c of n.childNodes) {
    if (c.nodeType === 3) o += c.data.replace(/[ \n\t\r]+/g, ' ')
    else if (c.nodeType === 1) {
      const t = c.tagName.toLowerCase()
      if (t === 'br') o += '<br>'
      else if (/^(i|b|em|strong|sup|sub|u|s)$/.test(t)) { const x = inline(c); if (x.trim()) o += `<${t}>${x}</${t}>` } else if (/^(div|p)$/.test(t)) o += '<br>' + inline(c)
      else o += inline(c)
    }
  }
  return o
}
// The paragraph opens above the keyboard, so the page behind it stays as it is.
function startEdit (n) {
  const e = $(`#page [data-b="${n}"]`); if (!e) return
  const my = book.id; const c = ch; const c2 = e.cloneNode(true); for (const m of c2.querySelectorAll('mark')) m.replaceWith(...m.childNodes)
  const box = h('div', { id: 'edit', contentEditable: 'true', role: 'textbox', 'aria-label': 'Paragraph', innerHTML: c2.innerHTML }); const was = inline(box); const err = h('p', { className: 'err', hidden: true })
  box.addEventListener('paste', plainPaste)
  const save = async () => {
    const text = inline(box).replace(/^(\s|<br>)+|(\s|<br>)+$/g, '')
    if (inline(box) !== was) { try { await api('edit', { b: my, ch: c, block: n, text }) } catch (x) { err.textContent = x.message; err.hidden = false; return } edited.add(c); changed([c]); if (book?.id === my && ch === c) await reload(); refreshToc() }
    $('#dlg').close()
  }
  dialog(true, h('h2', {}, 'Edit this paragraph'), box, err, h('div', { className: 'acts' }, h('button', { className: 'main', onclick: save }, 'Save'), h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
  box.focus(); getSelection().selectAllChildren(box); getSelection().collapseToEnd()
}
const stopEdit = run(async save => {
  const x = editing; if (!x) return
  const text = inline(x.e).replace(/^(\s|<br>)+|(\s|<br>)+$/g, '')
  editing = null; hideSel(); x.e.removeAttribute('contenteditable')
  if (!save || x.e.innerHTML === x.html) { x.e.innerHTML = x.html; return }
  try { await api('edit', { b: book.id, ch, block: x.n, text }) } catch (e) { x.e.innerHTML = x.html; throw e }
  edited.add(ch); changed([ch]); await reload(); refreshToc()
})
const plainPaste = e => { e.preventDefault(); document.execCommand('insertText', false, e.clipboardData.getData('text/plain')) }

/* ---------- fix a word ---------- */
function dialog (wide, ...kids) { const d = $('#dlg'); d.className = wide ? 'wide' : ''; d.replaceChildren(...kids.flat().filter(Boolean)); d.scrollTop = 0; if (!d.open) { d.showModal(); if (document.activeElement?.matches('#dlg input,#dlg textarea,#dlg select,#dlg button')) document.activeElement.blur() } return d }
const check = (label, checked, on) => h('label', { className: 'f in' }, h('input', { type: 'checkbox', checked, onchange: e => on(e.target.checked) }), label)
function fixWord (r) {
  r = { id: '', find: '', replace: '', global: false, whole: true, case: /\p{Lu}/u.test(r.find || ''), ...r }
  const out = h('div'); const msg = h('p', { className: 'err', hidden: true })
  let n = 0
  const prev = wait(async () => {
    const my = ++n
    if (!r.find.trim() || !book) return out.replaceChildren()
    try {
      const v = await api('rules/preview', { b: book.id, rule: r }); if (my !== n) return
      out.replaceChildren(h('p', { className: 'note' }, v.total ? `Changes ${plural(v.total, 'place')} in ${plural(v.chapters, 'chapter')} of this novel.` : r.id ? 'No other places in this novel still show the old word.' : 'This word is not in this novel.'), ...v.hits.map(x => h('p', { className: 'prev' }, '…' + x.pre, h('mark', {}, x.hit || '(removed)'), x.post + '…')))
    } catch (e) { out.replaceChildren(h('p', { className: 'err' }, e.message)) }
  }, 180)
  const scope = h('div', { className: 'seg' })
  const drawScope = () => scope.replaceChildren(...[[false, 'This novel only'], [true, 'All novels']].map(([g, t]) => h('button', { type: 'button', 'aria-pressed': String(r.global === g), disabled: !g && !book, onclick: () => { r.global = g; drawScope() } }, t)))
  if (!book) r.global = true
  drawScope()
  const save = async e => { e?.preventDefault(); try { await api('rules', { b: book?.id || '', rule: r }); $('#dlg').close(); await rulesChanged(); toast(r.global ? 'Saved for all novels.' : 'Saved for this novel.') } catch (x) { msg.textContent = x.message; msg.hidden = false } }
  const rep = h('input', { type: 'text', value: r.replace, placeholder: 'Leave empty to remove the word', oninput: e => { r.replace = e.target.value; prev() } })
  const find = h('input', { type: 'text', value: r.find, oninput: e => { r.find = e.target.value; prev() } })
  dialog(false, h('form', { onsubmit: save }, h('h2', {}, r.id ? 'Edit word fix' : 'Fix a word or name'), h('label', { className: 'f' }, h('span', {}, 'Change'), find), h('label', { className: 'f' }, h('span', {}, 'To'), rep), h('div', { className: 'f' }, h('span', {}, 'Where')), scope,
    check('Match capital letters exactly', r.case, v => { r.case = v; prev() }), check('Whole words only', r.whole, v => { r.whole = v; prev() }), out, msg, h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Save'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel'))));
  (r.find ? rep : find).focus(); prev()
}
async function rulesChanged () { changed(); if (book) { await reload(); refreshToc() } if (panel === 'names') drawPanel(); if (!book) libNames() }

/* ---------- panels ---------- */
let libAgain = null // the settings dialog open over the library
const redraw = () => book ? drawPanel() : libAgain()
function closePanel () { panel = ''; $('#panel').hidden = true; for (const b of ['search', 'names', 'notes', 'art', 'ai', 'look']) $('#b-' + b).setAttribute('aria-pressed', false) }
function openPanel (p) {
  const same = panel === p && !(p === 'ai' && aiScope === 'sel'); closePanel()
  setChrome(false); $('#toc').hidden = true; $('#panel').scrollTop = 0
  if (!same) { panel = p; $('#panel').dataset.p = p; $('#panel').hidden = false; $('#b-' + p)?.setAttribute('aria-pressed', true); drawPanel() }
}
const drawPanel = run(async () => { const p = panel; const k = await ({ search: pSearch, names: pNames, notes: pNotes, art: pArt, ai: pAI, look: pLook, voice: pVoice })[p](); if (panel === p) $('#panel').replaceChildren(h('h2', {}, k[0], h('button', { className: 'quiet', title: 'Close', onclick: () => openPanel(p) }, '✕')), ...k.slice(1).filter(Boolean)) })
const field = (label, el) => h('label', { className: 'f' }, h('span', {}, label), el)
const seg = (opts, val, on) => { const d = h('div', { className: 'seg' }); const draw = () => d.replaceChildren(...opts.map(([v, t]) => h('button', { type: 'button', 'aria-pressed': String(v === val), onclick: () => { val = v; draw(); on(v) } }, t))); draw(); return d }
const range = (label, k, min, max, st, say) => { const o = h('output', {}, say(ui[k])); return h('label', { className: 'f' }, h('span', {}, label, o), h('input', { type: 'range', min, max, step: st, value: ui[k], oninput: e => { ui[k] = +e.target.value; o.textContent = say(ui[k]); relook() } })) }

const hex = c => { const m = c.match(/\d+/g); return c[0] === '#' ? c : '#' + m.slice(0, 3).map(x => (+x).toString(16).padStart(2, '0')).join('') }
const shown = k => hex(ui[k] || (k === 'paper' ? getComputedStyle(view).backgroundColor : getComputedStyle($('#page')).color))
function colors (label, k, list) {
  const set = c => { ui[k] = c; relook(); redraw() }
  return h('div', { className: 'f' }, h('span', {}, label), h('div', { className: 'dots', role: 'group', 'aria-label': label },
    Object.entries(list).map(([n, c]) => h('button', { type: 'button', title: n, 'aria-label': n, 'aria-pressed': String(ui[k] === c), style: 'background:' + c, onclick: () => set(c) })),
    h('label', { className: 'any', title: 'Pick any color' }, h('input', { type: 'color', value: shown(k), 'aria-label': label + ', any color', oninput: e => { ui[k] = e.target.value; relook() }, onchange: () => redraw() }), 'Any'),
    ui[k] && h('button', { type: 'button', className: 'link', onclick: () => set('') }, 'Use theme')))
}
function contrast () {
  const l = c => { const [r, g, b] = [1, 3, 5].map(i => { const x = parseInt(c.slice(i, i + 2), 16) / 255; return x <= 0.03928 ? x / 12.92 : ((x + 0.055) / 1.055) ** 2.4 }); return 0.2126 * r + 0.7152 * g + 0.0722 * b }
  const [a, b] = [l(shown('paper')), l(shown('ink'))].sort((x, y) => y - x)
  return (ui.paper || ui.ink) && (a + 0.05) / (b + 0.05) < 3 && h('p', { className: 'err' }, 'These two colors are very close, so the text may be hard to read.')
}
async function pLook () {
  const theme = [...tintSegs(() => { if (!book) redraw() }), colors('Background color', 'paper', PAPERS), colors('Text color', 'ink', INKS), contrast()]
  return ['Font and page', ...fontPart(), h('h3', {}, 'Page'),
    h('div', { className: 'f' }, h('span', {}, 'Reading')), seg([['scroll', 'Scroll'], ['pages', 'Pages']], ui.mode, v => { const b = book && place().block; ui.mode = v; look(); saveUI(); if (book) load(ch, { block: b }); redraw() }),
    ui.mode === 'pages' && Math.max(innerWidth, innerHeight) >= 600 && seg([[1, 'One page'], [2, 'Two pages when wide']], ui.cols, v => { ui.cols = v; relook() }),
    ...theme,
    ui.mode === 'pages' && check('Slide when the page turns', ui.slide, v => { ui.slide = v; saveUI() }),
    check("Hide the phone's bars while reading", ui.hideBars, v => { ui.hideBars = v; phoneLook(); relook() }),
    check('Keep the screen on while reading', ui.keepOn, v => { ui.keepOn = v; phoneLook(); saveUI() }),
    check('Turn pages with the volume buttons', ui.volume, v => { ui.volume = v; phoneLook(); saveUI() }),
    check('Mark changed paragraphs in the margin', ui.marks, v => { ui.marks = v; look(); saveUI() })]
}
let lastQ = ''
async function pSearch () {
  const list = h('div'); let n = 0
  const go = wait(run(async q => {
    lastQ = q; const my = ++n; if (!q.trim()) return list.replaceChildren()
    const v = await api(`search?b=${book.id}&q=${encodeURIComponent(q)}`); if (my !== n) return
    list.replaceChildren(h('p', { className: 'note' }, v.total ? plural(v.total, 'match').replace('matchs', 'matches') + (v.total > v.hits.length ? `, first ${v.hits.length} shown` : '') : 'Nothing found.'), ...v.hits.map(x => h('button', { className: 'hitrow', onclick: () => { closePanel(); load(x.ch, { block: x.block, mark: true }) } }, h('small', {}, titleOf(x.ch, x.block)), '…' + x.pre, h('mark', {}, x.hit), x.post)))
  }), 200)
  const i = h('input', { type: 'search', value: lastQ, placeholder: 'Word or phrase', oninput: e => go(e.target.value) })
  if (lastQ) go(lastQ); else setTimeout(() => i.focus(), 0)
  return ['Search', h('div', { className: 'f' }, i), list]
}
const titleOf = (c, b = 0) => toc[tocAt(c, b)]?.title || 'Section ' + (c + 1)

const ruleItem = (r, b) => h('div', { className: 'item' + (r.off ? ' off' : '') }, h('div', { className: 'top' }, h('span', { className: 't' }, r.cut ? 'Removed: “' + r.find + '”' : r.find + ' → ' + (r.replace || '(removed)')), h('small', {}, r.global ? 'All novels' : 'This novel')), h('div', { className: 'acts' },
  h('button', { className: 'link', onclick: () => r.cut ? cutBox(r) : fixWord(r) }, 'Edit'),
  h('button', { className: 'link', onclick: run(async () => { await api('rules', { b, rule: { ...r, off: !r.off } }); await rulesChanged() }) }, r.off ? 'Turn on' : 'Turn off'),
  h('button', { className: 'link', onclick: run(async () => { await api('rules/delete', { b, id: r.id }); await rulesChanged() }) }, 'Delete')))
async function pNames () {
  const rules = await api('rules?b=' + book.id)
  const found = h('div', {}, h('p', { className: 'note' }, 'Reading the novel…'))
  api('names?b=' + book.id).then(v => {
    const fix = n => h('button', { className: 'link', onclick: () => fixWord({ find: n, case: true }) }, 'Fix')
    const names = v.found; const list = h('div')
    const draw = q => list.replaceChildren(...names.filter(n => !q || n.name.toLowerCase().includes(q)).slice(0, 200).map(n => h('div', { className: 'item' }, h('div', { className: 'top' }, h('span', { className: 't' }, n.name + ' ', h('small', {}, n.count)), fix(n.name)), n.like && h('small', { className: 'like' }, 'Looks like: ' + n.like.join(', ')))))
    names.sort((a, b) => !!b.like - !!a.like || b.count - a.count); draw('')
    const ai = Object.entries(v.ai)
    found.replaceChildren(...[h('p', { className: 'note' }, 'Similar spellings are listed first. They are often the same person.'), h('div', { className: 'f' }, h('input', { type: 'search', placeholder: 'Filter names', oninput: e => draw(e.target.value.toLowerCase()) })), list,
      ai.length && h('h3', {}, 'Names the AI is using'), ai.length && h('p', { className: 'note' }, 'Collected during translation so each name stays the same in every chapter. Change one here and finished chapters follow.'),
      ...ai.slice(0, 500).map(([s, d]) => h('div', { className: 'item' }, h('small', {}, s), h('input', { type: 'text', value: d, 'aria-label': 'Translation of ' + s, onchange: run(async e => { await api('names', { b: book.id, src: s, dst: e.target.value }); await rulesChanged() }) })))].filter(Boolean))
  }, e => found.replaceChildren(h('p', { className: 'err' }, e.message)))
  return ['Names and words', h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => fixWord({}) }, 'Fix a word or name'), h('button', { onclick: () => cutBox({}) }, 'Remove watermarks')), rules.length ? h('div', {}, rules.map(r => ruleItem(r, book.id))) : h('p', { className: 'note' }, 'No fixes yet. You can also select a word while reading and choose Fix word.'), h('h3', {}, 'Names in this novel'), found]
}

/* ---------- bookmarks and notes ---------- */
// A bookmark counts as "here" while its paragraph is anywhere on screen.
function here () {
  const v = view.getBoundingClientRect()
  return marks.find(m => { if (m.ch !== ch || m.note) return false; const e = $(`#page [data-b="${m.block}"]`); if (!e) return true; const q = e.getBoundingClientRect(); return paged() ? q.right > v.left + 4 && q.left < v.right - 4 : q.bottom > v.top + 8 && q.top < v.bottom })
}
const setMarks = l => { marks = l; drawMarks(); $('#b-mark').setAttribute('aria-pressed', !!here()); if (panel === 'notes') drawPanel() }
function drawMarks () {
  for (const e of document.querySelectorAll('#page .chnote')) e.remove()
  for (const e of document.querySelectorAll('#page mark.nt')) { const p = e.parentNode; e.replaceWith(...e.childNodes); p.normalize() }
  for (const e of document.querySelectorAll('#page .bm')) e.classList.remove('bm')
  const top = []
  for (const m of marks) {
    if (m.ch !== ch) continue
    if (m.block < 0) { top.push(h('button', { className: 'chnote', onclick: e => showNote(m, e.currentTarget) }, h('small', {}, 'Chapter note'), m.note)); continue }
    const e = $(`#page [data-b="${m.block}"]`); if (e) m.note ? markWords(e, m) : e.classList.add('bm')
  }
  $('#page').prepend(...top)
}
const flat = s => s.replace(/\s+/g, ' ')
// markWords highlights the words a note belongs to. If they have been edited
// away, the whole paragraph is highlighted so the note is never lost.
function markWords (e, m) {
  const at = []; let text = '' // at[i] is where character i of the flat text lives
  const w = document.createTreeWalker(e, NodeFilter.SHOW_TEXT)
  for (let n = w.nextNode(); n; n = w.nextNode()) for (let i = 0; i < n.data.length; i++) { const sp = /\s/.test(n.data[i]); if (sp && (!text || text.endsWith(' '))) continue; text += sp ? ' ' : n.data[i]; at.push([n, i]) }
  const q = m.quote.replace(/…$/, '').trim(); let from = -1; let to = 0
  for (let i = q ? text.indexOf(q) : -1; i >= 0; i = text.indexOf(q, i + 1)) if (from < 0 || Math.abs(i - (m.at || 0)) < Math.abs(from - (m.at || 0))) { from = i; to = i + q.length }
  const tail = text.slice(m.at || 0).trim()
  if (from < 0 && tail && q.startsWith(tail)) { from = m.at || 0; to = text.length } // it goes on in the next paragraph
  if (from < 0) { from = 0; to = text.length }
  const parts = []
  for (let i = from; i < to; i++) { const [n, k] = at[i]; const l = parts[parts.length - 1]; if (l && l.n === n) l.b = k + 1; else parts.push({ n, a: k, b: k + 1 }) }
  for (const p of parts.reverse()) { const r = document.createRange(); r.setStart(p.n, p.a); r.setEnd(p.n, p.b); const k = h('mark', { className: 'nt', title: 'Tap to read the note' }); k.dataset.note = m.id; r.surroundContents(k) }
}
function showNote (m, el) {
  const t = $('#seltools'); t.dataset.kind = 'note'
  t.replaceChildren(h('div', { className: 'pop' }, h('p', {}, m.note), h('div', { className: 'acts' }, h('button', { onclick: () => { hideSel(); editNote(m) } }, 'Edit'), h('button', { onclick: run(async () => { hideSel(); setMarks(await api('marks/delete', { b: book.id, id: m.id })); toast('Note deleted.') }) }, 'Delete'), h('button', { onclick: hideSel }, 'Close'))))
  t.hidden = false
}
const toggleMark = run(async () => {
  const m = here()
  if (m) { setMarks(await api('marks/delete', { b: book.id, id: m.id })); toast('Bookmark removed.'); return }
  const n = place().block; const e = $(`#page [data-b="${n}"]`)
  setMarks(await api('marks', { b: book.id, mark: { ch, block: n, quote: (e?.textContent || '').trim().replace(/\s+/g, ' ').slice(0, 160) } })); toast('Bookmarked.')
})
function editNote (m) {
  const t = h('textarea', { value: m.note || '', style: 'min-height:120px', 'aria-label': 'Note' })
  dialog(false, h('form', { onsubmit: run(async e => { e.preventDefault(); if (!t.value.trim() && !m.id) return t.focus(); setMarks(await api('marks', { b: book.id, mark: { ...m, note: t.value } })); $('#dlg').close() }) }, h('h2', {}, m.block < 0 ? 'Note for this chapter' : 'Note'), m.quote && h('p', { className: 'prev' }, m.quote.length > 200 ? m.quote.slice(0, 200) + '…' : m.quote), h('div', { className: 'f' }, t), h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Save'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel'))))
  t.focus()
}
async function pNotes () {
  const b = (await api('library')).find(x => x.id === book.id) || {}
  const set = o => run(() => api('book', { b: book.id, ...o }))()
  const item = m => h('div', { className: 'item' }, h('button', { className: 'hitrow', style: 'border:0;padding:0', onclick: () => { closePanel(); load(m.ch, { block: m.block, mark: true }) } }, h('small', {}, titleOf(m.ch, m.block)), m.note ? h('span', {}, m.note) : (m.quote || 'Bookmark'), m.note && m.quote && h('small', {}, m.quote.slice(0, 120))), h('div', { className: 'acts', style: 'margin:5px 0 0' }, h('button', { className: 'link', onclick: () => editNote(m) }, m.note ? 'Edit' : 'Add a note'), h('button', { className: 'link', onclick: run(async () => setMarks(await api('marks/delete', { b: book.id, id: m.id }))) }, 'Delete')))
  const notes = marks.filter(m => m.note); const bms = marks.filter(m => !m.note)
  return ['Bookmarks and notes', h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => toggleMark() }, here() ? 'Remove bookmark here' : 'Bookmark this place'), h('button', { onclick: () => editNote({ ch, block: -1, quote: '' }) }, 'Note for this chapter')),
    h('h3', {}, 'Bookmarks'), bms.length ? h('div', {}, bms.map(item)) : h('p', { className: 'note' }, 'None yet. Tap the middle of the page, then the bookmark sign at the top.'),
    h('h3', {}, 'Notes'), notes.length ? h('div', {}, notes.map(item)) : h('p', { className: 'note' }, 'None yet. Select words in the novel and choose Note. The words stay highlighted, and a tap shows the note.'),
    h('h3', {}, 'This novel'), field('Reading status', h('select', { onchange: e => set({ status: e.target.value }) }, [['', 'Automatic'], ...STATUS].map(([k, t]) => h('option', { value: k, selected: k === b.status }, t)))), h('div', { className: 'f' }, h('span', {}, 'Rating'), stars(b.rating || 0, n => set({ rating: n }))), field('Your notes about this novel', h('textarea', { value: b.note || '', onchange: e => set({ note: e.target.value }) }))]
}

/* ---------- AI ---------- */
let aiScope = 'ch'; let from = 1; let to = 1; let redo = false
const aiReq = () => ({ b: book.id, task: { mode: ui.task, lang: ui.task === 'translate' ? ui.lang : '', extra: ui.extra }, chapters: aiScope === 'all' ? [...Array(book.chapters).keys()] : aiScope === 'range' ? Array.from({ length: Math.max(0, to - from + 1) }, (_, i) => from - 1 + i) : [ch], blocks: aiScope === 'sel' ? sel : [], redo: redo || aiScope === 'sel' })
async function getTools (fresh) { if (!tools || fresh) tools = await api('ai/tools'); return tools }
async function pAI () {
  const [ts, st] = await Promise.all([getTools(), api('settings')]); S = st
  const cur = ts.find(t => t.id === S.provider)
  if (aiScope === 'sel' && !sel.length) aiScope = 'ch'
  if (from > book.chapters || (from === 1 && to === 1)) { from = ch + 1; to = Math.min(book.chapters, ch + 10) }
  const pickTool = h('select', { onchange: run(async e => { if (e.target.value === '+') return aiSetup(); await api('settings', { provider: e.target.value }); drawPanel() }) }, !cur && h('option', { selected: true, disabled: true }, 'Choose an AI tool'), ts.map(t => h('option', { value: t.id, selected: t.id === S.provider }, t.name + (t.found ? '' : ' (not found)'))), h('option', { value: '+' }, 'Set up AI tools…'))
  const out = ['AI', field('Tool', pickTool)]
  if (cur && !cur.found) out.push(h('p', { className: 'err' }, cur.name + (cur.kind === 'local' ? ' did not answer. Check that it runs on your PC, and that its address is right.' : ` is not installed on this ${PC}.`)), h('div', { className: 'acts' }, h('button', { onclick: aiSetup }, 'Set it up')))
  out.push(h('div', { className: 'f' }, h('span', {}, 'What to do')), seg([['translate', 'Translate'], ['fix', 'Fix rough translation'], ['custom', 'Custom']], ui.task, v => { ui.task = v; saveUI(); drawPanel() }))
  if (ui.task === 'translate') out.push(field('Into', h('input', { type: 'text', value: ui.lang, list: 'langs', oninput: e => { ui.lang = e.target.value; saveUI() } })), h('datalist', { id: 'langs' }, LANGS.map(l => h('option', { value: l }))))
  out.push(field(ui.task === 'custom' ? 'What should the AI change?' : 'Extra instructions (optional)', h('textarea', { value: ui.extra, placeholder: ui.task === 'custom' ? 'Example: make the dialogue less formal' : 'Example: keep honorifics like senior brother', oninput: e => { ui.extra = e.target.value; saveUI() } })))
  const manual = S.provider === 'manual'
  const scopes = [sel.length && ['sel', plural(sel.length, 'selected paragraph')], ['ch', 'This chapter'], !manual && ['range', 'Chapters'], !manual && ['all', 'Whole novel']].filter(Boolean)
  if (!scopes.some(s => s[0] === aiScope)) aiScope = 'ch'
  out.push(h('div', { className: 'f' }, h('span', {}, 'Which part')), seg(scopes, aiScope, v => { aiScope = v; drawPanel() }))
  if (aiScope === 'range') { const n = (v, f) => h('input', { type: 'number', min: 1, max: book.chapters, value: v, oninput: e => f(Math.max(1, Math.min(book.chapters, +e.target.value || 1))) }); out.push(h('div', { className: 'f in' }, n(from, v => { from = v }), h('span', { style: 'margin:0 8px' }, 'to'), n(to, v => { to = v }))) }
  if (aiScope === 'all') out.push(h('p', { className: 'note' }, `All ${book.chapters.toLocaleString()} sections will be sent to ${cur ? cur.name : 'the AI'}. A long novel can use up a plan's limit. If it does, the work pauses, finished parts stay, and you can resume later or with another tool.`))
  if (aiScope !== 'sel') out.push(check('Redo parts that are already done', redo, v => { redo = v }))
  if (manual) { out.push(manualBox()); return out }
  out.push(h('div', { className: 'acts' }, h('button', { className: 'main', disabled: !cur, onclick: run(async () => { await api('job', aiReq()); redo = false; seen = 0; hiddenJob = 0; closePanel(); poll(); toast('The AI has started. Finished parts show up by themselves.') }) }, 'Start')))
  if (edited.has(ch)) out.push(h('div', { className: 'acts' }, h('button', { onclick: run(async () => { await api('revert', { b: book.id, ch, block: -1 }); changed([ch]); await reload(); await refreshToc(); drawPanel(); toast('This chapter is back to the original text.') }) }, 'Undo all changes in this chapter'), h('button', { onclick: () => dropBox(book.id) }, 'Remove translation…')))
  else if (edited.size) out.push(h('div', { className: 'acts' }, h('button', { onclick: () => dropBox(book.id) }, 'Remove translation…')))
  return out
}
function manualBox () {
  const d = h('div'); const reply = h('textarea', { placeholder: "Paste the AI's whole reply here", style: 'min-height:120px' }); const info = h('p', { className: 'note' }, 'Copy the text, send it in the Claude, ChatGPT or Gemini app, then paste the reply below.'); const err = h('p', { className: 'err', hidden: true })
  let sent = ''; const share = h('button', { hidden: true, onclick: () => A.shareText(sent) }, 'Send to an app')
  // Redo covers every part each time, so manual mode undoes the chapter first instead.
  const req = () => { const r = aiReq(); if (aiScope !== 'sel') r.redo = false; return r }
  d.append(info, h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => {
    if (redo && aiScope !== 'sel') { await api('revert', { b: book.id, ch, block: -1 }); redo = false; changed([ch]); await reload() }
    const v = await api('manual/prompt', req()); if (!v.left) { info.textContent = 'This part is already done.'; return }
    await copy(v.prompt); sent = v.prompt; share.hidden = false; info.textContent = 'Copied. Paste it into your chat app.' + (v.left > 1 ? ` This chapter needs ${v.left} rounds.` : '')
  }) }, 'Copy text for the AI'), share), reply, err, h('div', { className: 'acts', style: 'margin-top:8px' }, h('button', { onclick: async () => {
    err.hidden = true
    try { const v = await api('manual/apply', { ...req(), reply: reply.value }); reply.value = ''; edited.add(ch); changed([ch]); await reload(); refreshToc(); const left = aiScope === 'sel' ? 0 : (await api('manual/prompt', req())).left; info.textContent = `Applied ${plural(v.applied, 'paragraph')}.` + (left ? ' Copy the next part to continue.' : ' This part is done.') } catch (e) { err.textContent = e.message; err.hidden = false }
  } }, 'Apply reply')))
  return d
}
async function copy (t) { A.copy(t, '') }

const aiSetup = run(async () => {
  const [ts, st] = await Promise.all([getTools(true), api('settings')]); S = st
  const row = t => {
    const msg = h('small'); const more = h('div')
    const save = o => run(() => api('settings', o))()
    if (t.kind === 'local') {
      const port = t.id === 'ollama' ? '11434' : '1234'
      const fix = v => { v = v.trim().replace(/\/+$/, ''); if (!v) return ''; if (!/^https?:/.test(v)) v = 'http://' + v; if (!/:\d+(\/|$)/.test(v.slice(6))) v = v.replace(/^(https?:\/\/[^/]+)/, '$1:' + port); return /\/v1$/.test(v) ? v : v + '/v1' }
      more.append(h('p', { className: 'note' }, t.id === 'ollama' ? 'In Ollama on your PC, open Settings and turn on "Expose Ollama to the network".' : 'In LM Studio on your PC, open Developer, start the server, and turn on "Serve on Local Network".', ' Then type the address of the PC here.'),
        h('div', { className: 'f' }, h('input', { type: 'text', inputMode: 'url', autocapitalize: 'off', spellcheck: false, placeholder: 'Example: 192.168.1.5', 'aria-label': 'Address of the PC', value: S.urls?.[t.id] || '', onchange: async e => { await save({ urls: { [t.id]: fix(e.target.value) } }); aiSetup() } })))
    }
    if (t.kind === 'api') more.append(h('div', { className: 'f' }, h('input', { type: 'password', placeholder: S.hasKey[t.id] ? 'Key saved. Type to replace it' : 'API key', autocomplete: 'off', onchange: e => save({ keys: { [t.id]: e.target.value } }) })))
    if (t.kind !== 'manual') {
      const m = h('input', { type: 'text', value: S.models[t.id] || '', placeholder: t.model ? 'Model (default ' + t.model + ')' : t.kind === 'cli' ? "Model (optional, uses the tool's default)" : 'Model name', onchange: e => save({ models: { [t.id]: e.target.value } }) })
      // A phone shows no suggestions while typing a model, so the models become a list to choose from.
      if (t.id !== 'anthropic' && (t.kind === 'local' ? t.found : S.hasKey[t.id])) api('ai/models?p=' + t.id).then(l => {
        if (!l.length) return
        const cur = S.models[t.id] || (t.kind === 'local' ? l[0] : ''); if (cur && cur !== S.models[t.id]) { S.models[t.id] = cur; save({ models: { [t.id]: cur } }) }
        if (cur && !l.includes(cur)) l.unshift(cur)
        m.replaceWith(h('select', { 'aria-label': 'Model', onchange: e => save({ models: { [t.id]: e.target.value } }) }, t.model && h('option', { value: '', selected: !cur }, 'Default (' + t.model + ')'), l.map(x => h('option', { value: x, selected: x === cur }, x))))
      }, () => {})
      more.append(h('div', { className: 'f' }, m))
      more.append(h('div', { className: 'acts' }, h('button', { disabled: !t.found, onclick: async e => { e.target.disabled = true; msg.textContent = ' Testing…'; try { const v = await api('ai/test', { provider: t.id }); msg.textContent = ' Working. It answered: ' + v.text } catch (x) { msg.textContent = ' ' + x.message } e.target.disabled = false } }, 'Test'), msg))
    }
    return h('div', { className: 'item' }, h('div', { className: 'top' }, h('b', {}, t.name), h('small', {}, S.provider === t.id ? 'In use' : t.kind === 'cli' || t.kind === 'local' ? (t.found ? 'Ready' : 'Not found') : '')), h('p', { className: 'note', style: 'margin:2px 0 8px' }, t.note), more, S.provider !== t.id && h('button', { className: 'link', onclick: run(async () => { await api('settings', { provider: t.id }); aiSetup() }) }, 'Use this'))
  }
  const d = dialog(true, h('h2', {}, 'AI tools'), h('p', { className: 'note' }, 'Use whichever tool you have at the moment and switch any time. Your translations stay in the book. With a Claude, ChatGPT or Gemini subscription, choose copy and paste.'), ts.map(row),
    h('div', { className: 'item' }, field('Chapters at the same time (higher is faster but reaches plan limits sooner)', h('input', { type: 'number', min: 1, max: 6, value: S.parallel, onchange: e => run(() => api('settings', { parallel: Math.max(1, Math.min(6, +e.target.value || 1)) }))() }))),
    h('div', { className: 'acts' }, h('button', { onclick: aiSetup }, 'Check again'), h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done')))
  d.onclose = () => { d.onclose = null; if (panel === 'ai') drawPanel() }
})

/* ---------- AI progress ---------- */
let seen = 0; let pollT; let hiddenJob = 0; let jobWas = ''
const poll = run(async () => {
  clearTimeout(pollT)
  const j = await api('job'); const box = $('#job')
  if (!j || j.id === hiddenJob || j.status === 'cancelled') { box.hidden = true; return }
  if (book?.id === j.book && j.sections !== seen) {
    seen = j.sections; const fresh = new Set(j.changed); changed(fresh); j.changed.forEach(c => edited.add(c))
    if (fresh.has(ch) && !editing && !orig && getSelection().isCollapsed) await reload()
    if (j.status === 'done' || j.sections % 5 === 0) refreshToc()
  }
  const act = a => h('button', { onclick: run(async () => { await api('job/control', { act: a }); poll() }) }, a[0].toUpperCase() + a.slice(1))
  if (book && j.status !== jobWas) { if (j.status === 'paused' && jobWas) toast('The AI work is paused. ' + (j.error || '')); if (j.status === 'done' && jobWas) toast('The AI has finished.') } jobWas = j.status
  const verb = { translate: 'Translating', fix: 'Fixing translation', custom: 'Editing' }[j.mode]
  box.hidden = false
  box.replaceChildren(...[h('b', {}, j.status === 'done' ? 'Finished' : j.status === 'paused' ? 'Paused' : verb + '…'), h('div', { className: 'm' }, h('i', { style: `width:${100 * j.done / j.total}%` })), h('span', {}, `${j.done.toLocaleString()} of ${plural(j.total, 'section')}`), h('span', { className: j.error ? 'err' : 'note' }, j.error || (j.skipped ? `${plural(j.skipped, 'paragraph')} came back empty. Start again to retry them.` : '')),
    j.status === 'running' && act('pause'), j.status === 'paused' && act('resume'), j.status === 'paused' && h('button', { onclick: aiSetup }, 'Switch tool'), (j.status === 'running' || j.status === 'paused') && act('cancel'), j.status === 'done' && h('button', { onclick: () => { hiddenJob = j.id; box.hidden = true } }, 'Close')].filter(Boolean))
  if (j.status === 'running') pollT = setTimeout(poll, 1000)
})

/* ---------- settings on the shelf ---------- */
const libNames = run(async () => {
  const rules = await api('rules?b=')
  dialog(true, h('h2', {}, 'Names and words'), h('p', { className: 'note' }, 'These fixes apply to all novels. To fix a word in one novel only, open that novel and use Names there.'),
    rules.length ? h('div', {}, rules.map(r => ruleItem(r, ''))) : h('p', { className: 'note' }, 'No fixes yet.'),
    h('div', { className: 'acts', style: 'margin-top:14px' }, h('button', { onclick: () => fixWord({}) }, 'Fix a word or name'), h('button', { onclick: () => cutBox({}) }, 'Remove a line'), h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done')))
})
const libLook = run(async () => {
  libAgain = libLook
  const [t, ...k] = await pLook()
  dialog(false, h('h2', {}, t), h('p', { id: 'sample' }, 'This is how your novels will look.'), ...k, h('div', { className: 'acts', style: 'margin-top:14px' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done')))
  sample()
})
// The library has no open page, so its Font dialog shows a sample line.
function sample () { const e = $('#sample'); if (e) { e.style.background = shown('paper'); e.style.color = shown('ink') } }
const exportBook = run(async (id = book.id) => { toast('Saving…'); const v = await api('export', { b: id }); $('#toast').hidden = true; exported(v.path) })

/* ---------- wiring ---------- */
$('#lib-open').onclick = pick; $('#lib-web').onclick = () => linkBox(); $('#lib-write').onclick = enterWriter; $('#lib-names').onclick = libNames; $('#lib-ai').onclick = () => aiSetup(); $('#lib-look').onclick = libLook; $('#lib-voice').onclick = libVoice; $('#b-listen').onclick = narToggle
$('#b-lib').onclick = () => toNovel(); $('#b-mark').onclick = () => toggleMark(); $('#b-toc').onclick = toggleToc
for (const p of ['search', 'names', 'notes', 'art', 'ai', 'look']) $('#b-' + p).onclick = () => openPanel(p)
/* The switch between the book as it was and the reader's version of it. It is
   there as soon as a novel has any change, at the top and beside Play. */
const hasChanges = () => edited.size > 0 || fixes > 0 || art.pictures.some(p => p.kept && p.placed)
function origSwitch () {
  if (!book || !hasChanges()) return null
  const b = (on, text, title) => h('button', { type: 'button', 'aria-pressed': String(orig === on), title: title + ' (press O to switch)', onclick: () => orig !== on && toggleOrig() }, text)
  return h('span', { className: 'switch', role: 'group', 'aria-label': 'Text shown and read aloud' }, b(true, 'Original', 'The book without translations, edits or word fixes'), b(false, shownSrc === 'ai' ? 'Translated' : 'Edited', 'The text with your translations, edits and word fixes'))
}
function drawOrig () { $('#b-orig').replaceChildren(origSwitch() || ''); if (nar.on) narBar() }
const toggleOrig = run(async () => {
  if (!orig && !hasChanges()) return toast('This novel has no translations or edits yet, so this is the original.')
  if (nar.on && !nar.paused) narHush() // not a word more of the other text
  orig = !orig; toc = orig ? names.raw : names.toc; if (!$('#toc').hidden) drawToc(); drawOrig(); await reload(); if (panel === 'voice') drawPanel(); narRevoice() // the narrator goes on with the same paragraph
})
$('#prev').onclick = () => chapterBy(-1); $('#next').onclick = () => chapterBy(1)
$('#where').onclick = toNovel; $('#n-lib').onclick = run(library); $('#n-look').onclick = libLook; $('#n-more').onclick = e => popMenu(e.currentTarget, novelItems(nv.book.id))
for (const w of document.querySelectorAll('.win')) w.before(tintBtn())
const icon = d => { const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); s.setAttribute('viewBox', '0 0 14 14'); s.setAttribute('width', 14); s.setAttribute('height', 14); s.setAttribute('aria-hidden', true); const p = document.createElementNS(s.namespaceURI, 'path'); p.setAttribute('d', d); s.append(p); return s }
function zoom (d) { ui.size = Math.max(13, Math.min(34, ui.size + d)); relook(); if (panel === 'look') drawPanel() }
document.addEventListener('keydown', e => {
  if (!e.key) return
  if (ctrl(e) && e.key.toLowerCase() === 'o') { e.preventDefault(); pick(); return }
  if (inWriter) { wKeys(e); return }
  if (nv && !$('#dlg').open && !e.ctrlKey && !e.metaKey && !e.altKey) {
    if (e.key === 'Escape') { e.preventDefault(); if (e.target.matches('input')) e.target.blur(); else run(library)() } else if (e.key === 'Enter' && e.target === document.body) { e.preventDefault(); $('#n-go').click() }
    return
  }
  if (!book || $('#dlg').open) return
  if (editing) { if (e.key === 'Escape') stopEdit(false); else if (e.key === 'Enter' && ctrl(e)) { e.preventDefault(); stopEdit(true) } return }
  if (ctrl(e)) {
    const f = { f: () => { if (panel !== 'search') openPanel('search'); else $('#panel input').focus() }, '=': () => zoom(1), '+': () => zoom(1), '-': () => zoom(-1), b: () => format('b'), i: () => format('i'), arrowright: () => chapterBy(1), arrowleft: () => chapterBy(-1) }[e.key.toLowerCase()]
    if (f && !(e.target.matches('input,textarea') && e.key.startsWith('Arrow'))) { e.preventDefault(); f() }
    return
  }
  if (e.target.matches('input,textarea,select')) { if (e.key === 'Escape') e.target.blur(); return }
  if (e.altKey || e.metaKey || e.ctrlKey || (e.target.matches('button') && (e.key === ' ' || e.key === 'Enter'))) return
  if (e.repeat && (paged() ? view.scrollLeft + view.clientWidth >= view.scrollWidth - 4 || view.scrollLeft < 4 : view.scrollTop + view.clientHeight >= view.scrollHeight - 4 || view.scrollTop < 4) && Date.now() - loadedAt < 700) { e.preventDefault(); return }
  const f = { ArrowRight: () => turn(1), ArrowLeft: () => turn(-1), PageDown: () => turn(1), PageUp: () => turn(-1), ' ': () => turn(e.shiftKey ? -1 : 1), Home: goTop, End: goEnd, ArrowDown: () => paged() ? turn(1) : (view.scrollTop += 60), ArrowUp: () => paged() ? turn(-1) : (view.scrollTop -= 60), Escape: () => panel ? openPanel(panel) : !$('#toc').hidden ? toggleToc() : run(library)(), c: toggleToc, o: toggleOrig, n: () => openPanel('names'), l: narToggle, s: () => narSkip(1), w: () => narSkip(-1), m: () => openPanel('notes'), b: toggleMark, a: () => openPanel('ai'), i: () => openPanel('art'), f: () => openPanel('look'), h: toNovel }[e.key.length === 1 ? e.key.toLowerCase() : e.key]
  if (f) { e.preventDefault(); f() }
})
addEventListener('beforeunload', () => { if (pend) navigator.sendBeacon('/api/progress', JSON.stringify(pend)) })
const openPath = run(async p => { if ($('#dlg').open) $('#dlg').close(); await flush(); await openBook({ path: p }) })

addEventListener('DOMContentLoaded', run(async () => {
  try { document.body.dataset.theme = localStorage.theme || 'light'; document.body.dataset.color = localStorage.color || 'blue' } catch {}
  try {
    const s = await api('settings')
    Object.assign(ui, s.ui || {}); await loadFonts().catch(() => {}); look()
    await (ui.room === 'writer' ? enterWriter() : library())
  } finally { phoneSync(); A.ready() }
  poll(); artPoll()
}))
