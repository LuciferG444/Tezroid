'use strict'
/* Small helpers shared by the other scripts. */
const $ = s => document.querySelector(s)

function h (tag, props, ...kids) {
  const e = document.createElement(tag)
  for (const [k, v] of Object.entries(props || {})) {
    if (k.startsWith('on')) e.addEventListener(k.slice(2), v)
    else if (k in e && k !== 'list') e[k] = v
    else if (v !== false && v != null) e.setAttribute(k, v)
  }
  e.append(...kids.flat().filter(x => x != null && x !== false))
  return e
}
async function api (path, body, shift) {
  // Chapter numbers can change when a novel gets chapters in between. The server
  // refuses requests that still use the old ones.
  // The paste window changes the novel several times, so it passes its own number.
  const at = shift !== undefined ? { 'X-Place': body.b + ':' + shift } : book?.id && !/^(open|update|web|library|chapters)\b/.test(path) && (body?.b === book.id || path.includes('b=' + book.id)) ? { 'X-Place': book.id + ':' + (book.shift || 0) } : {}
  const r = await fetch('/api/' + path, body === undefined ? { headers: at } : { method: 'POST', headers: { 'Content-Type': 'application/json', ...at }, body: JSON.stringify(body) })
  const v = await r.json()
  if (r.headers.get('X-Moved')) placeLost()
  if (!r.ok) throw new Error(v.error || 'Something went wrong')
  return v
}
let toastT
function toast (m) { const t = $('#toast'); t.textContent = m; t.hidden = false; clearTimeout(toastT); toastT = setTimeout(() => { t.hidden = true }, 1600 + m.length * 55) }
const run = f => async (...a) => { try { return await f(...a) } catch (e) { toast(e.message) } }
const wait = (f, ms) => { let t; return (...a) => { clearTimeout(t); t = setTimeout(() => f(...a), ms) } }
const plural = (n, w) => n.toLocaleString() + ' ' + w + (n === 1 ? '' : 's')
