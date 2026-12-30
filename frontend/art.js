'use strict'
/* Pictures: scenes and characters drawn by an AI tool, or added by hand. */
const DRAWERS = ['codex', 'agy', 'openai', 'gemini']
const STYLES = {
  'Light novel': 'Japanese light novel illustration, clean line art, soft cel shading, expressive faces',
  Webtoon: 'Korean webtoon art, crisp lines, glowing light, rich colors',
  'Painted fantasy': 'painted fantasy book illustration, visible brushwork, dramatic light',
  Realistic: 'realistic cinematic film still, natural light, fine detail',
  Ink: 'black and white ink drawing, bold brush lines, strong shadows',
  Watercolor: 'loose watercolor on paper, soft edges, quiet colors'
}
let art = { looks: {}, pictures: [], style: '' }
let artWhat = 'scene'; let artBlocks = null; let artCh = 0; let artWho = ''; let artExtra = ''; let artJob = null; let artT; let artSeen = 0

const picURL = p => `/art/${book.id}/${p.id}`
const artOpen = run(async () => { const id = book.id; art = { looks: {}, pictures: [], style: '' }; artBlocks = null; artWho = ''; artExtra = ''; const a = await api('art?b=' + id); if (book?.id !== id) return; art = a; if (a.pictures.some(p => p.ch === ch)) { const n = place().block; drawPics(); goBlock(n) } })
function setArt (a) { art = a; const p = place().block; drawPics(); layout(); goBlock(p); if (panel === 'art') drawPanel() }

// Pictures go after their paragraph, or after the list or table it is part of.
function drawPics () {
  drawOrig()
  for (const e of document.querySelectorAll('#page figure.pic')) e.remove()
  if (orig) return drawPart()
  for (const p of art.pictures) { // newest first, so the oldest ends up on top
    if (!p.kept || !p.placed || p.ch !== ch) continue
    let e = $(`#page [data-b="${p.block}"]`) || [...blocks()].pop(); if (!e) continue
    for (let n = e.parentElement; n && n.id !== 'page'; n = n.parentElement) if (/^(UL|OL|DL|TABLE)$/.test(n.tagName)) e = n
    const f = h('figure', { className: 'pic' }, h('img', { src: picURL(p), alt: p.caption, width: p.w, height: p.h, tabIndex: 0, onkeydown: k => { if (k.key === 'Enter') picBox(p.id) } }), p.caption && h('figcaption', {}, p.caption)); f.dataset.pic = p.id
    e.after(f)
  }
  drawPart()
}

