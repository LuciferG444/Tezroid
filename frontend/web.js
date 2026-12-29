'use strict'
/* Novels from a link: getting one, and adding the chapters that come out later. */
let webS = null // what the server is fetching
let webT = 0
const webOf = id => (nv?.book.id === id && nv.web) || (book?.id === id && book.web) || shelfList.find(b => b.id === id)?.web || null
const webHas = l => l.some(b => b.web)

function linkBox (was) {
  let v = null; let stop = null
  const url = h('input', { type: 'text', value: typeof was === 'string' ? was : '', placeholder: 'https://…', inputMode: 'url', autocapitalize: 'off', 'aria-label': 'Link', spellcheck: false, autocomplete: 'off' })
  const out = h('div'); const err = h('p', { className: 'err', role: 'alert', hidden: true }); const go = h('button', { className: 'main' }, 'Find chapters')
  const look = async () => {
    if (stop) return
    err.hidden = true; out.replaceChildren(); v = null; stop = new AbortController(); go.disabled = true; go.textContent = 'Looking…'
    const t = setInterval(async () => { try { const n = (await api('web/status')).found; if (stop && n) go.textContent = `Found ${n.toLocaleString()} so far…` } catch {} }, 1000)
    try {
      const r = await fetch('/api/web/look?url=' + encodeURIComponent(url.value.trim()), { method: 'POST', signal: stop.signal }); const x = await r.json()
      if (!r.ok) throw new Error(x.error || 'Something went wrong')
      v = x; show()
    } catch (e) { if (e.name !== 'AbortError') { err.textContent = e.message[0].toUpperCase() + e.message.slice(1) + '.'; err.hidden = false } } finally { clearInterval(t); stop = null; go.disabled = false; go.textContent = 'Find chapters'; go.className = v ? '' : 'main' }
  }
  const show = () => {
    const title = h('input', { type: 'text', value: v.title, maxLength: 200 }); const author = h('input', { type: 'text', value: v.author, maxLength: 120 })
    const n = v.chapters.length; let from = 0
    const name = i => v.chapters[i] || 'Chapter ' + (i + 1)
    const note = h('p', { className: 'note' }); const start = h('button', { className: 'main' })
    const count = () => {
      const k = n - from; const min = Math.ceil(k * 1.6 / 60)
      start.textContent = v.walk ? 'Get the novel' : `Get ${plural(k, 'chapter')}`
      note.textContent = v.walk ? 'This site does not show a full list, so the chapters are followed one by one from the first.' : `This takes about ${min < 90 ? plural(min, 'minute') : plural(Math.round(min / 60), 'hour')}, because the pages are fetched slowly to go easy on the site. You can start reading after the first few chapters.`
    }
    const pickFrom = h('select', { 'aria-label': 'Start with', onchange: e => { from = +e.target.value; count() } }, v.chapters.map((_, i) => h('option', { value: i }, name(i))))
    start.addEventListener('click', run(async () => {
      start.disabled = true
      try { await api('web/get', { url: v.url, title: title.value, author: author.value, from }) } finally { start.disabled = false }
      $('#dlg').close(); if (book || nv) { await flush(); await library() } webLook()
    }))
    out.replaceChildren(h('div', { className: 'k-found' }, h('div', { className: 'cover' }, v.cover ? h('img', { src: v.cover, alt: '' }) : v.title), h('div', {},
      v.have ? [h('h3', {}, v.title), h('p', {}, 'This novel is already in your library.')] : [field('Title', title), field('Author', author), !v.walk && field('Start with', pickFrom)],
      h('p', { className: 'k-count' }, v.walk ? 'From ' + v.host : `${plural(n, 'chapter')} on ${v.host}` + (n > 1 ? `, from “${name(0)}” to “${name(n - 1)}”.` : '.')))),
    !v.have && note, h('div', { className: 'acts' }, v.have ? [h('button', { className: 'main', onclick: run(async () => { $('#dlg').close(); await api('web/update', { b: v.have }); await openBook({ id: v.have }); webLook() }) }, 'Check for new chapters'), h('button', { onclick: run(async () => { $('#dlg').close(); await openBook({ id: v.have }) }) }, 'Open it')] : start))
    count(); (v.have ? out.querySelector('.main') : start).focus()
  }
  dialog(true, h('h2', {}, 'Novel from a link'), h('p', {}, "Paste the address of the novel's page, the one that lists its chapters."), h('form', { className: 'k-link', onsubmit: e => { e.preventDefault(); look() } }, url, go), err, out,
    h('p', { className: 'note' }, 'Only chapters that anyone can open are fetched. Some sites do not allow apps, or do not want their novels saved, so follow the rules of the site.'), h('div', { className: 'acts' }, h('button', { onclick: () => $('#dlg').close() }, 'Close')))
  $('#dlg').addEventListener('close', () => stop?.abort(), { once: true })
  if (was) look(); else url.focus()
}

