// ALTCHA + 文档 CSP 的真实 Chrome 回归门禁（零第三方依赖，CDP 驱动）。
//
// 默认跑本地夹具，证明两件事：
//   1. worker-src 'self' 会被真实 Chrome 判定为 blob Worker 违规并让 widget 进入 error；
//   2. worker-src 'self' blob: 能完成真实 PBKDF2 解题并进入 verified。
// 夹具使用仓库安装的 altcha ESM 制品，不复制、不模拟 Worker 实现。
//
// 可选真实登录闭环（需专用测试账号，服务端已启用 ALTCHA login_risk）：
//   SFORUM_ALTCHA_LOGIN=alice SFORUM_ALTCHA_PASSWORD=... node tests/browser-altcha-csp.mjs
// 会先验证缺少令牌返回 422，再让真实 widget 解题并验证登录返回 200。
// 不自动创建账号、不改数据库；环境未给出凭据时只跑默认夹具，不伪装成登录验收。
import { spawn } from 'node:child_process'
import { createHash } from 'node:crypto'
import { existsSync, mkdirSync, readFileSync, rmSync, writeFileSync } from 'node:fs'
import { createServer } from 'node:http'
import { createServer as createNetServer } from 'node:net'
import { dirname, join } from 'node:path'
import { fileURLToPath } from 'node:url'

const root = dirname(dirname(fileURLToPath(import.meta.url)))
const web = (process.env.SFORUM_WEB_BASE_URL || 'http://127.0.0.1:3000').replace(/\/+$/, '')
const login = process.env.SFORUM_ALTCHA_LOGIN?.trim() || ''
const password = process.env.SFORUM_ALTCHA_PASSWORD || ''
const outputPath = process.env.SFORUM_EVIDENCE_OUTPUT || ''
const evidence = { fixture: {}, live: null }
const failures = []
const fail = message => failures.push(message)

function chromeBinary() {
  if (process.env.SFORUM_CHROME && existsSync(process.env.SFORUM_CHROME)) return process.env.SFORUM_CHROME
  for (const candidate of ['/usr/bin/google-chrome', '/usr/bin/google-chrome-stable', '/opt/google/chrome/chrome', '/usr/bin/chromium', '/usr/bin/chromium-browser']) {
    if (existsSync(candidate)) return candidate
  }
  return ''
}

// PBKDF2/SHA-256 的廉价真 challenge（cost=1、keyPrefix=0，解在 counter=122）；
// 签名不参与前端解题，widget 也不验证签名。只测浏览器 Worker/CSP，不替代服务端验签测试。
function makeChallenge() {
  const parameters = {
    algorithm: 'PBKDF2/SHA-256',
    nonce: createHash('sha256').update('sforum-altcha-csp').digest('hex'),
    maxnumber: 65536,
    salt: createHash('sha256').update('sforum-altcha-salt').digest('hex'),
    keyPrefix: '0',
    keyLength: 32,
    cost: 1,
  }
  return { parameters, signature: 'fixture' }
}

const INIT_SCRIPT = `(() => {
  window.__altchaCspViolations = []
  document.addEventListener('securitypolicyviolation', event => {
    window.__altchaCspViolations.push({ directive: event.effectiveDirective, blockedURI: event.blockedURI })
  }, true)
})()`

const WIDGET_STATE = `document.querySelector('altcha-widget')?.getState?.() || 'missing'`
const MEASURE = `(() => ({
  state: ${WIDGET_STATE},
  violations: window.__altchaCspViolations || [],
}))()`

