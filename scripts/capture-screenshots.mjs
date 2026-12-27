// Takes the screenshots of the guide from the demo mode, so they always show
// made-up data and the current interface.
//
//   go build -o build/demo/xkeen-panel-demo .      (after the frontend build)
//   node scripts/capture-screenshots.mjs --demo build/demo/xkeen-panel-demo --browser <chrome or edge> [--only name,name]
//
// Needs Node 22+ (built-in WebSocket) and any Chromium-based browser. The demo
// listens on 127.0.0.1:3300; nothing leaves this computer.
import { spawn } from 'node:child_process'
import { mkdtempSync, mkdirSync, rmSync, writeFileSync } from 'node:fs'
import { tmpdir } from 'node:os'
import { join, resolve } from 'node:path'

const args = Object.fromEntries(process.argv.slice(2).reduce((pairs, value, index, all) => value.startsWith('--') ? [...pairs, [value.slice(2), all[index + 1]]] : pairs, []))
const demo = resolve(args.demo ?? 'build/demo/xkeen-panel-demo')
const browser = args.browser ?? process.env.BROWSER
const out = resolve(args.out ?? 'docs/screenshots')
const only = args.only ? args.only.split(',') : null
if (!browser) {
    console.error('Pass --browser <path to chrome or edge>')
    process.exit(2)
}

const wide = [1280, 720], tall = [1440, 1360], phone = [375, 812]
// click: the visible text of a button or link; scroll: the text of a heading to bring into view.
// theme: the look of the panel; hour: the time of day its picture shows.
// sheet: several such pages on one picture, two in a row.
const shots = [
    { file: 'overview', core: 'mihomo', path: '/', size: wide },
    { file: 'servers', core: 'mihomo', path: '/servers', size: wide, steps: [{ click: 'Автовыбор ·' }] },
    { file: 'all-servers', core: 'mihomo', path: '/servers', size: wide, steps: [{ click: 'Все серверы ·' }] },
    { file: 'sources', core: 'mihomo', path: '/servers?sources=1', size: wide },
    { file: 'multipools', core: 'mihomo', path: '/servers', size: wide, steps: [{ click: 'Все серверы ·' }, { click: 'Мультипулы' }] },
    { file: 'services', core: 'mihomo', path: '/services', size: tall },
    { file: 'service-picker', core: 'mihomo', path: '/services', size: [1280, 900], steps: [{ scroll: 'YouTube' }, { click: 'Маршрут · YouTube' }, { click: 'Пулы подписок' }] },
    { file: 'ai-route-warning', core: 'mihomo', path: '/services', size: tall, steps: [{ click: 'Маршрут · Claude' }, { click: 'Северный ветер' }, { click: 'Франкфурт' }], settle: 1200 },
    { file: 'custom-service', core: 'mihomo', path: '/services', size: wide, steps: [{ click: 'Свой сервис' }] },
    { file: 'devices', core: 'mihomo', path: '/devices', size: wide },
    { file: 'exclusions', core: 'mihomo', path: '/exclusions', size: wide },
    { file: 'journal', core: 'mihomo', path: '/journal?src=recent', size: tall },
    { file: 'history-settings', core: 'mihomo', path: '/journal?settings=1', size: tall },
    { file: 'diagnostics', core: 'mihomo', path: '/diagnostics', size: tall },
    { file: 'settings', core: 'mihomo', path: '/settings', size: wide },
    { file: 'exit-proxy', core: 'mihomo', path: '/settings/exit-proxy', size: tall },
    { file: 'protection', core: 'mihomo', path: '/settings/protection', size: wide },
    { file: 'components', core: 'mihomo', path: '/settings/components', size: tall },
    { file: 'security', core: 'mihomo', path: '/settings/security', size: wide },
    { file: 'transfer', core: 'mihomo', path: '/settings/transfer', size: wide },
    { file: 'recommended', core: 'mihomo', path: '/settings/recommended', size: wide },
    { file: 'updates', core: 'mihomo', path: '/settings/update', size: wide },
    { file: 'access', core: 'mihomo', path: '/settings/access', size: wide },
    { file: 'mobile', core: 'mihomo', path: '/', size: phone, mobile: true },
    { file: 'xray-routing', core: 'xray', path: '/settings/protection', size: wide },
    { file: 'ports', core: 'xray', path: '/exclusions', size: wide, steps: [{ click: 'Полный обход VPN' }] },
    { file: 'appearance', core: 'mihomo', path: '/settings/appearance', size: tall },
    { file: 'theme-pass', core: 'mihomo', path: '/', size: [1280, 860], theme: 'pass', hour: 11, settle: 1900 },
    { file: 'themes', core: 'mihomo', path: '/', size: [1280, 860], sheet: [
        { theme: 'space', hour: 12, settle: 5000 }, { theme: 'blizzard', hour: 21, settle: 3000 },
        { theme: 'holiday', hour: 19, settle: 4400 }, { theme: 'space', steps: [{ click: 'Серверы' }], settle: 7000 },
        { theme: 'pass', hour: 15, settle: 6000 }, { theme: 'pixel', hour: 11, steps: [{ click: 'Диагностика' }], settle: 3600 },
        { theme: 'skyrim', path: '/services', steps: [{ click: 'Главная' }], settle: 6500 }, { theme: 'cyberpunk', steps: [{ click: 'Устройства' }], settle: 3600 },
        { theme: 'steampunk', hour: 17, steps: [{ click: 'Диагностика' }], settle: 3600 }, { theme: 'steel', path: '/services', steps: [{ click: 'Главная' }], settle: 6500 },
        { theme: 'princess', hour: 12, settle: 5000 }, { theme: 'matte', path: '/services', steps: [{ click: 'Главная' }], settle: 6500 },
        { theme: 'glossy', steps: [{ click: 'Устройства' }], settle: 3600 }, { theme: 'light', hour: 10, settle: 5000 },
    ] },
    // notifications.jpg and wizard.jpg need a browser with push support and an
    // unfinished setup; the demo has neither, so those two are kept as they are.
    { file: 'geobases', core: 'xray', path: '/settings/components', size: wide, steps: [{ scroll: 'Источники геобаз' }] },
]