const webGet = run(async id => { await api('web/update', { b: id }); await webLook() })
const webStop = run(async id => { await api('web/stop', { b: id }); await webLook() })
const webAll = run(async () => { const r = await api('web/update', {}); toast(`Looking for new chapters of ${plural(r.novels, 'novel')}.`); await webLook() })
function webMove (id) {
  const i = h('input', { type: 'text', value: webOf(id)?.url || '', 'aria-label': 'Link', spellcheck: false }); const err = h('p', { className: 'err', hidden: true })
  dialog(false, h('form', { onsubmit: async e => { e.preventDefault(); try { await api('web/update', { b: id, url: i.value }); $('#dlg').close(); webLook() } catch (x) { err.textContent = x.message; err.hidden = false } } }, h('h2', {}, 'Change the link'), h('p', { className: 'note' }, 'Use this when the novel moved to a new address. The chapters you have stay as they are, and new ones are added after them.'), h('div', { className: 'f' }, i), err, h('div', { className: 'acts' }, h('button', { className: 'main' }, 'Save and check'), h('button', { type: 'button', onclick: () => $('#dlg').close() }, 'Cancel'))))
  i.select()
}
const webMode = run(async () => {
  const s = await api('web/status'); const set = mode => run(() => api('web/mode', { mode }))()
  dialog(false, h('h2', {}, 'New chapters'), h('p', {}, 'For novels that came from a link, Tezroid looks for new chapters a few times a day, also while it is closed.'), seg([['add', 'Add them'], ['tell', 'Only tell me'], ['off', 'Do not look']], s.mode, set), h('p', { className: 'note' }, 'You can always check yourself, with Add in the library or on the page of a novel. Dropped novels are left out.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => $('#dlg').close() }, 'Done')))
})

const webAgo = t => { const m = Math.floor((Date.now() - t) / 60000); return m < 2 ? 'just now' : m < 60 ? plural(m, 'minute') + ' ago' : m < 1440 ? plural(Math.floor(m / 60), 'hour') + ' ago' : plural(Math.floor(m / 1440), 'day') + ' ago' }
const webText = n => n.state === 'look' ? 'Looking for new chapters' : n.total ? `Getting chapter ${Math.min(n.done + 1, n.total).toLocaleString()} of ${n.total.toLocaleString()}` : `Getting chapter ${(n.done + 1).toLocaleString()}`
// webLine stands on the page of a novel that came from a link.
function webLine () {
  const w = nv.web; const id = nv.book.id; const n = webS?.now?.id === id ? webS.now : null; const queued = webS?.queue.includes(id); const b = (t, f, c = '') => h('button', { className: c, onclick: f }, t)
  if (n || queued) return [h('span', {}, n ? webText(n) + '…' : 'Waiting for its turn…'), b('Stop', () => webStop(id))]
  const wait = w.wait > 0 && (w.walk ? 'More chapters are ready.' : plural(w.wait, 'chapter') + (w.paused ? ' not fetched yet.' : w.err ? ' not fetched.' : ' ready to add.'))
  return [h('span', {}, wait || `From ${w.host}. ` + (w.checked ? `Checked ${webAgo(w.checked)}.` : '')), b(wait ? w.err ? 'Try again' : 'Get them' : 'Check for new chapters', () => webGet(id), wait && !w.err ? 'main' : ''), w.err && h('p', { className: 'err' }, w.err[0].toUpperCase() + w.err.slice(1) + '.')]
}
function drawWebLine () { const e = $('#n-web'); if (e && nv?.web) e.replaceChildren(...webLine().filter(Boolean)) }

function drawWeb () {
  const e = $('#web'); const n = webS?.now
  e.hidden = !n || !!book || inWriter || nv?.book.id === n.id
  if (e.hidden) return
  e.replaceChildren(...[h('span', {}, webText(n) + ' · ', h('b', {}, n.title)), n.total > 0 && n.state === 'get' && h('span', { className: 'm' }, h('i', { style: `width:${100 * n.done / n.total}%` })), h('span', { className: 'grow' }), webS.queue.length > 0 && h('small', {}, `${webS.queue.length} more waiting`), n.book && n.state === 'get' && h('button', { onclick: run(() => openBook({ id: n.id })) }, 'Read now'), h('button', { onclick: () => webStop(n.id) }, 'Stop')].filter(Boolean))
}
// webFresh shows chapters that came in, without moving the page being read.
async function webFresh () {
  if (book?.web) {
    const id = book.id; const was = book.chapters; const v = await api('open', { id }); if (book?.id !== id || v.book.chapters === was) return
    if (v.shift !== (book.shift || 0)) return placeLost()
    names = v; book = { ...v.book, web: v.web, shift: v.shift, progress: book.progress }; toc = orig ? v.raw : v.toc; await refreshToc()
  } else if (nv?.web) {
    const id = nv.book.id; const v = await api('open', { id }); if (nv?.book.id !== id) return
    const same = v.book.chapters === nv.book.chapters; const y = $('#n-body').scrollTop; if (same) { nv.web = v.web; return } nv = v; drawNovel(); $('#n-body').scrollTop = y
  } else if (!$('#library').hidden && !$('#dlg').open && !document.activeElement?.closest('#tools')) await refreshShelf()
}
async function webLook () {
  clearTimeout(webT); let s = null
  try {
    s = await api('web/status'); const old = webS; webS = s
    if (old && s.rev !== old.rev) await webFresh()
    if (old && s.last.n !== old.last.n) {
      const l = s.last; const t = l.title
      if (l.err && !l.auto) toast(l.added > 0 ? `Added ${plural(l.added, 'chapter')} to ${t}, then stopped: ${l.err}.` : `${t}: ${l.err}.`)
      else if (l.added > 0) toast(l.first ? `${t} is ready, with ${plural(l.added, 'chapter')}.` : `${plural(l.added, 'new chapter')} in ${t}.`)
      else if (!l.auto && !l.err && nv?.book.id === l.id) toast('No new chapters yet.')
    }
    drawWeb(); drawWebLine()
  } catch {}
  clearTimeout(webT); webT = setTimeout(webLook, s?.now ? 1200 : 20000)
}
webLook()
document.addEventListener('paste', e => {
  const t = e.clipboardData?.getData('text').trim() || ''
  if (!$('#library').hidden && !$('#dlg').open && !e.target.closest?.('input,textarea') && /^https?:\/\/\S+$/.test(t)) { e.preventDefault(); linkBox(t) }
})
