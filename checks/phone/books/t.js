const { chromium } = require('/tmp/ui/node_modules/playwright')
;(async () => {
  const b = await chromium.launch(); const p = await b.newPage({ viewport: { width: 1240, height: 820 } })
  const errs = []; p.on('pageerror', e => errs.push(e.message)); p.on('console', m => m.type() === 'error' && errs.push(m.text()))
  const ok = (n, c, x = '') => console.log((c ? 'ok   ' : 'FAIL ') + n, x)
  const shot = n => p.screenshot({ path: `/tmp/ui/${n}.png` })
  await p.goto('http://127.0.0.1:8765/'); await p.waitForSelector('.empty'); await shot('1empty')
  await p.evaluate(() => { window.t0 = performance.now(); document.querySelector('.empty button').click() })
  await p.waitForSelector('#page [data-b]'); ok('open to first page ms', true, await p.evaluate(() => Math.round(performance.now() - window.t0)))
  await p.waitForTimeout(200); await shot('2read')
  const t = await p.evaluate(async () => { const r = []; for (let i = 0; i < 20; i++) { const a = performance.now(); await load(ch + 1); document.body.offsetHeight; r.push(performance.now() - a); await new Promise(z => setTimeout(z, 90)) } return Math.max(...r) })
  ok('slowest of 20 chapter turns ms', t < 50, t.toFixed(1))
  // place restore
  await p.evaluate(() => { goBlock(30) }); await p.waitForTimeout(900)
  await p.click('#b-lib'); await p.waitForSelector('.book'); await p.waitForTimeout(100); await shot('3lib'); await p.click('.book'); await p.waitForSelector('#page [data-b]'); await p.waitForTimeout(200)
  ok('place restored', await p.evaluate(() => ch === 20 && Math.abs(place().block - 30) <= 1), await p.evaluate(() => ch + ':' + place().block))
  // word fix by selecting
  const selW = async (w, n) => { const r = await p.evaluate(([w, n]) => { const e = document.querySelector(`[data-b="${n}"]`); const x = e.firstChild; const i = x.data.indexOf(w); const g = document.createRange(); g.setStart(x, i); g.setEnd(x, i + w.length); const s = getSelection(); s.removeAllRanges(); s.addRange(g); document.dispatchEvent(new MouseEvent('mouseup', { bubbles: true })) }, [w, n]).catch(e => console.log(e.message)); await p.waitForTimeout(50) }
  await p.evaluate(() => { document.dispatchEvent = document.body.dispatchEvent.bind(document.body) })
  await selW('Xiao Yen', 32); ok('selection tools', await p.isVisible('#seltools')); await shot('4sel')
  await p.click('#seltools >> text=Fix word'); await p.fill('dialog input[placeholder^=Leave]', 'Xiao Yan'); await p.waitForSelector('.prev'); await shot('5fix')
  ok('preview', /72,000 places in 1,200 chapters/.test(await p.textContent('dialog')), (await p.textContent('dialog .note')))
  await p.click('dialog >> text=Save'); await p.waitForFunction(() => !document.querySelector('#page').textContent.includes('Yen')); ok('fix applied', true)
  await p.click('#b-names'); await p.waitForSelector('#panel h3'); await p.waitForFunction(() => document.querySelectorAll('#panel .item').length > 1); await p.waitForTimeout(400); await shot('6names'); await p.click('#b-names')
  // edit
  await selW('chapter', 33); await p.click('#seltools >> text=Edit'); await p.keyboard.press('Control+A'); await p.keyboard.type('Typed <by> hand'); await shot('7edit'); await p.keyboard.press('Control+Enter')
  await p.waitForSelector('[data-s=manual]'); ok('manual edit', (await p.textContent('[data-s=manual]')) === 'Typed <by> hand')
  // AI
  await p.click('#b-ai'); await p.waitForSelector('#panel select'); await p.selectOption('#panel select', 'claude'); await p.waitForTimeout(200); await shot('8ai')
  await p.click('#panel >> text=Start'); await p.waitForSelector('[data-s=ai]', { timeout: 9000 }); await p.waitForSelector('#job b:text-is("Finished")'); await p.waitForTimeout(300); await shot('9done')
  ok('AI chapter', (await p.textContent('[data-b="0"]')).startsWith('Translated: ')); ok('manual edit survives', await p.isVisible('[data-s=manual]'))
  await p.waitForTimeout(300); ok('title translated', /Translated/.test(await p.textContent('#where')))
  // limit pause
  require('fs').writeFileSync('/tmp/ui/limit', ''); await p.click('#panel button:text-is("Chapters")'); await p.click('#panel >> text=Start'); await p.waitForSelector('#job b:text-is("Paused")'); await shot('10paused')
  ok('limit pauses', /usage limit/.test(await p.textContent('#job'))); require('fs').unlinkSync('/tmp/ui/limit'); await p.click('#job button:text-is("Resume")'); await p.waitForSelector('#job b:text-is("Finished")', { timeout: 20000 }); ok('resume', true)
  // manual mode
  await p.selectOption('#panel select', 'manual'); await p.waitForSelector('#panel >> text=Copy text for the AI'); await shot('11manual')
  await p.click('#panel select'); await p.evaluate(() => aiSetup()); await p.waitForSelector('dialog.wide'); await p.waitForTimeout(500); await shot('12setup'); await p.click('dialog >> text=Done')
  // search
  await p.keyboard.press('Control+f'); await p.fill('#panel input', 'Typed'); await p.waitForSelector('.hitrow'); await p.click('.hitrow'); await p.waitForTimeout(200); await shot('13search'); ok('search hit', await p.isVisible('.hit'))
  // pages mode
  await p.click('#b-look'); await p.click('#panel >> text=Pages'); await p.waitForTimeout(200); await p.click('#panel >> text=Dark'); await p.click('#b-look'); await p.waitForTimeout(200); await shot('14pages')
  const r = await p.evaluate(async () => { await load(5); let n = 0; const seen = new Set(); while (ch === 5 && n++ < 100) { const v = view.getBoundingClientRect(); for (const e of blocks()) { const q = e.getBoundingClientRect(); if (q.right > v.left && q.left < v.right) seen.add(e.dataset.b) } turn(1); await new Promise(z => setTimeout(z, 20)) } const at = ch; turn(-1); await new Promise(z => setTimeout(z, 200)); return [n, seen.size, at, ch, view.scrollLeft > 0] })
  ok('pages cover chapter, turn into next and back to the end', r[1] === 61 && r[2] === 6 && r[3] === 5 && r[4], JSON.stringify(r))
  await p.keyboard.press('c'); await p.waitForTimeout(200); await shot('15toc')
  await p.keyboard.press('o'); await p.waitForTimeout(300); ok('original view', !(await p.textContent('#page')).includes('Xiao Yan smiled') || (await p.textContent('#page')).includes('Yen')); await p.keyboard.press('o')
  await p.click('#menu button'); await p.click('#drop button:has-text("Export")'); await p.waitForFunction(() => /Saved to/.test(document.querySelector('#toast').textContent), null, { timeout: 20000 }); ok('export', true)
  // published samples
  for (const f of ['moby-dick', 'wasteland', 'accessible_epub_3']) { await p.evaluate(f => openPath('/tmp/ui/' + f + '.epub'), f); await p.waitForTimeout(500); const v = await p.evaluate(async () => { const a = performance.now(); let bad = 0; const n = book.chapters; for (let i = 0; i < n; i++) { await load(i); if (document.querySelector('#page .err')) bad++ } return [n, bad, toc.length, Math.round(performance.now() - a)] }); ok(f, v[1] === 0, JSON.stringify(v)); await p.evaluate(() => { load(Math.min(3, book.chapters - 1)) }); await p.waitForTimeout(500); await shot('s-' + f) }
  ok('no page errors', !errs.length, errs.slice(0, 5).join(' | ')); await b.close()
})().catch(e => { console.log('CRASH', e.message.slice(0, 600)); process.exit(1) })
