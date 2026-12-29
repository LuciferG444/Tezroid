'use strict'
/* Be a Writer: the person's own novels. */
const WSTATUS = [['writing', 'Writing'], ['idea', 'Ideas'], ['hold', 'On hold'], ['finished', 'Finished'], ['dropped', 'Dropped']]
let W = null // the open novel
let wc = '' // the open chapter
let wList = []; let wSaved = ''; let wDirty = false; let wKept = false; let wPanel = ''; let wRev = { list: [], feedback: '' }; let wJob = null; let wCaret = null; let inWriter = false
const wp = $('#w-page'); const wtitle = $('#w-title')
const words = n => plural(n, 'word')
const live = () => W.chapters.filter(c => !c.deleted)
const total = n => n.chapters.reduce((s, c) => s + (c.deleted ? 0 : c.words), 0)
const chOf = id => W.chapters.find(c => c.id === id)
const chName = c => c.title || 'Chapter ' + (live().indexOf(c) + 1)
const ago = t => { const d = new Date(t); const day = x => new Date(x.getFullYear(), x.getMonth(), x.getDate()); const n = Math.round((day(new Date()) - day(d)) / 864e5); return n === 0 ? 'today' : n === 1 ? 'yesterday' : n < 7 ? n + ' days ago' : d.toLocaleDateString(undefined, { day: 'numeric', month: 'short', year: 'numeric' }) }
const esc = s => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')
const allNames = c => [c.name, ...c.alias.split(',')].map(s => s.trim()).filter(Boolean)

/* ---------- the two rooms ---------- */
function wLook () {
  tint()
  const r = document.documentElement.style; r.setProperty('--wsize', (ui.wSize || 19) + 'px'); r.setProperty('--wwidth', (ui.wWidth || 38) + 'rem')
}
const enterWriter = run(async () => {
  inWriter = true; await sendDraft()
  $('#library').hidden = true; $('#writer').hidden = false; wLook()
  ui.room = 'writer'; saveUI(); await wHome()
})
// Called before anything of the reader is shown.
async function leaveWriter () {
  if (!inWriter) return
  await wFlush(); inWriter = false; W = null; wFocus(false); hideSel()
  $('#writer').hidden = true; ui.room = ''; saveUI(); look()
}

/* ---------- my novels ---------- */
async function wHome () {
  await wFlush(); wFocus(false); hideSel(); W = null; wCloseFind()
  wList = await api('w'); $('#w-desk').hidden = $('#w-toc').hidden = true; $('#w-home').hidden = false; drawHome()
}
function drawHome () {
  const again = run(async () => { wList = await api('w'); drawHome() })
  const head = h('div', { className: 'whead' }, h('h1', {}, 'My novels'),  wList.length > 0 && h('button', { className: 'main', onclick: newNovel }, 'New novel'))
  if (!wList.length) {
    const i = h('input', { type: 'text', placeholder: 'Title, or a working title', 'aria-label': 'Title of the novel', maxLength: 200 })
    $('#w-home').replaceChildren(head, h('div', { className: 'wstart' }, h('h2', {}, 'What is your novel called?'), h('p', { className: 'note' }, `You can change the title at any time. Your writing is saved on this ${PC} as you type.`), h('form', { onsubmit: run(async e => { e.preventDefault(); await create(i.value) }) }, i, h('button', { className: 'main' }, 'Start writing'))))
    i.focus(); return
  }
  const row = n => h('div', { className: 'ms' }, h('button', { className: 'open', onclick: run(() => openNovel(n.id)) }, n.cover && h('img', { src: `/art/${n.id}/${n.cover}`, alt: '' }), h('span', {}, h('b', {}, n.title), n.about && h('p', {}, n.about), h('span', { className: 'stats' }, `${plural(n.chapters.filter(c => !c.deleted).length, 'chapter')}, ${words(total(n))}, last changed ${ago(n.edited)}`))),
    h('div', { className: 'side2' }, h('select', { 'aria-label': 'Status of ' + n.title, onchange: run(async e => { await api('w/details', { w: n.id, status: e.target.value }); again() }) }, WSTATUS.map(([k, t]) => h('option', { value: k, selected: k === n.status }, t === 'Ideas' ? 'Idea' : t))), h('button', { className: 'link', onclick: () => novelDetails(n, again) }, 'Details')))
  $('#w-home').replaceChildren(head, ...WSTATUS.flatMap(([k, t]) => { const l = wList.filter(n => n.status === k); return l.length ? [h('h2', {}, t), ...l.map(row)] : [] }))
}
async function create (title) { const n = await api('w/new', { title, author: ui.wAuthor || '' }); await openNovel(n.id, true) }
function newNovel () {
  const i = h('input', { type: 'text', maxLength: 200 })
  dialog(false, h('form', { onsubmit: run(async e => { e.preventDefault(); await create(i.value); $('#dlg').close() }) }, h('h2', {}, 'New novel'), field('Title, or a working title', i), h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Start writing'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel')))); i.focus()
}
function novelDetails (n, done) {
  const set = o => run(async () => { const v = await api('w/details', { w: n.id, ...o }); Object.assign(n, v); if (W?.id === n.id) { W = v; wBar(); if (wOnToc()) wDrawToc() } done?.() })()
  dialog(false, h('h2', {}, 'Details'), field('Title', h('input', { type: 'text', value: n.title, maxLength: 200, onchange: e => set({ title: e.target.value }) })),
    field('Author name', h('input', { type: 'text', value: n.author, maxLength: 120, onchange: e => { ui.wAuthor = e.target.value; saveUI(); set({ author: e.target.value }) } })),
    h('div', { className: 'f' }, h('span', {}, 'Status')), seg(WSTATUS.map(([k, t]) => [k, t === 'Ideas' ? 'Idea' : t]), n.status, v => set({ status: v })),
    field('What it is about', h('textarea', { value: n.about, style: 'min-height:90px', placeholder: 'A few lines. The AI editor and the name ideas use this too.', onchange: e => set({ about: e.target.value }) })),
    field('Goal: words a day (0 for none)', h('input', { type: 'number', min: 0, max: 100000, step: 100, value: n.goal, onchange: e => set({ goal: Math.round(+e.target.value) || 0 }) })),
    h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done'), h('button', { onclick: () => writerCover(n, done) }, 'Cover'),
      !W && h('button', { onclick: run(async e => { if (e.target.dataset.sure !== '1') { e.target.dataset.sure = '1'; e.target.textContent = 'Take it off the list?'; return } await api('w/remove', { w: n.id }); $('#dlg').close(); done?.(); toast('Taken off the list. A backup still holds it, under Removed novels.') }) }, 'Remove')))
}

