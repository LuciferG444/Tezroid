'use strict'
/* The phone's own parts: the buttons at the bottom, sheets, the bars that come
   with a tap, page turning with a finger, and what Android asks for. */

/* ---------- signs ---------- */
const IC = {
  lib: 'M4 4h4v16H4zM10 4h4v16h-4zM16.2 5.2l3.4-.9 3.1 14.7-3.5.8z', add: 'M12 5v14M5 12h14', pen: 'M4 20l1-4.5L16.5 4 20 7.5 8.5 19zM14 6.5l3.5 3.5', set: 'M4 7h9M17 7h3M4 17h3M11 17h9M15 4.5v5M9 14.5v5',
  left: 'M15 5l-7 7 7 7', right: 'M9 5l7 7-7 7', dots: 'M12 5.5v.01M12 12v.01M12 18.5v.01', list: 'M4 6h16M4 12h16M4 18h10', play: 'M8 5.5v13l10.5-6.5z', pause: 'M8.5 5.5v13M15.5 5.5v13', stop: 'M6.5 6.5l11 11M17.5 6.5l-11 11',
  back: 'M18 6l-8 6 8 6zM6.5 6v12', skip: 'M6 6l8 6-8 6zM17.5 6v12', listen: 'M4 14v-1a8 8 0 0 1 16 0v1M4 14h3v5H5.5A1.5 1.5 0 0 1 4 17.5zM20 14h-3v5h1.5a1.5 1.5 0 0 0 1.5-1.5z',
  ai: 'M12 4l1.8 5.200L19 11l-5.2 1.800L12 18l-1.8-5.200L5 11l5.2-1.800zM19 16.5v4M17 18.5h4', note: 'M5 4h14v11l-5 5H5zM19 15h-5v5M8.5 8.5h7M8.5 12h4', text: 'M3 18L8 6l5 12M4.7 14h6.600M15 18l3-7.5 3 7.5M16 15.5h4', undo: 'M8 5L4 9l4 4M4 9h10a5.5 5.5 0 0 1 0 11h-3', redo: 'M16 5l4 4-4 4M20 9H10a5.5 5.5 0 0 0 0 11h3'
}
function ic (n) {
  const s = document.createElementNS('http://www.w3.org/2000/svg', 'svg'); for (const [k, v] of [['viewBox', '0 0 24 24'], ['width', 24], ['height', 24], ['class', 'ic ic-' + n], ['aria-hidden', true]]) s.setAttribute(k, v)
  const p = document.createElementNS(s.namespaceURI, 'path'); p.setAttribute('d', IC[n]); s.append(p); return s
}
for (const [id, n] of [['n-lib', 'left'], ['b-lib', 'left'], ['t-back', 'left'], ['w-back', 'left'], ['n-more', 'dots'], ['b-more', 'dots'], ['w-more', 'dots'], ['prev', 'left'], ['next', 'right'], ['w-chapters', 'list']]) $('#' + id).replaceChildren(ic(n))
for (const [id, n] of [['b-toc', 'list'], ['b-listen', 'listen'], ['b-ai', 'ai'], ['b-notes', 'note'], ['b-look', 'text']]) $('#' + id).prepend(ic(n))

