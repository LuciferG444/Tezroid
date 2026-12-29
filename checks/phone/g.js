// AI translation on the PC, copy and paste, restore, tablet, themes, no voices.
const { start } = require('./lib.js'); const B = '/home/claude/test/books/'; const fs = require('fs')
const part = process.argv[2]
;(async () => {
  const { p, ok, end, swipe, shot, calls, c } = await start(part === 'ai' ? 8947 : 8948, part === 'ai' ? {} : { size: { width: 1280, height: 800 } })
  const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n); const vis = s => p.isVisible(s)
  const open = async f => { await ev(b => phoneOpen([b], 0), B + f); await p.waitForSelector('#novel:not([hidden]) #n-go'); await w(300) }
  if (part === 'ai') {
    await open('novel.epub'); await ev(() => aiSetup()); await w(500); await p.fill('#dlg input[aria-label="Address of the PC"]', '127.0.0.1:11999'); await ev(() => document.activeElement.blur()); await w(2500); await shot('g1'); ok((await ev(() => api('settings'))).models.ollama === 'pretend:7b', 'a model is chosen')
    await ev(() => phoneBack()); await ev(() => api('settings', { provider: 'ollama' })); await p.tap('#n-go'); await p.waitForSelector('#page [data-b]'); await w(300); await ev(() => openPanel('ai')); await w(700); await shot('g2')
    await p.tap('#panel button:has-text("Start")'); await w(700); await shot('g3'); await p.waitForFunction(() => $('#page [data-b="1"]').textContent.startsWith('EN '), null, { timeout: 15000 }).catch(() => {}); ok(await ev(() => $('#page [data-b="1"]').textContent.startsWith('EN ')), 'chapter translated: ' + await ev(() => $('#page [data-b="1"]').textContent.slice(0, 60)))
    await w(300); if (!(await ev(() => document.body.classList.contains('chrome')))) await p.touchscreen.tap(206, 400); await w(400); await shot('g4')
    // take it out again
    await ev(() => dropBox(book.id)); await w(900); await shot('g5'); await p.tap('#dlg button:has-text("Whole novel")'); await w(500); await p.tap('#dlg .acts button.main, #dlg .acts button:has-text("Remove")'); await w(1000); ok(await ev(() => !$('#page [data-b="1"]').textContent.startsWith('EN ')), 'translation removed'); if (await ev(() => $('#dlg').open)) await ev(() => phoneBack())
    // copy and paste
    await ev(() => api('settings', { provider: 'manual' })); await ev(async () => { S = await api('settings') }); await ev(() => openPanel('ai')); await w(500); await shot('g6'); console.log((await ev(() => [...$('#panel').querySelectorAll('button')].map(b => b.textContent))).join(' | '))
    // word fix in every novel
    await ev(() => phoneBack()); await ev(() => fixWord({})); await w(400); await shot('g7'); console.log(await ev(() => $('#dlg').innerText)); await ev(() => phoneBack())
    // the phone's own backup goes back in
    const zip = await ev(async () => (await (await fetch('/phone/backup')).arrayBuffer()).byteLength); ok(zip > 100000, 'backup ' + zip)
    const r = await ev(async () => { const b = await (await fetch('/phone/backup')).blob(); return (await fetch('/phone/restore', { method: 'POST', body: b })).json() }); ok(r.kept === 1 && !r.added, 'restore keeps what is there ' + JSON.stringify(r)); await ev(r => phoneRestored(r), r); await w(400); await shot('g8')
  } else {
    await open('long.epub'); await shot('h1'); await ev(() => phoneBack()); await w(300); await open('talk.epub'); await ev(() => phoneBack()); await w(400); await shot('h2')
    await p.tap('.book >> nth=0'); await p.waitForSelector('#n-go'); await p.tap('#n-go'); await p.waitForSelector('#page [data-b]'); await w(300); await ev(() => openPanel('look')); await w(400); await shot('h3'); await p.tap('#panel button:has-text("Pages")'); await w(400); await ev(() => phoneBack()); await w(300); await shot('h4')
    for (const t of ['sepia', 'gray', 'dark', 'black']) { await ev(t => { ui.theme = t; typeof applyUI === 'function' && applyUI() }, t); await w(200) }
    ok(await ev(() => document.documentElement.scrollWidth <= innerWidth), 'nothing wider than the screen')
    // no voices
    await ev(() => { window.NOVOICE = true; phoneVoices() }); await w(300); await p.touchscreen.tap(640, 400); await w(300); await p.tap('#b-listen'); await w(3200); await shot('h5'); ok(await ev(() => $('#dlg').innerText.includes('no voices yet')), 'tells that there is no voice')
  }
  await end()
})().catch(e => { console.log(e); process.exit(1) })
