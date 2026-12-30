'use strict'
/* Reads the novel aloud, live, with the voices of the phone. Loaded before app.js, whose helpers it uses once the app is running. */

// A voice is "pc:<number>" or "win:<name>". Empty means the app picks one.
const nar = { on: false, paused: false, t: 0, ch: 0, idx: 0, items: [], roles: {}, aud: null, hold: 0, stale: false, round: 1 }
const clips = new Map() // the next pieces and the last few, in memory only
const SAMPLE = { hi: 'दरवाज़े धीरे से खुले, और शहर जागने लगा।', es: 'Las puertas se abrieron despacio y la ciudad empezó a despertar.', fr: "Les portes s'ouvrirent lentement et la ville commença à s'éveiller.", it: 'Le porte si aprirono lentamente e la città cominciò a svegliarsi.', pt: 'Os portões se abriram devagar e a cidade começou a acordar.', en: 'The gates opened slowly, and the city beyond them began to wake.' }
let voiceInfo = null

const winSex = v => v.sex
const winShort = v => v.label
const winVoices = systemVoices
// Windows fills its voice list a moment after the first request.
let winWait = null
function winReady () {
  if (winWait) return winWait
  if (winVoices().length || !window.speechSynthesis) return Promise.resolve()
  return winWait = new Promise(resolve => { speechSynthesis.addEventListener('voiceschanged', resolve, { once: true }); setTimeout(resolve, 2500) }).finally(() => { winWait = null })
}
const LANG = { en: 'English', hi: 'Hindi', es: 'Spanish', fr: 'French', it: 'Italian', pt: 'Portuguese', de: 'German', id: 'Indonesian', vi: 'Vietnamese', bn: 'Bengali', ta: 'Tamil', te: 'Telugu', gu: 'Gujarati', kn: 'Kannada', ml: 'Malayalam', pa: 'Punjabi', ur: 'Urdu', ar: 'Arabic', th: 'Thai', ru: 'Russian', ja: 'Japanese', ko: 'Korean', zh: 'Chinese' }
const SCRIPTS = [['hi', /\p{sc=Devanagari}/gu], ['bn', /\p{sc=Bengali}/gu], ['ta', /\p{sc=Tamil}/gu], ['te', /\p{sc=Telugu}/gu], ['gu', /\p{sc=Gujarati}/gu], ['kn', /\p{sc=Kannada}/gu], ['ml', /\p{sc=Malayalam}/gu], ['pa', /\p{sc=Gurmukhi}/gu], ['ar', /\p{sc=Arabic}/gu], ['th', /\p{sc=Thai}/gu], ['ru', /\p{sc=Cyrillic}/gu], ['ko', /\p{sc=Hangul}/gu], ['zh', /[\p{sc=Han}\p{sc=Hiragana}\p{sc=Katakana}]/gu], ['', /\p{sc=Latin}/gu]]
// Everyday words tell languages in Latin letters apart.
const COMMON = Object.entries({
  en: 'the and of to was his her he she it that with you had for not is in at on they said but from',
  es: 'el la los las de que y en un una no se por con su para como pero más había dijo él ella estaba era',
  fr: 'le la les de des et un une que qui dans ne pas est il elle son sa pour avec mais était dit vous je sur',
  it: 'il lo la gli le di che e un una non si per con suo sua ma era disse più come lui lei aveva della nel',
  pt: 'o a os as de que e em um uma não se por com seu sua para mas mais era disse ele ela estava do da no na',
  de: 'der die das und ist nicht er sie es ein eine war mit den dem zu von auf sich sein ich aber sagte',
  id: 'yang dan di itu dengan ini dia tidak untuk dari ke pada akan ada mereka telah sudah seperti adalah',
  vi: 'và của là không có một người đã trong được với cho này hắn nàng ta những nói đó'
}).map(([k, v]) => [k, new Set(v.split(' '))])
function latinLang (text) {
  const w = text.toLowerCase().match(/\p{L}+/gu) || []
  const l = COMMON.map(([k, s]) => [k, w.filter(x => s.has(x)).length]).sort((a, b) => b[1] - a[1])
  return l[0][1] >= 2 && l[0][1] > l[1][1] ? l[0][0] : ''
}
// langOf finds the language of a text by its letters. Short lines in Latin
// letters say too little, and count as the language found just before them.
function langOf (text, near = 'en') {
  const l = SCRIPTS.map(([k, re]) => [k, (text.match(re) || []).length * (k ? 3 : 1)]).sort((a, b) => b[1] - a[1])[0] // names often stay in Latin letters
  if (!l[1] || !l[0]) return latinLang(text) || near
  if (l[0] === 'zh') return /[\u3040-\u30ff]/.test(text) ? 'ja' : 'zh'
  return l[0] === 'ar' && /[ٹڈڑںےہ]/.test(text) ? 'ur' : l[0]
}
const langName = l => LANG[l] || 'this language'
// Voices are chosen for each language. English ones are the plain settings.
const chosen = (k, lang) => ui.voiceBy[lang]?.[k] || ui[k]
function chooseVoice (k, lang, v) { if (lang === 'en') ui[k] = v; else (ui.voiceBy[lang] ||= {})[k] = v; saveUI() }
const pcReady = () => !!voiceInfo?.status.ready
const pcVoice = v => voiceInfo?.voices.find(x => 'pc:' + x.id === v)
function pcPick (role, lang) {
  const l = pcReady() ? voiceInfo.voices.filter(v => v.lang.slice(0, 2) === lang) : []
  const f = l.filter(v => v.gender === 'f')
  return role === 'n' ? l[0] : role === 'm' ? l.find(v => v.gender === 'm') || l[0] : f[1] || f[0] || l[0]
}
function winPick (role, lang) {
  const l = winVoices().filter(v => v.lang.toLowerCase().startsWith(lang)) // never one that can't read it
  const best = [...l].sort((a, b) => goodVoice(b) - goodVoice(a))
  return (role === 'n' ? best[0] : best.find(v => winSex(v) === role) || best[0])
}
// resolve turns a choice into a voice that can read the language: the chosen
// one, or the best other one. "none:" means that this PC has no such voice.
function resolve (v, role, lang) {
  const p = pcReady() && pcVoice(v); const w = v.startsWith('win:') && winVoices().find(x => x.name === v.slice(4))
  if (p && p.lang.slice(0, 2) === lang || w && w.lang.toLowerCase().startsWith(lang)) return v
  if (role === 'n') role = (p ? p.gender : w ? winSex(w) : '') === 'm' ? 'm' : 'n'
  const a = pcPick(role, lang); if (a) return 'pc:' + a.id
  const b = winPick(role, lang); return b ? 'win:' + b.name : 'none:' + lang
}
function voiceFor (seg, lang) {
  if (ui.cast && seg.s) {
    const own = nar.roles[seg.w]?.voice; const g = seg.g === 'm' || seg.g === 'f' ? seg.g : ''
    if (own) return resolve(own, g || 'n', lang)
    if (g) return resolve(chosen(g === 'm' ? 'voiceM' : 'voiceF', lang), g, lang)
  }
  return resolve(chosen('voice', lang), 'n', lang)
}
function voiceName (v) {
  if (v.startsWith('none:')) return 'no voice for ' + langName(v.slice(5))
  if (v.startsWith('pc:')) return pcVoice(v)?.name || 'Offline voice'
  const x = winVoices().find(w => w.name === v.slice(4)); return x ? winShort(x) : SYS + ' voice'
}
const noVoice = lang => (lang === 'en' ? `No voices were found on this ${PC}. ` : `This ${PC} has no voice that can read ${langName(lang)}. `) + ADDVOICE

