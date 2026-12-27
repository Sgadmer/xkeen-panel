import { boilers, camp, caravan, drift, FLOAT, forge, furnace, halt, hut, mast, AERIAL, pine, ridge, snag, stop as rest, trestle, VANE, weather, WHEEL, wreck } from './frost'
import { survivor } from '../heroes/survivor'
import { journey } from './journey'
import { clamp, css, hash, keep, lerp, mix, noise, ramp, rgb, seamless, sheet, TAU, type Ctx, type Info, type Scene } from './kit'
import { draw as places } from './places'
import { BAYER, blaze, halo, light, painter, pen, remember, smallFlag, twinkle, type Sprites } from './sprites'

// The blizzard: a man with a lantern goes from warmth to warmth along a line of posts and lights them.
// The storm comes in gusts: now the world is white, now it opens, and a far city stands round its fire.

const cell = (info: Info) => (info.phone ? 3 : 4)
const SNOW = '#eef3f8', SHADE = '#b8c6d6', ICE = '#1b2430'

const COAT = { C: '#cc8a48', c: '#9a5c30', q: '#6c3c22', h: '#3a4a66', H: '#5e7296', f: '#cdb48c', F: '#8c7454', s: '#f0b088', S: '#c07c58', k: '#1c1614', b: '#54362a', B: '#33211a', i: '#8a7468', p: '#5c6c48', P: '#7c8c60', d: '#3c4a34', r: '#4c6c9c', R: '#7c9cc8', g: '#4c3a30', l: '#6c4a34', t: '#3c4a60', T: '#28344a', o: '#5c3c2c', O: '#38241c' }
const BODY = ['.......hhhh.......', '......hhhhhh......', '......HHHHHHH.....', '.....ffsskss......', '....fffsssssS.....', '....FfbbbbB.......', '..rrrfbbBBi.......', '.rRRrffbiBff......', '.ppppCffffC.......', '.pPPpCCCCCcc......', '.pPPpCCCCCCcc.....', '.pPPdCCCCqCCcc....', '.pPPdCCCCcqCCcgg..', '.dppdlllllllll....', '..dd.CCCCCCc......', '.....CCCCCCc......', '.....cCCqCCc......']
const STRIDE = [['.....ttt.ttt......', '....ttt...tt......', '...oo.....ttt.....', '..ooo......ooo....', '............ooo...'], ['......tttt........', '......TTtt........', '......Ttt.........', '......Oooo........', '......OOoo........'], ['.....TTT.ttt......', '....TTT...tt......', '...OO.....ttt.....', '..OOO......ooo....', '............ooo...'], ['......ttTT........', '......ttTT........', '......ttT.........', '......oooO........', '......oooo........']]
const SPRITES: Sprites = {
    ...Object.fromEntries(STRIDE.map((legs, i) => ['walk' + i, { rows: [...BODY, ...legs], colours: COAT }])),
    // He sits with his hands to the fire, the pack beside him.
    sit: { rows: ['.........hhhh.......', '........hhhhhh......', '........HHHHHHH.....', '.......ffsskss......', '......fffsssssS.....', '......FfbbbbB.......', '.......fbbBBi.......', '......CffbiBff......', '.rrr..CCffffCc......', '.RRR.CCCCCCCcCcc....', '.ppp.CCCCCCqCCCcgg..', '.pPp.CCCCCCcqcccgg..', '.pPp.cCCCCCttttt....', '.pPp.cCCCttttttttt..', '.ppd..qqqtttt..ttt..', '.ddd...........ooo..', '...............oooo.'], colours: COAT },
    husky: { rows: ['...............g..g.', '..............gg.gg.', '..............gggggg', '.............ggwkwwg', '......ggggggggwwwwwn', '...gggggggggggwwwww.', 'gggggggggggwwwwwww..', 'wgGGggGGgwwwwwwwww..', '.wwwwwwwwwww.wwwwww.'], colours: { g: '#6c7c90', G: '#4c5a6c', w: '#eef3f8', k: '#1c2028', n: '#1c2028' } },
}
const sprite = painter(SPRITES)

const FAR = 600, MID = 700, HALT = 200, LAND = HALT * 6, POST = 23