/* ---------- where the person is ---------- */
let barsOn = false // the bars over the page
const at = () => !$('#library').hidden ? 'library' : !$('#novel').hidden ? 'novel' : !$('#reader').hidden ? 'reader' : !$('#w-home').hidden ? 'mine' : !$('#w-toc').hidden ? 'contents' : 'desk'
const inDialog = () => $('#dlg').open || menuOpen >= 0
const sheetOpen = () => ['#panel', '#toc'].find(s => at() === 'reader' && !$(s).hidden) || ['#w-panel', '#w-list'].find(s => at() === 'desk' && !$(s).hidden) || ''
function phoneSync () {
  const a = at(); const b = document.body
  if (b.dataset.at !== a) { b.dataset.at = a; if (a !== 'reader') { barsOn = false; b.classList.remove('chrome') } drawTabs2(); drawWeb() }
  const s = menuOpen >= 0 ? 'menu' : sheetOpen()
  if ($('#scrim').hidden === !!s) $('#scrim').hidden = !s // a change here comes back to this function
  $('#scrim').className = s === 'menu' ? 'top' : s === '#panel' && panel === 'look' ? 'clear' : ''
  phoneLook()
}
new MutationObserver(phoneSync).observe(document.body, { subtree: true, childList: false, attributes: true, attributeFilter: ['hidden', 'open'] })
new MutationObserver(phoneSync).observe(document.body, { childList: true }) // menus
$('#scrim').onclick = () => { if (menuOpen >= 0) return closeMenu(); const s = sheetOpen(); if (s) closeSheet(s) }
const closeSheet = s => { document.activeElement?.blur(); if (s === '#panel') closePanel(); else if (s === '#w-panel') wOpen(''); else $(s).hidden = true }
// A tap beside a dialog closes it, unless something was typed there.
$('#dlg').addEventListener('click', e => { const d = e.currentTarget; if (e.target === d && e.clientY < d.getBoundingClientRect().top && ![...d.querySelectorAll('input:not([type=checkbox],[type=range],[type=file],[type=radio]),textarea,[contenteditable]')].some(i => i.value !== i.defaultValue || i.isContentEditable)) d.close() })

function setChrome (on) { if (barsOn === on) return; barsOn = on; document.body.classList.toggle('chrome', on); phoneLook() }

/* ---------- the edges of the screen ---------- */
let edge = { top: 0, bottom: 0, left: 0, right: 0, cut: 0, low: 0, keys: false }; let lookWas = ''; let readerWas = ''
const lum = c => { const m = c.match(/[\d.]+/g); if (!m) return 1; const [r, g, b] = c[0] === '#' ? [1, 3, 5].map(i => parseInt(c.slice(i, i + 2), 16)) : m.map(Number); return (r * 0.3 + g * 0.59 + b * 0.11) / 255 }
function phoneLook () {
  if (!document.body.dataset.at) return
  const reading = at() === 'reader'; const hide = reading && ui.hideBars && !barsOn && !inDialog() && !sheetOpen()
  const r = document.documentElement.style
  r.setProperty('--rt', (ui.hideBars ? edge.cut : edge.top) + 'px'); r.setProperty('--rb', (ui.hideBars ? edge.low : edge.bottom) + 'px')
  const css = getComputedStyle(document.body); const page = shown('paper')
  const top = reading && !barsOn ? page : at() === 'desk' || at() === 'contents' ? css.getPropertyValue('--bg').trim() : css.getPropertyValue('--paper').trim(); const col = hex(reading ? page : css.getPropertyValue('--bg').trim())
  const k = [lum(top) < 0.5, hide, col]; if (String(k) !== lookWas) { lookWas = String(k); A.look(...k) }
  // Android's menu for selected words stays away only where the page has its own.
  const o = [reading && !inDialog() && !panel, reading && ui.keepOn && !nar.on, reading && ui.volume && !nar.on && !inDialog() && !sheetOpen()]; if (String(o) !== readerWas) { readerWas = String(o); A.reader(...o) }
}
function phoneInsets (o) {
  edge = o; const r = document.documentElement.style
  for (const [k, v] of [['--it', o.top], ['--ib', o.bottom], ['--il', o.left], ['--ir', o.right]]) r.setProperty(k, v + 'px')
  document.body.classList.toggle('typing', o.keys); fullHeight(); phoneLook()
}
// The page of a novel keeps its height while the keyboard is open.
const fullHeight = () => { if (!edge.keys) document.documentElement.style.setProperty('--full', innerHeight + 'px') }
addEventListener('resize', fullHeight); fullHeight()
document.addEventListener('focusin', e => { if (e.target.matches?.('#dlg input,#dlg textarea,.side input,.side textarea,#w-panel textarea,#w-panel input')) setTimeout(() => e.target.scrollIntoView({ block: 'nearest' }), 350) })