/* Long text is cut at sentence ends: Windows voices can stop partway through a
   long paragraph, and pausing goes back to the start of a piece. */
function pieces (text, max) {
  if (text.length <= max) return [text]
  const out = []; let cur = ''
  for (const s of text.match(/[^.!?…。！？]+[.!?…。！？]*["”’)\]]*\s*|[.!?…。！？]+\s*/g) || [text]) {
    if (cur && cur.length + s.length > max) { out.push(cur.trim()); cur = '' }
    cur += s
    while (cur.length > max * 2) { const at = cur.lastIndexOf(' ', max); const n = at > 0 ? at : max; out.push(cur.slice(0, n).trim()); cur = cur.slice(n) }
  }
  if (cur.trim()) out.push(cur.trim())
  return out
}
async function narBuild (c) {
  const id = book.id; const raw = orig
  const [sp, people] = await Promise.all([api(`speech?b=${id}&ch=${c}${raw ? '&orig=1' : ''}`), api('cast?b=' + id), loadVoices()])
  if (book?.id !== id) return null
  nar.roles = Object.fromEntries(people.map(p => [p.name, p]))
  const items = []; let near = 'en'
  sp.forEach((segs, b) => {
    let last = null; const lang = langOf((segs || []).map(s => s.t).join(' '), near); if (COMMON.some(([k]) => k === lang)) near = lang
    for (const s of segs || []) {
      if (!/[\p{L}\p{N}]/u.test(s.t)) continue
      const v = voiceFor(s, lang); const who = ui.cast && s.s ? s.w || '' : ''
      if (last && last.v === v && last.who === who) last.text += ' ' + s.t
      else { last = { b, v, who, lang, text: s.t }; items.push(last) }
    }
  })
  return items.flatMap(x => pieces(x.text, x.v.startsWith('pc:') ? 160 : 220).map(text => ({ ...x, text })))
}
const narAt = b => { const i = nar.items.findIndex(x => x.b >= b); return i < 0 ? nar.items.length : i }

const narStart = run(async (c, block, last) => {
  narHush(); const t = ++nar.t
  nar.on = true; nar.paused = false; nar.stale = false; nar.ch = c; nar.items = []; nar.hold = 0; nar.want = block || 0; narBar('Getting ready…')
  try {
    const items = await narBuild(c)
    if (t !== nar.t || !items) return
    nar.items = items; nar.idx = last && items.length ? narAt(items[items.length - 1].b) : narAt(block); narPlay()
  } catch (e) { if (t === nar.t) { narStop(); throw e } }
})
// narHush silences the current piece without forgetting the place.
function narHush () {
  nar.t++; nar.round = Math.max(Date.now(), nar.round + 1) // pieces still waiting for the engine are dropped
  if (nar.aud) { nar.aud.onended = nar.aud.onerror = null; nar.aud.pause(); URL.revokeObjectURL(nar.aud.src); nar.aud = null }
  window.speechSynthesis?.cancel()
}
function narStop () { if (!nar.on) return; narHush(); nar.on = false; nar.items = []; narMark(); $('#player').hidden = true; A.narrator(false, false, '', ''); phoneLook(); $('#b-listen').setAttribute('aria-pressed', false) }
function narFail (e) { narHush(); nar.paused = true; narBar(); toast(e.message) }

function clip (x) {
  const k = x.v + x.text
  if (!clips.has(k)) {
    const p = sound(x.v, x.text)
    p.catch(() => { if (clips.get(k) === p) clips.delete(k) }); clips.set(k, p)
    if (clips.size > 12) clips.delete(clips.keys().next().value)
  }
  return clips.get(k)
}
async function sound (v, text) {
  const r = await fetch('/api/say', { method: 'POST', headers: { 'Content-Type': 'application/json' }, body: JSON.stringify({ voice: +v.slice(3), lang: pcVoice(v).lang, text, round: nar.round }) })
  if (!r.ok) throw new Error((await r.json()).error)
  return new Blob([await r.arrayBuffer()], { type: 'audio/wav' })
}
async function narPlay () {
  const x = nar.items[nar.idx]; const t = ++nar.t
  if (!x) return narChapterEnd()
  narMark(); narFollow(); narBar()
  if (x.v.startsWith('none:')) return narFail(new Error(noVoice(x.lang)))
  if (!x.v.startsWith('pc:')) {
    const u = nar.u = new SpeechSynthesisUtterance(x.text) // kept, or it can be dropped before it ends
    const v = winVoices().find(w => w.name === x.v.slice(4)); if (!v) return narFail(new Error(noVoice(x.lang)))
    u.voice = v; u.lang = v.lang; u.rate = ui.rate
    u.onend = () => { if (t === nar.t) narNext() }
    u.onerror = e => { if (t === nar.t && e.error !== 'canceled' && e.error !== 'interrupted') narFail(new Error('This voice could not read the text. Try another voice.')) }
    speechSynthesis.speak(u)
    return
  }
  try {
    const waiting = setTimeout(() => { if (t === nar.t) narBar('Preparing the voice…') }, 400)
    let b
    // It may have been waiting when the listener skipped, and was dropped then.
    try { b = await clip(x).catch(e => { if (t !== nar.t || e.message !== 'no longer needed') throw e; return clip(x) }) } finally { clearTimeout(waiting) }
    if (t !== nar.t) return
    const a = nar.aud = new Audio(URL.createObjectURL(b))
    a.playbackRate = ui.rate
    a.onended = () => { if (t === nar.t) { URL.revokeObjectURL(a.src); nar.aud = null; narNext() } }
    a.onerror = () => { if (t === nar.t) narFail(new Error('This audio could not be played.')) }
    narBar(); await a.play()
    // The next pieces are made early, so there is no gap.
    let n = 0; for (let i = nar.idx + 1; i < nar.items.length && n < 3; i++) if (nar.items[i].v.startsWith('pc:')) { n++; clip(nar.items[i]).catch(() => {}) }
  } catch (e) { if (t === nar.t) narFail(e) }
}
const narNext = run(async () => {
  if (nar.stale) { // the text or a voice changed during this piece
    const t = nar.t; const b = nar.items[nar.idx].b; nar.stale = false
    const items = await narBuild(nar.ch); if (t !== nar.t || !items) return
    nar.items = items; nar.idx = narAt(b + 1)
  } else nar.idx++
  narPlay()
})
async function narChapterEnd () {
  if (nar.ch + 1 >= book.chapters) { narStop(); toast('That was the end of the novel.'); return }
  if (!ui.autoNext) { narStop(); toast('End of the chapter.'); return }
  const c = nar.ch + 1; const t = nar.t
  await load(c, { nar: true }); if (t === nar.t && nar.on) narStart(c, 0)
}
const narBegin = run(async () => {
  setChrome(false); const b = place().block; await loadVoices()
  if (winVoices().length) return narStart(ch, b)
  dialog(false, h('h2', {}, 'Your phone has no voices yet'), h('p', {}, 'Tezroid reads aloud with the voices of your phone. Install "Speech Services by Google" from the Play Store, or choose a voice in the settings of your phone.'),
    h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => { $('#dlg').close(); A.voiceSettings() } }, 'Voice settings'), h('button', { onclick: () => $('#dlg').close() }, 'Not now')))
})
function narToggle () {
  if (!nar.on) return narBegin()
  if (nar.paused) {
    nar.paused = false; nar.hold = 0
    if (nar.aud) { nar.aud.play(); narBar(); return }
    return nar.items.length ? narPlay() : narStart(nar.ch, 0)
  }
  nar.paused = true
  if (nar.aud) nar.aud.pause(); else narHush()
  narBar()
}
const narSkip = run(async d => {
  if (!nar.on) return
  if (!nar.items.length) return
  const b = nar.items[nar.idx]?.b ?? 0
  let i = nar.idx
  if (d > 0) { while (i < nar.items.length && nar.items[i].b === b) i++ } else { i = narAt(b); if (i === nar.idx && i > 0) i = narAt(nar.items[i - 1].b) }
  if (d < 0 && nar.idx === 0 && nar.ch > 0) { // back into the chapter before
    const c = nar.ch - 1; narHush(); const t = nar.t
    await load(c, { nar: true, end: true }); if (t === nar.t && nar.on) narStart(c, 0, true)
    return
  }
  narHush(); nar.idx = i; nar.paused = false; nar.hold = 0; narPlay()
})
// Called after a chapter is shown. Moving to another chapter takes the narrator along.
function narLoaded (i, to) {
  if (!nar.on || to.nar) return
  if (i === nar.ch) narMark(); else if (!nar.paused) narStart(i, place().block); else narStop()
}
const narRevoice = run(async () => { // new voices take effect at the current paragraph
  if (!nar.on) return
  // While a chapter is still being prepared, it starts again from the wanted place.
  const b = nar.items.length ? (nar.items[nar.idx] || nar.items[nar.items.length - 1]).b : nar.want; const was = nar.paused
  if (!was) return narStart(nar.ch, b)
  narHush(); const items = await narBuild(nar.ch); if (items) { nar.items = items; nar.idx = narAt(b) }; narBar()
})
function narRate (r) {
  ui.rate = r; saveUI()
  if (nar.aud) nar.aud.playbackRate = r; else if (nar.on && !nar.paused && nar.items.length) { narHush(); narPlay() }
}

