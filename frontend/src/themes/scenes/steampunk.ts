import { clamp, dense, drawFlag, fbm, glow, hash, keep, lerp, linear, random, sheet, TAU, tripTime, type Ctx, type Info, type Scene } from './kit'

// The workshop of an airship postman: a panorama window with the port behind
// it, gauges that show the real load, and a machine room under the floor.

const BRASS: [number, string][] = [[0, '#f6dc9c'], [0.3, '#cf9c4e'], [0.55, '#8c5f28'], [0.8, '#c08d42'], [1, '#6a4418']]

function gearPath(teeth: number, outer: number, inner: number, hub: number, holes: number) {
    const path = new Path2D()
    const step = TAU / teeth
    for (let i = 0; i < teeth; i++) for (const [a, r] of [[-0.29, inner], [-0.17, outer], [0.17, outer], [0.29, inner]]) {
        const angle = (i + a) * step
        path[i || a !== -0.29 ? 'lineTo' : 'moveTo'](Math.cos(angle) * r, Math.sin(angle) * r)
    }
    path.closePath()
    const middle = (inner + hub) / 2 - 1, wide = (inner - hub) / 2 - 5
    for (let i = 0; i < holes; i++) { const a = (i / holes) * TAU; path.moveTo(Math.cos(a) * middle + wide, Math.sin(a) * middle); path.arc(Math.cos(a) * middle, Math.sin(a) * middle, wide, 0, TAU, true) }
    path.moveTo(hub * 0.4, 0); path.arc(0, 0, hub * 0.4, 0, TAU, true)
    return path
}

function gearSheet(teeth: number, outer: number, colours: [string, string], k: number, holes = 5) {
    const inner = outer - 11, hub = outer * 0.24
    return sheet((outer * 2 + 8) * k, (outer * 2 + 8) * k, ctx => {
        ctx.setTransform(k, 0, 0, k, (outer + 4) * k, (outer + 4) * k)
        const path = gearPath(teeth, outer, inner, hub, holes)
        ctx.fillStyle = linear(ctx, -outer, -outer, outer, outer, [[0, colours[0]], [1, colours[1]]])
        ctx.fill(path, 'evenodd'); ctx.strokeStyle = '#150c05'; ctx.lineWidth = 1.6; ctx.stroke(path)
        ctx.strokeStyle = 'rgb(255 226 160 / 0.28)'; ctx.lineWidth = 1.2
        for (const r of [inner - 4, hub + 2]) { ctx.beginPath(); ctx.arc(0, 0, r, 0, TAU); ctx.stroke() }
        for (let i = 0; i < 6; i++) { const a = (i / 6) * TAU; ctx.fillStyle = '#2a1808'; ctx.beginPath(); ctx.arc(Math.cos(a) * hub * 0.7, Math.sin(a) * hub * 0.7, 1.4, 0, TAU); ctx.fill() }
    })
}

function rivet(ctx: Ctx, x: number, y: number, r = 2.6) {
    ctx.fillStyle = '#1a0f06'; ctx.beginPath(); ctx.arc(x + 0.4, y + 0.8, r + 0.5, 0, TAU); ctx.fill()
    const g = ctx.createRadialGradient(x - r * 0.35, y - r * 0.4, 0, x, y, r)
    g.addColorStop(0, '#ffe9b8'); g.addColorStop(0.5, '#c99347'); g.addColorStop(1, '#6b4419')
    ctx.fillStyle = g; ctx.beginPath(); ctx.arc(x, y, r, 0, TAU); ctx.fill()
}