/* ---------- making one ---------- */
function artScene (l) { artWhat = 'scene'; artBlocks = l; artCh = ch; if (panel === 'art') drawPanel(); else openPanel('art') }
// Without a selection, the scene is what is on screen.
function onScreen () {
  const n = place().block; const v = view.getBoundingClientRect()
  const l = [...blocks()].filter(e => { const r = e.getBoundingClientRect(); return paged() ? r.right > v.left + 4 && r.left < v.right - 4 : r.bottom > v.top + 8 && r.top < v.bottom }).map(e => +e.dataset.b)
  return l.length ? l : [n]
}
const artReq = tool => ({ b: book.id, who: artWhat === 'who' ? artWho.trim() : '', ch: artWhat === 'who' ? ch : artCh, blocks: artBlocks || [], extra: artExtra, style: art.style, shape: ui.artShape || 'tall', tool })
// The choices that are the same for every picture.
const artTool = ts => ui.artTool || (ts.find(t => DRAWERS.includes(t.id) && t.kind === 'cli' && t.found) || { id: 'manual' }).id
function artFields (album, can, tool, extra, setExtra, again, cover) {
  return [field('Style', h('select', { onchange: e => { album.style = e.target.value } }, !album.style && h('option', { value: '', selected: true }, 'Let the AI choose'), Object.entries(STYLES).map(([n, s]) => h('option', { value: s, selected: s === album.style }, n)), album.style && h('option', { value: '' }, 'Let the AI choose'))),
    ...cover ? [] : [h('div', { className: 'f' }, h('span', {}, 'Shape')), seg([['tall', 'Tall'], ['wide', 'Wide'], ['square', 'Square']], ui.artShape || 'tall', v => { ui.artShape = v; saveUI() })],
    field(cover ? 'What it should show (optional)' : 'Anything else (optional)', h('textarea', { value: extra, placeholder: cover ? 'Example: a girl with a red umbrella in front of a city of towers' : 'Example: at night, seen from behind', oninput: e => setExtra(e.target.value) })),
    field('Made by', h('select', { onchange: e => { ui.artTool = e.target.value; saveUI(); again() } }, can.map(t => h('option', { value: t.id, selected: t.id === tool }, t.name + (t.kind === 'cli' && !t.found ? ' (not installed)' : ''))), h('option', { value: 'manual', selected: tool === 'manual' }, 'Any chat app (copy and paste)')))]
}
const artCost = cur => h('p', { className: 'note' }, cur.kind === 'api' ? 'This is charged to your API account.' : `Uses your ${cur.id === 'codex' ? 'ChatGPT' : 'Google'} plan. Pictures use up a plan's limit faster than text.`)
const readFile = f => new Promise((resolve, reject) => { const r = new FileReader(); r.onload = () => resolve(r.result.split(',')[1]); r.onerror = () => reject(new Error('The picture could not be read.')); r.readAsDataURL(f) })
async function pArt () {
  const [ts, people] = await Promise.all([getTools(), artWhat === 'who' ? api('cast?b=' + book.id).catch(() => []) : []])
  const can = ts.filter(t => DRAWERS.includes(t.id))
  const tool = artTool(ts)
  const cur = can.find(t => t.id === tool)
  if (artWhat === 'scene' && !artBlocks) { artBlocks = onScreen(); artCh = ch }
  const out = ['Pictures', seg([['scene', 'A scene'], ['who', 'A character']], artWhat, v => { artWhat = v; artBlocks = null; drawPanel() })]
  if (artWhat === 'scene') {
    const words = artBlocks.map(n => artCh === ch ? $(`#page [data-b="${n}"]`)?.textContent.trim() || '' : '').join(' ').replace(/\s+/g, ' ')
    out.push(h('p', { className: 'prev' }, words ? (words.length > 260 ? words.slice(0, 260) + '…' : words) : titleOf(artCh)),
      h('div', { className: 'acts' }, h('button', { className: 'link', onclick: () => { artBlocks = onScreen(); artCh = ch; drawPanel() } }, 'Use the text on screen now')),
      h('p', { className: 'note' }, 'For another scene, select its words in the novel and choose Picture.'))
  } else {
    const names = [...new Set([...Object.keys(art.looks), ...people.map(p => p.name)])]
    out.push(field('Character', h('input', { type: 'text', value: artWho, list: 'art-names', placeholder: 'Type or choose a name', onchange: e => { artWho = e.target.value.trim(); drawPanel() } })), h('datalist', { id: 'art-names' }, names.map(n => h('option', { value: n }))))
    if (artWho) {
      const t = h('textarea', { value: art.looks[artWho] || '', placeholder: 'Example: about 17, slim, long black hair tied back, grey eyes, plain blue robe', onchange: run(async e => { art = await api('art/look', { b: book.id, who: artWho, text: e.target.value }) }) })
      out.push(field(`How ${artWho} looks`, t), h('div', { className: 'acts' }, h('button', { onclick: run(async e => {
        const b = e.target; const who = artWho; b.disabled = true; b.textContent = 'Reading the novel…'
        try { const v = await api(`art/find?b=${book.id}&who=${encodeURIComponent(who)}`, {}); art = await api('art/look', { b: book.id, who, text: v.text }); if (panel === 'art' && artWho === who) drawPanel() } finally { b.disabled = false; b.textContent = 'Find it in the novel with AI' }
      }) }, 'Find it in the novel with AI')), h('p', { className: 'note' }, `This description is used in every picture with ${artWho}, so they look the same each time.`))
    }
  }
  out.push(...artFields(art, can, tool, artExtra, v => { artExtra = v }, drawPanel))
  const mine = artJob && artJob.status === 'drawing'
  if (tool === 'manual') out.push(manualArt())
  else if (cur && !cur.found) out.push(h('p', { className: 'err' }, cur.name + ` is not installed on this ${PC}.`), h('div', { className: 'acts' }, h('button', { onclick: aiSetup }, 'Set it up')))
  else {
    out.push(artCost(cur),
      h('div', { className: 'acts' }, h('button', { className: 'main', disabled: mine, onclick: run(makePic) }, 'Make picture'), mine && h('button', { onclick: run(async () => { await api('art/cancel', {}); artPoll() }) }, 'Cancel'), h('span', { className: 'note', id: 'art-time' })))
    if (artJob?.status === 'failed' && artJob.book === book.id) out.push(h('p', { className: 'err' }, artJob.error))
  }
  const l = art.pictures
  out.push(h('h3', {}, 'Pictures of this novel'), l.length ? h('div', { className: 'pics' }, l.map(p => h('button', { title: p.caption || titleOf(p.ch), onclick: () => picBox(p.id) }, h('img', { src: picURL(p), alt: p.caption || titleOf(p.ch), loading: 'lazy' }), h('small', {}, !p.kept ? 'Not kept yet' : p.caption || titleOf(p.ch))))) : h('p', { className: 'note' }, 'None yet. Pictures you keep are stored in this novel\'s folder and go into the EPUB when you use Export.'))
  setTimeout(artTime, 0)
  return out
}
async function makePic () {
  if (artWhat === 'who' && !artWho.trim()) throw new Error('Choose a character first.')
  artJob = await api('art/draw', artReq(artTool(await getTools()))); artPoll(); drawPanel()
}
function manualArt () {
  const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: run(async e => { const f = e.target.files[0]; if (f) await addPic(f) }) })
  return h('div', {}, h('p', { className: 'note' }, 'Copy the request and send it in the ChatGPT or Gemini app. When the picture is ready, save it there and choose it here.'),
    h('div', { className: 'acts' }, h('button', { className: 'main', onclick: run(async () => { if (artWhat === 'who' && !artWho.trim()) throw new Error('Choose a character first.'); await copy((await api('art/prompt', artReq('manual'))).prompt); toast('Copied. Paste it into your chat app.') }) }, 'Copy request'), h('button', { onclick: () => file.click() }, 'Choose picture file'), file))
}
async function addPic (f) {
  if (artWhat === 'who' && !artWho.trim()) throw new Error('Choose a character first.')
  const data = await readFile(f)
  const p = await api('art/add', { ...artReq('manual'), data }); setArt(await api('art?b=' + book.id)); picBox(p.id)
}
document.addEventListener('paste', e => {
  if (!book || panel !== 'art' || $('#dlg').open) return
  const f = [...e.clipboardData.files].find(x => x.type.startsWith('image/')); if (!f) return
  e.preventDefault(); run(addPic)(f)
})

