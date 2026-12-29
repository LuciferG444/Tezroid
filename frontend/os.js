'use strict'
/* What belongs to the phone: names, fonts, and the voices of Android, which
   take the place of the browser's own. Loaded first. */
const PC = 'phone'; const SYS = 'Phone'; const MAC = false
const A = window.Android
const ctrl = e => e.ctrlKey
const isFullKey = () => false
const keyName = t => t

const FONTS = { Literata: 'Literata,"Noto Serif",serif', 'Noto Serif': '"Noto Serif",serif', Roboto: 'Roboto,sans-serif', 'Roboto Condensed': '"Roboto Condensed","sans-serif-condensed",sans-serif', Handwritten: '"casual","Coming Soon",cursive', Typewriter: '"serif-monospace","Cutive Mono",monospace' }
const fontOf = n => FONTS[n] || FONTS.Literata

/* Google's voices have names like en-in-x-ene-local. These letters say who speaks. */
const WHO = { f: 'iob iog sfg tpc tpf ena enc ahp cxx hia hic cfn gba gbc fis aub aud afh auc'.split(' '), m: 'iol iom tpd end ene hid hie gbb gbd rjs auB'.split(' ') }
function phoneVoice (v) {
  const n = v.name.toLowerCase(); const code = (n.match(/-x-([a-z]{3})/) || [])[1]
  const sex = /female|smtf/.test(n) ? 'f' : /male|smtm/.test(n) ? 'm' : WHO.f.includes(code) ? 'f' : WHO.m.includes(code) ? 'm' : ''
  return { name: v.name, lang: v.lang, place: v.place, sex, quality: v.quality, main: v.main, label: (v.place.match(/\(([^()]+)\)/) || [])[1] || v.place, voiceURI: v.name }
}
function phoneVoiceList () {
  let l = []; try { l = JSON.parse(A.voices()).map(phoneVoice) } catch {}
  // "en-us-language" is one of the other voices under a second name.
  l = l.filter(v => !/-language$/i.test(v.name) || !l.some(x => x !== v && x.lang === v.lang && !/-language$/i.test(x.name)))
  l.sort((a, b) => a.lang.localeCompare(b.lang) || b.main - a.main || b.quality - a.quality || a.name.localeCompare(b.name))
  const n = {}; for (const v of l) { const many = l.filter(x => x.place === v.place).length > 1; n[v.place] = (n[v.place] || 0) + 1; if (many) v.label += ' ' + n[v.place] }
  return l
}
const said = new Map(); let sayN = 0; let voiceL = null
const spoken = {
  getVoices: () => voiceL ||= phoneVoiceList(),
  speak (u) { said.clear(); const id = String(++sayN); said.set(id, u); A.speak(id, u.text, u.voice?.name || '', u.rate || 1) },
  cancel () { said.clear(); A.hush() },
  addEventListener (t, f) { window.addEventListener('phonevoices', f, { once: true }) }
}
Object.defineProperty(window, 'speechSynthesis', { value: spoken, configurable: true })
window.SpeechSynthesisUtterance = class { constructor (t) { this.text = t } }
function phoneSaid (id, what) { const u = said.get(id); if (!u) return; said.delete(id); if (what === 'end') u.onend?.(); else u.onerror?.({ error: what }) }
function phoneVoices () { voiceL = null; window.dispatchEvent(new Event('phonevoices')) }

const systemVoices = () => speechSynthesis.getVoices()
const goodVoice = v => v.main ? 2 : v.quality >= 400 ? 1 : 0
const ADDVOICE = "You can add one in your phone's settings for text to speech. Then come back here."