export default function blizzard(): Scene {
    const skyLayer = keep<HTMLCanvasElement>(), farLayer = keep<HTMLCanvasElement>(), midLayer = keep<HTMLCanvasElement>(), landLayer = keep<HTMLCanvasElement>(), caveLayer = keep<HTMLCanvasElement>(), frostLayer = keep<HTMLCanvasElement>(), houses = { home: keep<HTMLCanvasElement>(), vpn: keep<HTMLCanvasElement>(), proxy: keep<HTMLCanvasElement>(), net: keep<HTMLCanvasElement>() }, flags = [0, 1].map(() => keep<HTMLCanvasElement>())
    const walk = journey(HALT); let veil: { canvas: HTMLCanvasElement; ctx: Ctx; image: ImageData; out: Uint32Array } | undefined
    /** How hard it blows, from 0 to 1: calm, then a gust that hides everything. */
    const gust = (t: number) => Math.pow(clamp(0.5 + 0.5 * Math.sin(t * 0.31 - 1.7 + Math.sin(t * 0.13) * 1.8) + 0.16 * Math.sin(t * 1.1)), 1.5)
    /** The way of the wind: it adds up, so that flakes only change their speed. */
    const wind = () => { let far = 0, last = -1; return (t: number) => { if (last >= 0 && t > last) far += Math.min(0.2, t - last) * (0.34 + gust(t) * 0.62); last = t; return far } }
    const above = wind(), over = wind()

    const plan = (info: Info) => { const p = cell(info), base = Math.round(info.base / p), left = Math.round(info.left / p), right = Math.round(info.right / p); return { W: Math.max(1, Math.round(info.w / p)), base, road: base - 13, left, right, tall: info.phone ? left : left + 92, small: info.phone } }
    const dayOf = (info: Info) => {
        const own = light(info.hour), at = info.hour / 24, top = ramp([[0, '#060c17'], [0.27, '#0c1624'], [0.35, '#4c566c'], [0.44, '#8494a6'], [0.6, '#8292a6'], [0.68, '#566078'], [0.76, '#1c2438'], [1, '#060c17']], at), low = ramp([[0, '#1d3044'], [0.27, '#33485c'], [0.35, '#c89a84'], [0.44, '#d4dde4'], [0.6, '#cfd8e0'], [0.68, '#d09c80'], [0.76, '#4c5064'], [1, '#1d3044']], at)
        const dark = clamp(Math.max((9.4 - info.hour) / 1.8, (info.hour - 15.4) / 2)); return { ...own, top, low, night: info.hour < 8.8 || info.hour > 16.2, tint: mix(rgb('#8c8ca4'), rgb('#1a2c44'), dark), shade: 0.08 + dark * 0.38, haze: mix(low, rgb('#dfe7ee'), 0.3 - dark * 0.2) }
    }
    type Day = ReturnType<typeof dayOf>
    const toneOf = (day: Day) => remember(hex => css(mix(rgb(hex), day.tint, day.shade)))

    const paintSky = (info: Info, day: Day) => { const { W, road } = plan(info), h = Math.max(1, road + 6); return sheet(W, h, ctx => { const image = ctx.createImageData(W, h); for (let y = 0; y < h; y++) for (let x = 0; x < W; x++) { const cloud = (noise(x * 0.018, y * 0.07, 5) - 0.5) * 0.3, c = mix(day.top, day.low, clamp(Math.floor((y / h + cloud) * 11 + BAYER[(y & 3) * 4 + (x & 3)] / 16) / 10)), i = (y * W + x) * 4; image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255 } ctx.putImageData(image, 0, 0) }) }
    /** The far city: roofs in a ring round its furnace; the glow stands over it. */
    const paintCity = (ctx: Ctx, x: number, g: number, fog: (hex: string, k: number) => string, night: boolean) => {
        const put = (a: number, b: number, w: number, h: number, colour: string, k: number) => { ctx.fillStyle = fog(colour, k); ctx.fillRect(Math.round(a), Math.round(b), Math.round(w), Math.round(h)) }
        halo(ctx, x, g - 15, 32, night ? 'rgb(255 150 60 / 0.2)' : 'rgb(255 170 90 / 0.16)', 1, 0.8)
        for (let i = 0; i < 22; i++) { const u = (i / 21 - 0.5) * 2, w = 4 + Math.floor(hash(i, 3) * 4), h = 3 + Math.floor((1 - Math.abs(u)) * 10 * (0.5 + hash(i, 4) * 0.7)), px = x + u * 36 - w / 2, y = g + Math.abs(u) * 3; put(px, y - h, w, h + 4, i % 3 ? '#2c3644' : '#3c4656', 0.2 + Math.abs(u) * 0.2); put(px - 1, y - h - 1, w + 2, 2, '#f4f8fc', 0.12); for (let q = 0; q < w - 2; q += 2) for (let v = 3; v < h; v += 3) if (hash(i * 9 + q, v) > 0.5) { ctx.fillStyle = night ? '#ffb860' : fog('#ffb860', 0.2); ctx.fillRect(Math.round(px + 1 + q), Math.round(y - h + v), 1, 1) } }
        for (const [w, from, to] of [[11, 0, 10], [8, 10, 18], [5, 18, 25]]) { put(x - w / 2, g - to, w, to - from, '#242c38', 0.18); put(x - w / 2, g - to, 2, to - from, '#6c7a88', 0.2); put(x - w / 2 - 1, g - to, w + 2, 1, '#94a0ac', 0.2); for (let v = from + 3; v < to; v += 3) { ctx.fillStyle = '#ff9c40'; ctx.fillRect(Math.round(x - w / 2 + 3), Math.round(g - v), w - 5, 1) } }
    }
    /** The land: snow with sharp crests, dark ice under it, what every section has of its own. */
    const paintLand = (info: Info, day: Day, H: number, road: number) => sheet(LAND, H, ctx => {
        const r = pen(ctx, toneOf(day)), d = places(ctx, r, day.night), page = info.page, ground = (x: number) => Math.round(road + 2 + Math.sin((x / LAND) * TAU * 7) * 1.4 - Math.pow((x * 0.021) % 1, 3) * 2.4 + (noise(x * 0.12, 4, 8) - 0.5) * 2)
        let count = 0; const on = () => (info.online < 0 ? hash(count++, 4) > 0.4 : count++ < info.online)
        for (let i = 0; i < LAND / HALT; i++) {
            // Every camp by the way has a light for each device anew.
            const x = i * HALT + 78, g = road + 3, k = i % 3; count = 0
            if (page === 0) { if (k === 0) rest(d, x, g); else { pine(d, x + 10, g, 26); pine(d, x + 24, g, 19); if (k === 1) snag(d, x + 58, g, 26); else pine(d, x + 60, g, 30); drift(d, x + 26, g + 1, 34, 7, i) } }
            else if (page === 1) caravan(d, x, g); else if (page === 2) boilers(d, x, g, i); else if (page === 3) { if (k === 1) { snag(d, x + 20, g, 32); pine(d, x + 52, g, 25); drift(d, x + 26, g + 1, 32, 7, i) } else wreck(d, x, g) }
            else if (page === 4) camp(d, x, g, on); else if (page === 5) trestle(d, x - 6, g); else if (page === 6) weather(d, x, g, info.temp); else forge(d, x, g)
            for (const [dx, h] of [[-9, 17], [98, 22], [108, 15]]) pine(d, x + dx, g, h + (i % 2) * 4)
        }
        for (let x = 0; x < LAND; x++) {
            const y = ground(x), ice = Math.round(y + 5 + noise(x * 0.11, 9, 3) * 4); r(x, y, 1, ice - y, SNOW); for (let q = y + 1; q < ice; q++) if (noise(x * 0.06, q * 0.3, 12) + (q - y) * 0.1 + BAYER[(q & 3) * 4 + (x & 3)] / 40 > 0.86) r(x, q, 1, 1, SHADE)
            r(x, ice, 1, 1, '#8c9eb6'); ctx.fillStyle = '#2c3a4c'; ctx.fillRect(x, ice + 1, 1, 1); ctx.fillStyle = ICE; ctx.fillRect(x, ice + 2, 1, H)
        }
    })
    const strip = (ctx: Ctx, image: HTMLCanvasElement, from: number, y: number, W: number) => { const L = image.width, x = -((((Math.floor(from) % L) + L) % L)); for (let q = x; q < W; q += L) ctx.drawImage(image, q, y) }
    /** A flag that the storm tears at; it blows to the left. */
    const pennant = (ctx: Ctx, i: number, flag: string, x: number, y: number, t: number, force: number, alpha = 1) => {
        x = Math.round(x); y = Math.round(y); ctx.fillStyle = '#8a96a4'; ctx.fillRect(x, y - 15, 1, 15); ctx.fillStyle = '#dfe7ee'; ctx.fillRect(x, y - 16, 1, 1); if (!flag) return
        const image = flags[i](flag, () => smallFlag(flag, 17, 11)); ctx.globalAlpha = alpha
        for (let c = 0; c < 17; c++) { const torn = c > 14 ? Math.floor(hash(c, Math.floor(t * 6), 3) * 5) : 0; ctx.drawImage(image, 16 - c, 0, 1, 11 - torn, x - 1 - c, y - 15 + Math.round(Math.sin(c * 0.55 - t * (6 + force * 7)) * Math.min(1, c / 4) * (0.8 + force * 0.8) + c * 0.06), 1, 11 - torn) } ctx.globalAlpha = 1
    }

    return {
        pointer: 'sparks',
        // Old ice: cracks, bubbles, things that froze into it long ago.
        tile: info => {
            const p = cell(info), n = 112
            return { size: n * p, image: sheet(n * p, n * p, ctx => {
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(sheet(n, n, inner => {
                    const q = (x: number, y: number, w: number, h: number, colour: string) => { inner.fillStyle = colour; inner.fillRect(((x % n) + n) % n, ((y % n) + n) % n, w, h) }
                    q(0, 0, n, n, ICE); for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) { const v = seamless(x, y, n, 0.03, 0.06, 3, 14) + BAYER[(y & 3) * 4 + (x & 3)] / 110; if (v > 0.6) q(x, y, 1, 1, '#222d3b'); else if (v < 0.48) q(x, y, 1, 1, '#161e29') }
                    // Cracks.
                    for (const [x0, y0, long, lean] of [[8, 14, 44, 0.5], [70, 58, 38, -0.7], [30, 86, 30, 0.2]]) { let y = y0; for (let k = 0; k < long; k++) { y += lean + (hash(k, x0) - 0.5) * 1.6; q(x0 + k, Math.round(y), 1, 1, '#34475c'); if (k % 9 === 4) for (let m = 1; m < 6; m++) q(x0 + k + m * 0.5, Math.round(y + m * (k % 2 ? 1 : -1)), 1, 1, '#2a394a') } }
                    for (let i = 0; i < 26; i++) { const x = Math.floor(hash(i, 5) * n), y = Math.floor(hash(i, 6) * n); q(x, y, 1, 1, '#3c5068'); if (i % 5 === 0) { q(x + 1, y - 1, 2, 1, '#31425a'); q(x + 1, y + 1, 2, 1, '#31425a'); q(x + 3, y, 1, 1, '#31425a') } }
                    // A wheel of some machine, a fish.
                    for (let b = -6; b <= 6; b++) for (let a = -6; a <= 6; a++) { const w = Math.hypot(a, b), tooth = Math.cos(Math.atan2(b, a) * 8) > 0.1; if (w > 1.6 && w < (tooth ? 6.4 : 4.6)) q(84 + a, 24 + b, 1, 1, a + b < 0 ? '#3d4b5c' : '#2b3745') } ;['...##.....', '.######..#', '##.#######', '.######..#', '...#......'].forEach((row, y) => [...row].forEach((mark, x) => { if (mark === '#') q(22 + x, 54 + y, 1, 1, '#374a5e') }))
                }), 0, 0, n * p, n * p)
            }) }
        },
        top: {
            fps: 15,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const { W, road, base, left, tall, small } = plan(info), day = dayOf(info), dead = info.gap >= 0, beat = Math.floor(t * 4), high = Math.max(10, road + 5), force = info.still ? 0.3 : dead ? Math.max(0.55, gust(t)) : gust(t), blown = above(t)
                const key = [info.w, info.h, info.base, info.left, info.right, info.page, info.phone, Math.floor(info.hour * 4)].join(), tone = toneOf(day), fog = remember((hex, k) => css(mix(mix(rgb(hex), day.tint, day.shade), day.haze, k)))
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                const man = small ? left + 14 : tall + 14, front = man + 24, { gone, walks, halted, broke, lostAt, kind } = walk(info, t, front, small ? 10 : 34), from = Math.floor(gone)
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info, day)), 0, 0)
                if (day.night) {
                    for (let i = 0; i < W / 4; i++) { const on = Math.floor(t * 2 + hash(i, 3) * 40) % 9; twinkle(ctx, Math.floor(hash(i, 1) * W), Math.floor(hash(i, 2) * road * 0.6), 0, on ? `rgb(226 236 248 / ${0.9 - force * 0.7})` : '#5c6c80') }
                    // Northern lights: curtains that wander; a gust puts them out.
                    const h = Math.min(road, 60); if (!veil || veil.canvas.width !== W || veil.canvas.height !== h) { const canvas = sheet(W, h, () => {}), own = canvas.getContext('2d'); if (own) { const image = own.createImageData(W, h); veil = { canvas, ctx: own, image, out: new Uint32Array(image.data.buffer) } } }
                    if (veil) {
                        const { out } = veil; out.fill(0)
                        for (let x = 0; x < W; x++) for (const [k, seed, drop] of [[1, 3, 0.5], [0.75, 9, 0.34]]) {
                            const foot = h * (drop + 0.2 * Math.sin(x * 0.021 + t * 0.13 + seed) + 0.1 * Math.sin(x * 0.053 - t * 0.2 + seed)), long = 12 + noise(x * 0.09 + t * 0.35, seed, 4) * 26, power = k * clamp(noise(x * 0.028 - t * 0.09, seed, 7) * 2.1 - 0.62) * (0.7 + 0.5 * noise(x * 0.5 + t * 0.9, seed, 8)) * (1 - force * 0.75)
                            for (let q = 0; q < long && power > 0.04; q++) { const y = Math.round(foot - q); if (y < 0 || y >= h) continue; const u = q / long, v = power * (u < 0.12 ? u / 0.12 : 1 - (u - 0.12) / 0.88); if (v * 1.15 < (BAYER[(y & 3) * 4 + (x & 3)] + 0.5) / 16) continue; out[y * W + x] = u < 0.34 ? 0xb0a8ffb0 : u < 0.62 ? 0xa0a4e85c : u < 0.82 ? 0x90c89048 : 0x80c05c84 }
                        }
                        veil.ctx.putImageData(veil.image, 0, 0); ctx.drawImage(veil.canvas, 0, 0)
                    }
                } else { const sx = small ? W * 0.66 : tall + 122; halo(ctx, sx, road * 0.3, 15, 'rgb(255 250 236 / 0.5)', 1.3); for (let b = -4; b <= 4; b++) for (let a = -4; a <= 4; a++) if (Math.hypot(a, b) < 4.4) r(sx + a, road * 0.3 + b, 1, 1, '#fdf8ea') }

                const lofty = Math.min(high, small ? 76 : 92), farH = Math.round(lofty * 0.72), midH = Math.round(lofty * 0.42)
                strip(ctx, farLayer(key, () => sheet(FAR, farH, c => ridge(c, FAR, farH, info.page, fog, 'far'))), gone * 0.04, high - farH, W)
                r(0, 0, W, high, css(day.haze, force * 0.34))
                strip(ctx, midLayer(key, () => sheet(MID, midH + 34, c => { c.translate(0, 34); ridge(c, MID, midH, info.page + 3, fog, 'mid'); paintCity(c, [190, 262, 270, 232, 250, 258, 262, 268][info.page] ?? 190, Math.round(midH * 0.6), fog, day.night) })), gone * 0.13, high - midH - 34, W)
                // Somebody looks out of the wood.
                if (day.night && !dead) for (let i = 0; i < 4; i++) { const x = Math.round((((hash(i, 71) * MID - gone * 0.13) % MID) + MID) % MID), y = high - Math.round(midH * 0.36) + i, open = Math.sin(t * 0.4 + i * 2.1) > 0.1 && Math.floor(t * 1.7 + i * 3) % 7 > 0; if (open && x < W) { r(x, y, 1, 1, '#d8ff8c'); r(x + 3, y, 1, 1, '#d8ff8c') } }
                r(0, 0, W, high, css(day.haze, force * force * 0.32))

                // ---- The land and the stops.
                strip(ctx, landLayer(key + info.online + (info.page === 6 ? Math.round(info.temp / 4) : ''), () => paintLand(info, day, base + 1, road)), from, 0, W)
                const g = road + 3, d = places(ctx, pen(ctx, tone), day.night), smoke = (x: number, y: number, long = 1) => { for (let q = 0; q < 9; q++) { const f = (t * (0.5 + force * 0.5) + q / 9) % 1; r(x - f * (12 + force * 22) * long, y - f * (9 - force * 6) * long + Math.sin(f * 7 + q) * 1.4, 2 + f * 3, 2 + f * 2, `rgb(${day.night ? '150 164 184' : '118 128 142'} / ${0.62 * (1 - f)})`) } }
                const place = (what: keyof typeof houses) => houses[what](key + (what === 'proxy' || what === 'vpn' ? dead : ''), () => sheet(92, 72, inner => { const it = places(inner, pen(inner, tone), day.night); if (what === 'home') hut(it, 16, 71); else if (what === 'vpn') furnace(it, 16, 71, -1, !dead); else if (what === 'proxy') halt(it, 16, 71, !dead); else mast(it, 16, 71) }))
                for (let i = Math.floor((from - 70) / HALT); i * HALT < from + W + 70; i++) {
                    const x = i * HALT - from, stop = info.road[kind(i)], cut = dead && i >= lostAt; let cx = x + 24, cy = g - 22
                    ctx.globalAlpha = cut ? 0.6 : 1; ctx.drawImage(place(stop.kind), x - 16, g - 71)
                    if (stop.kind === 'home') { smoke(x + 29, g - 33); if (day.night) halo(ctx, x + 10, g - 9, 11, 'rgb(255 190 100 / 0.2)', 1) }
                    else if (stop.kind === 'vpn') {
                        pennant(ctx, 0, stop.flag, x + 8, g - 33, t, force, cut ? 0.55 : 1); cy = g - 30
                        if (!cut) { furnace(d, x, g, t); halo(ctx, x + 25, g - 26, 36 + Math.sin(t * 1.7) * 2, 'rgb(255 150 60 / 0.13)', 1.05); smoke(x + 26, g - 58, 1.5) }
                    } else if (stop.kind === 'proxy') { pennant(ctx, 1, stop.flag, x - 4, g - 34, t, force, cut ? 0.55 : 1); smoke(x + 41, g - 30, 1.2); if (!cut) for (let q = 0; q < 16; q++) for (let s = -q * 0.3; s <= q * 0.3; s++) if ((Math.round(x + 53 + q) + Math.round(g - 15 + s)) & 1) r(x + 53 + q, g - 15 + s, 1, 1, `rgb(255 236 176 / ${0.5 * (1 - q / 16)})`) }
                    else {
                        // Waves run out from the top of the mast.
                        const ax = x + AERIAL.x, ay = g - AERIAL.y; cy = g - 30; if (!cut) for (let q = 0; q < 3; q++) { const f = (t * 0.5 + q / 3) % 1, far = 3 + f * 21; for (let a = 0; a < 40; a++) { const w = (a / 40) * TAU; if (Math.abs(Math.sin(w)) < 0.8) r(ax + Math.cos(w) * far, ay + Math.sin(w) * far * 0.8, 1, 1, `rgb(124 220 255 / ${0.9 * (1 - f)})`) } }
                        r(ax - 1, ay - 3, 3, 2, beat % 4 < 2 ? '#ff5a4c' : '#6c2420'); if (beat % 4 < 2) halo(ctx, ax, ay - 2, 7, 'rgb(255 90 70 / 0.4)', 1.1)
                    }
                    ctx.globalAlpha = 1
                    // What moves beside the way.
                    const px = x + 78
                    if (info.page === 6) { const vx = px + VANE.x + 1, vy = g - VANE.y; for (let q = 0; q < 3; q++) { const a = blown * 9 + (q * TAU) / 3, dx = Math.cos(a) * 7; r(vx + Math.min(0, dx), vy, Math.abs(dx), 1, tone('#a4b0bc')); r(vx + dx - 1, vy - 1, 3, 3, Math.sin(a) > 0 ? '#ff8a5c' : tone('#a8543c')) } const bx = px + FLOAT.x - 8 - force * 8, by = g - 48 + Math.sin(t * 0.9) * 2; for (let q = 0; q <= 26; q++) r(lerp(bx, px + FLOAT.x, q / 26), lerp(by + 6, g - FLOAT.y, q / 26) + Math.sin((q / 26) * Math.PI) * 4, 1, 1, tone('#8a96a4')); for (let b = -6; b <= 6; b++) for (let a = -5; a <= 5; a++) if (Math.hypot(a, b * 0.86) < 5.4) r(bx + a, by + b, 1, 1, tone(a - b > 3 ? '#ffffff' : a - b > -3 ? '#e8b05c' : '#a86c34')) }
                    else if (info.page === 7) { const wx = px + WHEEL.x, wy = g - WHEEL.y; for (let b = -9; b <= 9; b++) for (let a = -9; a <= 9; a++) { const q = Math.hypot(a, b), angle = Math.atan2(b, a) - t * 0.8, tooth = Math.cos(angle * 10) > 0; if (q > (tooth ? 8.8 : 7.2) || q < 1.4) continue; if (q > 2.8 && q < 5.4 && Math.cos(angle * 5) < 0.3) continue; r(wx + a, wy + b, 1, 1, tone(q > 6.4 ? '#c08a54' : a + b < 0 ? '#94a0ac' : '#5c6874')) } blaze(ctx, px + 19, g - 3, 4, 9, t); halo(ctx, px + 19, g - 6, 15, 'rgb(255 160 70 / 0.24)', 1.1); smoke(px + 19, g - 41); for (let q = 0; q < 7; q++) { const f = (t * 1.6 + q / 7) % 1; r(px + 34 - f * 8 + q, g - 6 - Math.sin(f * 3) * 6, 1, 1, f < 0.5 ? '#fff0b0' : '#ff9a3c') } }
                    else if (info.page === 2) { smoke(px + 9, g - 32); smoke(px + 48, g - 36) } else if (info.page === 4) { smoke(px + 9, g - 20, 0.8); smoke(px + 35, g - 21, 0.8); smoke(px + 60, g - 20, 0.8) } else if (info.page === 1) smoke(px + 69, g - 20)
                    else if (info.page === 0 && ((i % 3) + 3) % 3 === 0 && day.night) halo(ctx, px + 38, g - 4, 8, 'rgb(255 180 90 / 0.1)', 1)
                    if (cut && i === lostAt) { const hot = beat % 2 ? '#ff6a4c' : '#c03a2c'; for (const [wide, colour] of [[1, '#2a0c0c'], [0, hot]] as const) for (let q = -6; q <= 6; q++) { r(cx + q - wide, cy + q - wide, 2 + wide * 2, 1 + wide * 2, colour); r(cx + q - wide, cy - q - wide, 2 + wide * 2, 1 + wide * 2, colour) } }
                }

                // ---- Posts with lanterns on a rope: behind him they burn, ahead they are still dark.
                const edge = halted ? broke - from : front, swing = (i: number) => Math.round(Math.sin(t * (2 + force * 3) + i) * (0.4 + force))
                for (let i = Math.floor(from / POST) - 1; i * POST - from < W + POST; i++) {
                    const x = i * POST - from, on = x < edge && !(dead && x > edge) && (info.tone !== 'warn' || (beat + i) % 5 > 0), y = g - 15
                    r(x, y, 1, 16, tone('#5c4838')); r(x + 1, y, 1, 16, tone('#36261f')); r(x - 1, y - 1, 4, 1, tone(SNOW)); for (let q = 1; q < POST; q++) r(x + q, y + 2 + Math.sin((q / POST) * Math.PI) * 3.4 + Math.sin(q * 0.4 - t * 5) * force * 0.7, 1, 1, tone('#7c6a58'))
                    const lx = x - 2 + swing(i); r(lx, y + 2, 3, 4, on ? '#ffc45c' : tone('#48525e')); r(lx, y + 1, 3, 1, tone('#36404a')); r(lx, y + 6, 3, 1, tone('#36404a')); if (on) { r(lx + 1, y + 3, 1, 2, '#fff6d0'); halo(ctx, lx + 1, y + 4, day.night ? 9 : 6, 'rgb(255 190 90 / 0.3)', 1.1) }
                }

                // ---- The man. His lantern makes the flakes round him warm.
                const f = Math.floor(gone * 0.3) % 4, lamp = { x: man + 18, y: g - 7 + swing(3) * 0.5 }
                if (walks) {
                    for (let q = 1; q < 14; q++) { r(man + 9 - q * 7 - (gone % 7), g + (q % 2), 3, 1, tone(q < 8 ? '#8c9eb6' : SHADE)) }
                    ctx.drawImage(sprite('walk' + f), man - 2, g - 21 + (f % 2 ? 1 : 0))
                    // A long scarf behind him in the wind.
                    for (let q = 0; q < 15; q++) { const y = g - 14 + Math.sin(q * 0.5 - t * (7 + force * 6)) * Math.min(1.8, q * 0.3) + q * 0.08; r(man + 3 - q, y, 1, 3, q % 5 < 2 ? tone('#f0d8b0') : tone('#c8483c')) }
                    r(lamp.x - 4, g - 9 + (f % 2), 4, 1, tone('#4c3a30')); r(lamp.x - 1, lamp.y - 1, 3, 1, '#48525e'); r(lamp.x - 1, lamp.y, 3, 5, '#ffc45c'); r(lamp.x, lamp.y + 1, 1, 3, '#ffffff'); r(lamp.x - 1, lamp.y + 5, 3, 1, '#48525e')
                    for (let q = 0; q < 4; q++) { const k = (t * 0.7 + q / 4) % 1; r(man + 11 - k * 9, g - 17 - k * 3, 1 + k * 2, 1 + k, `rgb(240 246 252 / ${0.5 * (1 - k)})`) }
                } else {
                    // He waits behind a wall of snow, a fire at his feet.
                    ctx.drawImage(sprite('sit'), man - 6, g - 16); const fx = man + 22; r(fx - 4, g, 9, 1, '#4c3228'); blaze(ctx, fx, g + 1, 3, 10, t); lamp.x = fx; lamp.y = g - 5; for (let q = 0; q < 9; q++) { const h = 9 - Math.abs(q - 3) * 1.1; r(fx + 8 + q, g + 1 - h, 1, h, tone(q < 4 ? SNOW : SHADE)) }
                }
                halo(ctx, lamp.x, lamp.y + 2, 27 + Math.sin(t * 5) * 1.2, 'rgb(255 176 80 / 0.16)', 1.1); halo(ctx, lamp.x, lamp.y + 2, 11, 'rgb(255 214 130 / 0.26)', 1.2)

                // ---- The storm: snow along the ground, then flakes that fly like arrows.
                for (let i = 0; i < W / 9; i++) { const k = (hash(i, 41) + blown * (0.5 + hash(i, 42) * 0.4)) % 1, x = W + 24 - k * (W + 48), long = 6 + hash(i, 43) * 15; for (let q = 0; q < long; q++) if ((q + i) % 5) r(x + q, g - 1 + (i % 5) + Math.sin(q * 0.3 + i + t * 3) * 1.1, 1, 1, `rgb(250 253 255 / ${0.3 + force * 0.35})`) }
                const n = Math.round(W * (0.42 + force * 0.45))
                for (let i = 0; i < n; i++) {
                    const near = i % 7 === 0, k = (hash(i, 31) + blown * (near ? 1.25 : 0.55 + hash(i, 32) * 0.4)) % 1, x = W + 16 - k * (W + 32), y = (hash(i, 33) * (road + 26) + k * (near ? 30 : 18)) % (road + 14) + Math.sin(k * 12 + i) * 1.5, long = (near ? 4 : 2) + Math.round(force * (near ? 5 : 3)), close = Math.hypot(x - lamp.x, y - lamp.y) < 25
                    r(x, y, long, 1, close ? `rgb(255 220 156 / ${near ? 0.95 : 0.75})` : `rgb(248 252 255 / ${near ? 0.85 : 0.3 + hash(i, 34) * 0.35})`); if (near && i % 14 === 0) r(x, y + 1, 2, 1, close ? '#ffdc9c' : 'rgb(248 252 255 / 0.8)')
                }
                // The heart of a gust: long white shreds.
                if (force > 0.5) for (let i = 0; i < 9; i++) { const k = (hash(i, 51) + blown * 0.8) % 1, x = W + 90 - k * (W + 190), y = hash(i, 52) * road * 0.95; for (let q = 0; q < 6; q++) r(x + q * 9 + Math.sin(i + q) * 4, y + q % 3, 26 - q * 2, 1 + (q % 2), css(mix(day.haze, [255, 255, 255], 0.4), (force - 0.5) * 0.3)) }
            },
        },
        // The storm goes on over the whole window; frost grows in its corners.
        air: {
            fps: 15,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), force = info.still ? 0.3 : gust(t), blown = over(t), n = Math.round((W * H) / 520 * (0.6 + force * 0.6))
                ctx.imageSmoothingEnabled = false
                for (let i = 0; i < n; i++) { const near = i % 8 === 0, k = (hash(i, 1) + blown * (near ? 1.1 : 0.45 + hash(i, 2) * 0.35)) % 1, x = W + 14 - k * (W + 28), y = (hash(i, 3) * H + k * (near ? 60 : 34)) % H; ctx.fillStyle = `rgb(236 244 252 / ${near ? 0.5 : 0.14 + hash(i, 4) * 0.22})`; ctx.fillRect(Math.round(x), Math.round(y), (near ? 3 : 2) + Math.round(force * 3), 1) }
                ctx.drawImage(frostLayer([W, H].join(), () => sheet(W, H, inner => {
                    const size = info.phone ? 26 : 44
                    for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
                        const a = Math.min(x, W - 1 - x), b = Math.min(y, H - 1 - y); if (a > size && b > 9 && a > 9) { x = Math.max(x, W - 1 - size); continue }
                        const corner = clamp(1 - Math.hypot(a / size, b / (size * 0.8))), rim = Math.max(0, 1 - Math.min(a, b) / 7) * 0.42, power = Math.max(corner, rim * (0.4 + corner)); if (power <= 0.02) continue
                        // Needles branch from the corner: thin lines where the noise turns over.
                        const angle = Math.atan2(b + 0.5, a + 0.5), far = Math.hypot(a, b), vein = Math.abs(noise(angle * 9, far * 0.05, 3) - 0.5), twig = Math.abs(noise(far * 0.42 + angle * 4, angle * 14, 6) - 0.5), v = Math.min(vein * 1.1, twig * 0.8)
                        if (v < power * 0.15) { inner.fillStyle = `rgb(214 234 248 / ${0.16 + power * 0.5})`; inner.fillRect(x, y, 1, 1) }
                    }
                })), 0, 0)
            },
        },
        dial: survivor(),
        // The page ends under the snow: a dugout with a stove, a dog, a radio; a lantern for every device.
        bottom: {
            fps: 10,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), left = Math.round(info.left / p), right = Math.round(info.right / p), floor = H - (info.phone ? 34 : 6), beat = Math.floor(t * 4), stove = info.phone ? Math.round(W * 0.56) : Math.round((left + right) / 2) + 14, x0 = info.phone ? -4 : left - 14, x1 = info.phone ? W + 4 : right + 14
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                const roof = (x: number) => { const u = clamp((x - x0) / (x1 - x0)); return Math.round(floor - 41 + Math.pow(Math.abs(u * 2 - 1), 5) * 30 + (noise(x * 0.09, 3, 6) - 0.5) * 4) }
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(caveLayer([W, H, left, right, info.phone].join(), () => sheet(W, H, inner => {
                    const q = (x: number, y: number, w: number, h: number, colour: string) => { inner.fillStyle = colour; inner.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                    for (let x = Math.max(0, x0); x < Math.min(W, x1); x++) {
                        const top = roof(x); q(x, top - 2, 1, 2, '#8cb4d0'); q(x, top - 3, 1, 1, '#4c6c88')
                        // Walls of packed snow, warm by the stove, blue far from it.
                        for (let y = top; y < floor; y++) { const warm = clamp(1.05 - Math.hypot((x - stove) / 88, (y - floor + 14) / 58)), block = (Math.floor(y / 7) % 2 ? x + 6 : x) % 13 === 0 || y % 7 === 0, i = clamp(Math.floor(warm * 5 + BAYER[(y & 3) * 4 + (x & 3)] / 16), 0, 5); q(x, y, 1, 1, block ? ['#1e2c3c', '#2a3848', '#453f48', '#6a4a40', '#94603f', '#b87444'][i] : ['#2a3c50', '#384a5e', '#5a5058', '#845a4a', '#b07248', '#d88c4c'][i]) }
                        if (hash(x, 5) > 0.72) q(x, top, 1, 1 + Math.floor(hash(x, 6) * 5), '#b8dcf0')
                    }
                    q(Math.max(0, x0), floor, x1 - Math.max(0, x0), 2, '#7c5438'); q(Math.max(0, x0), floor, x1 - Math.max(0, x0), 1, '#b07c50'); q(Math.max(0, x0), floor + 2, x1 - Math.max(0, x0), H, '#3c2820'); for (let x = Math.max(0, x0); x < x1; x += 11) q(x, floor, 1, 3, '#3c2820')
                    // Props and a beam hold the roof.
                    for (const x of info.phone ? [6, W - 9] : [left + 4, stove - 46, stove + 36, right - 8]) { q(x, roof(x) + 2, 4, floor - roof(x) - 2, '#6c4a34'); q(x, roof(x) + 2, 1, floor - roof(x) - 2, '#a07048'); q(x + 3, roof(x) + 2, 1, floor - roof(x) - 2, '#432c22') } const beam = floor - 35; for (let x = Math.max(0, x0); x < Math.min(W, x1); x++) if (roof(x) < beam - 1) { q(x, beam, 1, 3, '#7c5438'); q(x, beam, 1, 1, '#b07c50'); q(x, beam + 2, 1, 1, '#432c22') }
                    // The stove, its pipe, wood beside it.
                    q(stove + 6, 0, 4, floor - 18, '#2c3440'); q(stove + 6, 0, 1, floor - 18, '#6c7886'); for (let y = 8; y < floor - 20; y += 11) q(stove + 5, y, 6, 2, '#48525e'); q(stove - 2, floor - 19, 20, 16, '#2c3440'); q(stove - 2, floor - 19, 3, 16, '#6c7886'); q(stove + 14, floor - 19, 4, 16, '#1c222a'); q(stove - 4, floor - 20, 24, 2, '#48525e'); q(stove - 4, floor - 20, 24, 1, '#94a0ac'); for (const dx of [0, 14]) q(stove + dx, floor - 3, 2, 3, '#1c222a'); q(stove + 1, floor - 13, 11, 7, '#1c1614'); q(stove - 1, floor - 25, 7, 5, '#94a0ac'); q(stove + 5, floor - 24, 3, 1, '#94a0ac'); q(stove, floor - 26, 5, 1, '#c8d0d8')
                    for (let row = 0; row < 3; row++) for (let a = 0; a < 4 - row; a++) { q(stove + 23 + a * 4 + row * 2, floor - 4 - row * 4, 4, 4, '#7c583c'); q(stove + 24 + a * 4 + row * 2, floor - 3 - row * 4, 2, 2, '#d8b088') }
                    if (!info.phone) {
                        // A bunk with blankets, a table with a radio, a map, shelves, skis; a ladder up to the hatch.
                        const b = left + 14; q(b, floor - 10, 37, 3, '#7c5438'); q(b, floor - 10, 37, 1, '#b07c50'); for (const dx of [0, 34]) { q(b + dx, floor - 16, 3, 16, '#6c4a34'); q(b + dx, floor - 16, 1, 16, '#a07048') } q(b + 3, floor - 14, 31, 4, '#a8483c'); q(b + 3, floor - 14, 31, 1, '#d8685a'); for (let a = 0; a < 31; a += 6) q(b + 3 + a, floor - 13, 2, 3, '#7c3430'); q(b + 3, floor - 17, 9, 4, '#e8e0d0'); q(b + 3, floor - 14, 9, 1, '#b0a494')
                        q(b + 8, floor - 31, 22, 12, '#e0d0a8'); q(b + 8, floor - 31, 22, 1, '#fff4d0'); for (const [a, c, w] of [[2, 3, 6], [7, 5, 5], [11, 3, 7], [5, 8, 9], [14, 7, 5]]) q(b + 8 + a, floor - 31 + c, w, 1, '#8c9c74'); for (const [a, c] of [[4, 6], [10, 4], [17, 8]]) q(b + 8 + a, floor - 31 + c, 1, 1, '#d8483c')
                        const m = stove - 38; q(m, floor - 13, 24, 2, '#8c6040'); q(m, floor - 13, 24, 1, '#c08c5c'); for (const dx of [2, 20]) q(m + dx, floor - 11, 2, 11, '#6c4a34'); q(m + 3, floor - 22, 13, 9, '#5c6c50'); q(m + 3, floor - 22, 13, 1, '#8c9c74'); q(m + 13, floor - 22, 3, 9, '#3c4a34'); q(m + 5, floor - 20, 5, 4, '#f0e4c0'); q(m + 11, floor - 19, 2, 2, '#c8d0d8'); q(m + 15, floor - 33, 1, 11, '#94a0ac'); q(m + 18, floor - 16, 4, 3, '#e8eef2'); q(m + 22, floor - 15, 1, 1, '#e8eef2')
                        const s = stove + 43; q(s, floor - 27, 30, 2, '#7c5438'); q(s, floor - 27, 30, 1, '#b07c50'); for (const [a, h, c] of [[1, 5, '#c8483c'], [6, 4, '#94a0ac'], [11, 6, '#5c8c6c'], [16, 4, '#e0a848'], [21, 5, '#94a0ac'], [25, 6, '#6c8cb8']] as const) { q(s + a, floor - 27 - h, 4, h, c); q(s + a, floor - 27 - h, 4, 1, '#ffffff'); q(s + a + 3, floor - 27 - h, 1, h, '#1c222a') } for (const [dx, h] of [[17, 25], [21, 24]]) { q(s + dx, floor - h, 2, h, '#c8643c'); q(s + dx, floor - h - 1, 2, 2, '#f0a060') } q(s + 28, floor - 21, 2, 21, '#a07048'); q(s + 26, floor - 21, 7, 4, '#94a0ac'); q(s + 32, floor - 22, 2, 6, '#d8e0e8')
                        const l = right - 20; for (let y = roof(l) - 4; y < floor; y++) { q(l, y, 2, 1, '#8c6040'); q(l + 9, y, 2, 1, '#6c4a34'); if (y % 5 === 0) q(l, y, 11, 1, '#b07c50') }
                    }
                })), 0, 0)

                // The fire of the stove and its light, a kettle that steams.
                blaze(ctx, stove + 6, floor - 6, 4, 6, t); for (let q = 0; q < 11; q += 2) r(stove + 1 + q, floor - 13, 1, 7, '#1c1614'); halo(ctx, stove + 6, floor - 8, 40 + Math.sin(t * 5) * 2, 'rgb(255 160 70 / 0.12)', 1.1); halo(ctx, stove + 6, floor, 26, 'rgb(255 180 90 / 0.3)', 1.1, 0.16); for (let q = 0; q < 4; q++) { const k = (t * 0.5 + q / 4) % 1; r(stove + 8 + Math.sin(k * 6) * 1.5, floor - 26 - k * 8, 1 + k * 2, 1 + k, `rgb(240 246 252 / ${0.5 * (1 - k)})`) }
                // Lanterns hang from the beam.
                const count = Math.min(Math.max(info.online, 0), info.phone ? 6 : 12), a0 = info.phone ? 14 : left + 24, a1 = info.phone ? W - 16 : right - 34
                for (let i = 0; i < count; i++) { const x = Math.round(lerp(a0, a1, (i + 0.5) / count) + Math.sin(t * 0.8 + i) * 0.8), y = floor - 32; r(x, y, 1, 3, '#432c22'); r(x - 1, y + 3, 3, 1, '#48525e'); r(x - 1, y + 4, 3, 4, '#ffc45c'); r(x, y + 5, 1, 2, '#fff6d0'); r(x - 1, y + 8, 3, 1, '#48525e'); halo(ctx, x, y + 6, 9, 'rgb(255 200 110 / 0.3)', 1.1) }
                // The man by the stove, the dog asleep; the radio blinks, snow comes in by the hatch.
                const mx = stove - (info.phone ? 27 : 23); r(mx - 1, floor - 5, 11, 5, '#7c583c'); r(mx - 1, floor - 5, 11, 1, '#b07c50'); ctx.drawImage(sprite('sit'), mx - 4, floor - 17); const breath = beat % 6 < 3 ? 1 : 0; ctx.drawImage(sprite('husky'), stove + (info.phone ? 21 : 40), floor - 9 - breath, 20, 9 + breath)
                if (!info.phone) { const m = stove - 38; r(m + 11, floor - 16, 2, 1, beat % 3 ? '#6cf0b0' : '#2c5c44'); for (let q = 0; q < 2; q++) { const f = (t * 0.6 + q / 2) % 1, far = 2 + f * 9; for (let a = 0; a < 16; a++) { const w = (a / 16) * TAU; r(m + 15 + Math.cos(w) * far, floor - 34 + Math.sin(w) * far * 0.6, 1, 1, `rgb(150 226 255 / ${0.6 * (1 - f)})`) } } for (let q = 0; q < 9; q++) { const f = (t * 0.35 + hash(q, 3)) % 1; r(right - 20 + hash(q, 4) * 11 + Math.sin(f * 5 + q) * 2, roof(right - 15) + f * 34, 1, 1, `rgb(240 248 255 / ${0.8 * (1 - f)})`) } }
            },
        },
    }
}