/* ---------- progress ---------- */
function artTime () { for (const e of document.querySelectorAll('#art-time,.art-time')) e.textContent = artJob?.status === 'drawing' ? `Drawing, ${Math.max(0, Math.round((Date.now() - artJob.started) / 1000))} seconds. You can keep ${W ? 'writing' : 'reading'}.` : '' }
const artPoll = run(async () => {
  clearTimeout(artT)
  const was = artJob?.status; artJob = await api('art/job'); if (!artJob) return
  artTime()
  if (artJob.status === 'drawing') { artT = setTimeout(artPoll, 1000); return }
  if (was !== 'drawing' || artSeen === artJob.id) return
  artSeen = artJob.id
  if (coverWait) { const f = coverWait; coverWait = null; return f(artJob) }
  if (W && W.id === artJob.book) return wArtDone(artJob)
  if (book?.id !== artJob.book) { if (artJob.status === 'done') toast('Your picture is ready. Open the novel, then Pictures.'); return }
  if (artJob.status === 'done') { setArt(await api('art?b=' + book.id)); if (editing || $('#dlg').open || document.activeElement?.matches('textarea,input')) toast('Your picture is ready in Pictures.'); else picBox(artJob.picture); return }
  if (panel === 'art') drawPanel(); else if (artJob.status === 'failed') toast(artJob.error)
})

/* ---------- one picture ---------- */
function picBox (id) {
  const p = art.pictures.find(x => x.id === id); if (!p) return
  const cap = h('input', { type: 'text', value: p.caption, maxLength: 200, placeholder: 'No caption' })
  const save = async o => { const a = await api('art/save', { b: book.id, picture: { ...p, caption: cap.value, ...o } }); $('#dlg').close(); setArt(a) }
  const here = { kept: true, placed: true, ch, block: place().block }
  dialog(true, h('div', { className: 'picbox' }, h('img', { src: picURL(p), alt: p.caption, width: p.w, height: p.h })), field('Caption', cap),
    h('p', { className: 'note' }, p.placed ? 'Place: ' + titleOf(p.ch) : 'Not shown in a chapter.'),
    h('div', { className: 'acts' }, !p.kept && h('button', { className: 'main', onclick: run(() => save({ kept: true })) }, p.placed ? 'Keep in the novel' : 'Keep'),
      p.kept && h('button', { className: 'main', onclick: run(() => save({})) }, 'Save'),
      (!p.placed || p.kept) && h('button', { onclick: run(() => save(here)) }, p.placed ? 'Move to this page' : 'Put on this page'),
      p.kept && p.placed && h('button', { onclick: run(() => save({ placed: false })) }, 'Hide from chapter'),
      h('button', { onclick: run(async e => { if (p.kept && e.target.dataset.sure !== '1') { e.target.dataset.sure = '1'; e.target.textContent = 'Delete for good?'; return } const a = await api('art/delete', { b: book.id, id }); $('#dlg').close(); setArt(a) }) }, p.kept ? 'Delete' : 'Discard'),
      h('button', { onclick: () => $('#dlg').close() }, 'Close')))
}
