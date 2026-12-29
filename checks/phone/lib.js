const { chromium, devices } = require('playwright'); const fs = require('fs')
const { spawn } = require('child_process')
const T = 't'.repeat(40)
exports.start = async (port, o = {}) => {
  const dir = o.dir || fs.mkdtempSync('/tmp/tz-'); const e = o.site ? spawn('/tmp/dev', ['-addr', '127.0.0.1:' + port, '-data', dir, '-lib', dir + '/lib', '-save', dir + '/out.epub', '-site', o.site], { cwd: '/home/claude/tezroid/source', stdio: ['pipe', 'pipe', 'inherit'] }) : spawn('python3', ['/home/claude/test/engine.py', o.bin || '/tmp/eng-host', dir, String(port)], { stdio: ['pipe', 'pipe', 'inherit'] })
  if (o.site) await new Promise(r => setTimeout(r, 1200)); else await new Promise((ok, no) => { e.stdout.on('data', d => /READY/.test(d) && ok()); e.on('exit', () => no(new Error('engine ended'))) })
  const b = await chromium.launch(); const c = await b.newContext({ viewport: o.size || { width: 412, height: 892 }, deviceScaleFactor: o.dpr || 1, isMobile: true, hasTouch: true, userAgent: devices['Pixel 7'].userAgent })
  await c.addCookies([{ name: 'tez', value: T, url: 'http://127.0.0.1:' + port }]); await c.addInitScript({ path: '/home/claude/test/mock.js' })
  const p = await c.newPage(); const errs = []; p.on('pageerror', x => errs.push(x.message + ' ' + (x.stack || '').split('\n')[1])); p.on('console', m => m.type() === 'error' && errs.push(m.text()))
  p.setDefaultTimeout(8000); await p.goto('http://127.0.0.1:' + port); await p.waitForFunction(() => window.calls.some(c => c[0] === 'ready'))
  let n = 0, bad = 0
  const ok = (v, t) => { n++; if (!v) { bad++; console.log('FAIL', t) } else if (process.env.V) console.log('ok', t) }
  const cdp = await c.newCDPSession(p)
  const swipe = async (x1, y1, x2, y2, steps = 8, ms = 12) => { const q = (type, x, y) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x, y }] }); await q('touchStart', x1, y1); for (let i = 1; i <= steps; i++) { await q('touchMove', x1 + (x2 - x1) * i / steps, y1 + (y2 - y1) * i / steps); await p.waitForTimeout(ms) } await q('touchEnd') }
  const end = async () => { ok(!errs.length, 'no script errors: ' + errs.join(' | ')); console.log(`${n - bad} of ${n} passed`); await b.close(); e.stdin.end(); if (o.site) e.kill(); process.exitCode = bad ? 1 : 0 }
  return { p, ok, end, swipe, dir, calls: k => p.evaluate(k => window.calls.filter(c => c[0] === k), k), shot: f => p.screenshot({ path: `/tmp/shots/${f}.png` }), errs, c, cdp }
}