async function launchChrome(binary) {
  const profile = `/tmp/sforum-altcha-csp-${Date.now()}-${Math.random().toString(16).slice(2)}`
  mkdirSync(profile, { recursive: true })
  const port = await new Promise((resolve, reject) => {
    const listener = createNetServer()
    listener.once('error', reject)
    listener.listen(0, '127.0.0.1', () => {
      const { port } = listener.address()
      listener.close(error => error ? reject(error) : resolve(port))
    })
  })
  const child = spawn(binary, [
    '--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`,
    '--no-first-run', '--no-default-browser-check', '--disable-gpu', '--disable-background-networking',
    '--disable-component-update', '--disable-default-apps', '--disable-extensions', '--disable-sync',
    '--no-proxy-server', '--metrics-recording-only', '--disable-dev-shm-usage', 'about:blank',
  ], { stdio: 'ignore' })
  try {
    for (let attempt = 0; attempt < 120; attempt++) {
      try {
        if ((await fetch(`http://127.0.0.1:${port}/json/version`)).ok) return { child, port, profile }
      } catch { /* Chrome 尚未就绪 */ }
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    throw new Error('Chrome did not expose CDP')
  } catch (error) {
    child.kill('SIGKILL')
    rmSync(profile, { recursive: true, force: true })
    throw error
  }
}

async function connect(port) {
  const target = await (await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' })).json()
  const socket = new WebSocket(target.webSocketDebuggerUrl)
  await new Promise((resolve, reject) => {
    socket.addEventListener('open', resolve, { once: true })
    socket.addEventListener('error', reject, { once: true })
  })
  let nextId = 1
  const pending = new Map()
  socket.addEventListener('message', event => {
    const message = JSON.parse(event.data)
    if (message.id && pending.has(message.id)) {
      const { resolve, reject } = pending.get(message.id)
      pending.delete(message.id)
      if (message.error) reject(new Error(message.error.message))
      else resolve(message.result)
    }
  })
  const send = (method, params = {}) => new Promise((resolve, reject) => {
    const id = nextId++
    pending.set(id, { resolve, reject })
    socket.send(JSON.stringify({ id, method, params }))
  })
  const evaluate = async expression => {
    const result = await send('Runtime.evaluate', { expression, returnByValue: true, awaitPromise: true })
    if (result.exceptionDetails) throw new Error(result.exceptionDetails.exception?.description || result.exceptionDetails.text)
    return result.result.value
  }
  await send('Page.enable')
  await send('Runtime.enable')
  return { socket, send, evaluate }
}

async function waitForWidget(client) {
  for (let attempt = 0; attempt < 100; attempt++) {
    if (await client.evaluate(`Boolean(document.querySelector('altcha-widget'))`)) return
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error('ALTCHA widget did not render')
}

async function waitForSelector(client, selector) {
  for (let attempt = 0; attempt < 150; attempt++) {
    if (await client.evaluate(`Boolean(document.querySelector(${JSON.stringify(selector)}))`)) return
    await new Promise(resolve => setTimeout(resolve, 100))
  }
  throw new Error(`page did not render ${selector}; url=${await client.evaluate('location.href')}`)
}

async function solveWidget(client) {
  const state = await client.evaluate(`(async () => {
    const widget = document.querySelector('altcha-widget')
    if (!widget) return 'missing'
    await widget.verify()
    return widget.getState()
  })()`)
  if (state !== 'verified') {
    const measured = await client.evaluate(MEASURE)
    throw new Error(`ALTCHA did not verify: ${JSON.stringify(measured)}`)
  }
}

async function fixtureGate(binary) {
  const bundle = readFileSync(join(root, 'apps/web/node_modules/altcha/dist/main/altcha.js'))
  const challenge = JSON.stringify(makeChallenge())
  const server = createServer((request, response) => {
    if (request.url === '/altcha.js') {
      response.writeHead(200, { 'content-type': 'text/javascript', 'cache-control': 'no-store' })
      response.end(bundle)
      return
    }
    if (request.url === '/challenge') {
      response.writeHead(200, { 'content-type': 'application/json', 'cache-control': 'no-store' })
      response.end(challenge)
      return
    }
    const broken = request.url === '/broken'
    const workerSrc = broken ? "worker-src 'self'" : "worker-src 'self' blob:"
    response.writeHead(200, {
      'content-type': 'text/html; charset=utf-8',
      'cache-control': 'no-store',
      'content-security-policy': `default-src 'none'; script-src 'self'; connect-src 'self'; style-src 'self' 'unsafe-inline'; ${workerSrc}`,
    })
    response.end(`<!doctype html><html><body><script src="/altcha.js"></script><altcha-widget workers="1" challenge="/challenge" configuration='{"minDuration":0}'></altcha-widget></body></html>`)
  })
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve))
  const base = `http://127.0.0.1:${server.address().port}`
  const { child, port, profile } = await launchChrome(binary)
  let client
  try {
    client = await connect(port)
    await client.send('Page.addScriptToEvaluateOnNewDocument', { source: INIT_SCRIPT })
    await client.send('Page.navigate', { url: `${base}/broken` })
    await waitForWidget(client)
    try { await solveWidget(client) } catch { /* 旧策略下必须失败，下面断言具体状态和违规来源 */ }
    const broken = await client.evaluate(MEASURE)
    evidence.fixture.broken = broken
    if (broken.state !== 'error') fail(`self-only fixture must put ALTCHA in error, got ${broken.state}`)
    if (!broken.violations.some(violation => violation.directive === 'worker-src' && violation.blockedURI === 'blob')) {
      fail(`self-only fixture did not capture the blob worker violation: ${JSON.stringify(broken.violations)}`)
    }

    await client.send('Page.navigate', { url: `${base}/fixed` })
    await waitForWidget(client)
    await solveWidget(client)
    const fixed = await client.evaluate(MEASURE)
    evidence.fixture.fixed = fixed
    if (fixed.state !== 'verified') fail(`blob-allowed fixture must verify, got ${fixed.state}`)
    if (fixed.violations.length) fail(`blob-allowed fixture had violations: ${JSON.stringify(fixed.violations)}`)
  } finally {
    client?.socket.close()
    child.kill('SIGKILL')
    await new Promise(resolve => server.close(resolve))
    rmSync(profile, { recursive: true, force: true })
  }
}

async function liveLoginGate(binary) {
  const { child, port, profile } = await launchChrome(binary)
  let client
  try {
    client = await connect(port)
    await client.send('Page.addScriptToEvaluateOnNewDocument', { source: INIT_SCRIPT })
    await client.send('Page.navigate', { url: `${web}/login` })
    await waitForSelector(client, '#login-input')
    for (let attempt = 0; attempt < 150; attempt++) {
      if (await client.evaluate(`Boolean(document.querySelector('#__nuxt')?.__vue_app__)`)) break
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    const typeInto = async (selector, value) => {
      await client.evaluate(`document.querySelector(${JSON.stringify(selector)}).focus()`)
      await client.send('Input.insertText', { text: value })
    }
    await typeInto('#login-input', login)
    await typeInto('#password-input', password)
    await client.evaluate(`(() => {
      window.__sforumLoginRequests = []
      window.__sforumAltchaEvents = []
      const widget = document.querySelector('altcha-widget')
      widget?.addEventListener('statechange', event => window.__sforumAltchaEvents.push(event.detail))
      widget?.addEventListener('verified', event => window.__sforumAltchaEvents.push({ verified: true, payload: event.detail?.payload || '' }))
      // 只移除 ALTCHA 原生 checkbox 的 required，让 requestSubmit(真实 submitter)
      // 能走到 API；Nuxt/Vue 与 ALTCHA 的 submit 捕获/冒泡路径仍然完整执行。
      const checkbox = widget?.querySelector('input[type=checkbox]')
      if (checkbox) checkbox.required = false
      const originalFetch = window.fetch
      window.fetch = async (...args) => {
        const [url, options] = args
        const isLogin = new URL(String(url), location.href).href === ${JSON.stringify(`${web}/api/v1/auth/login`)} && options?.method === 'POST'
        const body = typeof options?.body === 'string' ? options.body : JSON.stringify(options?.body || null)
        if (isLogin) window.__sforumLoginRequests.push({ body, status: null, responseReason: '' })
        const response = await originalFetch(...args)
        if (isLogin) {
          window.__sforumLoginRequests.at(-1).status = response.status
          window.__sforumLoginRequests.at(-1).responseReason = (await response.clone().json()).data?.reason || ''
        }
        return response
      }
    })()`)
    const submit = () => client.evaluate(`(() => {
      const form = document.querySelector('form')
      const button = [...form.querySelectorAll('button')].find(element => element.type === 'submit')
      // 使用真实 submitter 走浏览器提交路径（含 capture/bubble 与 preventDefault）；
      // 原生 required 已单独处理，不伪造 DOM submit 事件。
      form.requestSubmit(button)
    })()`)
    const loginResponses = async () => {
      const loginRequests = await client.evaluate('window.__sforumLoginRequests || []')
      return loginRequests.map(request => {
        let verification = null
        try { verification = JSON.parse(request.body || '{}').humanVerification || null } catch { /* request body 尚不可读 */ }
        return {
          status: request.status,
          humanVerification: Boolean(verification),
          token: verification?.token || '',
          reason: request.responseReason,
        }
      })
    }

    // 第一次提交故意不带验证码：证明 API 仍然权威要求人机验证（不能被 CSP 修复绕过）。
    await submit()
    await new Promise(resolve => setTimeout(resolve, 500))
    let missingStatus
    for (let attempt = 0; attempt < 100; attempt++) {
      const submitted = await loginResponses()
      if (submitted.length && submitted[0].status) { missingStatus = submitted[0].status; break }
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    if (missingStatus !== 422) fail(`login without ALTCHA must return 422, got ${missingStatus}`)
    if ((await loginResponses())[0]?.token) fail('first login unexpectedly carried an ALTCHA token')

    // login_risk.always=off 时，widget 由服务端 422 触发；always=on 时已经在页面上。
    await waitForWidget(client)
    await solveWidget(client)
    const solved = await client.evaluate(MEASURE)
    if (solved.violations.length) fail(`live ALTCHA had CSP violations: ${JSON.stringify(solved.violations)}`)
    const widgetEvents = await client.evaluate('window.__sforumAltchaEvents || []')
    const verifiedEvent = widgetEvents.find(event => event.verified === true)
    if (!verifiedEvent?.payload) fail('ALTCHA widget did not emit a verified event with payload')
    await submit()
    await new Promise(resolve => setTimeout(resolve, 500))
    let submitted
    for (let attempt = 0; attempt < 150; attempt++) {
      submitted = await loginResponses()
      if (submitted.length >= 2 && submitted[1].status) break
      await new Promise(resolve => setTimeout(resolve, 100))
    }
    if (submitted?.[1]?.status !== 200) fail(`verified login must return 200, got ${JSON.stringify(submitted?.[1] || null)}`)
    if (submitted?.[1]?.token !== verifiedEvent?.payload) fail('verified login did not submit the fresh widget payload')
    const session = await client.evaluate(`(async () => {
      const response = await fetch('/api/v1/auth/session')
      return response.status
    })()`)
    if (session !== 200) fail(`authenticated session endpoint returned ${session}`)
    evidence.live = {
      missingVerification: { status: submitted?.[0]?.status ?? missingStatus, reason: submitted?.[0]?.reason || '' },
      verifiedLogin: { status: submitted?.[1]?.status, payloadMatchesWidget: submitted?.[1]?.token === verifiedEvent?.payload },
      sessionStatus: session,
      widget: solved,
    }
  } finally {
    client?.socket.close()
    child.kill('SIGKILL')
    rmSync(profile, { recursive: true, force: true })
  }
}

const binary = chromeBinary()
if (!binary) {
  fail('no Chrome/Chromium binary found; install Chrome to run the ALTCHA CSP gate')
} else if (Boolean(login) !== Boolean(password)) {
  fail('SFORUM_ALTCHA_LOGIN and SFORUM_ALTCHA_PASSWORD must be supplied together')
} else {
  await fixtureGate(binary)
  if (login && password) await liveLoginGate(binary)
  else console.log('  live login skipped: set SFORUM_ALTCHA_LOGIN and SFORUM_ALTCHA_PASSWORD for the authenticated flow')
}
if (outputPath) writeFileSync(outputPath, `${JSON.stringify({ evidence, failures }, null, 2)}\n`)
for (const failure of failures) console.error(`  FAIL ${failure}`)
if (!failures.length) console.log('  ALTCHA CSP gate passed: self-only fixture rejected, blob worker verified' + (evidence.live ? ', live login 422→200' : ''))
process.exitCode = failures.length ? 1 : 0
