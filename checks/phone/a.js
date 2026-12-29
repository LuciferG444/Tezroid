const { start } = require('./lib.js'); const B = '/home/claude/test/books/'
;(async () => {
  const { p, ok, end, swipe, shot, calls } = await start(8941)
  await shot('01-empty')
  await p.evaluate(b => phoneOpen([b + 'novel.epub'], 0), B); await p.waitForSelector('#novel:not([hidden]) #n-go'); await p.waitForTimeout(400); await shot('02-novel')
  await p.tap('#n-go'); await p.waitForSelector('#reader:not([hidden]) #page p'); await p.waitForTimeout(400); await shot('03-read')
  await p.touchscreen.tap(206, 400); await p.waitForTimeout(350); await shot('04-bars')
  await p.tap('#b-look'); await p.waitForTimeout(350); await shot('05-look')
  await p.evaluate(() => phoneBack()); await p.tap('#stage', { position: { x: 206, y: 300 } }); await p.waitForTimeout(300); await p.tap('#b-toc'); await p.waitForTimeout(300); await shot('06-toc')
  await p.evaluate(() => phoneBack()); await p.evaluate(() => { phoneBack(); }); await p.waitForTimeout(400); await p.evaluate(() => phoneBack()); await p.waitForTimeout(400)
  await p.evaluate(b => phoneOpen([b + 'many.zip', b + 'talk.epub'], 0), B); await p.waitForTimeout(4000); await shot('07-library')
  await p.tap('#tabs button:last-child'); await p.waitForTimeout(300); await shot('08-settings')
  await end()
})().catch(e => { console.log(e); process.exit(1) })