/* ---------- opening and saving ---------- */
// A novel opens on its contents page. A new one goes straight to its first chapter.
async function openNovel (id, start) {
  W = await api('w/novel?w=' + id); wPanel = ''; wc = ''; wArt = null
  wArt = await api('art?b=' + id)
  if (start) await wGoOn(); else await wContents()
}
const wGoOn = async () => { const l = live(); if (l.length) await openCh((l.find(c => c.id === W.last) || l[0]).id); else await addCh('') }
function wDesk () {
  if (!$('#w-desk').hidden) return
  $('#w-home').hidden = $('#w-toc').hidden = true; $('#w-desk').hidden = false; $('#w-panel').hidden = !wPanel; $('#w-list').hidden = true; drawTabs(); wTools()
}
async function openCh (id, toEnd) {
  await wFlush(); hideSel(); wDesk()
  const [t, r] = await Promise.all([api(`w/text?w=${W.id}&c=${id}`), api(`w/review?w=${W.id}&c=${id}`)])
  wc = id; wKept = false; wRev = r; wCaret = null
  setPage(t.html); wSaved = pageHTML(); wDirty = false
  $('#w-list').hidden = true; wtitle.value = chOf(id).title; wBar(); drawList(); drawPanelW(); wCloseFind()
  $('#w-scroll').scrollTop = 0; 
  if (toEnd) { getSelection().selectAllChildren(wp); getSelection().collapseToEnd() }
  if (W.last !== id) { W.last = id; run(() => api('w/details', { w: W.id, last: id }))() }
}
// On the page a footnote mark is a small picture of its number, because the
// caret moves around pictures without trouble. In the file it is a <sup>.
const fnMark = t => `<img data-fn="${esc(t)}">`
const fnPic = n => 'data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" width="${4 + 7 * String(n).length}" height="13"><text x="50%" y="11" text-anchor="middle" font-family="Segoe UI,sans-serif" font-weight="600" font-size="12" fill="#4f74e0">${n}</text></svg>`)
function setPage (html) { wp.innerHTML = html || '<p><br></p>'; for (const s of wp.querySelectorAll('sup[data-fn]')) s.replaceWith(h('img', { 'data-fn': s.dataset.fn })); dress(); wCount(); wMarks() }
// dress fills in what is not stored: pictures and the fixed parts.
function dress () {
  let n = 0; const notes = []
  for (const s of wp.querySelectorAll('img[data-fn]')) { const src = fnPic(++n); if (s.src !== src) s.src = src; s.alt = `Footnote ${n}`; s.title = s.dataset.fn; notes.push([n, s]) }
  for (const f of wp.querySelectorAll('figure[data-pic]')) if (!f.firstChild) { f.contentEditable = 'false'; const p = wArt?.pictures.find(x => x.id === f.dataset.pic); f.append(h('img', { src: `/art/${W.id}/${f.dataset.pic}`, alt: p?.caption || '', width: p?.w || 300, height: p?.h || 400 }), ...(p?.caption ? [h('figcaption', {}, p.caption)] : [])) }
  $('#w-foot').hidden = !n; $('#w-foot').replaceChildren(...notes.map(([i, s]) => h('button', { onclick: () => footnote(s) }, h('b', {}, i), s.dataset.fn)))
  wp.classList.toggle('blank', !wp.textContent.trim() && !wp.querySelector('figure,hr,sup') && wp.children.length < 2)
}
function pageHTML () {
  const c = wp.cloneNode(true)
  for (const e of c.querySelectorAll('img[data-fn]')) e.replaceWith(h('sup', { 'data-fn': e.dataset.fn }))
  for (const e of c.querySelectorAll('figure')) { e.replaceChildren(); e.removeAttribute('contenteditable') }
  const s = c.innerHTML; return s === '<p><br></p>' || s === '<br>' ? '' : s
}
const DRAFT = 'tez-draft'
const wSave = wait(() => wFlush(), 500)
let wBusy = Promise.resolve()
// Every change is noted in the window's own storage at once, and in the
// novel's folder half a second later. A crash between the two loses nothing.
function wChanged () {
  dress(); const html = pageHTML(); if (html === wSaved && !wDirty) return
  wDirty = true; try { localStorage[DRAFT] = JSON.stringify({ w: W.id, c: wc, html }) } catch {}
  $('#w-saved').textContent = 'Saving…'; wCount(); wMarksSoon(); wSave()
}
function wFlush (keep) {
  if (wNaming) wName()
  wBusy = wBusy.then(async () => {
    if (!W || !wDirty || !wc) return
    const html = pageHTML(); const id = W.id; const c = wc; wDirty = false
    try { const n = await api('w/text', { w: id, c, html, keep: !!keep }); if (W?.id === id) { W = n; if (wc === c) wSaved = html; if (!wDirty) { try { delete localStorage[DRAFT] } catch {} if ($('#w-saved')) $('#w-saved').textContent = 'Saved' } wStatus(); drawListSoon() } } catch (e) { wDirty = true; if ($('#w-saved')) $('#w-saved').textContent = 'Not saved'; toast('This chapter could not be saved: ' + e.message + ' Your words are kept here, and the app tries again.'); setTimeout(wSave, 4000) }
  })
  return wBusy
}
// Words left over from a crash or a full disk go into their chapter first. The
// text they replace stays under Earlier versions.
async function sendDraft () {
  let d; try { d = JSON.parse(localStorage[DRAFT] || 'null') } catch {} if (!d) return
  try { await api('w/text', { w: d.w, c: d.c, html: d.html, keep: true }); delete localStorage[DRAFT]; toast('Your last unsaved words were recovered.') } catch {}
}

