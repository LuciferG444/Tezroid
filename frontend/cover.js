'use strict'
/* The cover of a novel, read or written here: a picture of your own, or one
   made by an AI tool. Nothing changes until Save. */
let coverWait = null // takes the picture that is being drawn for a cover

const bookCover = run(async id => {
  const [v, pics] = await Promise.all([api('open', { id }), api('refine/pictures?b=' + id)])
  await coverBox({ id, title: v.book.title, src: v.book.cover ? `/cover/${id}${coverV || '?'}` : '', off: pics.own && (pics.file ? "Use the file's own" : 'No cover'), book: pics.pictures,
    save: async c => { await api('refine/cover', { b: id, ...c }); coverV = '?v=' + Date.now(); await novelChanged(id, await api('open', { id })); toast('Cover saved. The original file is unchanged. Export puts the cover into the new EPUB.') } })
})
const writerCover = run(async (n, done) => coverBox({ id: n.id, title: n.title, src: n.cover ? `/art/${n.id}/${n.cover}` : '', off: n.cover && 'No cover', book: [],
  save: async c => {
    if (c.data) c.art = (await api('art/add', { b: n.id, cover: true, tool: 'manual', data: c.data })).id
    if (c.art) { const p = (await api('art?b=' + n.id)).pictures.find(x => x.id === c.art); if (p && !p.kept) await api('art/save', { b: n.id, picture: { ...p, kept: true, placed: false } }) }
    const v = await api('w/details', { w: n.id, cover: c.art || '' }); Object.assign(n, v)
    if (W?.id === n.id) { W = v; wArt = await api('art?b=' + n.id); if (wOnToc()) wDrawToc(); else drawPanelW() }
    done?.(); toast('Cover saved.')
  } }))

async function coverBox (o) {
  let [album, ts] = await Promise.all([api('art?b=' + o.id), getTools()])
  const can = ts.filter(t => DRAWERS.includes(t.id)); let pick = null; let extra = ''; let failed = ''; let open = true
  const left = h('div', { className: 'n-cover' }); const right = h('div'); const err = h('p', { className: 'err', hidden: true })
  const url = c => c.data ? 'data:image/*;base64,' + c.data : c.art ? `/art/${o.id}/${c.art}` : c.path ? resURL(o.id, c.path) : ''
  const file = h('input', { type: 'file', accept: 'image/*', hidden: true, onchange: run(async e => { const f = e.target.files[0]; e.target.value = ''; if (f) set({ data: await readFile(f) }) }) })
  const set = c => { pick = c; err.hidden = true; draw() }
  const req = tool => ({ b: o.id, cover: true, words: ui.coverWords !== false, extra, style: album.style, shape: 'tall', tool })
  const thumb = (c, src) => h('button', { type: 'button', 'aria-pressed': String(!!pick && (c.art ? pick.art === c.art : pick.path === c.path)), 'aria-label': 'Use this picture as the cover', onclick: () => set(c) }, h('img', { src, alt: '', loading: 'lazy' }))
  const make = run(async () => {
    failed = ''; artJob = await api('art/draw', req(artTool(ts)))
    coverWait = async j => {
      if (j.status === 'done') { if (!open) return toast(`The cover for ${o.title} is ready. Open Cover again to use it.`); album = await api('art?b=' + o.id); return set({ art: j.picture }) }
      failed = j.status === 'failed' ? j.error : ''; if (open) draw(); else if (failed) toast(failed)
    }
    artPoll(); draw()
  })
  const draw = () => {
    const src = pick ? url(pick) : o.src; const tool = artTool(ts); const cur = can.find(t => t.id === tool); const busy = artJob?.status === 'drawing'
    left.replaceChildren(h('div', { className: 'cover' }, src ? h('img', { src, alt: 'Cover', onerror: e => e.target.replaceWith(o.title) }) : pick?.none && o.off !== 'No cover' ? "The file's own cover" : o.title),
      h('button', { type: 'button', onclick: () => file.click() }, 'Choose a picture'), ...o.off ? [h('button', { type: 'button', onclick: () => set({ none: true }) }, o.off)] : [])
    const pics = [...album.pictures.map(p => thumb({ art: p.id }, `/art/${o.id}/${p.id}`)), ...o.book.map(p => thumb({ path: p }, resURL(o.id, p)))]
    right.replaceChildren(...[pics.length > 0 && h('div', { className: 'f' }, h('span', {}, 'Pictures of this novel'), h('div', { className: 'r-pics' }, pics)), h('h3', {}, 'Make a cover with AI'),
      ...artFields(album, can, tool, extra, v => { extra = v }, draw, true), check('Write the title and author on it', ui.coverWords !== false, v => { ui.coverWords = v; saveUI() }),
      tool === 'manual' ? h('div', {}, h('div', { className: 'acts' }, h('button', { type: 'button', onclick: run(async () => { await copy((await api('art/prompt', req('manual'))).prompt); toast('Copied. Paste it into your chat app.') }) }, 'Copy request')), h('p', { className: 'note' }, 'Send it in the ChatGPT or Gemini app. When the picture is ready, save it there and choose it here.'))
        : cur && !cur.found ? h('div', {}, h('p', { className: 'err' }, `${cur.name} is not installed on this ${PC}.`), h('div', { className: 'acts' }, h('button', { type: 'button', onclick: aiSetup }, 'Set it up')))
          : h('div', {}, h('div', { className: 'acts' }, h('button', { type: 'button', disabled: busy, onclick: make }, 'Make cover'), busy && h('button', { type: 'button', onclick: run(async () => { await api('art/cancel', {}); artPoll() }) }, 'Cancel drawing'), h('span', { className: 'note art-time', role: 'status' })), artCost(cur)),
      failed && h('p', { className: 'err' }, failed), h('p', { className: 'note' }, 'The AI gets the title, the author, the summary and how the characters look. Without a summary, it gets the opening of the novel.')].filter(Boolean))
    ok.disabled = !pick; artTime()
  }
  const ok = h('button', { className: 'main', onclick: async () => {
    ok.disabled = true; err.hidden = true
    try { const { none, ...c } = pick; await o.save(c); $('#dlg').close() } catch (e) { err.textContent = e.message; err.hidden = false; ok.disabled = false }
  } }, 'Save')
  const d = dialog(true, h('h2', {}, 'Cover'), h('div', { className: 'r-cover' }, left, right), file, err, h('div', { className: 'acts r-end' }, ok, h('button', { onclick: () => d.close() }, 'Cancel')))
  d.classList.add('big'); draw(); artPoll()
  const paste = run(async e => { const f = [...e.clipboardData.files].find(x => x.type.startsWith('image/')); if (f) { e.preventDefault(); set({ data: await readFile(f) }) } })
  d.addEventListener('paste', paste); d.addEventListener('close', () => { open = false; d.removeEventListener('paste', paste) }, { once: true })
}
