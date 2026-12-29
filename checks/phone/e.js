// The engine from the finished APK (arm64), with a PDF and the tidy-up dialogs.
const { start } = require('./lib.js'); const B = '/home/claude/test/books/'
;(async () => {
  const { p, ok, end, swipe, shot, calls } = await start(8945, { bin: process.env.SO })
  const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n); const vis = s => p.isVisible(s)
  p.setDefaultTimeout(25000)
  ok((await ev(async () => (await fetch('phone.css')).text())).includes('last touches'), 'newest screens in the engine')
  await ev(b => phoneOpen([b + 'Lamp Keeper.pdf'], 0), B); await p.waitForSelector('#novel:not([hidden]) #n-go'); await w(400); await shot('e1')
  const n = await ev(async () => (await api('library'))[0]); ok(n.chapters === 4, 'PDF chapters: ' + n.chapters + ' ' + n.title)
  await p.tap('#n-go'); await p.waitForSelector('#page [data-b]'); await w(500); await shot('e2'); const txt = await ev(() => $('#page').textContent)
  const want = JSON.parse(require('fs').readFileSync('/tmp/pdf.json')).filter(x => x[0] === 1).map(x => x[1]); const flat = t => t.replace(/\s+/g, ''); const lost = want.filter(t => !flat(txt).includes(flat(t))); ok(!lost.length, 'PDF words are whole: ' + lost.slice(0, 4).join(' / '))
  await ev(() => phoneBack()); await w(500)
  await ev(b => phoneOpen([b + 'novel.epub'], 0), B); await p.waitForFunction(() => !$('#novel').hidden && nv?.book.title !== 'Lamp Keeper'); await w(500); await shot('e3')
  const id = await ev(() => nv.book.id)
  for (const [f, k] of [['refineBox(ID)', 'e4'], ['bookCover(ID)', 'e5'], ['cutBox({}, ID)', 'e6'], ['dropBox(ID)', 'e7'], ['shelfDetails(ID)', 'e8']]) { await ev(f.replace('ID', `'${id}'`)); await w(1500); ok(await ev(() => $('#dlg').open), f); ok(await ev(() => $('#dlg').scrollWidth <= $('#dlg').clientWidth + 1), 'fits: ' + f); await shot(k); await ev(() => phoneBack()); await w(150) }
  await p.tap('#n-go'); await p.waitForSelector('#page [data-b]'); await w(400)
  for (const [k, s] of [['ai', 'e9'], ['notes', 'e10'], ['look', 'e11'], ['art', 'e12'], ['search', 'e13']]) { const er = await ev(async k => { try { await openPanel(k) } catch (e) { return e.message } }, k); await w(500); ok(!er && await vis('#panel'), 'panel ' + k + ' ' + er); ok(await ev(() => $('#panel').scrollWidth <= $('#panel').clientWidth + 1), 'fits: ' + k); await shot(s); await ev(() => phoneBack()); await w(100) }
  await end()
})().catch(e => { console.log(e); process.exit(1) })
