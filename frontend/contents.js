'use strict'
/* The contents page of a novel written here: cover, facts, chapters. */
const wOnToc = () => !!W && !$('#w-toc').hidden
async function wContents () {
  await wFlush(); wFocus(false); hideSel(); wCloseFind(); wPanel = ''; wc = ''
  $('#w-home').hidden = $('#w-desk').hidden = true; $('#w-toc').hidden = false
  wDrawToc(); $('#t-body').scrollTop = 0;
}
function wDrawToc () {
  const n = W; const l = live(); const gone = n.chapters.filter(c => c.deleted); const last = l.find(c => c.id === n.last)
  const body = $('#t-body'); const top = body.scrollTop
  $('#t-title').textContent = n.title
  const set = f => run(async () => { W = await f(); wDrawToc() })
  const put = (id, before) => set(() => { const o = n.chapters.map(c => c.id).filter(x => x !== id); o.splice(before ? o.indexOf(before) : o.length, 0, id); return api('w/order', { w: n.id, order: o }) })()
  const add = after => run(() => addCh(after))()
  let from = ''
  const row = (c, i) => {
    const e = h('div', { className: 't-ch' + (c === last ? ' here' : ''), draggable: false,
      ondragstart: x => { from = c.id; x.dataTransfer.effectAllowed = 'move'; x.dataTransfer.setData('text/plain', '') }, ondragend: () => { from = '' },
      ondragover: x => { if (from && from !== c.id) { x.preventDefault(); e.classList.add('over') } }, ondragleave: () => e.classList.remove('over'),
      ondrop: x => { x.preventDefault(); e.classList.remove('over'); if (from && from !== c.id) put(from, c.id) } })
    const rename = () => {
      let done = false
      const t = h('input', { type: 'text', value: c.title, maxLength: 200, placeholder: 'Chapter ' + (i + 1), 'aria-label': 'Chapter title' })
      const end = keep => { if (done) return; done = true; if (keep && t.value !== c.title) set(() => api('w/chapter', { w: n.id, c: c.id, title: t.value }))(); else wDrawToc() }
      t.addEventListener('blur', () => end(true)); t.addEventListener('keydown', k => { if (k.key === 'Enter' || k.key === 'Escape') { k.preventDefault(); k.stopPropagation(); end(k.key === 'Enter') } })
      e.replaceChildren(h('i', {}, i + 1), t); t.focus(); t.select()
    }
    const items = () => [['Open', run(() => openCh(c.id))], ['Rename', rename], '', i > 0 && ['Move up', () => put(c.id, l[i - 1].id)], i < l.length - 1 && ['Move down', () => put(c.id, l[i + 2]?.id)], '',
      ['Add a chapter after this', () => add(c.id)], ['Delete', set(async () => { const v = await api('w/chapter', { w: n.id, c: c.id, deleted: true }); toast('Chapter deleted. You can bring it back at the bottom of this page.'); return v })]]
    const more = h('button', { className: 'quiet t-more', 'aria-label': 'Options for ' + chName(c), title: 'Options', 'aria-haspopup': 'menu', onclick: () => popMenu(more, items()) }, dots3())
    e.addEventListener('contextmenu', x => { x.preventDefault(); popMenu(more, items()) })
    e.append(...[h('i', {}, i + 1), h('button', { className: 'open' + (c.title ? '' : ' none'), onclick: run(() => openCh(c.id)) }, chName(c)), c === last && h('small', { className: 'mark' }, 'Last open'), h('small', {}, c.words ? words(c.words) : 'Empty'), more].filter(Boolean))
    return e
  }
  const src = n.cover && `/art/${n.id}/${n.cover}`
  body.replaceChildren(h('div', { className: 'n-top' },
    h('div', { className: 'n-cover' }, h('div', { className: 'cover' }, src ? h('img', { src, alt: 'Cover of ' + n.title }) : n.title), h('button', { onclick: () => writerCover(W) }, src ? 'Change cover' : 'Add a cover')),
    h('div', { className: 'n-about' }, h('h1', {}, n.title), n.author && h('p', { className: 'n-by' }, n.author),
      h('p', { className: 'n-facts' }, h('span', {}, WSTATUS.find(s => s[0] === n.status)?.[1].replace('Ideas', 'Idea')), h('span', {}, plural(l.length, 'chapter')), h('span', {}, words(total(n))), h('span', {}, 'Last changed ' + ago(n.edited))),
      h('div', { className: 'acts' }, h('button', { id: 't-go', className: 'main', onclick: run(wGoOn) }, total(n) ? 'Continue writing' : 'Start writing'), h('button', { onclick: () => add('') }, 'New chapter'), h('button', { onclick: () => novelDetails(W) }, 'Details'), h('button', { onclick: () => $('#w-export').click() }, 'Export')),
      n.about ? h('div', { className: 'n-box' }, h('h2', {}, 'What it is about'), h('div', { className: 'n-sum all' }, h('p', {}, n.about))) : h('p', { className: 'note', style: 'margin-top:22px' }, 'Add a few lines about the novel in Details. They go into the exported book, and the AI uses them for covers and ideas.'))),
  h('section', { className: 'n-toc', 'aria-label': 'Contents' }, h('div', { className: 'n-head' }, h('h2', {}, 'Contents'), l.length > 1 && h('span', { className: 'note' }, 'To move a chapter, tap its dots.')), h('div', { id: 't-list' }, l.map(row)),
    h('button', { className: 't-add', onclick: () => add(''), ondragover: x => { if (from) x.preventDefault() }, ondrop: x => { x.preventDefault(); if (from) put(from) } }, 'New chapter'),
    gone.length > 0 && h('div', { className: 't-gone' }, h('h2', {}, 'Deleted chapters'), gone.map(c => h('div', { className: 't-ch' }, h('span', {}, c.title || 'No title'), h('small', {}, words(c.words)), h('button', { className: 'link', onclick: set(() => api('w/chapter', { w: n.id, c: c.id, deleted: false })) }, 'Bring back'))))))
  body.scrollTop = top
}
$('#t-back').onclick = run(wHome)