const sleep = ms => new Promise(done => setTimeout(done, ms))
const port = 9333

async function until(check, what) {
    for (let attempt = 0; attempt < 60; attempt++) {
        try {
            if (await check()) return
        } catch { /* not up yet */ }
        await sleep(250)
    }
    throw new Error('timed out waiting for ' + what)
}

function connect(url) {
    const socket = new WebSocket(url)
    const waiting = new Map()
    let next = 0
    socket.addEventListener('message', event => {
        const message = JSON.parse(event.data)
        const pending = waiting.get(message.id)
        if (!pending) return
        waiting.delete(message.id)
        if (message.error) pending.reject(new Error(message.error.message))
        else pending.resolve(message.result)
    })
    const send = (method, params = {}) => new Promise((resolve, reject) => {
        const id = ++next
        waiting.set(id, { resolve, reject })
        socket.send(JSON.stringify({ id, method, params }))
    })
    return new Promise((ready, failed) => {
        socket.addEventListener('open', () => ready({ send, close: () => socket.close() }))
        socket.addEventListener('error', () => failed(new Error('browser connection failed')))
    })
}

// Finds what a person would click: the innermost button, link or summary with this text.
const clicker = text => `(() => {
    const wanted = ${JSON.stringify(text)}
    // An open dialog covers the page: what is clicked next is inside it.
    const dialogs = document.querySelectorAll('[role=dialog], [role=alertdialog]')
    const scope = dialogs.length ? dialogs[dialogs.length - 1] : document
    const all = [...scope.querySelectorAll('button, a, summary, [role=button], [role=option], li')]
    const found = all.filter(el => (el.getAttribute('aria-label') || el.textContent || '').includes(wanted) && el.offsetParent !== null)
        // A probe's accessible name includes the server or subscription it checks.
        // Prefer the route button over its neighboring gauge for the same name.
        .sort((a, b) => Number(b.hasAttribute('data-route-choice')) - Number(a.hasAttribute('data-route-choice'))
            || a.textContent.length - b.textContent.length)[0]
    if (!found) return false
    found.scrollIntoView({ block: 'center' })
    found.click()
    return true
})()`
const scroller = text => `(() => {
    const found = [...document.querySelectorAll('h1, h2, h3')].find(el => el.textContent.includes(${JSON.stringify(text)}))
    if (!found) return false
    found.scrollIntoView({ block: 'start' })
    window.scrollBy(0, -24)
    return true
})()`