function narMark () {
  for (const e of document.querySelectorAll('#page .say')) e.classList.remove('say')
  const x = nar.items[nar.idx]; if (nar.on && x && nar.ch === ch) $(`#page [data-b="${x.b}"]`)?.classList.add('say')
}
function narFollow () {
  if (Date.now() < nar.hold || nar.ch !== ch) return // the reader is looking elsewhere
  const e = $('#page .say'); if (!e) return
  const k = e.dataset.b == null ? part : partAt(+e.dataset.b); if (k !== part) { showPart(k); goTop(); moved() }
  const r = e.getBoundingClientRect(); const v = view.getBoundingClientRect()
  if (paged()) { if (r.left < v.left - 2 || r.left > v.right - 4) { goEl(e); moved() } } else if (r.top < v.top || r.bottom > v.bottom - 20) view.scrollTop += r.top - v.top - v.height * 0.2
}
const RATES = [0.7, 0.8, 0.9, 1, 1.1, 1.2, 1.35, 1.5, 1.75, 2, 2.5, 3]
function narTell () { const t = current(); A.narrator(true, !nar.paused, book.title, t ? t.title : '') }
function narBar (note) {
  const p = $('#player'); const was = p.hidden; p.hidden = false; $('#b-listen').setAttribute('aria-pressed', true); if (was) phoneLook()
  const x = nar.items[nar.idx]; const b = (label, i, onclick, cls = '') => h('button', { className: 'quiet ico ' + cls, 'aria-label': label, onclick }, ic(i))
  p.replaceChildren(b('Back one paragraph', 'back', () => narSkip(-1)), b(nar.paused ? 'Play' : 'Pause', nar.paused ? 'play' : 'pause', narToggle, 'main'), b('Skip one paragraph', 'skip', () => narSkip(1)),
    h('button', { className: 'quiet now', 'aria-label': 'Voices', onclick: () => openPanel('voice') }, note || (x ? (x.who ? x.who + ', ' : '') + voiceName(x.v) : '')),
    h('select', { 'aria-label': 'Speed', onchange: e => narRate(+e.target.value) }, RATES.map(r => h('option', { value: r, selected: r === ui.rate }, r + '×'))),
    b('Stop', 'stop', narStop))
  narTell()
}

