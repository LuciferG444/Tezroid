// Plays Android's part in a normal browser. Calls are kept in window.calls.
(() => {
  const calls = window.calls = []; const V = [['en-us-x-iob-local', 'en-US', 'English (United States)', 400, true], ['en-us-x-iol-local', 'en-US', 'English (United States)', 400, false], ['en-US-language', 'en-US', 'English (United States)', 400, false], ['en-in-x-ena-local', 'en-IN', 'English (India)', 400, false], ['en-in-x-end-local', 'en-IN', 'English (India)', 400, false], ['hi-in-x-hia-local', 'hi-IN', 'Hindi (India)', 400, false], ['hi-in-x-hie-local', 'hi-IN', 'Hindi (India)', 400, false]].map(([name, lang, place, quality, main]) => ({ name, lang, place, quality, main }))
  const M = { paste: () => JSON.stringify(window.CLIP || {}), pickNewer: () => {}, canScan: () => window.CANSCAN !== false, insets: () => JSON.stringify(window.INSETS || { top: 32, bottom: 20, left: 0, right: 0, cut: 32, low: 0, keys: false }), version: () => '1.0.0', voices: () => JSON.stringify(window.NOVOICE ? [] : V) }
  window.Android = new Proxy({}, { get: (_, k) => typeof k !== 'string' ? undefined : (...a) => {
    calls.push([k, ...a])
    if (k === 'speak') { const t = setTimeout(() => phoneSaid(a[0], 'end'), window.SPEAK || 60000); window.speakT = t }
    if (k === 'hush') clearTimeout(window.speakT)
    return M[k]?.()
  } })
})()