async function picture(shot) {
    const created = await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' }).then(response => response.json())
    const page = await connect(created.webSocketDebuggerUrl)
    try {
        const [width, height] = shot.size
        await page.send('Page.enable')
        await page.send('Runtime.enable')
        await page.send('Emulation.setDeviceMetricsOverride', { width, height, deviceScaleFactor: 1, mobile: !!shot.mobile })
        const storage = Object.entries({ ...shot.storage, ...(shot.theme && { 'xkeen-theme': shot.theme }) }).map(([key, value]) => `localStorage.setItem(${JSON.stringify(key)}, ${JSON.stringify(value)});`).join('')
        // Tabs share the storage: what one picture has chosen must not reach the next.
        const clock = shot.hour === undefined ? '' : `Date.prototype.getHours = () => ${shot.hour};`
        await page.send('Page.addScriptToEvaluateOnNewDocument', { source: `${clock} try { localStorage.removeItem('xkeen-theme'); ${storage} } catch {}` })
        await page.send('Page.navigate', { url: `http://127.0.0.1:3300${shot.path}` })
        await until(async () => (await page.send('Runtime.evaluate', { expression: 'document.readyState === "complete" && !!document.querySelector("main, h1")', returnByValue: true })).result.value, shot.file)
        await sleep(1600)
        for (const step of shot.steps ?? []) {
            const expression = step.click ? clicker(step.click) : scroller(step.scroll)
            const done = (await page.send('Runtime.evaluate', { expression, returnByValue: true })).result.value
            if (!done) throw new Error(`${shot.file}: nothing to ${step.click ? 'click' : 'scroll to'} for "${step.click ?? step.scroll}"`)
            await sleep(700)
        }
        await sleep(shot.settle ?? 400)
        return (await page.send('Page.captureScreenshot', { format: 'jpeg', quality: shot.quality ?? 86 })).data
    } finally {
        page.close()
        await fetch(`http://127.0.0.1:${port}/json/close/${created.id}`).catch(() => {})
    }
}

// Lays the pages out two in a row, each at half its size.
async function sheet(shot) {
    const pages = []
    for (const item of shot.sheet) pages.push(await picture({ ...shot, ...item, quality: 95 }))
    const [width, height] = shot.size, gap = 12, half = width / 2, rows = Math.ceil(pages.length / 2)
    const created = await fetch(`http://127.0.0.1:${port}/json/new?about:blank`, { method: 'PUT' }).then(response => response.json())
    const page = await connect(created.webSocketDebuggerUrl)
    try {
        const size = { width: width + gap, height: Math.round(rows * (height / 2) + (rows - 1) * gap) }
        await page.send('Emulation.setDeviceMetricsOverride', { ...size, deviceScaleFactor: 1, mobile: false })
        const images = pages.map(data => `<img width="${half}" height="${height / 2}" src="data:image/jpeg;base64,${data}">`).join('')
        const html = `<body style="margin:0;background:#fff;display:grid;grid-template-columns:repeat(2,${half}px);gap:${gap}px">${images}</body>`
        await page.send('Runtime.evaluate', { expression: `document.documentElement.innerHTML = ${JSON.stringify(html)}; Promise.all([...document.images].map(image => image.decode()))`, awaitPromise: true })
        return (await page.send('Page.captureScreenshot', { format: 'jpeg', quality: 84 })).data
    } finally {
        page.close()
        await fetch(`http://127.0.0.1:${port}/json/close/${created.id}`).catch(() => {})
    }
}

async function capture(shot) {
    writeFileSync(join(out, shot.file + '.jpg'), Buffer.from(await (shot.sheet ? sheet(shot) : picture(shot)), 'base64'))
    console.log('saved', shot.file + '.jpg', shot.size.join('x'))
}

mkdirSync(out, { recursive: true })
const profile = mkdtempSync(join(tmpdir(), 'xkeen-shots-'))
const chrome = spawn(browser, ['--headless=new', `--remote-debugging-port=${port}`, `--user-data-dir=${profile}`, '--no-first-run', '--disable-extensions', '--hide-scrollbars', '--force-dark-mode', '--lang=ru', 'about:blank'], { stdio: 'ignore' })
let failed = false
try {
    await until(() => fetch(`http://127.0.0.1:${port}/json/version`).then(response => response.ok), 'the browser')
    for (const core of ['mihomo', 'xray']) {
        const wanted = shots.filter(shot => shot.core === core && (!only || only.includes(shot.file)))
        if (wanted.length === 0) continue
        const server = spawn(demo, ['-demo'], { stdio: 'ignore', env: { ...process.env, XKEEN_DEMO_CORE: core } })
        try {
            await until(() => fetch('http://127.0.0.1:3300/api/status').then(response => response.ok), 'the demo')
            for (const shot of wanted) {
                try {
                    await capture(shot)
                } catch (error) {
                    failed = true
                    console.error('FAILED', shot.file, error.message)
                }
            }
        } finally {
            server.kill()
            await sleep(600)
        }
    }
} finally {
    chrome.kill()
    await sleep(500)
    try { rmSync(profile, { recursive: true, force: true }) } catch { /* the browser may still hold a file */ }
}
process.exit(failed ? 1 : 0)