/** An airship seen from the side; `s` is half of its length. */
function airship(ctx: Ctx, x: number, y: number, s: number, way: number, t: number, coat: [string, string], flag = '') {
    ctx.save()
    ctx.translate(x, y); ctx.scale(way, 1)
    const r = s * 0.32
    ctx.strokeStyle = '#2a1608'; ctx.lineWidth = Math.max(0.5, s * 0.012)
    for (const dx of [-0.34, -0.12, 0.12, 0.34]) { ctx.beginPath(); ctx.moveTo(dx * s, r * 0.8); ctx.lineTo(dx * s * 0.72, r * 1.42); ctx.stroke() }
    // Tail fins behind the balloon.
    ctx.fillStyle = linear(ctx, 0, -r * 1.3, 0, r, [[0, coat[0]], [1, coat[1]]])
    ctx.beginPath(); ctx.moveTo(-s * 0.62, -r * 0.5); ctx.lineTo(-s * 1.08, -r * 1.2); ctx.lineTo(-s * 1.02, -r * 0.1); ctx.lineTo(-s * 1.1, r * 0.95); ctx.lineTo(-s * 0.62, r * 0.45); ctx.closePath(); ctx.fill(); ctx.stroke()
    const hull = new Path2D()
    hull.moveTo(-s * 0.98, 0); hull.bezierCurveTo(-s * 0.7, -r * 1.12, -s * 0.1, -r * 1.18, s * 0.38, -r); hull.bezierCurveTo(s * 0.8, -r * 0.8, s, -r * 0.3, s, 0); hull.bezierCurveTo(s, r * 0.3, s * 0.8, r * 0.8, s * 0.38, r); hull.bezierCurveTo(-s * 0.1, r * 1.18, -s * 0.7, r * 1.12, -s * 0.98, 0)
    ctx.fillStyle = linear(ctx, 0, -r * 1.1, 0, r * 1.1, [[0, '#ffe2ae'], [0.16, coat[0]], [0.7, coat[1]], [1, '#2c1408']])
    ctx.fill(hull)
    ctx.save(); ctx.clip(hull)
    ctx.strokeStyle = 'rgb(50 22 8 / 0.5)'; ctx.lineWidth = Math.max(0.6, s * 0.012)
    for (let i = -4; i <= 4; i++) { ctx.beginPath(); ctx.ellipse(0, 0, Math.abs(i) * s * 0.21 + 0.1, r * 1.16, 0, i < 0 ? Math.PI / 2 : -Math.PI / 2, i < 0 ? Math.PI * 1.5 : Math.PI / 2); ctx.stroke() }
    ctx.fillStyle = 'rgb(120 52 24 / 0.75)'; ctx.fillRect(-s, -r * 0.14, s * 2, r * 0.3)
    ctx.fillStyle = 'rgb(255 214 140 / 0.7)'; ctx.fillRect(-s, -r * 0.18, s * 2, Math.max(0.6, r * 0.05)); ctx.fillRect(-s, r * 0.16, s * 2, Math.max(0.6, r * 0.05))
    ctx.restore()
    ctx.fillStyle = '#e8bf74'; ctx.beginPath(); ctx.arc(s * 0.97, 0, r * 0.16, 0, TAU); ctx.fill()
    // The gondola with lit windows and a propeller.
    ctx.fillStyle = linear(ctx, 0, r * 1.3, 0, r * 2, [[0, '#a8672c'], [1, '#3c1f0c']])
    ctx.beginPath(); ctx.moveTo(-s * 0.36, r * 1.36); ctx.lineTo(s * 0.4, r * 1.36); ctx.quadraticCurveTo(s * 0.34, r * 2.02, s * 0.12, r * 2.02); ctx.lineTo(-s * 0.24, r * 2.02); ctx.quadraticCurveTo(-s * 0.36, r * 1.9, -s * 0.36, r * 1.36); ctx.fill(); ctx.stroke()
    ctx.fillStyle = '#ffd98a'
    for (let i = 0; i < 5; i++) ctx.fillRect(-s * 0.26 + i * s * 0.12, r * 1.5, s * 0.07, r * 0.2)
    ctx.save(); ctx.translate(-s * 0.42, r * 1.68); ctx.scale(0.24, 1); ctx.rotate(t * 16)
    ctx.fillStyle = 'rgb(240 205 138 / 0.85)'; for (let i = 0; i < 3; i++) { ctx.rotate(TAU / 3); ctx.beginPath(); ctx.ellipse(0, -r * 0.36, r * 0.12, r * 0.36, 0, 0, TAU); ctx.fill() }
    ctx.restore()
    ctx.restore()
    if (flag) drawFlag(ctx, flag, x - way * s * 1.02, y - r * 1.55, s * 0.34)
}

