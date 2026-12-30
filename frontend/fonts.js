'use strict'
/* Fonts for reading: the ones of the system, free ones that come with the app,
   and font files that the reader added. */
Object.assign(FONTS, { Literata: 'Literata,"Noto Serif",serif', Lora: 'Lora,"Noto Serif",serif', Merriweather: 'Merriweather,"Noto Serif",serif', 'Source Serif': '"Source Serif","Noto Serif",serif', 'Open Sans': '"Open Sans",Roboto,sans-serif', 'Atkinson Hyperlegible': '"Atkinson Hyperlegible",Roboto,sans-serif', OpenDyslexic: 'OpenDyslexic,Roboto,sans-serif', 'Noto Serif Devanagari': '"Noto Serif Devanagari","Noto Serif",serif' })
const FONTNOTE = { 'Atkinson Hyperlegible': 'clear letters', OpenDyslexic: 'for dyslexia', 'Noto Serif Devanagari': 'Hindi, हिन्दी' }
const FONTBASE = { size: 18, lead: 1.6, side: 22, weight: 400, space: 0, para: 0.85, indent: 0, align: 'start' }
const ownFonts = new Map() // name in the list, with its family and loaded faces

async function loadFonts () {
  const l = await api('fonts')
  for (const [n, o] of ownFonts) { delete FONTS[n]; o.faces.forEach(f => document.fonts.delete(f)) }
  ownFonts.clear()
  for (const f of l) {
    let n = f.family; if (FONTS[n] && !ownFonts.has(n)) n += ' (yours)'
    if (!ownFonts.has(n)) { ownFonts.set(n, { family: f.family, faces: [] }); FONTS[n] = `"own ${f.family}","Noto Serif",serif` }
    const face = new FontFace('own ' + f.family, `url("/font/${encodeURIComponent(f.file)}?${Date.now()}")`, { weight: f.vary ? '100 900' : f.bold ? '700' : '400', style: f.italic ? 'italic' : 'normal', display: 'swap' })
    document.fonts.add(face); ownFonts.get(n).faces.push(face)
  }
}
function setFont (n) { ui.font = n; relook() }
const fontFile = h('input', { type: 'file', accept: '.ttf,.otf,.woff,.woff2', multiple: true, hidden: true, onchange: run(async e => {
  const l = [...e.target.files]; e.target.value = ''; let f
  for (const x of l) f = await api('fonts/add', { name: x.name, data: await readFile(x) })
  if (!f) return
  await loadFonts(); setFont([...ownFonts].find(([, o]) => o.family === f.family)[0]); redraw(); toast(`Added ${f.family}.`)
}) })
document.body.append(fontFile)

const fontList = () => {
  const box = h('div', { className: 'fonts', role: 'radiogroup', 'aria-label': 'Font' }); const now = FONTS[ui.font] ? ui.font : Object.keys(FONTS)[0]
  const row = n => h('div', { className: 'fontrow' }, h('button', { type: 'button', role: 'radio', 'aria-checked': String(n === now), style: 'font-family:' + FONTS[n].replace(/"/g, "'"), onclick: e => { setFont(n); for (const b of box.querySelectorAll('[role=radio]')) b.setAttribute('aria-checked', String(b === e.currentTarget)) } }, n, FONTNOTE[n] && h('small', {}, FONTNOTE[n])),
    ownFonts.has(n) && h('button', { type: 'button', className: 'quiet', title: 'Remove this font', 'aria-label': `Remove the font ${n}`, onclick: run(async () => { await api('fonts/delete', { family: ownFonts.get(n).family }); await loadFonts(); if (ui.font === n) setFont(Object.keys(FONTS)[0]); redraw() }) }, '×'))
  box.append(...[...ownFonts.keys()].map(row), ...Object.keys(FONTS).filter(n => !ownFonts.has(n)).map(row))
  setTimeout(() => { const c = box.querySelector('[aria-checked=true]'); if (c) box.scrollTop = c.offsetTop - box.offsetTop - 40 }, 0)
  return box
}
const pct = v => Math.round(v * 100) + '%'
// What happens to bold text is a choice for each novel.
const boldPart = () => book && [h('div', { className: 'f' }, h('span', {}, 'Bold text in this novel')), seg([['', 'Automatic'], ['off', 'Remove all'], ['keep', 'Keep all']], book.bold || '', run(async v => { const id = book.id; await api('bold', { b: id, bold: v }); if (book?.id !== id) return; book.bold = v; changed(); await reload() })),
  h('p', { className: 'note' }, 'Automatic takes the bold off only where a whole chapter is bold by mistake. To change single words, hold a word, stretch the selection and tap B or I.')]
const fontPart = () => [
  h('div', { className: 'f' }, h('span', {}, 'Font')), fontList(),
  h('div', { className: 'acts fontacts' }, h('button', { type: 'button', onclick: () => fontFile.click() }, 'Add a font file'), h('button', { type: 'button', className: 'link', onclick: () => { Object.assign(ui, FONTBASE); setFont(Object.keys(FONTS)[0]); redraw() } }, 'Back to normal')),
  range('Text size', 'size', 13, 34, 1, v => v), range('Thickness', 'weight', 300, 800, 50, v => v < 400 ? 'light' : v < 500 ? 'normal' : v < 650 ? 'medium' : 'bold'),
  range('Line spacing', 'lead', 1.2, 2.4, 0.05, v => (+v).toFixed(2)), range('Letter spacing', 'space', -0.02, 0.12, 0.01, v => +v ? pct(v) : 'normal'), range('Space between paragraphs', 'para', 0, 2, 0.05, v => +v ? (+v).toFixed(2) : 'none'), range('First line indent', 'indent', 0, 3, 0.25, v => +v || 'none'),
  range('Space at the sides', 'side', 8, 60, 2, v => v),
  h('div', { className: 'f' }, h('span', {}, 'Alignment')), seg([['start', 'Left'], ['justify', 'Both sides']], ui.align, v => { ui.align = v; relook() }), ...boldPart() || []]