/* ---------- the bottom of the library ---------- */
const addItems = () => [['Scan the phone for books', scanPhone], ['Open a file (EPUB, PDF or ZIP)', pick], ['Novel from a link', () => linkBox()], webHas(shelfList) && ['Check for new chapters', webAll], '', ['Bring my library over from the PC', backupBox]]
const settingsItems = () => [['Theme…', () => popMenu($('#tabs').lastChild, tintItems(appearance))], ['Text and page…', () => libLook()], ['Voices…', () => libVoice()], ['AI tools…', () => aiSetup()], ['Names and words…', () => libNames()], ['New chapters…', webMode], ['Back up and restore…', backupBox], '', ['What everything does', guideBox], ['About', aboutBox]]
function drawTabs2 () {
  const a = document.body.dataset.at; const t = (name, i, on, f) => h('button', { 'aria-current': on ? 'page' : null, onclick: f }, ic(i), name)
  $('#tabs').replaceChildren(t('Library', 'lib', a === 'library', () => { if (at() === 'library') $('#library main').scrollTo({ top: 0, behavior: 'smooth' }); else run(library)() }), t('Add', 'add', false, e => popMenu(e.currentTarget, addItems())), t('Write', 'pen', a === 'mine', () => at() === 'mine' || enterWriter()), t('Settings', 'set', false, e => popMenu(e.currentTarget, settingsItems())))
}

/* ---------- reading ---------- */
$('#b-more').onclick = e => { const id = book.id; popMenu(e.currentTarget, [['Search in the novel', () => openPanel('search')], ['Names and words', () => openPanel('names')], ['Pictures', () => openPanel('art')], ['Voices', () => openPanel('voice')], ['Theme…', () => popMenu($('#b-more'), tintItems(appearance))], '', ['Page of this novel', toNovel], ...novelItems(id).filter(x => x === '' || x[0] !== 'Edit details…' && x[0] !== 'Remove from library')]) }
$('#w-more').onclick = e => popMenu(e.currentTarget, [...TABS.map(([k, t]) => [t, () => wOpen(k, true)]), '', ['Find and replace', openFind], ['Earlier versions', run(versions)], ['Copy the chapter', run(copyCh)], ['Page look…', pageLook], ['Only the page', () => wFocus(true)], '', ['Novel details…', () => novelDetails(W)], ['Export as EPUB…', () => $('#w-export').click()]])
$('#w-where').onclick = () => run(wContents)()
$('#seltools').addEventListener('mousedown', e => e.preventDefault()) // the words stay selected

/* The line at the bottom goes anywhere in the novel. */
{
  const t = $('#track'); let to = -1
  const many = () => toc.length > book.chapters && toc.some((x, i) => i && x.ch === toc[i - 1].ch); const all = () => many() ? toc.length : book.chapters // one file can hold several chapters
  const find = e => { const r = t.getBoundingClientRect(); return Math.max(0, Math.min(all() - 1, Math.floor((e.clientX - r.left) / r.width * all()))) }
  const tell = () => { t.querySelector('i').style.width = (to + 0.5) / all() * 100 + '%'; $('#pct').textContent = `${to + 1} / ${all()}  ·  ${many() ? toc[to].title : titleOf(to)}` }
  t.addEventListener('pointerdown', e => { t.setPointerCapture(e.pointerId); to = find(e); tell() })
  t.addEventListener('pointermove', e => { if (to >= 0) { to = find(e); tell() } })
  t.addEventListener('pointerup', () => { if (to >= 0) { const n = to; to = -1; many() ? load(toc[n].ch, { frag: toc[n].frag, block: toc[n].block }) : load(n) } })
  t.addEventListener('pointercancel', () => { to = -1; moved() })
}

