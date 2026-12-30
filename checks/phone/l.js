// Refine: a novel in one piece. Each chapter that is found starts on a page of its own.
const { start } = require('./lib.js'); const U = '/tmp/u/'
;(async () => {
  const { p, ok, end, shot, swipe } = await start(8962, { bin: process.env.SO }); const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n)
  await ev(f => phoneOpen([f], 0), U + 'lump.epub'); await p.waitForSelector('#novel:not([hidden]) #n-go'); await w(300); await p.tap('#n-body button:has-text("Refine")'); await w(900); await shot('l1')
  await p.tap('#dlg button.main:has-text("Save")'); await w(900); ok((await ev(() => nv.toc.length)) === 12, '12 chapters found: ' + await ev(() => nv.toc.length)); await shot('l2')
  await p.tap('#n-go'); await p.waitForSelector('#page p'); await w(500)
  const seen = () => ev(() => { const l = [...blocks()]; return [l[0].textContent.slice(0, 12), l.at(-1).textContent.slice(0, 18), l.length].join('|') })
  for (const mode of ['pages', 'scroll']) {
    await ev(m => { ui.mode = m; look(); load(0) }, mode); await w(500)
    ok((await seen()).startsWith('Chapter 1:') && (await seen()).includes('of part 1'), mode + ' first: ' + await seen())
    if (mode === 'pages') {
      let n = 0; while ((await ev(() => part)) === 0 && n++ < 12) { await swipe(330, 500, 60, 500); await w(350) } ok(n > 1 && n < 12, 'swipes to chapter 2 after ' + n); ok((await seen()).startsWith('Chapter 2:') && (await ev(() => view.scrollLeft)) === 0, 'chapter 2 starts the page: ' + await seen()); await shot('l3')
      await swipe(60, 500, 330, 500); await w(350); ok((await ev(() => part)) === 0 && (await ev(() => view.scrollLeft)) > 0, 'back to the last page of chapter 1'); await shot('l4')
      await p.setViewportSize({ width: 892, height: 412 }); await w(500); ok((await ev(() => part)) === 0, 'turned sideways it stays in chapter 1'); await p.setViewportSize({ width: 412, height: 892 }); await w(500)
      ok(await ev(() => { const a = $('#page').querySelectorAll('[data-b]:not(.apart)'); const r = a[a.length - 1].getBoundingClientRect(); return view.scrollWidth <= view.scrollLeft + r.right + step() }), 'no empty pages at the end')
    } else { await ev(() => { setChrome(false); view.scrollTop = 1e6 }); await w(400); await shot('l5'); await p.tap('.endnav button'); await w(300); ok((await seen()).startsWith('Chapter 2:') && (await ev(() => view.scrollTop)) === 0, 'the button goes to chapter 2') }
    await ev(() => { setChrome(true) }); await w(200); await p.tap('#next'); await w(300); ok(/^Chapter [23]:/.test(await seen()), 'next chapter: ' + await seen())
    await p.tap('#b-toc'); await w(300); await p.tap('#toc .row >> nth=6'); await w(400); ok((await seen()).startsWith('Chapter 7:'), 'from the list: ' + await seen()); ok((await ev(() => $('#pct').textContent)).startsWith('7 / 12'), 'counter: ' + await ev(() => $('#pct').textContent)); await ev(() => setChrome(true)); await w(200); await shot('l6-' + mode)
    const b = await ev(() => { const r = $('#track').getBoundingClientRect(); return [r.left + r.width * 0.95, r.top + r.height / 2] }); await p.touchscreen.tap(b[0], b[1]); await w(400); ok((await seen()).startsWith('Chapter 12:'), 'the line at the bottom: ' + await seen()); await ev(() => onward()); await w(200); ok((await seen()).startsWith('Chapter 12:'), 'stays at the end')
  }
  // the place comes back, and the narrator goes on into the next chapter
  await ev(() => { ui.mode = 'pages'; look(); goBlock(toc[4].block + 5); moved(); return flush() }); await ev(() => library()); await w(300); await ev(() => api('library').then(l => api('open', { id: l[0].id })).then(v => show(v))); await w(600); ok((await seen()).startsWith('Chapter 5:') && (await ev(() => place().block)) >= (await ev(() => toc[4].block)), 'place comes back: ' + await seen())
  await ev(() => { window.SPEAK = 15; narStart(ch, toc[5].block - 3) }); await p.waitForFunction(() => part === 5, null, { timeout: 8000 }); ok(true, 'the narrator turns to chapter 6'); await ev(() => narStop())
  // a novel whose first chapters are missing
  await ev(() => library()); await ev(f => phoneOpen([f], 0), U + 'late.epub'); await p.waitForSelector('.n-gap'); await w(300); await shot('l7'); ok((await ev(() => $('.n-gap').innerText)).includes('Chapters 1 to 10 are missing'), 'says what is missing'); await p.tap('.n-gap button:has-text("Add them")'); await w(300); await p.tap('#dlg button:has-text("Choose a newer file")'); await ev(f => phoneNewer([f], 0), U + 'new.epub'); await p.waitForSelector('#dlg .u-say'); await p.tap('#dlg button:has-text("Add 10 chapters")'); await w(1200); ok((await ev(() => nv.book.chapters)) === 20 && (await ev(() => nv.toc[0].title)).startsWith('Chapter 1:') && !(await ev(() => !!$('.n-gap'))), 'chapters 1 to 10 came first')
  // Help: opened from Refine, with pictures that all load
  await ev(() => refineBox(nv.book.id)); await w(500); await p.tap('#dlg .how'); await w(700); await shot('l8'); ok(await ev(() => { const r = [...document.querySelectorAll('.guide h3')].find(x => x.textContent === 'Refine').getBoundingClientRect(); return r.top >= $('#dlg').getBoundingClientRect().top - 2 && r.top < 260 }), 'help opens at Refine')
  await ev(() => document.querySelectorAll('.guide img').forEach(i => { i.loading = 'eager' })); await w(1200); ok((await ev(() => { const l = [...document.querySelectorAll('.guide img')]; return l.length > 18 && l.every(i => i.naturalWidth === 608) })), 'all pictures of Help are there'); ok(await ev(() => $('#dlg').scrollWidth <= $('#dlg').clientWidth), 'help fits'); await ev(() => { $('.guide img').scrollIntoView() }); await w(200); await shot('l9')
  await end()
})().catch(e => { console.log(e); process.exit(1) })
