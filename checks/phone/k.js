// Update a novel from a newer file and from a link. Everything made in it stays.
const { start } = require('./lib.js'); const U = '/tmp/u/'
;(async () => {
  const link = process.argv[2] === 'link'
  const { p, ok, end, shot, calls } = await start(link ? 8961 : 8960, link ? { site: '127.0.0.1:8798' } : { bin: process.env.SO }); const ev = (f, a) => p.evaluate(f, a); const w = n => p.waitForTimeout(n)
  const box = () => ev(() => $('#dlg').innerText); const open = f => ev(f => phoneOpen([f], 0), f)
  if (link) {
    await open(U + 'harbour.epub'); await w(1200); const id = await ev(() => shelfList[0]?.id || nv?.book.id || book.id); await ev(() => flush().then(library)); await w(300)
    await ev(id => updateBox(id), id); await w(300); await shot('k10'); await p.fill('#dlg .k-link input', 'http://127.0.0.1:8798/fiction/77/harbour-lights'); await p.tap('#dlg .k-link button'); await p.waitForSelector('#dlg .u-say'); await w(200); await shot('k11')
    ok(/52 new chapters on 127/.test(await box()), 'finds the new ones: ' + (await ev(() => $('.u-say').textContent)))
    await p.tap('#dlg .u-list ~ p button:has-text("Select none")'); for (const i of [0, 1, 2]) await p.tap(`#dlg .u-list label >> nth=${i}`); await p.tap('#dlg .acts button:has-text("Add 3 chapters")'); await p.waitForFunction(async id => (await api('library')).find(b => b.id === id).chapters === 11, id, { timeout: 30000 }); ok(true, 'three came in'); await w(800)
    await ev(id => api('open', { id }).then(v => novelPage(v)), id); await w(500); await shot('k12'); ok((await ev(() => $('#n-body').innerText)).includes('127.0.0.1'), 'the site is shown'); await ev(id => updateBox(id), id); await w(300); ok((await box()).includes('already gets its chapters from'), 'says so'); await shot('k13'); return end()
  }
  await open(U + 'old.epub'); await p.waitForFunction(() => at() === 'novel' || at() === 'reader'); const id = await ev(() => (nv || {}).book?.id || book.id); if (await ev(() => at() === 'novel')) { await p.tap('#n-go'); await p.waitForFunction(() => at() === 'reader'); await w(400) }
  // in the sixth file, which is chapter 8: a place, a note, an edit, and a name fix
  await ev(() => load(5, { block: 9 })); await w(600); ok((await ev(() => $('#page').innerText)).includes('part 8'), 'at chapter 8')
  await ev(async id => { window.mk = await api('marks', { b: id, mark: { ch: 5, block: 4, quote: 'counted', at: 0, note: 'remember' } }) }, id)
  await ev(async id => { window.ed = await api('edit', { b: id, ch: 5, block: 3, text: 'My own words here.' }) }, id); await ev(async id => { window.ru = await api('rules', { b: id, rule: { find: 'Arlen', replace: 'Arjun', whole: true, case: true } }).catch(e => String(e)) }, id)
  if (process.env.V) console.log(await ev(() => [window.mk, window.ed, window.ru].map(x => JSON.stringify(x).slice(0, 200))))
  await ev(() => novelChanged(book.id)); await w(500); await ev(() => load(5, { block: 9 })); await w(500); const b0 = await ev(() => place().block); await ev(() => flush())
  const seen = () => ev(() => $('#page').innerText)
  await p.tap('#stage', { position: { x: 200, y: 400 } }); await w(300); await p.tap('#b-more'); await w(200); await shot('k1'); await p.tap('#drop button:has-text("Update novel")'); await w(400); await shot('k2'); await p.tap('#dlg button:has-text("Choose a newer file")'); ok((await calls('pickNewer')).length === 1, 'asks Android'); ok(!(await p.isDisabled('#dlg button:has-text("Choose a newer file")')), 'nothing hangs when no file is chosen')
  await ev(f => phoneNewer([f], 0), U + 'new.epub'); await p.waitForSelector('#dlg .u-say'); await w(200); await shot('k3'); ok((await ev(() => $('.u-say').textContent)).startsWith('12 new chapters in this file'), await ev(() => $('.u-say').textContent))
  ok((await ev(() => document.documentElement.scrollWidth <= innerWidth && $('#dlg').scrollWidth <= $('#dlg').clientWidth)), 'fits the width')
  await p.tap('#dlg button:has-text("Add 12 chapters")'); await w(1500); await shot('k4'); ok(!(await ev(() => $('#dlg').open)), 'closed'); const v = await ev(id => api('open', { id }), id)
  ok(v.book.chapters === 20, '20 chapters'); ok(v.book.progress.ch === 7 && v.book.progress.block === b0, 'place moved along: ' + v.book.progress.ch + '/' + v.book.progress.block + ' was block ' + b0); ok(v.marks.length === 1 && v.marks[0].ch === 7, 'the note is at chapter 8'); ok(v.edited.includes(7) && !v.edited.includes(5), 'the edit is at chapter 8'); ok(v.fixes === 1, 'the name fix stays')
  await p.tap('#n-go'); await w(900); await shot('k5'); const t = await seen(); ok(t.includes('part 8') && t.includes('My own words here.') && t.includes('Arjun') && !t.includes('Arlen'), 'the text with the changes'); await ev(() => load(4)); await w(500); ok((await seen()).includes('part 5') && (await seen()).includes('Arjun'), 'chapter 5 is there, with the fix')
  // the first, shorter file opened again must not take the place of the longer novel
  await ev(() => flush().then(library)); await open(U + 'old.epub'); await w(900); ok((await ev(id => api('open', { id }), id)).book.chapters === 20, 'the first file does not shorten the novel'); await ev(() => flush().then(library)); await w(300)
  // the same file again, a missing one, and the page loaded again in between
  await ev(id => updateBox(id), id); await w(300); ok((await box()).includes('Put the old version back'), 'offers the way back'); await ev(() => A.pickNewer()); await p.tap('#dlg button:has-text("Choose a newer file")'); await ev(() => phoneNewer([], 1)); await w(200); ok((await ev(() => $('#toast').textContent)).includes('could not be read'), 'unreadable file: ' + await ev(() => $('#toast').textContent))
  await p.tap('#dlg button:has-text("Choose a newer file")'); await p.reload(); await p.waitForFunction(() => window.calls.some(c => c[0] === 'ready')); await w(500); await ev(f => phoneNewer([f], 0), U + 'two.zip'); await p.waitForSelector('#dlg .hitrow'); await w(200); ok((await box()).includes('Update The Long Road'), 'still knows the novel after a reload'); await shot('k6')
  await p.tap('#dlg .hitrow:has-text("other")'); await p.waitForSelector('#dlg .u-say'); await shot('k7'); ok((await box()).includes('looks like another novel') && await p.isDisabled('#dlg .u-say ~ .acts button'), 'another novel is not ticked'); await ev(() => phoneBack()); ok(!(await ev(() => $('#dlg').open)), 'back closes')
  // back to the old version
  await ev(id => updateBox(id), id); await w(300); await p.tap('#dlg button:has-text("Put the old version back")'); await w(300); await shot('k8'); await p.tap('#dlg button:has-text("Put it back")'); await w(1200); const o = await ev(id => api('open', { id }), id); ok(o.book.chapters === 8 && o.marks[0]?.ch === 5 && o.edited.includes(5), 'the old version is back with note and edit')
  // help
  await ev(() => guideBox()); await w(200); await shot('k9'); await p.fill('#dlg .g-find', 'refine'); ok((await box()).includes('For book files that were made badly'), 'help finds Refine'); await p.fill('#dlg .g-find', 'zzzz'); ok((await box()).includes('Nothing about this'), 'help finds nothing')
  await end()
})().catch(e => { console.log(e); process.exit(1) })
