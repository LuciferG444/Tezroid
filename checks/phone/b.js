// Reading: pages, swipes, taps, bars, words, notes, search, places.
const { start } = require('./lib.js'); const B = '/home/claude/test/books/'
;(async () => {
  const { p, ok, end, swipe, shot, calls } = await start(8942, { dpr: 2.625, size: { width: 411, height: 891 } })
  const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n)
  await ev(b => phoneOpen([b + 'talk.epub'], 0), B); await p.waitForSelector('#novel:not([hidden])'); await ev(() => run(library)()); await w(200)
  await ev(b => phoneOpen([b + 'long.epub'], 0), B); await p.waitForSelector('#novel:not([hidden]) #n-go'); await p.tap('#n-go'); await p.waitForSelector('#page p'); await w(300)
  ok((await calls('look')).pop()[2] === true, 'bars of the phone hide while reading'); ok((await calls('reader')).pop()[1] === true, 'own menu for words')
  // scroll mode
  await swipe(200, 700, 200, 300); await w(1500); ok(await ev(() => view.scrollTop) > 200, 'scrolls with a finger')
  await p.touchscreen.tap(206, 400); await w(300); ok(await ev(() => document.body.classList.contains('chrome')), 'a tap shows the bars'); ok((await calls('look')).pop()[2] === false, 'phone bars come back')
  const top0 = await ev(() => view.scrollTop); await p.touchscreen.tap(206, 400); await w(300); ok(!(await ev(() => document.body.classList.contains('chrome'))), 'a second tap hides them'); ok(Math.abs(top0 - await ev(() => view.scrollTop)) < 1, 'the text did not move')
  // pages
  await p.touchscreen.tap(206, 400); await w(250); await p.tap('#b-look'); await w(250); await p.tap('#panel .seg button:has-text("Pages")'); await w(400); await shot('b1'); await ev(() => phoneBack()); await w(100)
  ok(await ev(() => $('#panel').hidden), 'back closes the sheet')
  await ev(() => load(0)); await w(300)
  const page = () => ev(() => view.scrollLeft / step()); const n = await ev(() => Math.round(view.scrollWidth / step())); ok(n > 3, 'the chapter has pages: ' + n)
  await swipe(350, 500, 90, 490); await w(400); ok(await page() === 1, 'swipe turns the page: ' + await page())
  await swipe(60, 500, 330, 510); await w(400); ok(await page() === 0, 'swipe goes back')
  await swipe(300, 500, 270, 500, 6, 60); await w(400); ok(await page() === 0, 'a small slow pull springs back')
  await p.touchscreen.tap(390, 500); await w(350); ok(await page() === 1, 'tap on the right'); await p.touchscreen.tap(20, 500); await w(350); ok(await page() === 0, 'tap on the left')
  for (let i = 0; i < 3; i++) await p.touchscreen.tap(390, 500); await w(450); ok(await page() === 3, 'three quick taps are three pages: ' + await page())
  await ev(() => goEnd()); const last = await page(); ok(Number.isInteger(last) && last === n - 1, 'no drift at the last page ' + last)
  const c0 = await ev(() => ch); await swipe(350, 500, 60, 500); await w(500); ok(await ev(() => ch) === c0 + 1 && await page() === 0, 'swipe into the next chapter')
  await swipe(60, 500, 350, 500); await w(500); ok(await ev(() => ch) === c0 && await page() === n - 1, 'and back to its last page')
  await ev(() => phoneTurn(-1)); await w(300); ok(await page() === n - 2, 'volume button turns')
  // the keyboard must not lay the page out again
  const wide = await ev(() => [view.clientHeight, view.scrollWidth]); await ev(() => phoneInsets({ top: 32, bottom: 0, left: 0, right: 0, cut: 32, low: 0, keys: true })); await p.setViewportSize({ width: 411, height: 560 }); await w(200)
  ok(String(wide) === String(await ev(() => [view.clientHeight, view.scrollWidth])), 'the page keeps its size with the keyboard: ' + wide + ' ' + await ev(() => [view.clientHeight, view.scrollWidth, innerHeight, document.body.clientHeight, getComputedStyle(document.documentElement).getPropertyValue('--full')])); await p.setViewportSize({ width: 411, height: 891 }); await ev(() => phoneInsets({ top: 32, bottom: 20, left: 0, right: 0, cut: 32, low: 0, keys: false })); await w(200)
  // turning the phone
  const blk = await ev(() => place().block); await p.setViewportSize({ width: 891, height: 411 }); await w(500); await shot('b2'); ok(Number.isInteger(await page()) && await ev(b => { const r = [...$(`#page [data-b="${b}"]`).getClientRects()]; return r.some(q => q.left >= 0 && q.left < innerWidth) }, blk), 'the same words are on screen after turning the phone'); await p.setViewportSize({ width: 411, height: 891 }); await w(500); ok(await ev(() => place().block) === blk, 'and turning it back ' + [blk, await ev(() => place().block)])
  // words
  const W1 = await ev(() => { const m = /\p{L}{4,}/u.exec($('#page [data-b="1"]').textContent); return [m.index, m.index + m[0].length] }); const pick = (b, a, z) => ev(([b, a, z]) => { const e = $(`#page [data-b="${b}"]`); const m = textMap(e); const s = getSelection(); s.removeAllRanges(); s.addRange(rangeOf(m[1], a, z)) }, [b, a, z])
  await ev(() => load(0)); await w(300); await pick(1, ...W1); await w(450); ok(await p.isVisible('#seltools'), 'choices for words'); await shot('b3')
  const words = await ev(() => getSelection().toString()); await p.tap('#seltools button:has-text("Copy")'); ok((await calls('copy'))[0]?.[1] === words, 'copy'); ok(await ev(() => getSelection().isCollapsed && $('#seltools').hidden), 'and the choices go')
  await pick(1, ...W1); await w(450); await p.tap('#seltools button:has-text("Note")'); await p.fill('#dlg textarea', 'My note'); await p.tap('#dlg button.main'); await w(300); ok(await p.isVisible('mark.nt'), 'a note'); await p.tap('mark.nt'); await w(250); ok(await p.isVisible('#seltools .pop'), 'tap shows the note'); await shot('b4'); await ev(() => phoneBack())
  await pick(2, 0, 6); await w(450); await p.tap('#seltools button:has-text("Edit")'); await w(200); await shot('b5'); await ev(() => { $('#edit').textContent = 'Changed by hand.' }); await p.tap('#dlg button.main'); await w(500); ok(await ev(() => $('#page [data-b="2"]').textContent) === 'Changed by hand.', 'edit a paragraph'); ok(await ev(() => edited.has(0)), 'marked as edited')
  await p.touchscreen.tap(206, 400); await w(300); await shot('b6'); ok(await p.isVisible('#b-orig .switch'), 'original switch'); await p.tap('#b-orig button:first-child'); await w(400); ok(await ev(() => $('#page [data-b="2"]').textContent) !== 'Changed by hand.', 'original text'); await ev(() => toggleOrig()); await w(300)
  await pick(1, ...W1); await w(450); await p.tap('#seltools button:has-text("Fix word")'); await w(400); await p.fill('#dlg input[placeholder^=Leave]', 'ZZTOP'); await w(500); await shot('b7'); await p.tap('#dlg button.main'); await w(600); ok((await ev(() => $('#page [data-b="1"]').textContent)).includes('ZZTOP'), 'word fix')
  // search, bookmark
  await p.evaluate(() => { setChrome(true) }); await w(200); await p.tap('#b-mark'); await w(300); ok(await ev(() => marks.length) === 2, 'bookmark'); await p.tap('#b-more'); await w(250); await shot('b8'); await p.tap('#drop button:has-text("Search")'); await w(200); await p.fill('#panel input', 'ZZTOP'); await w(600); await shot('b9'); await p.tap('#panel .hitrow'); await w(400); ok(await ev(() => $('#panel').hidden), 'a result closes the search')
  for (const [k, n] of [['notes', 'b10'], ['names', 'b11'], ['ai', 'b12'], ['art', 'b13'], ['voice', 'b14']]) { await ev(k => openPanel(k), k); await w(500); await shot(n); await ev(() => phoneBack()) }
  // leaving and coming back
  await ev(() => load(3, { block: 4 })); await w(900); await ev(() => phoneBack()); await w(500); ok(await p.isVisible('#novel'), 'back to the novel'); await shot('b15'); await p.tap('#n-go'); await w(500); ok(await ev(() => ch) === 3, 'same place again')
  await ev(() => phoneBack()); await w(400); await ev(() => phoneBack()); await w(400); ok(await p.isVisible('#library'), 'back to the library'); ok(await ev(() => phoneBack()) === false, 'back leaves the app there'); await shot('b16')
  await end()
})().catch(e => { console.log(e); process.exit(1) })