export default function steampunk(): Scene {
    const port = keep<HTMLCanvasElement>(), frame = keep<HTMLCanvasElement>(), room = keep<HTMLCanvasElement>(), face = keep<HTMLCanvasElement>()
    const wheels = keep<HTMLCanvasElement[]>()

    // In the middle of a pane, so the frame does not cut the clock.
    const tower = (info: Info) => (info.phone ? info.w * 0.86 : info.left - 26 + (Math.floor((info.right - 104 - info.left) / 232) + 0.5) * 232)
    const mast = (info: Info) => (info.phone ? 34 : info.left + 330)

    const paintPort = (info: Info, k: number) => sheet(info.w * k, info.base * k, ctx => {
        ctx.setTransform(k, 0, 0, k, 0, 0)
        const { w, base, phone } = info
        ctx.fillStyle = linear(ctx, 0, 0, 0, base, [[0, '#2c1710'], [0.3, '#5c2f1a'], [0.58, '#a85c2a'], [0.82, '#e8a04c'], [1, '#ffd48a']])
        ctx.fillRect(0, 0, w, base)
        const sun = phone ? w * 0.62 : lerp(info.left, info.right, 0.72)
        glow(ctx, sun, base * 0.82, base * 0.9, [255, 226, 150], 0.75)
        ctx.fillStyle = '#fff2c8'; ctx.beginPath(); ctx.arc(sun, base * 0.82, phone ? 17 : 24, 0, TAU); ctx.fill()
        // Banks of cloud, lit from below.
        for (let i = 0; i < 26; i++) {
            const y = base * lerp(0.26, 0.86, hash(i, 1)), x = hash(i, 2) * w, s = lerp(26, 82, hash(i, 3)) * lerp(0.6, 1.2, y / base)
            for (let j = 0; j < 5; j++) { ctx.save(); ctx.translate(x + (j - 2) * s * 0.55, y + hash(i, j, 4) * 8); ctx.scale(1.5, 0.52); glow(ctx, 0, 0, s * lerp(0.5, 0.9, hash(i, j, 5)), i % 3 ? [150, 74, 40] : [255, 204, 136], 0.3); ctx.restore() }
        }
        // The city: works, domes, a viaduct.
        for (const [seed, tall, colour] of [[3, 0.34, '#9c5a30'], [9, 0.26, '#5e3218'], [15, 0.16, '#2e180c']] as const) {
            const next = random(seed)
            ctx.fillStyle = colour
            for (let x = -30; x < w;) {
                const bw = lerp(24, 74, next()), bh = base * tall * lerp(0.4, 1.1, next()), top = base - bh, kind = next()
                ctx.fillRect(x, top, bw, bh)
                if (kind < 0.25) { ctx.beginPath(); ctx.arc(x + bw / 2, top, bw * 0.4, Math.PI, 0); ctx.fill(); ctx.fillRect(x + bw / 2 - 0.8, top - bw * 0.4 - 11, 1.6, 12) }
                else if (kind < 0.55) for (let i = 0; i < 2; i++) { const cx = x + bw * (0.25 + i * 0.42), ch = lerp(18, 44, next()); ctx.beginPath(); ctx.moveTo(cx - 4.5, top); ctx.lineTo(cx - 3, top - ch); ctx.lineTo(cx + 3, top - ch); ctx.lineTo(cx + 4.5, top); ctx.fill(); ctx.fillRect(cx - 4.4, top - ch - 2, 8.8, 3) }
                else if (kind < 0.8) { ctx.beginPath(); ctx.moveTo(x - 3, top); ctx.lineTo(x + bw / 2, top - bw * 0.36); ctx.lineTo(x + bw + 3, top); ctx.fill() }
                if (seed !== 3) { ctx.fillStyle = 'rgb(255 214 130 / 0.8)'; for (let y = top + 7; y < base - 5; y += 9) for (let i = x + 5; i < x + bw - 5; i += 8) if (next() > 0.7) ctx.fillRect(i, y, 2.6, 3.8); ctx.fillStyle = colour }
                x += bw + next() * 10
            }
        }
        // The clock tower. Its hands are drawn alive.
        const x = tower(info), high = phone ? base * 0.42 : base * 0.6
        ctx.fillStyle = linear(ctx, x - 20, 0, x + 20, 0, [[0, '#7a4522'], [0.5, '#4c2812'], [1, '#231106']])
        ctx.fillRect(x - 17, base - high, 34, high)
        ctx.fillStyle = '#231106'; ctx.beginPath(); ctx.moveTo(x - 23, base - high); ctx.lineTo(x, base - high - 40); ctx.lineTo(x + 23, base - high); ctx.fill(); ctx.fillRect(x - 0.9, base - high - 58, 1.8, 20)
        ctx.fillStyle = '#c08d42'; ctx.fillRect(x - 21, base - high - 1, 42, 3); ctx.fillRect(x - 19, base - high + 42, 38, 2.4)
        for (let i = 0; i < 3; i++) { ctx.fillStyle = 'rgb(255 214 130 / 0.9)'; ctx.beginPath(); ctx.arc(x, base - high + 58 + i * 18, 3.4, Math.PI, 0); ctx.fillRect(x - 3.4, base - high + 58 + i * 18, 6.8, 6); ctx.fill() }
        glow(ctx, x, base - high + 21, 34, [255, 220, 140], 0.6)
        ctx.fillStyle = linear(ctx, x - 17, base - high, x + 17, base - high + 40, BRASS); ctx.beginPath(); ctx.arc(x, base - high + 21, 16.5, 0, TAU); ctx.fill()
        ctx.fillStyle = '#fff3d0'; ctx.beginPath(); ctx.arc(x, base - high + 21, 13.6, 0, TAU); ctx.fill()
        ctx.fillStyle = '#3c1f0c'; for (let i = 0; i < 12; i++) { ctx.save(); ctx.translate(x, base - high + 21); ctx.rotate((i / 12) * TAU); ctx.fillRect(-0.6, -12.6, 1.2, i % 3 ? 2 : 3.6); ctx.restore() }
        // The mooring mast on the home side.
        const m = mast(info)
        ctx.strokeStyle = '#231106'; ctx.lineWidth = 2; ctx.beginPath(); ctx.moveTo(m - 11, base); ctx.lineTo(m, base * 0.5); ctx.lineTo(m + 11, base); ctx.stroke(); ctx.lineWidth = 1
        for (let i = 0; i < 6; i++) { const y = lerp(base, base * 0.5, i / 6), a = 11 * (1 - i / 6); ctx.beginPath(); ctx.moveTo(m - a, y); ctx.lineTo(m + a * 0.84, lerp(base, base * 0.5, (i + 1) / 6)); ctx.moveTo(m + a, y); ctx.lineTo(m - a * 0.84, lerp(base, base * 0.5, (i + 1) / 6)); ctx.stroke() }
        // Shade for the title.
        const quiet = ctx.createRadialGradient(info.left + 130, 44, 0, info.left + 130, 44, phone ? 250 : 430)
        quiet.addColorStop(0, 'rgb(26 13 6 / 0.72)'); quiet.addColorStop(1, 'rgb(26 13 6 / 0)')
        ctx.fillStyle = quiet; ctx.fillRect(0, 0, w, base)
    })

    // Iron arches of the window and the brass sill the page hangs from.
    const paintFrame = (info: Info, k: number) => sheet(info.w * k, info.h * k, ctx => {
        ctx.setTransform(k, 0, 0, k, 0, 0)
        const { w, base, phone } = info
        const pane = phone ? w / 2 : 232, from = phone ? 0 : info.left - 26
        ctx.strokeStyle = '#150b05'; ctx.lineWidth = phone ? 5 : 7
        for (let x = from - Math.ceil(from / pane) * pane; x < w + pane; x += pane) {
            ctx.beginPath(); ctx.moveTo(x, base); ctx.lineTo(x, base * 0.3); ctx.stroke()
            ctx.beginPath(); ctx.moveTo(x, base * 0.42); ctx.quadraticCurveTo(x, 0, x + pane / 2, -6); ctx.quadraticCurveTo(x + pane, 0, x + pane, base * 0.42); ctx.stroke()
            ctx.fillStyle = '#150b05'; ctx.beginPath(); ctx.moveTo(x - 3, 0); ctx.lineTo(x + pane / 2, 0); ctx.quadraticCurveTo(x + 4, 4, x, base * 0.4); ctx.quadraticCurveTo(x - 4, 4, x - pane / 2, 0); ctx.fill()
            ctx.strokeStyle = 'rgb(255 214 140 / 0.24)'; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(x - 2.4, base); ctx.lineTo(x - 2.4, base * 0.36); ctx.stroke(); ctx.strokeStyle = '#150b05'; ctx.lineWidth = phone ? 5 : 7
            for (let y = base * 0.44; y < base - 8; y += 26) rivet(ctx, x, y, 1.7)
        }
        const y = base - 15
        ctx.fillStyle = 'rgb(0 0 0 / 0.5)'; ctx.fillRect(0, y + 12, w, 9)
        ctx.fillStyle = linear(ctx, 0, y, 0, y + 14, BRASS); ctx.fillRect(0, y, w, 14)
        ctx.fillStyle = 'rgb(30 14 4 / 0.55)'; ctx.fillRect(0, y + 13, w, 1.4)
        for (let x = 13; x < w; x += 39) rivet(ctx, x, y + 7, 2.2)
    })

    return {
        voice: (info, place) => {
            if (info.tone === 'bad') return 'Гроза на маршруте, дирижабль у мачты, тчк'
            if (info.tone === 'warn') return 'Боковой ветер, держим курс, тчк'
            if (info.tone === 'idle') return 'Ждём депешу с вышки, тчк'
            return [
                place ? `Дирижабль на линии, порт ${place}, груз цел, тчк` : 'Дирижабль на линии, груз цел, тчк',
                'У каждого цеха своя пневмопочта, тчк',
                'Причалы открыты, идём к ближайшему, тчк',
                'Всё записано пером и промокнуто, тчк',
                'Экипаж в сборе, чай горячий, тчк',
                'Этот груз идёт по земле, тчк',
                'Давление в норме, стук в трубе прекратился, тчк',
                'Красный вентиль без нужды не крутить, тчк',
            ][info.page] ?? ''
        },
        tile: () => ({
            size: 320,
            image: sheet(640, 640, ctx => {
                ctx.scale(2, 2)
                for (let i = 0; i < 4; i++) {
                    const x = i * 80
                    ctx.fillStyle = ['#241509', '#28180b', '#211307', '#26160a'][i]; ctx.fillRect(x, 0, 80, 320)
                    for (let n = 0; n < 13; n++) {
                        ctx.strokeStyle = `rgb(${n % 2 ? '255 200 130' : '0 0 0'} / ${0.02 + hash(i, n) * 0.03})`; ctx.lineWidth = 1 + hash(i, n, 2)
                        ctx.beginPath(); const gx = x + 4 + hash(i, n, 3) * 72
                        for (let y = 0; y <= 320; y += 20) ctx.lineTo(gx + Math.sin((y / 320) * TAU + n) * 3, y)
                        ctx.stroke()
                    }
                    ctx.fillStyle = 'rgb(0 0 0 / 0.55)'; ctx.fillRect(x, 0, 1.6, 320); ctx.fillStyle = 'rgb(255 200 130 / 0.05)'; ctx.fillRect(x + 1.6, 0, 1, 320)
                    for (const y of [40, 200]) for (const dx of [10, 70]) rivet(ctx, x + dx, (y + i * 60) % 320, 1.8)
                }
            }),
        }),
        top: {
            fps: 30,
            extra: 12,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, base, phone } = info
                const key = [w, info.h, base, info.left, info.right, k].join()
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(port(key, () => paintPort(info, k)), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, w, base); ctx.clip()
                // Drifting cloud, smoke of the works.
                for (let i = 0; i < 5; i++) { const x = ((hash(i, 11) * w * 1.4 + t * (3 + i)) % (w * 1.4)) - w * 0.2; ctx.save(); ctx.translate(x, base * (0.4 + i * 0.09)); ctx.scale(3.4, 0.7); glow(ctx, 0, 0, 34, [255, 206, 146], 0.17); ctx.restore() }
                for (let i = 0; i < (phone ? 2 : 5); i++) { const sx = (0.12 + i * 0.2) * w; for (let j = 0; j < 6; j++) { const a = (t * 0.05 + j / 6 + i * 0.13) % 1; glow(ctx, sx + a * 60, base * 0.74 - a * base * 0.42, 5 + a * 26, [62, 34, 22], 0.34 * Math.sin(a * Math.PI)) } }
                const tx = tower(info), high = phone ? base * 0.42 : base * 0.6, cy = base - high + 21
                const now = new Date(), minutes = info.still ? info.hour * 60 : now.getHours() * 60 + now.getMinutes()
                ctx.strokeStyle = '#2a1408'; ctx.lineCap = 'round'
                for (const [turn, long, wide] of [[minutes / 720, 7, 2], [minutes / 60, 10.6, 1.3]] as const) { ctx.lineWidth = wide; ctx.beginPath(); ctx.moveTo(tx, cy); ctx.lineTo(tx + Math.sin(turn * TAU) * long, cy - Math.cos(turn * TAU) * long); ctx.stroke() }

                const far = ((t * 5) % (w + 160)) - 80
                airship(ctx, w - far, base * (phone ? 0.6 : 0.34), phone ? 13 : 19, -1, t, ['#c98a5a', '#6a3a20'])
                const a = mast(info), b = tx - (phone ? 46 : 66), s = phone ? 32 : 50
                if (info.tone === 'idle') airship(ctx, a + s * 1.06, base * 0.5 + Math.sin(t * 0.9) * 1.6, s, 1, t * 0.1, ['#e0a45a', '#8a4c22'])
                else if (info.tone === 'bad') {
                    // Storm: the postman waits at the mast.
                    ctx.fillStyle = 'rgb(20 14 20 / 0.5)'; ctx.fillRect(0, 0, w, base)
                    for (let i = 0; i < 9; i++) { ctx.save(); ctx.translate(((i / 9) * w * 1.2 + t * 9) % (w * 1.2) - w * 0.1, base * 0.24 + (i % 3) * 12); ctx.scale(2, 0.8); glow(ctx, 0, 0, 60, [34, 26, 36], 0.75); ctx.restore() }
                    const strike = Math.floor(t * 0.7), flash = (t * 0.7) % 1
                    if (flash < 0.14) { ctx.fillStyle = `rgb(220 225 255 / ${0.4 * (1 - flash / 0.14)})`; ctx.fillRect(0, 0, w, base); ctx.strokeStyle = '#f4f2ff'; ctx.lineWidth = 1.8; ctx.beginPath(); let x = lerp(a + 80, w - 60, hash(strike, 3)); for (let y = base * 0.2; y < base * 0.8; y += 12) { ctx.lineTo(x, y); x += (hash(strike, y) - 0.5) * 22 } ctx.stroke() }
                    airship(ctx, a + s * 1.06, base * 0.5 + Math.sin(t * 1.6) * 2.4, s, 1, t * 0.2, ['#d89a50', '#7a4420'])
                } else {
                    const trip = tripTime(info, 26, 12), phase = (t / trip) % 2, go = phase < 1
                    const u = go ? phase : 2 - phase, soft = u * u * (3 - 2 * u)
                    airship(ctx, lerp(a + s, b, soft), base * (phone ? 0.56 : 0.5) - Math.sin(u * Math.PI) * base * 0.12 + Math.sin(t * 1.1) * 2, s, go ? 1 : -1, t, ['#e0a45a', '#8a4c22'], info.flag)
                    if (info.tone === 'warn' && Math.sin(t * 7) > 0) glow(ctx, tx, base - high - 58, 16, [255, 90, 40], 0.9)
                }
                ctx.restore()
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(frame(key, () => paintFrame(info, k)), 0, 0)
            },
        },
        // Under the floor: a boiler turns a small gear, that one a larger, and so on. The teeth really mesh.
        bottom: {
            fps: 30,
            height: 300,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 74 : 0, floor = h - nav - 14
                const z = phone ? 0.8 : 0.9, bx = phone ? 86 : info.right - 370
                // The machine is measured from the foot of the boiler.
                const machine = (into: Ctx) => { into.translate(bx, floor); into.scale(z, z); into.translate(-bx, -floor) }
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(room([w, h, bx, k].join(), () => sheet(w * k, h * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = linear(inner, 0, 0, 0, h, [[0, 'rgb(12 6 3 / 0)'], [0.4, 'rgb(12 6 3 / 0.72)'], [1, 'rgb(8 4 2 / 0.96)']]); inner.fillRect(0, 0, w, h)
                    const pipe = (points: [number, number][], wide: number) => {
                        for (const [grow, paint] of [[4, '#0d0603'], [0, '#8a4a22'], [-wide * 0.45, '#d88a4c'], [-wide * 0.75, '#ffd0a0']] as const) { inner.strokeStyle = paint; inner.lineWidth = wide + grow; inner.lineJoin = 'round'; inner.beginPath(); points.forEach(([x, y], i) => inner[i ? 'lineTo' : 'moveTo'](x, y)); inner.stroke() }
                        for (const [x, y] of points.slice(1, -1)) { inner.fillStyle = linear(inner, x - wide, y - wide, x + wide, y + wide, BRASS); inner.beginPath(); inner.arc(x, y, wide * 0.78, 0, TAU); inner.fill(); inner.strokeStyle = '#1a0c04'; inner.lineWidth = 1.2; inner.stroke() }
                    }
                    inner.fillStyle = '#1a0e06'; inner.fillRect(0, floor, w, h - floor); inner.fillStyle = 'rgb(255 200 120 / 0.2)'; inner.fillRect(0, floor, w, 1.4)
                    machine(inner)
                    pipe([[bx + 6, floor - 90], [bx + 6, floor - 142], [bx + (w + 20 - bx) / z, floor - 142]], 13)
                    pipe([[bx - (bx + 20) / z, floor - 34], [bx - 78, floor - 34], [bx - 78, floor - 62], [bx - 40, floor - 62]], 11)
                    // The boiler.
                    inner.fillStyle = linear(inner, bx - 52, 0, bx + 64, 0, [[0, '#4a2510'], [0.25, '#c87a3c'], [0.42, '#ffd09a'], [0.62, '#a85c28'], [1, '#2a1206']])
                    inner.beginPath(); inner.moveTo(bx - 52, floor); inner.lineTo(bx - 52, floor - 92); inner.quadraticCurveTo(bx + 6, floor - 134, bx + 64, floor - 92); inner.lineTo(bx + 64, floor); inner.fill()
                    for (const y of [92, 58, 14]) { inner.fillStyle = 'rgb(40 16 4 / 0.75)'; inner.fillRect(bx - 53, floor - y, 118, 5); for (let x = -46; x < 62; x += 13) rivet(inner, bx + x, floor - y + 2.5, 1.7) }
                    inner.fillStyle = '#170a04'; inner.beginPath(); inner.arc(bx + 6, floor - 32, 20, 0, TAU); inner.fill(); inner.strokeStyle = linear(inner, bx - 14, floor - 52, bx + 26, floor - 12, BRASS); inner.lineWidth = 4.6; inner.stroke()
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                machine(ctx)
                const heat = 0.8 + 0.12 * Math.sin(t * 8) + 0.08 * Math.sin(t * 19)
                glow(ctx, bx + 6, floor - 30, 110, [255, 130, 40], 0.34 * heat)
                ctx.save(); ctx.beginPath(); ctx.arc(bx + 6, floor - 32, 17.4, 0, TAU); ctx.clip()
                ctx.fillStyle = '#ff6a1a'; ctx.fillRect(bx - 14, floor - 52, 40, 40)
                for (let i = 0; i < 9; i++) { const a = (t * 1.6 + hash(i, 5)) % 1; ctx.fillStyle = `rgb(255 ${240 - a * 150} ${150 - a * 130} / ${1 - a})`; ctx.beginPath(); ctx.ellipse(bx - 10 + hash(i, 6) * 32 + Math.sin(t * 5 + i) * 2, floor - 14 - a * 34, 6 * (1 - a) + 1, 11 * (1 - a) + 2, 0, 0, TAU); ctx.fill() }
                ctx.fillStyle = '#170a04'; for (let i = -1; i < 2; i++) ctx.fillRect(bx + 5 + i * 9, floor - 52, 2, 40)
                ctx.restore()
                // Gears: every next one turns the other way, faster by the ratio of teeth.
                const [ga, gb, gc] = wheels([k].join(), () => [gearSheet(26, 78, ['#c48a42', '#4c2c10'], k, 6), gearSheet(17, 53, ['#e2b566', '#6a4218'], k), gearSheet(11, 36, ['#8fae96', '#33483a'], k, 4)])
                const gx = bx + 285, gy = floor - 54
                const turn = t * 0.32 * (info.cpu >= 0 ? lerp(0.6, 2.6, info.cpu / 100) : 1)
                const wheel = (image: HTMLCanvasElement, x: number, y: number, r: number, angle: number) => { ctx.save(); ctx.translate(x, y); ctx.fillStyle = 'rgb(0 0 0 / 0.3)'; ctx.rotate(angle); ctx.drawImage(image, -r - 4, -r - 4, r * 2 + 8, r * 2 + 8); ctx.restore() }
                const mesh = (x: number, y: number, r: number, n: number, angle: number, side: number, r2: number, n2: number) => { const d = r + r2 - 9; return [x + Math.cos(side) * d, y + Math.sin(side) * d, side + Math.PI + Math.PI / n2 - ((angle - side) * n) / n2] as const }
                const [x2, y2, a2] = mesh(gx, gy, 78, 26, turn, -2.72, 53, 17)
                const [x3, y3, a3] = mesh(x2, y2, 53, 17, a2, 2.64, 36, 11)
                wheel(gc, x3, y3, 36, a3); wheel(gb, x2, y2, 53, a2); wheel(ga, gx, gy, 78, turn)
                // Steam from the valve.
                for (let i = 0; i < 10; i++) { const a = (t * 0.32 + i / 10) % 1; glow(ctx, bx - 30 + a * 30 + Math.sin(a * 8 + i) * 6, floor - 104 - a * 120, 6 + a * 30, [240, 225, 205], 0.2 * Math.sin(a * Math.PI)) }
            },
        },
        // Three gauges with the real load of the router.
        dial: {
            fps: 24,
            height: 150,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w } = info
                const cx = w / 2
                const gauges = [[cx, 68, 62, info.cpu, 'НАГРУЗКА'], [cx - 72, 118, 28, info.ram, ''], [cx + 72, 118, 28, info.temp, '']] as const
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(face([w, k].join(), () => sheet(w * k, 150 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    for (const [x, y, r, , name] of gauges) {
                        inner.fillStyle = 'rgb(0 0 0 / 0.5)'; inner.beginPath(); inner.arc(x, y + 3, r + 1, 0, TAU); inner.fill()
                        inner.fillStyle = linear(inner, x - r, y - r, x + r, y + r, BRASS); inner.beginPath(); inner.arc(x, y, r, 0, TAU); inner.fill()
                        inner.strokeStyle = '#2a1608'; inner.lineWidth = 1; inner.stroke()
                        const inside = r * 0.84, paper = inner.createRadialGradient(x, y - r * 0.3, 0, x, y, inside)
                        paper.addColorStop(0, '#fff6dc'); paper.addColorStop(1, '#e2c792'); inner.fillStyle = paper; inner.beginPath(); inner.arc(x, y, inside, 0, TAU); inner.fill()
                        inner.strokeStyle = '#b8401c'; inner.lineWidth = r * 0.07; inner.beginPath(); inner.arc(x, y, inside * 0.86, -Math.PI / 2 + 1.35, -Math.PI / 2 + 2.2); inner.stroke()
                        inner.strokeStyle = '#3c1f0c'
                        const ticks = r > 40 ? 40 : 10
                        for (let i = 0; i <= ticks; i++) { const a = -Math.PI / 2 + lerp(-2.2, 2.2, i / ticks), big = i % (r > 40 ? 4 : 5) === 0; inner.lineWidth = big ? 1.6 : 0.7; inner.beginPath(); inner.moveTo(x + Math.cos(a) * inside * 0.93, y + Math.sin(a) * inside * 0.93); inner.lineTo(x + Math.cos(a) * inside * (big ? 0.78 : 0.86), y + Math.sin(a) * inside * (big ? 0.78 : 0.86)); inner.stroke() }
                        if (r > 40) { inner.fillStyle = '#3c1f0c'; inner.textAlign = 'center'; inner.font = '600 9px Georgia, serif'; for (let i = 0; i <= 5; i++) { const a = -Math.PI / 2 + lerp(-2.2, 2.2, i / 5); inner.fillText(String(i * 20), x + Math.cos(a) * inside * 0.63, y + Math.sin(a) * inside * 0.63 + 3) } inner.font = '600 6.5px Georgia, serif'; inner.fillText(name, x, y + inside * 0.32) }
                        for (let i = 0; i < 6; i++) { const a = (i / 6) * TAU + 0.3; rivet(inner, x + Math.cos(a) * r * 0.92, y + Math.sin(a) * r * 0.92, r > 40 ? 1.9 : 1.1) }
                    }
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                gauges.forEach(([x, y, r, value], i) => {
                    const shake = info.still ? 0 : (fbm(t * 1.7, i * 9, 2, 3) - 0.5) * 0.09
                    const a = lerp(-2.2, 2.2, clamp(Math.max(0, value) / 100)) + shake
                    ctx.save(); ctx.translate(x, y); ctx.rotate(a)
                    ctx.fillStyle = 'rgb(0 0 0 / 0.25)'; ctx.fillRect(-0.4, -r * 0.62 + 2, 2.4, r * 0.62)
                    ctx.fillStyle = '#8a1c10'; ctx.beginPath(); ctx.moveTo(-r * 0.035, r * 0.16); ctx.lineTo(0, -r * 0.68); ctx.lineTo(r * 0.035, r * 0.16); ctx.fill()
                    ctx.restore()
                    rivet(ctx, x, y, r * 0.09)
                    ctx.fillStyle = 'rgb(255 255 255 / 0.22)'; ctx.beginPath(); ctx.ellipse(x - r * 0.2, y - r * 0.44, r * 0.46, r * 0.2, -0.5, 0, TAU); ctx.fill()
                })
            },
        },
    }
}
