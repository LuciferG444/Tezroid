// Novels from a link, new chapters, backup, restore, sharing in.
const { start } = require('./lib.js'); const B = '/home/claude/test/books/'
;(async () => {
  const { p, ok, end, shot, calls } = await start(8944, { site: '127.0.0.1:8798' })
  const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n)
  await ev(() => phoneLink('http://127.0.0.1:8798/fiction/77/harbour-lights')); await p.waitForSelector('#dlg .k-found'); await w(300); await shot('d1'); await p.tap('#dlg button:has-text("Get ")'); await w(1500); await shot('d2'); await w(6000); ok(await ev(async () => (await api('library'))[0]?.chapters) > 20, 'chapters came in'); await ev(() => webMode()); await w(200); await p.tap('#dlg button:has-text("Add them")'); await ev(() => phoneBack()); const n0 = await ev(async () => (await api('library'))[0].chapters); await fetch('http://127.0.0.1:8799/more'); await ev(() => webAll()); await w(4000); ok(await ev(async () => (await api('library'))[0].chapters) === n0 + 12, 'new chapters are added'); await shot('d3'); const st = await (await fetch('http://127.0.0.1:8944/phone/state')).json(); ok(st.news[0]?.n > 0, 'news for the notification: ' + JSON.stringify(st)); const z = Buffer.from(await (await fetch('http://127.0.0.1:8944/phone/backup')).arrayBuffer()); require('fs').writeFileSync('/tmp/bk.zip', z); ok(z.length > 1000, 'backup of ' + z.length)
  await p.tap('.book'); await w(600); await shot('d4'); await end()
})().catch(e => { console.log(e); process.exit(1) })