/* ---------- choosing voices ---------- */
async function loadVoices (fresh) {
  await winReady()
  if (!voiceInfo || fresh) voiceInfo = await api('voices')
  return voiceInfo
}
// With a language, only voices that can read it are listed.
function voiceSelect (label, val, auto, on, lang) {
  const pc = (pcReady() ? voiceInfo.voices : []).filter(v => !lang || v.lang.slice(0, 2) === lang); const win = winVoices().filter(v => !lang || v.lang.toLowerCase().startsWith(lang))
  const opt = (v, t) => h('option', { value: v, selected: v === val }, t)
  const group = (name, l) => l.length > 0 && h('optgroup', { label: name }, l)
  const e = v => opt('pc:' + v.id, `${v.name}, ${v.about}` + (v.lang === 'en' ? '' : v.gender === 'f' ? ', woman' : ', man'))
  const known = !val || pc.some(v => 'pc:' + v.id === val) || win.some(v => 'win:' + v.name === val)
  return h('select', { 'aria-label': label, onchange: x => on(x.target.value) }, opt('', auto), !known && !lang && opt(val, 'A voice that is not available now'),
    group('Women', pc.filter(v => v.lang === 'en' && v.gender === 'f').map(e)), group('Men', pc.filter(v => v.lang === 'en' && v.gender === 'm').map(e)), group(lang ? langName(lang) : 'Other languages', pc.filter(v => v.lang !== 'en').map(e)),
    group('Voices of the phone', win.map(v => opt('win:' + v.name, winShort(v) + ({ f: ', woman', m: ', man' }[winSex(v)] || '')))))
}
const hear = run(async (role, val, lang) => {
  const own = pcVoice(val)?.lang.slice(0, 2) || winVoices().find(x => 'win:' + x.name === val)?.lang.slice(0, 2).toLowerCase()
  const l = lang || own || 'en'; const v = resolve(val, role, l); const text = SAMPLE[l] || SAMPLE.en
  if (nar.on && !nar.paused) narToggle()
  nar.try?.pause(); window.speechSynthesis?.cancel()
  if (v.startsWith('none:')) throw new Error(noVoice(l))
  if (v.startsWith('pc:')) { const a = nar.try = new Audio(URL.createObjectURL(await sound(v, text))); a.playbackRate = ui.rate; a.onended = () => URL.revokeObjectURL(a.src); await a.play(); return }
  const w = winVoices().find(x => x.name === v.slice(4))
  const u = nar.u = new SpeechSynthesisUtterance(text); u.voice = w; u.lang = w.lang; u.rate = ui.rate
  speechSynthesis.speak(u)
})
let voiceLang = '' // the language whose voices are shown; empty follows the page
const pageLang = () => book ? langOf([...blocks()].slice(0, 60).map(e => e.textContent).join(' ')) : 'en'
async function pVoice () {
  await loadVoices(true); const people = book ? await api('cast?b=' + book.id) : []
  const lang = voiceLang || pageLang(); const have = new Set(['en', lang, ...voiceInfo.voices.map(v => v.lang.slice(0, 2)), ...winVoices().map(v => v.lang.slice(0, 2).toLowerCase())])
  const pick = (label, k, role, auto) => h('div', { className: 'f' }, h('span', {}, label), h('div', { className: 'pair' }, voiceSelect(label, chosen(k, lang), auto, x => { chooseVoice(k, lang, x); narRevoice() }, lang), h('button', { onclick: () => hear(role, chosen(k, lang), lang) }, 'Hear')))
  const autoName = role => { const v = resolve('', role, lang); return 'Automatic (' + voiceName(v) + ')' }
  return ['Voices', field('Voices for text in', h('select', { onchange: e => { voiceLang = e.target.value; redraw() } }, Object.keys(LANG).filter(l => have.has(l)).map(l => h('option', { value: l, selected: l === lang }, LANG[l])))),
    resolve('', 'n', lang).startsWith('none:') && h('p', { className: 'err' }, noVoice(lang)), pick('Narrator', 'voice', 'n', autoName('n')),
    check('Use different voices for characters', ui.cast, x => { ui.cast = x; saveUI(); redraw(); narRevoice() }),
    ui.cast && pick('Men without their own voice', 'voiceM', 'm', autoName('m')), ui.cast && pick('Women without their own voice', 'voiceF', 'f', autoName('f')),
    check('Continue to the next chapter', ui.autoNext, x => { ui.autoNext = x; saveUI() }),
    ui.cast && book && h('h3', {}, 'Characters'), ui.cast && book && castList(people),
    h('div', { className: 'acts', style: 'margin-top:18px' }, h('button', { onclick: () => A.voiceSettings() }, 'Voice settings of the phone')), h('p', { className: 'note' }, 'More and better voices can be downloaded there for free.')]
}
function castList (people) {
  if (!people.length) return h('p', { className: 'note' }, 'No speaking characters were found. The app looks for them in English text with quotation marks. Without them, the narrator reads everything.')
  const list = h('div')
  const save = (p, o) => run(async () => { Object.assign(p, o); await api('cast', { b: book.id, name: p.name, voice: p.voice, gender: p.gender }); narRevoice() })()
  const row = p => h('div', { className: 'item who' }, h('div', { className: 'top' }, h('span', { className: 't' }, p.name), h('small', {}, plural(p.lines, 'line'))),
    h('div', { className: 'pair' }, h('select', { 'aria-label': p.name + ' is', onchange: e => save(p, { gender: e.target.value }) }, [['', { m: 'Man (guess)', f: 'Woman (guess)' }[p.guess] || 'Not known'], ['m', 'Man'], ['f', 'Woman']].map(([k, t]) => h('option', { value: k, selected: k === p.gender }, t))),
      voiceSelect('Voice for ' + p.name, p.voice, 'Default voice', x => save(p, { voice: x })), h('button', { onclick: () => { const g = p.gender || p.guess; hear(g || 'n', p.voice || (g === 'm' ? ui.voiceM : g === 'f' ? ui.voiceF : ui.voice)) } }, 'Hear')))
  let all = false
  const draw = q => { const l = people.filter(p => !q || p.name.toLowerCase().includes(q)); const n = all || q ? 300 : 8; list.replaceChildren(...l.slice(0, n).map(row), ...(l.length > n && !q && !all ? [h('button', { className: 'link', onclick: () => { all = true; draw('') } }, `Show all ${l.length}`)] : [])) }
  draw('')
  return h('div', {}, h('p', { className: 'note' }, 'The app guesses who is speaking. If a line is wrong, hold it in the novel and choose Speaker.'), people.length > 8 && h('div', { className: 'f' }, h('input', { type: 'search', placeholder: 'Find a character', oninput: e => draw(e.target.value.trim().toLowerCase()) })), list)
}
const speakerOf = run(async (bs) => {
  const [people, sp] = await Promise.all([api('cast?b=' + book.id), api(`speech?b=${book.id}&ch=${ch}`)])
  const lines = bs.filter(b => sp[b]?.some(s => s.s)); if (!lines.length) return toast('There is no speech in quotation marks here.')
  const now = sp[lines[0]].find(s => s.s); const other = h('input', { type: 'text', placeholder: 'Another name', maxLength: 60 })
  const set = who => run(async () => { for (const b of lines) await api('cast/line', { b: book.id, ch, block: b, who }); if (who && who[0] !== '@' && !people.some(p => p.name === who)) await api('cast', { b: book.id, name: who, voice: '', gender: '' }); nar.stale = nar.on; $('#dlg').close(); toast('Speaker saved.') })()
  const b = (who, t) => h('button', { type: 'button', onclick: () => set(who) }, t)
  dialog(false, h('h2', {}, 'Who says this?'), h('p', { className: 'prev' }, now.t.slice(0, 160)), h('p', { className: 'note' }, 'Now: ' + (now.w || { m: 'a man', f: 'a woman' }[now.g] || 'not known, read by the narrator')),
    h('div', { className: 'seg pick' }, people.slice(0, 40).map(p => b(p.name, p.name))), h('div', { className: 'seg pick' }, b('@m', 'Another man'), b('@f', 'Another woman'), b('@n', 'Narrator'), b('', 'Let the app guess')),
    h('form', { className: 'f', onsubmit: e => { e.preventDefault(); if (other.value.trim()) set(other.value.trim()) } }, h('div', { className: 'pair' }, other, h('button', {}, 'Save'))), h('div', { className: 'acts' }, h('button', { onclick: () => $('#dlg').close() }, 'Cancel')))
})
const libVoice = run(async () => { libAgain = libVoice; const [t, ...k] = await pVoice(); dialog(false, h('h2', {}, t), ...k, h('div', { className: 'acts', style: 'margin-top:14px' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done'))) })