let slideRaf = 0; let slideAim = 0
const slideAt = () => slideRaf ? slideAim : view.scrollLeft
function slideStop () { if (slideRaf) { cancelAnimationFrame(slideRaf); slideRaf = 0; view.scrollLeft = slideAim } }
function slideTo (x) {
  slideStop(); const from = view.scrollLeft
  if (!ui.slide || document.hidden || matchMedia('(prefers-reduced-motion:reduce)').matches) { view.scrollLeft = x; moved(); return }
  slideAim = x; let t0 = 0
  const go = t => { t0 ||= t; const p = Math.min(1, (t - t0) / 170); view.scrollLeft = from + (x - from) * (1 - (1 - p) ** 3); if (p < 1) slideRaf = requestAnimationFrame(go); else { slideRaf = 0; view.scrollLeft = x; moved() } }
  slideRaf = requestAnimationFrame(go)
}
let sw = null; let tapOK = false
view.addEventListener('touchstart', e => {
  tapOK = getSelection().isCollapsed && $('#seltools').hidden
  if (e.touches.length > 1 || !getSelection().isCollapsed) { sw = null; return }
  const q = e.touches[0]; if (paged()) { slideStop(); tail() } sw = { x: q.clientX, y: q.clientY, t: e.timeStamp, left: view.scrollLeft, dir: '' }
}, { passive: true })
view.addEventListener('touchmove', e => {
  if (!sw || !getSelection().isCollapsed) { sw = null; return }
  const q = e.touches[0]; const dx = q.clientX - sw.x; const dy = q.clientY - sw.y
  if (!sw.dir) { if (Math.abs(dx) < 9 && Math.abs(dy) < 9) return; sw.dir = Math.abs(dx) > Math.abs(dy) ? 'x' : 'y'; sw.x = q.clientX; setChrome(false); hideSel(); nar.hold = Date.now() + 8000; return }
  if (!paged() || sw.dir !== 'x') return
  if (e.cancelable) e.preventDefault()
  const want = sw.left - dx; const max = view.scrollWidth - view.clientWidth; view.scrollLeft = want
  const over = want < 0 ? want : want > max ? want - max : 0; $('#page').style.transform = over ? `translateX(${-over * 0.4}px)` : ''
}, { passive: false })
view.addEventListener('touchend', e => {
  const s = sw; sw = null; if (!s || s.dir !== 'x' || !paged()) return
  const dx = e.changedTouches[0].clientX - s.x; const fast = Math.abs(dx) / Math.max(1, e.timeStamp - s.t) > 0.35 && Math.abs(dx) > 18
  const d = fast || Math.abs(dx) > step() * 0.22 ? (dx < 0 ? 1 : -1) : 0; const x = s.left + d * step(); $('#page').style.transform = ''
  if (d > 0 && x >= view.scrollWidth - 4) onward(); else if (d < 0 && s.left < 4) back(); else slideTo(Math.round(x / step()) * step())
})
view.addEventListener('touchcancel', () => { if (sw?.dir === 'x' && paged()) { $('#page').style.transform = ''; slideTo(Math.round(sw.left / step()) * step()) } sw = null })
view.addEventListener('contextmenu', e => { if (e.target.closest('img')) e.preventDefault() })
// A tap: left and right turn the page, the middle shows the bars.
$('#stage').addEventListener('click', e => {
  if (!book || e.target.closest('a[href],a[data-ch],a[data-ext],button,mark.nt,figure.pic')) return
  if (!tapOK && e.isTrusted) { if (getSelection().isCollapsed) hideSel(); return }
  if (!getSelection().isCollapsed) return
  if (barsOn) return setChrome(false)
  const x = e.clientX / innerWidth
  if (paged() && x < 0.28) turn(-1); else if (paged() && x > 0.72) turn(1); else setChrome(true)
})

