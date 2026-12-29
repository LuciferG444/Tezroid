'use strict'
/* Finds the EPUB and PDF files on the phone. Android looks through the folders,
   the engine reads the titles, and the person chooses what goes in the library. */
let scan = null // what the open dialog shows

const scanSize = n => n < 1e6 ? Math.max(1, Math.round(n / 1e3)) + ' KB' : (n / 1e6).toFixed(n < 1e7 ? 1 : 0) + ' MB'

function scanPhone () {
  if (!A.canScan()) return scanAsk(false)
  const count = h('p', { className: 'note', role: 'status' }, 'Looking through the folders…')
  const d = dialog(false, h('h2', {}, 'Scan the phone'), count, h('div', { className: 'acts' }, h('button', { onclick: () => d.close() }, 'Stop')))
  const my = scan = { count, d }
  // The close of the dialog before this one is told late, when this one is open.
  d.onclose = () => { if (d.open) return; d.onclose = null; if (scan === my) { scan = null; A.stopScan() } }
  A.scan()
}
function scanAsk (refused) {
  dialog(false, h('h2', {}, 'Scan the phone'), h('p', {}, refused ? 'Tezroid may not look through your files yet, so it cannot find books by itself.' : 'Tezroid can look through the storage of your phone for EPUB and PDF files. Then you choose which ones go in your library.'),
    h('p', { className: 'note' }, 'Android asks for your permission first. On most phones a settings page opens: turn on "Allow access to manage all files" and come back. The app only looks for books. Nothing is changed, and nothing leaves your phone.'),
    h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => { $('#dlg').close(); A.askScan() } }, 'Allow access'), h('button', { onclick: () => { $('#dlg').close(); pick() } }, 'Choose files myself')))
}
// Android calls these.
function phoneScanAllowed (yes) { closeMenu(); if ($('#dlg').open) $('#dlg').close(); if (yes) scanPhone(); else scanAsk(true) }
function phoneScanning (n) { if (scan?.count) scan.count.textContent = n ? `Found ${plural(n, 'file')} so far…` : 'Looking through the folders…' }
function phoneScanned (files) { if (scan?.count) scanList(files) }

function scanList (files) {
  const d = scan.d; d.onclose = null
  files.sort((a, b) => b.t - a.t)
  const my = scan = { d }; let kind = ''; let q = ''; const chosen = new Set()
  if (!files.length) {
    scan = null
    dialog(false, h('h2', {}, 'No books found'), h('p', {}, 'There is no EPUB or PDF file in the storage of this phone. Books inside other reading apps cannot be seen by Tezroid.'), h('div', { className: 'acts' }, h('button', { className: 'main', onclick: () => { $('#dlg').close(); linkBox() } }, 'Novel from a link'), h('button', { onclick: () => $('#dlg').close() }, 'Close')))
    return
  }
  const isPDF = f => /\.pdf$/i.test(f.p); const name = f => f.p.split('/').pop().replace(/\.(epub|pdf)$/i, '')
  const usable = f => !f.have && !f.err && !f.twin
  const add = h('button', { className: 'main', onclick: () => take() }); const all = h('input', { type: 'checkbox' }); const none = h('p', { className: 'note', hidden: true }, 'Nothing fits.')
  const list = h('div', { className: 's-list' })
  for (const f of files) {
    f.box = h('input', { type: 'checkbox', onchange: () => { if (f.box.checked) chosen.add(f); else chosen.delete(f); foot() } })
    f.b = h('b', {}, name(f)); f.small = h('small')
    f.row = h('label', { className: 's-row' }, f.box, h('span', {}, f.b, f.small)); label(f)
  }
  list.append(...files.map(f => f.row))
  function label (f) {
    f.b.textContent = f.title || name(f)
    f.small.textContent = [f.have ? 'In your library' : f.twin ? 'Same as another file' : f.err ? 'Cannot be opened: ' + f.err : f.author, isPDF(f) ? 'PDF' : 'EPUB', scanSize(f.n), f.d].filter(Boolean).join(' · ')
    f.box.disabled = !usable(f); f.row.classList.toggle('off', f.box.disabled)
    if (f.box.disabled && chosen.delete(f)) f.box.checked = false
  }
  const fits = f => (!kind || (kind === 'pdf') === isPDF(f)) && (!q || (f.p + ' ' + (f.title || '') + ' ' + (f.author || '')).toLowerCase().includes(q))
  const seen = () => files.filter(f => !f.row.hidden && usable(f))
  function filter () { let n = 0; for (const f of files) { f.row.hidden = !fits(f); n += !f.row.hidden } none.hidden = n > 0; foot() }
  function foot () {
    const l = seen(); const on = l.filter(f => chosen.has(f)).length
    all.checked = on > 0 && on === l.length; all.indeterminate = on > 0 && on < l.length; all.disabled = !l.length
    add.disabled = !chosen.size; add.textContent = chosen.size ? `Add ${plural(chosen.size, 'book')}` : 'Add to library'
  }
  all.addEventListener('change', () => { for (const f of seen()) { f.box.checked = all.checked; if (all.checked) chosen.add(f); else chosen.delete(f) } foot() })
  const pdfs = files.filter(isPDF).length
  dialog(true, h('h2', {}, plural(files.length, 'book file') + ' found'), h('p', { className: 'note' }, 'Choose the ones to keep in your library. The library makes its own copy, and the files stay where they are.'),
    pdfs > 0 && pdfs < files.length && seg([['', 'All ' + files.length], ['epub', 'EPUB ' + (files.length - pdfs)], ['pdf', 'PDF ' + pdfs]], '', v => { kind = v; filter() }),
    files.length > 8 && h('div', { className: 'f' }, h('input', { type: 'search', placeholder: 'Find by title, author or folder', oninput: e => { q = e.target.value.trim().toLowerCase(); filter() } })),
    h('label', { className: 'f in s-all' }, all, 'Select all'), list, none,
    h('div', { className: 'acts r-end' }, add, h('button', { onclick: () => d.close() }, 'Cancel')))
  d.onclose = () => { if (d.open) return; d.onclose = null; if (scan === my) scan = null }
  foot()
  peek()
  // Titles come in while the list can already be used.
  async function peek () {
    const ids = new Set()
    for (let i = 0; i < files.length && scan === my; i += 12) {
      const part = files.slice(i, i + 12); let l
      try { l = await api('peek', { paths: part.map(f => f.p) }) } catch { return }
      part.forEach((f, k) => {
        const v = l[k]; if (v.denied) { f.denied = true; return }
        f.title = v.title; f.author = v.author; f.have = v.have; f.err = v.err
        if (v.id) { f.twin = !f.have && ids.has(v.id); ids.add(v.id) }
        label(f)
      })
      filter()
    }
  }
  function take () {
    const l = files.filter(f => chosen.has(f)); scan = null; d.close()
    // Where the engine may not read the storage itself, Android hands it copies.
    if (l.some(f => f.denied)) A.bring(JSON.stringify(l.map(f => f.p))); else phoneOpen(l.map(f => f.p), 0)
  }
}