/* ---------- bar, list, status ---------- */
const TABS = [['people', 'Characters'], ['notes', 'Notes'], ['names', 'Names'], ['pics', 'Pictures'], ['ai', 'AI editor']]
function drawTabs () { $('#w-tabs').replaceChildren(...TABS.map(([k, t]) => h('button', { className: 'quiet', 'aria-pressed': String(wPanel === k), onclick: () => wOpen(k) }, t))) }
function wBar () { const c = chOf(wc); $('#w-where').replaceChildren(h('b', {}, c ? chName(c) : W.title), h('span', {}, c ? W.title : '')); wtitle.placeholder = c ? 'Chapter ' + (live().indexOf(c) + 1) : ''; wStatus() }
function wOpen (k, same) { document.activeElement?.blur(); if (wPanel === k && !same) k = ''; wPanel = k; $('#w-panel').hidden = !k; drawTabs(); drawPanelW() }
function countIn (e) { let n = 0; for (const b of e.querySelectorAll('p,h2,blockquote,li')) if (!b.querySelector('p,li')) { const t = b.textContent; n += (t.match(/[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Thai}]|[\p{L}\p{N}\p{M}](?:(?![\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}\p{sc=Thai}])[\p{L}\p{N}\p{M}'’.,-])*/gu) || []).length } return n }
let wNow = 0
const wCount = () => { wNow = countIn(wp); wStatus() }
function wStatus () {
  const c = chOf(wc); if (!W || !c) return
  const all = total(W) - c.words + wNow; const t = new Date(); const d = [t.getFullYear(), t.getMonth() + 1, t.getDate()].map(x => String(x).padStart(2, '0')).join('-')
  const today = Math.max(0, all - (W.day.date === d ? W.day.start : total(W)))
  const saved = $('#w-saved')?.textContent || 'Saved'
  $('#w-status').replaceChildren(h('span', { id: 'w-saved', role: 'status' }, saved), h('span', { className: 'grow' }), h('span', {}, words(wNow)), h('span', {}, all.toLocaleString() + ' in all'),
    W.goal ? h('span', { className: 'goal' }, h('i', { style: `--p:${Math.min(100, 100 * today / W.goal)}%` }), `${today.toLocaleString()} of ${W.goal.toLocaleString()} today`) : h('span', {}, `${today.toLocaleString()} today`))
}
const drawListSoon = wait(() => W && drawList(), 300)
function drawList () {
  const l = live(); const gone = W.chapters.filter(c => c.deleted); let from = ''
  const put = run(async (id, before) => { const o = W.chapters.map(c => c.id).filter(x => x !== id); const i = before ? o.indexOf(before) : o.length; o.splice(i, 0, id); W = await api('w/order', { w: W.id, order: o }); drawList(); wBar() })
  $('#w-list').replaceChildren(...l.map((c, i) => {
    const e = h('div', { className: 'wch' + (c.id === wc ? ' on' : ''), draggable: false, ondragstart: x => { from = c.id; x.dataTransfer.effectAllowed = 'move'; x.dataTransfer.setData('text/plain', '') }, ondragover: x => { if (from && from !== c.id) { x.preventDefault(); e.classList.add('over') } }, ondragleave: () => e.classList.remove('over'), ondrop: x => { x.preventDefault(); x.stopPropagation(); e.classList.remove('over'); if (from && from !== c.id) put(from, c.id); from = '' } },
      h('button', { title: chName(c), onclick: run(() => c.id !== wc && openCh(c.id)) }, h('span', {}, chName(c)), h('small', {}, (c.id === wc ? wNow : c.words).toLocaleString())),
      c.id === wc && h('div', { className: 'acts' }, i > 0 && h('button', { className: 'link', onclick: () => put(c.id, l[i - 1].id) }, 'Up'), i < l.length - 1 && h('button', { className: 'link', onclick: () => put(c.id, l[i + 2]?.id) }, 'Down'), h('button', { className: 'link', onclick: run(() => dropCh(c)) }, 'Delete')))
    return e
  }), h('button', { style: 'width:100%;margin-top:10px', onclick: run(() => addCh('')) }, 'New chapter'),
  ...(gone.length ? [h('p', { className: 'note', style: 'margin:22px 9px 6px' }, 'Deleted chapters'), ...gone.map(c => h('div', { className: 'nm', style: 'padding:5px 9px' }, h('small', { style: 'flex:1' }, (c.title || 'No title') + ', ' + words(c.words)), h('button', { className: 'link', onclick: run(async () => { W = await api('w/chapter', { w: W.id, c: c.id, deleted: false }); await openCh(c.id) }) }, 'Bring back')))] : []))
}
async function addCh (after) { await wFlush(); const v = await api('w/chapter/add', { w: W.id, after }); W = v.novel; await openCh(v.c); wtitle.focus() }
async function dropCh (c) {
  await wFlush(); const l = live(); const i = l.indexOf(chOf(c.id)); W = await api('w/chapter', { w: W.id, c: c.id, deleted: true })
  const next = l[i + 1] || l[i - 1]; next ? await openCh(next.id) : await addCh(''); toast('Chapter deleted. You can bring it back at the bottom of the chapter list.')
}
let wNaming = null // a chapter title that is not saved yet
const wName = () => { const t = wNaming; wNaming = null; if (t) wBusy = wBusy.then(run(async () => { const n = await api('w/chapter', t); if (W?.id === n.id) { W = n; drawList(); wBar() } })) }
const wNameSoon = wait(wName, 400)
wtitle.addEventListener('input', () => { if (W && wc) { wNaming = { w: W.id, c: wc, title: wtitle.value }; wNameSoon() } })
wtitle.addEventListener('keydown', e => { if (e.key === 'Enter' || e.key === 'ArrowDown') { e.preventDefault(); wp.focus() } })

/* ---------- writing tools ---------- */
const cmd = (c, v) => { wp.focus(); document.execCommand(c, false, v) }
const wBlocks = () => [...wp.querySelectorAll('p,h2,blockquote,li')].filter(b => !b.querySelector('p,li'))
function blockAt (n) { n = n && (n.nodeType === 1 ? n : n.parentElement); return n && wp.contains(n) ? n.closest('p,h2,blockquote,li') : null }
const atCaret = () => blockAt(getSelection().anchorNode)
const toggleBlock = t => () => { const b = atCaret(); cmd('formatBlock', b?.closest(t) ? 'p' : t) }
function wTools () {
  const b = (t, title, on, extra = {}) => h('button', { title, onmousedown: e => e.preventDefault(), onclick: on, ...extra }, t)
  const sep = () => h('i', { className: 'sep' })
  const f = (tag, name, c, key) => b(h(tag, {}, name[0]), keyName(`${name} (Ctrl+${key})`), () => cmd(c), { 'aria-label': name, 'data-c': c })
  const i = (name, title, on) => b(ic(name), title, on, { 'aria-label': title })
  $('#w-tools').replaceChildren(i('undo', 'Undo', () => cmd('undo')), i('redo', 'Redo', () => cmd('redo')), sep(), f('b', 'Bold', 'bold', 'B'), f('i', 'Italic', 'italic', 'I'), f('u', 'Underline', 'underline', 'U'), f('s', 'Strikethrough', 'strikeThrough', 'Shift+X'), sep(),
    b('“ ”', 'Quotation marks', () => { const s = getSelection().toString(); document.execCommand('insertText', false, '“' + s + '”'); if (!s) getSelection().modify('move', 'backward', 'character') }), b('—', 'Dash', () => document.execCommand('insertText', false, '—')), b('* * *', 'Three stars between scenes', sceneBreak), sep(),
    b('Heading', 'A heading inside the chapter', toggleBlock('h2')), b('Quote', 'A letter, poem or quotation', toggleBlock('blockquote')), b('Center', 'Center this paragraph', () => { const e = atCaret(); if (e?.tagName === 'P') { e.classList.toggle('center'); if (!e.className) e.removeAttribute('class'); wChanged() } }), sep(),
    b('Footnote', 'Add a footnote here', () => footnote()), b('Picture', 'Put a picture here', () => wOpen('pics', true)))
}
// The browser leaves the caret outside any paragraph after a line.
function sceneBreak () { cmd('insertHorizontalRule'); if (!atCaret()) document.execCommand('insertHTML', false, '<p><br></p>'); wChanged() }
function toolState () { for (const b of document.querySelectorAll('#w-tools [data-c]')) { let on = false; try { on = document.queryCommandState(b.dataset.c) } catch {} b.setAttribute('aria-pressed', on) } }
document.execCommand('defaultParagraphSeparator', false, 'p'); document.execCommand('styleWithCSS', false, false)
wp.addEventListener('input', () => { if (!wp.firstElementChild) { wp.innerHTML = '<p><br></p>'; getSelection().collapse(wp.firstChild, 0) } wChanged(); if (wIsFocus()) follow() })
/* Phone keyboards change text without saying so first, so straight quotes and
   double dashes are replaced after they appear. */
function curly () {
  const s = getSelection(); const n = s.focusNode; if (ui.wPlain || !s.isCollapsed || n?.nodeType !== 3) return
  const at = s.focusOffset; const c = n.data[at - 1]; const before = n.data[at - 2] || ''
  const open = !before || /[\s([{—–“‘]/.test(before)
  const to = c === '"' ? open ? '“' : '”' : c === "'" ? open ? '‘' : '’' : c === '-' && before === '-' ? '—' : ''; if (!to) return
  for (let i = to === '—' ? 2 : 1; i > 0; i--) s.modify('extend', 'backward', 'character')
  document.execCommand('insertText', false, to)
}
wp.addEventListener('input', e => { if (!e.isComposing && /^insert(Text|CompositionText)$/.test(e.inputType) && /["'-]$/.test(e.data || '')) curly() })
wp.addEventListener('compositionend', e => { if (/["'-]$/.test(e.data || '')) setTimeout(curly) })
const PASTE = { P: 'p', DIV: 'p', H1: 'h2', H2: 'h2', H3: 'h2', H4: 'h2', LI: 'p', BLOCKQUOTE: 'blockquote' }
// Pasted pages keep their paragraphs, bold and italics, and nothing else.
function cleanPaste (html) {
  const d = new DOMParser().parseFromString(html, 'text/html'); const out = []; let cur = ''; let tag = 'p'
  const end = () => { if (cur.replace(/<(?!img)[^>]*>/g, '').trim()) out.push(`<${tag}>${cur.trim()}</${tag}>`); cur = '' }
  const go = (n, b, i) => {
    for (const c of n.childNodes) {
      if (c.nodeType === 3) { const t = esc(c.data.replace(/\s+/g, ' ')); cur += t.trim() ? (b ? '<b>' : '') + (i ? '<i>' : '') + t + (i ? '</i>' : '') + (b ? '</b>' : '') : t; continue }
      if (c.nodeType !== 1 || /^(SCRIPT|STYLE|HEAD|META|TITLE)$/.test(c.tagName)) continue
      if (c.dataset?.fn) { cur += fnMark(c.dataset.fn); continue } // moved within the novel
      if (c.dataset?.pic) { end(); if (wArt?.pictures.some(p => p.id === c.dataset.pic)) out.push(`<figure data-pic="${esc(c.dataset.pic)}"></figure>`); continue }
      if (c.tagName === 'BR') { cur += '<br>'; continue }
      if (c.tagName === 'HR') { end(); out.push('<hr>'); continue }
      const w = c.style.fontWeight; const bb = w ? w === 'bold' || +w >= 600 : b || /^(B|STRONG)$/.test(c.tagName); const ii = c.style.fontStyle ? c.style.fontStyle === 'italic' : i || /^(I|EM)$/.test(c.tagName)
      const t = PASTE[c.tagName]; if (t) { end(); const was = tag; tag = t; go(c, t === 'h2' ? false : bb, ii); end(); tag = was } else go(c, bb, ii)
    }
  }
  go(d.body, false, false); end(); return out
}
wp.addEventListener('paste', e => {
  const c = e.clipboardData; if ([...c.files].some(f => f.type.startsWith('image/')) && !c.getData('text/plain')) { e.preventDefault(); e.stopPropagation(); run(async () => wPlace((await wAddPic([...c.files].find(f => f.type.startsWith('image/')), {})).id))(); return }
  e.preventDefault(); const html = c.getData('text/html'); const l = html ? cleanPaste(html) : c.getData('text/plain').split(/\r?\n\s*\r?\n|\r?\n/).filter(t => t.trim()).map(t => `<p>${esc(t.trim())}</p>`)
  if (l.length < 2) { const t = l[0] ? l[0].replace(/^<(p|h2|blockquote)>|<\/(p|h2|blockquote)>$/g, '') : esc(c.getData('text/plain')); document.execCommand('insertHTML', false, t) } else document.execCommand('insertHTML', false, l.join(''))
})
wp.addEventListener('drop', e => e.preventDefault())
wp.addEventListener('click', e => { const s = e.target.closest('img[data-fn]'); if (s) return footnote(s); const f = e.target.closest('figure[data-pic]'); if (f) wPicBox(f.dataset.pic, f) })
function takeCaret () { const s = getSelection(); const on = s.rangeCount > 0 && wp.contains(s.anchorNode); if (on) wCaret = s.getRangeAt(0).cloneRange(); return on }
document.addEventListener('selectionchange', () => { if (!W) return; if (takeCaret()) { toolState(); if (wIsFocus()) follow() } })
// Clicking in a panel takes the caret away; this puts it back.
function backToCaret () { wp.focus({ preventScroll: true }); const s = getSelection(); if (wCaret && wp.contains(wCaret.startContainer)) { s.removeAllRanges(); s.addRange(wCaret) } else { s.selectAllChildren(wp); s.collapseToEnd() } }
const insertText = t => { if (wPanel) wOpen(''); backToCaret(); getSelection().collapseToEnd(); document.execCommand('insertText', false, t) }

function footnote (s) {
  const on = ['bold', 'italic', 'underline'].filter(k => document.queryCommandState(k)) // lost while the dialog has the caret
  if (!s) { takeCaret(); if (!wCaret) { backToCaret(); takeCaret() } wCaret.collapse(false) }
  const t = h('textarea', { value: s?.dataset.fn || '', style: 'min-height:110px', 'aria-label': 'Footnote' }); const at = wCaret
  dialog(false, h('form', { onsubmit: e => {
    e.preventDefault(); const v = t.value.trim(); if (!v) return t.focus(); $('#dlg').close()
    if (s) { s.dataset.fn = v; wChanged(); return }
    wCaret = at; backToCaret(); document.execCommand('insertHTML', false, fnMark(v)); for (const k of ['bold', 'italic', 'underline']) if (document.queryCommandState(k) !== on.includes(k)) document.execCommand(k); wChanged()
  } }, h('h2', {}, s ? 'Footnote' : 'New footnote'), h('div', { className: 'f' }, t), h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Save'), s && h('button', { type: 'button', onclick: () => { $('#dlg').close(); s.remove(); wChanged() } }, 'Delete'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel')))); t.focus()
}
function pageLook () {
  const r = (label, k, min, max, st, d) => field(label, h('input', { type: 'range', min, max, step: st, value: ui[k] || d, oninput: e => { ui[k] = +e.target.value; wLook(); saveUI() } }))
  dialog(false, h('h2', {}, 'Page look'), ...tintSegs(pageLook), r('Text size', 'wSize', 14, 30, 1, 19), r('Page width', 'wWidth', 26, 60, 1, 38), check('Turn "straight" quotes into curly ones, and -- into a dash', !ui.wPlain, v => { ui.wPlain = !v; saveUI() }), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done')))
}
async function copyCh () {
  await wFlush(); const c = wp.cloneNode(true); const notes = []
  for (const s of c.querySelectorAll('img[data-fn]')) { notes.push(s.dataset.fn); s.replaceWith(`[${notes.length}]`) }
  for (const f of c.querySelectorAll('figure')) f.remove()
  for (const x of c.querySelectorAll('hr')) x.replaceWith(h('p', {}, '* * *'))
  notes.forEach((n, i) => c.append(h('p', {}, `[${i + 1}] ${n}`)))
  const text = [...c.querySelectorAll('p,h2,blockquote,li')].filter(b => !b.querySelector('p,li')).map(b => b.textContent.trim()).filter(Boolean).join('\n\n')
  A.copy(text, c.innerHTML)
  toast('Chapter copied. Paste it wherever you publish.')
}
async function versions () {
  await wFlush(); const l = await api(`w/versions?w=${W.id}&c=${wc}`); const view = h('div', { className: 'wtext' }); let cur = null
  const show = run(async (v, b) => { cur = v; for (const x of b.parentNode.children) x.setAttribute('aria-pressed', x === b); view.innerHTML = (await api(`w/version?w=${W.id}&c=${wc}&id=${v.id}`)).html; for (const f of view.querySelectorAll('figure')) f.append(h('img', { src: `/art/${W.id}/${f.dataset.pic}`, alt: '' })); go.disabled = false })
  const go = h('button', { className: 'main', disabled: true, onclick: run(async () => { const t = (await api(`w/version?w=${W.id}&c=${wc}&id=${cur.id}`)).html; setPage(t); wDirty = true; await wFlush(true); $('#dlg').close(); drawPanelW(); toast('Brought back. The text you had until now is under Earlier versions too.') }) }, 'Bring this one back')
  const list = h('div', {}, l.map(v => h('button', { onclick: e => show(v, e.currentTarget) }, new Date(v.at).toLocaleString(undefined, { day: 'numeric', month: 'short', hour: 'numeric', minute: '2-digit' }), h('small', { style: 'display:block;color:var(--dim)' }, words(v.words)))))
  dialog(true, h('h2', {}, 'Earlier versions of this chapter'), l.length ? h('div', { className: 'vers' }, list, view) : h('p', { className: 'note' }, 'None yet. While you write, the app keeps an older version every ten minutes, and always before AI changes are accepted.'), h('div', { className: 'acts', style: 'margin-top:14px' }, l.length > 0 && go, h('button', { onclick: () => $('#dlg').close() }, 'Close')))
  if (l.length) list.firstChild.click()
}

/* ---------- focus ---------- */
const wIsFocus = () => $('#writer').classList.contains('focus')
function wFocus (on) { $('#writer').classList.toggle('focus', on); $('#w-leave').hidden = !on; CSS.highlights?.delete('wcur'); if (on) { hideSel(); backToCaret(); follow() } }
// The paragraph being written stays dark and near the middle of the screen.
function follow () {
  const b = atCaret(); if (!b) return
  if (CSS.highlights) CSS.highlights.set('wcur', new Highlight(...wordRanges(b)))
  const s = getSelection(); if (!s.isCollapsed) return
  const q = s.getRangeAt(0).getBoundingClientRect(); const y = q.height ? q.top : b.getBoundingClientRect().top; const v = $('#w-scroll').getBoundingClientRect(); $('#w-scroll').scrollTop += y - (v.top + v.height * 0.42)
}

/* ---------- find ---------- */
let wHits = []; let wAt = 0
// textMap joins the text of one paragraph and remembers where each letter is.
function textMap (b) { const at = []; let t = ''; const w = document.createTreeWalker(b, NodeFilter.SHOW_TEXT); for (let n = w.nextNode(); n; n = w.nextNode()) { for (let i = 0; i < n.data.length; i++) { t += n.data[i]; at.push([n, i]) } } return [t, at] }
const rangeOf = (at, a, b) => { const r = document.createRange(); r.setStart(...at[a]); r.setEnd(at[b - 1][0], at[b - 1][1] + 1); return r }
function findAll (q) { const out = []; if (!q) return out; const l = q.toLowerCase(); for (const b of wBlocks()) { const [t, at] = textMap(b); const s = t.toLowerCase(); if (s.length !== t.length) continue; for (let i = s.indexOf(l); i >= 0; i = s.indexOf(l, i + l.length)) out.push(rangeOf(at, i, i + l.length)) } return out }
function openFind () {
  const box = $('#w-find'); const sel = getSelection().toString(); const info = h('span', { className: 'note', role: 'status' }); const others = h('span')
  const q = h('input', { type: 'text', placeholder: 'Find in this chapter', 'aria-label': 'Find', value: sel.length < 60 && !sel.includes('\n') ? sel : '', oninput: () => { wAt = 0; look2() } }); const r = h('input', { type: 'text', placeholder: 'Replace with', 'aria-label': 'Replace with' })
  const mark = () => { if (!CSS.highlights) return; CSS.highlights.set('wfind', new Highlight(...wHits)); wHits[wAt] ? CSS.highlights.set('wnow', new Highlight(wHits[wAt])) : CSS.highlights.delete('wnow') }
  const elsewhere = wait(run(async () => { const v = q.value.trim(); if (!v || !W) return others.replaceChildren(); const l = (await api(`w/find?w=${W.id}&q=${encodeURIComponent(v.replace(/,/g, ' '))}`)).filter(x => x.ch !== wc); others.replaceChildren(...l.slice(0, 4).flatMap(x => [h('button', { className: 'link', onclick: run(async () => { await openCh(x.ch); openFind(); const i = $('#w-find input'); i.value = v; i.dispatchEvent(new Event('input')) }) }, `${chName(chOf(x.ch))} (${x.n})`), ' '])) }), 300)
  const look2 = () => { wHits = findAll(q.value); wAt = Math.min(wAt, Math.max(0, wHits.length - 1)); info.textContent = q.value ? (wHits.length ? `${wAt + 1} of ${wHits.length}` : 'Not in this chapter') : ''; mark(); if (wHits[wAt]) { const y = wHits[wAt].getBoundingClientRect(); const v = $('#w-scroll').getBoundingClientRect(); if (y.top < v.top + 40 || y.bottom > v.bottom - 40) $('#w-scroll').scrollTop += y.top - v.top - v.height / 3 } elsewhere() }
  const step = d => { if (wHits.length) { wAt = (wAt + d + wHits.length) % wHits.length; look2() } }
  const swap = x => { const s = getSelection(); wp.focus({ preventScroll: true }); s.removeAllRanges(); s.addRange(x); r.value ? document.execCommand('insertText', false, r.value) : document.execCommand('delete') }
  box.replaceChildren(q, h('button', { onclick: () => step(-1) }, 'Previous'), h('button', { onclick: () => step(1) }, 'Next'), info, r, h('button', { onclick: () => { if (wHits[wAt]) { swap(wHits[wAt]); look2(); r.focus() } } }, 'Replace'), h('button', { onclick: () => { const n = wHits.length; for (const x of [...wHits].reverse()) swap(x); look2(); r.focus(); toast(n ? `Replaced ${plural(n, 'place')} in this chapter. Undo brings them back.` : 'Nothing to replace.') } }, 'Replace all'), others, h('button', { className: 'quiet', 'aria-label': 'Close', onclick: wCloseFind }, '✕'))
  q.onkeydown = e => { if (e.key === 'Enter') { e.preventDefault(); step(e.shiftKey ? -1 : 1) } }
  box.hidden = false; wAt = 0; look2(); q.focus(); q.select()
}
function wCloseFind () { $('#w-find').hidden = true; wHits = []; CSS.highlights?.delete('wfind'); CSS.highlights?.delete('wnow') }

/* ---------- panels ---------- */
let wPers = null; let wArt = null
const drawPanelW = run(async () => {
  const p = wPanel; if (!p || !W) return
  const k = await ({ people: pPeople, notes: pWNotes, names: pWNames, pics: pWPics, ai: pWAI })[p](); if (wPanel !== p) return
  $('#w-panel').replaceChildren(h('h2', {}, k[0], h('button', { className: 'quiet', title: 'Close', 'aria-label': 'Close', onclick: () => wOpen(p) }, '✕')), ...k.slice(1).flat().filter(Boolean))
})
const face = c => c.face && wArt?.pictures.some(p => p.id === c.face) ? h('img', { src: `/art/${W.id}/${c.face}`, alt: '' }) : h('i', { 'aria-hidden': 'true' }, [...c.name][0])
function pPeople () {
  if (wPers) return onePerson(wPers)
  return ['Characters', h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => { wPers = { name: '', alias: '', role: '', looks: '', about: '', notes: '', face: '' }; drawPanelW() } }, 'New character')), W.characters.length ? W.characters.map(c => h('button', { className: 'person', onclick: () => { wPers = c; drawPanelW() } }, face(c), h('span', {}, h('b', {}, c.name), h('small', {}, c.role || c.about || c.looks)))) : h('p', { className: 'note' }, 'Keep a page for everyone in your novel: how they look, what they want, what they hide. You can also select a name in the text and choose Character.')]
}
function onePerson (c) {
  const save = run(async () => { if (!c.name.trim()) return; const isNew = !c.id; W = await api('w/character', { w: W.id, character: c }); wPers = c = isNew ? W.characters[W.characters.length - 1] : W.characters.find(x => x.id === c.id); wArt = await api('art?b=' + W.id); if (isNew) drawPanelW() })
  const f = (label, k, ph, tall) => field(label, h(tall ? 'textarea' : 'input', { ...(tall ? { style: `min-height:${tall}px` } : { type: 'text' }), value: c[k], placeholder: ph, onchange: e => { c[k] = e.target.value; save() } }))
  const where = h('div', {}, h('p', { className: 'note' }, 'Looking…'))
  if (c.id) run(async () => { await wFlush(); const l = await api(`w/find?w=${W.id}&q=${encodeURIComponent(allNames(c).join(','))}`); where.replaceChildren(...(l.length ? l.map(x => h('button', { className: 'hitrow', onclick: run(async () => { if (x.ch !== wc) await openCh(x.ch); const r = allNames(c).flatMap(findAll)[0]; if (r) { const v = $('#w-scroll'); v.scrollTop += r.getBoundingClientRect().top - v.getBoundingClientRect().top - 120 } }) }, h('small', {}, `${chName(chOf(x.ch))}, ${plural(x.n, 'time')}`), x.text)) : [h('p', { className: 'note' }, 'Not in any chapter yet.')])) })()
  return [h('button', { className: 'link', onclick: () => { wPers = null; drawPanelW() } }, '‹ All characters'), f('Name', 'name', ''), f('Other names, separated by commas', 'alias', 'Nickname, title, false name'), f('Role in the story', 'role', 'Example: the healer who lies'), f('How they look', 'looks', 'Used in every picture with them', 80), f('Who they are', 'about', 'Past, wants, fears, way of speaking', 120), f('Notes to yourself', 'notes', 'Example: never says her real name before chapter 9', 80),
    c.id && h('div', { className: 'acts' }, h('button', { onclick: () => { wPicWho = c.name; wPicWhat = 'who'; wOpen('pics', true) } }, 'Make a picture'), h('button', { onclick: run(async e => { if (e.target.dataset.sure !== '1') { e.target.dataset.sure = '1'; e.target.textContent = 'Delete this page?'; return } W = await api('w/character/delete', { w: W.id, id: c.id }); wPers = null; drawPanelW() }) }, 'Delete')), c.id && h('h3', {}, 'In the text'), c.id && where]
}
function pWNotes () {
  const one = n => h('div', { className: 'item' }, h('input', { type: 'text', value: n.title, placeholder: 'Title', 'aria-label': 'Title of the note', style: 'font-weight:600;margin-bottom:6px;width:100%', onchange: e => { n.title = e.target.value; put(n) } }), h('textarea', { value: n.text, 'aria-label': 'Note', style: 'min-height:120px;width:100%;field-sizing:content', onchange: e => { n.text = e.target.value; put(n) } }), h('button', { className: 'link', onclick: run(async () => { W = await api('w/note/delete', { w: W.id, id: n.id }); drawPanelW() }) }, 'Delete'))
  const put = run(async n => { W = await api('w/note', { w: W.id, note: n }) })
  return ['Notes', h('p', { className: 'note' }, 'Plot, world, research, loose ideas. Readers never see these.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { W = await api('w/note', { w: W.id, note: { title: '', text: '' } }); await drawPanelW(); $('#w-panel .item:last-of-type input')?.focus() }) }, 'New note')), W.notes.map(one)]
}

let nKind = 'Fantasy'; let nSex = 'any'; let nList = []; let nAsk = ''
function pWNames () {
  const make = () => { nList = makeNames(nKind, nSex, 12).map(name => ({ name })); drawPanelW() }
  if (!nList.length) nList = makeNames(nKind, nSex, 12).map(name => ({ name }))
  const person = n => run(async () => { W = await api('w/character', { w: W.id, character: { name: n, alias: '', role: '', looks: '', about: '', notes: '', face: '' } }); wPers = W.characters[W.characters.length - 1]; wOpen('people', true) })
  return ['Names', field('Kind', h('select', { onchange: e => { nKind = e.target.value; make() } }, Object.keys(NAMES).map(k => h('option', { selected: k === nKind }, k)))), NAMES[nKind][0] && seg([['any', 'Any'], ['f', 'Female'], ['m', 'Male']], nSex, v => { nSex = v; make() }), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: make }, 'More names')),
    nList.map(n => h('div', { className: 'nm' }, h('span', {}, n.name, n.note && h('small', {}, n.note)), h('button', { className: 'link', onclick: () => insertText(n.name) }, 'Insert'), (n.note || NAMES[nKind][0]) && h('button', { className: 'link', onclick: person(n.name) }, 'Character'))),
    h('h3', {}, 'Ask AI for names that fit'), h('div', { className: 'f' }, h('textarea', { value: nAsk, placeholder: 'Example: an old ferryman in a Bengali river town who was once a thief', oninput: e => { nAsk = e.target.value } })), h('div', { className: 'acts' }, h('button', { onclick: run(async e => { const b = e.target; b.disabled = true; b.textContent = 'Thinking…'; try { nList = await api(`w/names?w=${W.id}&q=${encodeURIComponent(nAsk)}`, {}); if (wPanel === 'names') { await drawPanelW(); $('#w-panel').scrollTop = 0 } } finally { b.disabled = false; b.textContent = 'Ask AI' } }) }, 'Ask AI'))]
}

/* ---------- the AI editor ---------- */
const WEDIT = [['fix', 'Fix mistakes'], ['improve', 'Improve writing'], ['shorten', 'Tighten'], ['custom', 'My request'], ['feedback', 'Feedback only']]
let wMode = 'fix'; let wExtra = ''; let wPick = null; let wPart = 0
// A paragraph as the AI sees it: simple tags, and {{1}} where a footnote is.
function plainOf (b) {
  let k = 0
  const go = n => { let o = ''; for (const c of n.childNodes) { if (c.nodeType === 3) o += esc(c.data).replace(/&quot;/g, '"').replace(/&gt;/g, '>'); else if (c.nodeType === 1) { const t = c.tagName.toLowerCase(); if (c.dataset.fn) o += `{{${++k}}}`; else if (t === 'br') o += '<br>'; else if (/^(b|i|u|s|em|strong)$/.test(t)) { const x = go(c); if (x.trim()) o += `<${t}>${x}</${t}>`; else o += x } else o += go(c) } } return o }
  return go(b).replace(/(<br>\s*)+$/, '').replace(/\s+/g, ' ').trim()
}
// And back, keeping only those tags and the real footnotes.
function richOf (text, b) {
  const notes = [...b.querySelectorAll('img[data-fn]')].map(s => fnMark(s.dataset.fn))
  const go = n => { let o = ''; for (const c of n.childNodes) { if (c.nodeType === 3) o += esc(c.data); else if (c.nodeType === 1) { const t = c.tagName.toLowerCase(); o += t === 'br' ? '<br>' : /^(b|i|u|s|em|strong)$/.test(t) ? `<${t}>${go(c)}</${t}>` : go(c) } } return o }
  return go(new DOMParser().parseFromString(text, 'text/html').body).replace(/\{\{(\d+)\}\}/g, (m, k) => notes[k - 1] || '')
}
const showText = t => t.replace(/\{\{\d+\}\}/g, '').replace(/<br>/g, ' ').replace(/<[^>]+>/g, '').replace(/&lt;/g, '<').replace(/&amp;/g, '&')
// The smallest set of cuts and additions between two texts, word by word.
function diff (a, b) {
  const x = a.match(/\s+|[\p{L}\p{N}'’-]+|[^\s\p{L}\p{N}]/gu) || []; const y = b.match(/\s+|[\p{L}\p{N}'’-]+|[^\s\p{L}\p{N}]/gu) || []
  if (x.length * y.length > 4e6) return [h('del', {}, a), ' ', h('ins', {}, b)]
  const m = x.length; const n = y.length; const L = Array.from({ length: m + 1 }, () => new Uint16Array(n + 1))
  for (let i = m - 1; i >= 0; i--) for (let j = n - 1; j >= 0; j--) L[i][j] = x[i] === y[j] ? L[i + 1][j + 1] + 1 : Math.max(L[i + 1][j], L[i][j + 1])
  const out = []; let del = ''; let ins = ''; const end = () => { if (del) out.push(h('del', {}, del)); if (ins) out.push(h('ins', {}, ins)); del = ins = '' }
  let i = 0; let j = 0; while (i < m || j < n) { if (i < m && j < n && x[i] === y[j] && !(/^\s+$/.test(x[i]) && (del || ins) && x[i + 1] !== y[j + 1])) { end(); out.push(x[i]); i++; j++ } else if (i < m && j < n && x[i] === y[j]) { del += x[i++]; ins += y[j++] } else if (j >= n || (i < m && L[i + 1][j] >= L[i][j + 1])) del += x[i++]; else ins += y[j++] }
  end(); return out
}
const targets = () => { const m = new Map(); for (const b of wBlocks()) { const t = plainOf(b); if (t && !m.has(t)) m.set(t, b) } return m }
// Only the words are highlighted, or the color would cover footnote numbers.
function wordRanges (b) { const l = []; const w = document.createTreeWalker(b, NodeFilter.SHOW_TEXT); for (let n = w.nextNode(); n; n = w.nextNode()) { const r = document.createRange(); r.selectNodeContents(n); l.push(r) } return l }
function wMarks () { if (!CSS.highlights) return; if (!wRev.list.length) { CSS.highlights.delete('wsug'); return } const m = targets(); CSS.highlights.set('wsug', new Highlight(...wRev.list.map(s => m.get(s.old)).filter(Boolean).flatMap(wordRanges))) }
const wMarksSoon = wait(() => { if (W) { wMarks(); if (wPanel === 'ai' && wRev.list.length) refreshSug() } }, 700)
function refreshSug () { const m = targets(); for (const e of document.querySelectorAll('#w-panel .sug')) { const gone = !m.has(e.dataset.old); e.classList.toggle('gone', gone); e.querySelector('.yes').disabled = gone; e.querySelector('.why').hidden = !gone } }
const decide = async (l, yes) => {
  if (yes) {
    // The text as it was goes to Earlier versions before the first change.
    if (!wKept) { wDirty = true; await wFlush(true); wKept = true }
    const m = targets(); const s = getSelection(); let first = true
    for (const x of l) { const b = m.get(x.old); if (!b) continue; const r = document.createRange(); r.selectNodeContents(b); wp.focus({ preventScroll: true }); s.removeAllRanges(); s.addRange(r); document.execCommand('insertHTML', false, richOf(x.new, b)); first = false }
    if (first) throw new Error('These paragraphs have changed since, so nothing was replaced.')
    s.collapseToEnd(); wChanged(); if (l.length > 1) { wDirty = true; await wFlush(true) }
  }
  wRev = await api('w/review', { w: W.id, c: wc, drop: l.map(x => x.old) }); wMarks(); drawPanelW()
}
const editBody = () => { const all = wBlocks(); const l = (wPick || all).filter(b => wp.contains(b)); return { w: W.id, c: wc, texts: l.map(plainOf), edit: { mode: wMode, extra: wMode === 'feedback' ? '' : wExtra } } }
async function pWAI () {
  const [ts, st] = await Promise.all([getTools(), api('settings')]); S = st; const cur = ts.find(t => t.id === S.provider); const manual = S.provider === 'manual'; if (wPick && !wPick.every(b => wp.contains(b))) wPick = null
  const out = ['AI editor', h('p', { className: 'note' }, 'It suggests, you decide. Nothing in your text changes until you accept it.'), seg(WEDIT, wMode, v => { wMode = v; wPart = 0; drawPanelW() }),
    wMode !== 'feedback' && field(wMode === 'custom' ? 'What should it do?' : 'Extra wishes (optional)', h('textarea', { value: wExtra, placeholder: wMode === 'custom' ? 'Example: make the argument colder, with shorter lines' : 'Example: keep British spelling', oninput: e => { wExtra = e.target.value } })),
    wPick ? h('p', { className: 'note' }, `Only the ${plural(wPick.length, 'paragraph')} you selected. `, h('button', { className: 'link', onclick: () => { wPick = null; drawPanelW() } }, 'Use the whole chapter')) : h('p', { className: 'note' }, 'The whole chapter. To use a part, select it in the text and choose AI editor.'),
    field('Tool', h('select', { onchange: run(async e => { await api('settings', { provider: e.target.value }); drawPanelW() }) }, !cur && h('option', { selected: true, disabled: true }, 'Choose an AI tool'), ts.map(t => h('option', { value: t.id, selected: t.id === S.provider }, t.name + (t.found ? '' : ' (not found)')))))]
  const busyHere = wJob?.status === 'working'
  if (manual) out.push(wManual())
  else if (cur && !cur.found) out.push(h('div', { className: 'acts' }, h('button', { onclick: aiSetup }, 'Set it up')))
  else out.push(h('div', { className: 'acts' }, h('button', { className: 'main', disabled: !cur || busyHere, onclick: run(async () => { await wFlush(); wJob = await api('w/edit', editBody()); drawPanelW(); wPoll() }) }, wMode === 'feedback' ? 'Get feedback' : 'Read my chapter'), busyHere && h('button', { onclick: run(async () => { await api('w/edit/cancel', {}); wPoll() }) }, 'Stop')))
  if (busyHere) out.push(h('p', { className: 'note', id: 'w-job' }, jobText()))
  else if (wJob?.status === 'failed' && wJob.c === wc) out.push(h('p', { className: 'err' }, wJob.error))
  else if (wJob?.status === 'done' && wJob.c === wc && wJob.mode !== 'feedback' && !wJob.found && !wRev.list.length) out.push(h('p', { className: 'note' }, 'It read the text and would not change anything.'))
  if (wRev.feedback) out.push(h('h3', {}, 'Feedback'), h('div', { className: 'crit' }, wRev.feedback), h('button', { className: 'link', onclick: run(async () => { wRev = await api('w/review', { w: W.id, c: wc, feedback: true }); drawPanelW() }) }, 'Clear feedback'))
  const m = targets(); const order = [...m.keys()]; const l = [...wRev.list].sort((a, b) => (order.indexOf(a.old) + 1 || 1e9) - (order.indexOf(b.old) + 1 || 1e9)); const can = l.filter(x => m.has(x.old))
  if (l.length) {
    out.push(h('h3', {}, plural(l.length, 'suggestion')), h('div', { className: 'acts' }, can.length > 0 && h('button', { onclick: run(() => decide(can, true)) }, 'Accept all'), h('button', { onclick: run(() => decide(l, false)) }, 'Reject all')))
    for (const x of l) { const gone = !m.has(x.old); const e = h('div', { className: 'sug' + (gone ? ' gone' : '') }, ...diff(showText(x.old), showText(x.new)), h('p', { className: 'err why', hidden: !gone, style: 'font-family:var(--ui);font-size:13px;margin:6px 0 0' }, 'You have changed this paragraph since, so this no longer fits.'), h('div', { className: 'acts' }, h('button', { className: 'yes', disabled: gone, onclick: run(() => decide([x], true)) }, 'Accept'), h('button', { onclick: run(() => decide([x], false)) }, 'Reject'), h('button', { className: 'link', onclick: () => { const b = targets().get(x.old); if (b) b.scrollIntoView({ block: 'center' }) } }, 'Show'))); e.dataset.old = x.old; out.push(e) }
  }
  return out
}
const jobText = () => `Reading, part ${Math.min(wJob.done + 1, wJob.total)} of ${wJob.total}. You can keep writing.`
let wPollT
const wPoll = run(async () => {
  clearTimeout(wPollT); const was = wJob; wJob = await api('w/edit'); if (!wJob || !W) return; wJob.mode = was?.mode || wMode
  if (wJob.w === W.id && wJob.c === wc && (wJob.done !== was?.done || wJob.status !== 'working')) { wRev = await api(`w/review?w=${W.id}&c=${wc}`); wMarks(); if (wPanel === 'ai' && !$('#w-panel').contains(document.activeElement?.closest('textarea'))) drawPanelW() }
  if (wJob.status === 'working') { const e = $('#w-job'); if (e) e.textContent = jobText(); wPollT = setTimeout(wPoll, 900) } else if (was?.status === 'working') { if (wPanel === 'ai') drawPanelW(); else if (wJob.status === 'done') toast('The AI editor has finished. Open AI editor to see what it says.') }
})
function wManual () {
  const reply = h('textarea', { placeholder: "Paste the AI's whole reply here", style: 'min-height:110px' }); const info = h('p', { className: 'note' }, 'Copy the text, send it in the Claude, ChatGPT or Gemini app, then paste the reply below.')
  return h('div', {}, info, h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { const v = await api('w/edit/prompt', { ...editBody(), part: wPart }); await copy(v.prompt); info.textContent = 'Copied. Paste it into your chat app.' + (v.parts > 1 ? ` This is part ${wPart + 1} of ${v.parts}.` : ''); reply.dataset.parts = v.parts }) }, 'Copy text for the AI')), h('div', { className: 'f' }, reply), h('div', { className: 'acts' }, h('button', { onclick: run(async () => {
    const v = await api('w/edit/apply', { ...editBody(), part: wPart, reply: reply.value }); wPart = wPart + 1 < +reply.dataset.parts ? wPart + 1 : 0; wRev = await api(`w/review?w=${W.id}&c=${wc}`); wMarks(); toast(wMode === 'feedback' ? 'Feedback added.' : v.found ? plural(v.found, 'suggestion') + ' added.' : 'It would not change anything.'); drawPanelW() }) }, 'Use the reply')))
}

/* ---------- pictures ---------- */
let wPicWhat = 'scene'; let wPicWho = ''; let wPicText = ''; let wPicExtra = ''; let wPicAt = null
const wScene = () => { const l = wBlocks(); const b = blockAt(wCaret?.startContainer); const i = b ? l.indexOf(b) : l.length - 1; return l.slice(Math.max(0, i - 4), i + 1).map(x => showText(plainOf(x))).filter(Boolean).join('\n') }
const wPicReq = tool => ({ b: W.id, who: wPicWhat === 'who' ? wPicWho.trim() : '', scene: wPicWhat === 'who' ? '' : wPicText, ch: 0, blocks: [], extra: wPicExtra, style: wArt.style, shape: ui.artShape || 'tall', tool })
const wNeed = () => { if (wPicWhat === 'who' && !wPicWho.trim()) throw new Error('Choose a character first.'); if (wPicWhat === 'scene' && !wPicText.trim()) throw new Error('Describe the scene first, or select it in the text and choose Picture.') }
async function wAddPic (f, o) { const p = await api('art/add', { ...wPicReq('manual'), scene: wPicText || 'x', ...o, data: await readFile(f) }); wArt = await api('art?b=' + W.id); return p }
async function pWPics () {
  const ts = await getTools(); const can = ts.filter(t => DRAWERS.includes(t.id)); const tool = artTool(ts); const cur = can.find(t => t.id === tool)
  if (wPicWhat === 'scene' && !wPicText) wPicText = wScene()
  const out = ['Pictures', seg([['scene', 'A scene'], ['who', 'A character']], wPicWhat, v => { wPicWhat = v; drawPanelW() })]
  if (wPicWhat === 'scene') out.push(field('The scene', h('textarea', { value: wPicText, style: 'min-height:120px', placeholder: 'What happens, where, in what light', oninput: e => { wPicText = e.target.value } })), h('div', { className: 'acts' }, h('button', { className: 'link', onclick: () => { wPicText = wScene(); drawPanelW() } }, 'Take the text above the cursor')))
  else { const c = W.characters.find(x => x.name === wPicWho); out.push(W.characters.length ? field('Character', h('select', { onchange: e => { wPicWho = e.target.value; drawPanelW() } }, !c && h('option', { value: '', selected: true }, 'Choose'), W.characters.map(x => h('option', { value: x.name, selected: x === c }, x.name)))) : h('p', { className: 'note' }, 'Add a character first, in Characters.')); if (c) out.push(h('p', { className: 'prev' }, c.looks || 'No looks written yet, so the AI goes by the text.'), h('div', { className: 'acts' }, h('button', { className: 'link', onclick: () => { wPers = c; wOpen('people', true) } }, 'Change how they look'))) }
  out.push(...artFields(wArt, can, tool, wPicExtra, v => { wPicExtra = v }, drawPanelW))
  const mine = artJob?.status === 'drawing'
  if (tool === 'manual') { const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: run(async e => { const f = e.target.files[0]; if (f) { wNeed(); const p = await wAddPic(f); drawPanelW(); wPicBox(p.id) } }) }); out.push(h('p', { className: 'note' }, 'Copy the request, send it in a chat app that makes pictures, save the picture there and choose it here.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { wNeed(); await copy((await api('art/prompt', wPicReq('manual'))).prompt); toast('Copied. Paste it into your chat app.') }) }, 'Copy request'), h('button', { onclick: () => file.click() }, 'Choose picture file'), file)) } else if (cur && !cur.found) out.push(h('div', { className: 'acts' }, h('button', { onclick: aiSetup }, 'Set it up')))
  else out.push(artCost(cur), h('div', { className: 'acts' }, h('button', { className: 'main', disabled: mine, onclick: run(async () => { wNeed(); wPicAt = blockAt(wCaret?.startContainer); artJob = await api('art/draw', wPicReq(tool)); artPoll(); drawPanelW() }) }, 'Make picture'), mine && h('button', { onclick: run(async () => { await api('art/cancel', {}); artPoll() }) }, 'Cancel'), h('span', { className: 'note', id: 'art-time' })), artJob?.status === 'failed' && artJob.book === W.id && h('p', { className: 'err' }, artJob.error))
  const l = wArt.pictures
  out.push(h('h3', {}, 'Pictures of this novel'), l.length ? h('div', { className: 'pics' }, l.map(p => h('button', { title: p.caption, onclick: () => wPicBox(p.id) }, h('img', { src: `/art/${W.id}/${p.id}`, alt: p.caption || 'Picture', loading: 'lazy' }), h('small', {}, p.caption)))) : h('p', { className: 'note' }, 'None yet.'))
  setTimeout(artTime, 0); return out
}
const wArtDone = run(async j => { if (j.status === 'done') wArt = await api('art?b=' + W.id); if (wPanel === 'pics') drawPanelW(); if (j.status === 'failed' && wPanel !== 'pics') toast(j.error); if (j.status === 'done') { if ($('#dlg').open || wIsFocus() || $('#w-desk').hidden) toast('Your picture is ready in Pictures.'); else wPicBox(j.picture) } })
document.addEventListener('paste', e => { if (!W || wPanel !== 'pics' || $('#dlg').open || wp.contains(e.target)) return; const f = [...e.clipboardData.files].find(x => x.type.startsWith('image/')); if (f) { e.preventDefault(); run(async () => { wNeed(); const p = await wAddPic(f); drawPanelW(); wPicBox(p.id) })() } })
// wPlace puts a picture after the paragraph with the cursor.
function wPlace (id, after) { const f = h('figure', { 'data-pic': id }); const b = after || blockAt(wCaret?.startContainer) || wp.lastElementChild; let t = b; while (t && t.parentElement !== wp) t = t.parentElement; t ? t.after(f) : wp.append(f); if (!f.nextElementSibling) f.after(h('p', {}, h('br'))); wChanged(); f.scrollIntoView({ block: 'center' }) }
function wPicBox (id, inText) {
  const p = wArt.pictures.find(x => x.id === id); if (!p) { if (inText) { inText.remove(); wChanged() } return }
  const cap = h('input', { type: 'text', value: p.caption, maxLength: 200, placeholder: 'No caption' }); const close = () => $('#dlg').close()
  const keep = async () => { wArt = await api('art/save', { b: W.id, picture: { ...p, caption: cap.value, kept: true, placed: false } }); for (const f of wp.querySelectorAll(`figure[data-pic="${id}"]`)) f.replaceChildren(); dress(); close() }
  const act = f => run(async () => { await keep(); await f(); drawPanelW() })
  const used = !!inText || !!wp.querySelector(`figure[data-pic="${id}"]`); const c = p.who && W.characters.find(x => x.name === p.who)
  dialog(true, h('div', { className: 'picbox' }, h('img', { src: `/art/${W.id}/${id}`, alt: p.caption, width: p.w, height: p.h })), field('Caption', cap),
    h('div', { className: 'acts' }, !used && h('button', { className: 'main', onclick: act(() => wPlace(id, wPicAt && wp.contains(wPicAt) ? wPicAt : null)) }, 'Put in the text'), c && h('button', { onclick: act(async () => { W = await api('w/character', { w: W.id, character: { ...c, face: id } }) }) }, 'Use for ' + c.name), h('button', { onclick: act(async () => { W = await api('w/details', { w: W.id, cover: id }) }) }, W.cover === id ? 'Is the cover' : 'Use as cover'), used && h('button', { onclick: act(() => { for (const f of wp.querySelectorAll(`figure[data-pic="${id}"]`)) f.remove(); wChanged() }) }, 'Take out of the text'), h('button', { onclick: act(() => {}) }, 'Save'),
      !used && h('button', { onclick: run(async e => { if (p.kept && e.target.dataset.sure !== '1') { e.target.dataset.sure = '1'; e.target.textContent = 'Delete for good?'; return } wArt = await api('art/delete', { b: W.id, id }); close(); drawPanelW() }) }, p.kept ? 'Delete' : 'Discard')))
}

/* ---------- selection and keys ---------- */
// Here Android's own menu shows too, because writing needs cut and paste.
const wShowSel = wait(() => {
    if (!W || $('#w-desk').hidden) return
    const s = getSelection(); if (wPanel || $('#dlg').open || s.isCollapsed || !wp.contains(s.anchorNode) || !wp.contains(s.focusNode) || !s.toString().trim()) return hideSel()
    const text = s.toString().trim(); const r = s.getRangeAt(0); const l = wBlocks().filter(b => r.intersectsNode(b)); const known = W.characters.find(c => allNames(c).some(n => n.toLowerCase() === text.toLowerCase())); const t = $('#seltools'); const go = f => () => { hideSel(); f() }
    t.replaceChildren(...[h('button', { onclick: go(() => footnote()) }, 'Footnote'), text.length < 50 && !text.includes('\n') && h('button', { onclick: go(() => { wPers = known || { name: text, alias: '', role: '', looks: '', about: '', notes: '', face: '' }; wOpen('people', true); if (!known) run(async () => { W = await api('w/character', { w: W.id, character: wPers }); wPers = W.characters[W.characters.length - 1]; drawPanelW() })() }) }, known ? 'Open ' + known.name : 'Character'), h('button', { onclick: go(() => { wPicWhat = 'scene'; wPicText = text; wOpen('pics', true) }) }, 'Picture'), h('button', { onclick: go(() => { wPick = l; wOpen('ai', true) }) }, 'AI editor')].filter(Boolean))
    t.hidden = false; t.dataset.kind = 'write'; t.scrollLeft = 0
}, 260)
document.addEventListener('selectionchange', wShowSel)
function wKeys (e) {
  if (!W || $('#dlg').open) return
  if (wOnToc()) { if (e.key === 'Escape' && !e.target.matches('input')) run(wHome)(); return }
  if (e.key === 'F9') { e.preventDefault(); wFocus(!wIsFocus()); return }
  if (e.key === 'Escape') { if (!$('#seltools').hidden) hideSel(); else if (!$('#w-find').hidden) { wCloseFind(); backToCaret() } else if (wIsFocus()) wFocus(false); else if (wPanel) wOpen(wPanel); return }
  if (!ctrl(e)) return
  const k = e.key.toLowerCase(); const f = e.shiftKey ? { n: () => footnote(), x: () => cmd('strikeThrough') }[k] : { f: openFind, h: openFind, s: () => { wDirty = true; wFlush(true); toast('Saved. The app also saves by itself as you type.') } }[k]
  if (f) { e.preventDefault(); f() }
}
$('#w-back').onclick = run(() => wContents()); $('#w-focus').onclick = () => wFocus(true); $('#w-leave').onclick = () => wFocus(false)
$('#w-chapters').onclick = () => { document.activeElement?.blur(); $('#w-list').hidden = !$('#w-list').hidden; if (!$('#w-list').hidden) drawList() }
$('#w-export').onclick = run(async () => {
  await wFlush(); const v = await api('w/export', { w: W.id }); if (!v) return toast('Not saved.')
  exported(v.path, h('button', { onclick: run(async () => { $('#dlg').close(); await openBook({ path: v.path }) }) }, 'Read it as a reader'))
})
addEventListener('blur', () => { if (W) wFlush() })