/* ---------- files going out and coming in ---------- */
function exported (path, more) {
  const name = path.split('/').pop(); const go = f => () => { $('#dlg').close(); f(name) }
  dialog(false, h('h2', {}, 'Your EPUB is ready'), h('p', { className: 'path' }, name), h('p', { className: 'note' }, 'It works in other reading apps and e-readers, and on your PC.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: go(n => A.save(n)) }, 'Save to the phone'), h('button', { onclick: go(n => A.share(n)) }, 'Share'), more, h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
}
function backupBox () {
  const go = f => () => { $('#dlg').close(); f() }
  dialog(false, h('h2', {}, 'Back up and restore'), h('p', {}, 'A backup is one ZIP file with all your novels, places, notes, translations, covers, and what you wrote. Save one now and then, because Android deletes the library when the app is uninstalled.'),
    h('div', { className: 'acts' }, h('button', { className: 'main', onclick: go(() => A.backup()) }, 'Save a backup'), h('button', { onclick: go(() => A.restore()) }, 'Restore')),
    h('h3', {}, 'From your PC to the phone'), h('p', { className: 'note' }, 'In Tez Reader on the PC, choose File, then Library folder, then Open folder. Go one folder up, right-click the folder "Tez Reader Library" and compress it to a ZIP file. Send the ZIP to the phone and choose Restore here. Novels are added. If a novel is on both, the one you changed last is kept.'),
    h('div', { className: 'acts' }, h('button', { onclick: () => $('#dlg').close() }, 'Close')))
}
const phoneRestored = run(async o => {
  await flush(); if (W) await wFlush(); await library()
  const l = [o.added && plural(o.added, 'novel') + ' added', o.updated && plural(o.updated, 'novel') + ' updated', o.kept && plural(o.kept, 'novel') + ' already here', o.writing && plural(o.writing, 'novel') + ' of your own added'].filter(Boolean)
  toast(l.length ? 'Done: ' + l.join(', ') + '.' : 'There was nothing new in this file.')
})
function phoneBusy (t) { const b = $('#busy'); b.textContent = t; b.hidden = !t }
const phoneOpen = run(async (paths, bad) => {
  if ($('#dlg').open) $('#dlg').close()
  closeMenu(); await flush()
  if (paths.length === 1) return openBook({ path: paths[0] })
  let n = 0
  for (const [i, p] of paths.entries()) {
    phoneBusy(`Adding ${i + 1} of ${paths.length}…`)
    try { const v = await api('open', { path: p }); if (v.choose) for (const c of v.choose) try { await api('open', { path: p + '|' + c }); n++ } catch { bad++ } else n++ } catch { bad++ }
  }
  phoneBusy(''); if (n) await library()
  toast((n ? `Added ${plural(n, 'novel')}.` : '') + (bad ? ` ${plural(bad, 'file')} could not be read.` : ''))
})
const phoneLink = run(async u => { if ($('#dlg').open) $('#dlg').close(); closeMenu(); await library(); linkBox(u) })

/* ---------- what Android tells ---------- */
function phoneTurn (d) { if (at() === 'reader' && !inDialog() && !sheetOpen()) { setChrome(false); turn(d) } }
const phonePause = () => { flush(); if (W) wFlush() }
function phoneResume () { A.refreshVoices(); phoneVoices(); poll(); artPoll(); webLook(); if (at() === 'library') run(refreshShelf)(); if ($('#dlg').open && $('#dlg h2')?.textContent === 'Voices') libVoice() }
// Back closes what is on top, then goes up one level. False leaves the app.
function phoneBack () {
  if (menuOpen >= 0) { closeMenu(); return true }
  const d = $('#dlg'); if (d.open) { if (d.dispatchEvent(new Event('cancel', { cancelable: true }))) d.close(); return true }
  if (!$('#seltools').hidden) { inWriter ? hideSel() : endSel(); return true }
  const s = sheetOpen(); if (s) { if (s === '#w-panel' && wPanel === 'people' && wPers) { wPers = null; drawPanelW() } else closeSheet(s); return true }
  switch (at()) {
    case 'reader': toNovel(); return true
    case 'novel': run(library)(); return true
    case 'desk': if (!$('#w-find').hidden) wCloseFind(); else if (wIsFocus()) wFocus(false); else run(wContents)(); return true
    case 'contents': run(wHome)(); return true
    case 'mine': run(library)(); return true
  }
  if (shelfView[0] !== 'all' || shelfQ) { shelfView = ['all', '']; shelfQ = ''; drawViews(); drawTools(); drawShelf(); return true }
  return false
}
phoneInsets(JSON.parse(A.insets() || '{}').top === undefined ? edge : JSON.parse(A.insets()))
const appearance = () => inWriter ? pageLook() : at() === 'reader' ? openPanel('look') : libLook()
