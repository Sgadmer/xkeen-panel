import { clamp, ease, fbm, hash, keep, lerp, mix, noise, open, rgb, seamless, sheet, TAU, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'
import { behind, bend, glow, look, set } from './hole'
import { BAYER, blaze, halo, ink, painter, smallFlag, twinkle, type Sprites } from './sprites'
import { hole as pet } from '../heroes/hole'
import { craters, crystals, desert, earth, home, ice, machine, moonbase, observatory, plates, racks, world, type Land, type World } from './worlds'

// Space: small worlds near a black hole. A rocket like a lighthouse carries letters along the real way out:
// from the home world through a tunnel in space, past a station, to a world that is one city.
// Every section has a world of its own and something great in the sky behind it.

const cell = (info: Info) => (info.phone ? 3 : 4)
const DEEP: RGB = [5, 6, 15]

/** The gas between the stars, from the dark to the light. */
const GAS = [
    ['#0a0b1e', '#17132e', '#2c1a3c', '#4a2540', '#6e3844'], ['#080c20', '#101c3c', '#1a3056', '#2a4a78', '#4c6ca0'], ['#071218', '#0c2430', '#143c46', '#1e5a5c', '#3c8078'], ['#070d1e', '#0c1a38', '#123058', '#1c4a7c', '#3870a4'],
    ['#100c14', '#221820', '#3a2628', '#583a2c', '#7c5638'], ['#0a0c1a', '#1c1830', '#3a2440', '#1c4650', '#3c7c80'], ['#0a081e', '#1a1040', '#301a64', '#4c2a88', '#7446ac'], ['#12080e', '#28101a', '#461a20', '#6a2a22', '#94442a'],
].map(row => row.map(rgb))
const WARMTH = ['#1c1018', '#30181c', '#4c2420', '#6c3424'].map(rgb)
type Ground = { top: string; turf: string; soil: [string, string, string]; air?: string; build: (land: Land) => void; face?: (x: number, y: number) => string | undefined }
/** The world of each section; the one of the services is all water and is drawn anew in every frame. */
const GROUND: Ground[] = [
    { top: '#8ae08a', turf: '#4aa864', soil: ['#2f78c8', '#2f78c8', '#2f78c8'], air: '#8ad4ff', build: home, face: earth },
    { top: '#c8f4ff', turf: '#58b8d8', soil: ['#1c5c94', '#2474b0', '#164a7c'], build: () => {} },
    { top: '#c4d8f4', turf: '#7c94c0', soil: ['#4c5e8c', '#5c709c', '#3c4a74'], air: '#a0c4ff', build: racks },
    { top: '#f0fbff', turf: '#a8d4f0', soil: ['#4c78b4', '#6094c8', '#3c5c98'], air: '#c0e8ff', build: crystals, face: ice },
    { top: '#dfe4f4', turf: '#a4abc4', soil: ['#8088a8', '#9098b8', '#747c9c'], build: moonbase, face: craters },
    { top: '#ffb878', turf: '#d47c4c', soil: ['#a8543c', '#c06c44', '#844038'], air: '#ffc0a0', build: desert },
    { top: '#9adcd4', turf: '#4c9ca0', soil: ['#2c6474', '#387888', '#244c60'], air: '#9affe8', build: observatory },
    { top: '#d0b8b8', turf: '#8a7484', soil: ['#6c5a6c', '#7c6878', '#5a4a5c'], air: '#ff9a7a', build: machine, face: plates },
]

const SPRITES: Sprites = {
    // The rocket: a striped tower, a lamp under its red cap.
    rocket: {
        rows: ['.RR..............', '.RRr.............', 'oMWWRRWWRRWWM....', 'oMWWRbWWRRWWMYYR.', 'mMWWRbWWRRWWMYYRR', 'omwwrrwwrrwwmyyr.', '.rrq.............', '.qq..............'],
        colours: { o: '#4a5078', M: '#c8d0ea', m: '#6c749c', W: '#ffffff', w: '#b8b4d4', R: '#f0503c', r: '#a83040', q: '#6c2038', b: '#8ae4ff', Y: '#fff4b0', y: '#ffc040' },
    },
    // The pilot on a log, a cup in the hands.
    pilot: { rows: ['...WWWW....', '..WWWWWw...', '..WWbbbB...', '..WWbbbB...', '..wWWWWw...', '.TOOOOo....', 'TTOOOOOWWc.', 'TtOOOOo.cc.', 'TtWWWWWWW..', '.t.wwwwwWW.', '........WW.', '........kkk'], colours: { W: '#ffffff', w: '#b8b4d4', b: '#24407c', B: '#ffc870', O: '#ff9a4a', o: '#c8642c', T: '#8a98c8', t: '#5a6694', c: '#7ae0d0', k: '#4a4468' } },
    comet: { rows: ['..aa.', '.aaab', 'aaabb', '.abbc', '..bc.'], colours: { a: '#8a94b8', b: '#5c6488', c: '#3a3f60' } },
}
const sprite = painter(SPRITES)

/** The rocket turned nose first along its way, in 32 directions. */
const turned = new Map<number, HTMLCanvasElement>()
function rocket(angle: number) {
    const k = ((Math.round((angle / TAU) * 32) % 32) + 32) % 32; let image = turned.get(k)
    if (!image) {
        const own = sprite('rocket'), data = own.getContext('2d')?.getImageData(0, 0, own.width, own.height).data, c = Math.cos((k / 32) * TAU), s = Math.sin((k / 32) * TAU), n = 21
        image = sheet(n, n, ctx => { if (data) for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) { const dx = x - 10, dy = y - 10, u = Math.floor(dx * c + dy * s + own.width / 2), v = Math.floor(dy * c - dx * s + own.height / 2), i = (v * own.width + u) * 4; if (u >= 0 && v >= 0 && u < own.width && v < own.height && data[i + 3]) { ctx.fillStyle = `rgb(${data[i]} ${data[i + 1]} ${data[i + 2]})`; ctx.fillRect(x, y, 1, 1) } } })
        turned.set(k, image)
    }
    return image
}

/** A picture whose points are counted anew: `paint` gives a colour of `ink`, 0 leaves the point empty. */
function board() {
    let canvas: HTMLCanvasElement | undefined, own: Ctx | null = null, image: ImageData | undefined, out = new Uint32Array(0)
    return (ctx: Ctx, x0: number, y0: number, w: number, h: number, paint: (x: number, y: number) => number) => {
        if (!canvas || !image || canvas.width !== w || canvas.height !== h) { canvas = sheet(w, h, () => {}); own = canvas.getContext('2d'); image = new ImageData(w, h); out = new Uint32Array(image.data.buffer) }
        for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) out[y * w + x] = paint(x, y)
        own?.putImageData(image, 0, 0); ctx.drawImage(canvas, x0, y0)
    }
}
const shades = (...hex: string[]) => hex.map(c => ink(rgb(c)))
/** Which of `n` colours a light from 0 to 1 gets in a point; -1 is darker than the first of them. */
const step = (v: number, n: number, x: number, y: number) => Math.min(n - 1, Math.floor(v * (n + 0.5) + BAYER[(y & 3) * 4 + (x & 3)] / 16 - 0.95))

type Spot = [number, number]
/** A smooth way through places, as points about one apart. */
function track(places: Spot[]) {
    const out: Spot[] = [], P = (i: number) => places[clamp(i, 0, places.length - 1)]
    for (let i = 0; i < places.length - 1; i++) {
        const [a, b, c, d] = [P(i - 1), P(i), P(i + 1), P(i + 2)], n = Math.max(2, Math.ceil(Math.hypot(c[0] - b[0], c[1] - b[1]) * 1.15))
        for (let q = 0; q < n; q++) { const t = q / n, f = (k: 0 | 1) => 0.5 * (2 * b[k] + (c[k] - a[k]) * t + (2 * a[k] - 5 * b[k] + 4 * c[k] - d[k]) * t * t + (3 * b[k] - a[k] - 3 * c[k] + d[k]) * t * t * t); out.push([f(0), f(1)]) }
    }
    out.push(places[places.length - 1])
    return out
}

export default function space(): Scene {
    const skyLayer = keep<HTMLCanvasElement>(), worlds = keep<World>(), camp = keep<HTMLCanvasElement>(), rays = keep<ReturnType<typeof look>>(), flags = [0, 1].map(() => keep<HTMLCanvasElement>()), ways = keep<{ way: Spot[]; half: number }>(), sky = board(), tunnel = board(), cities = board(), water = board()
    let field = new Float32Array(0), art: { canvas: HTMLCanvasElement; ctx: Ctx; image: ImageData } | undefined

    /** Everything is counted up from the line where the page's blocks begin. */
    const plan = (info: Info) => {
        const p = cell(info), W = Math.max(1, Math.round(info.w / p)), base = Math.round(info.base / p), left = Math.round(info.left / p), right = Math.round(info.right / p), small = info.phone, first = info.page === 0, k = small ? 0.68 : 1
        const R = small ? (first ? 9 : 12) : first ? 13 : 17, near: Spot = small ? [left + (first ? 13 : 24), base - R - 2] : [left + (first ? 20 : 32), base - R - 2]
        return {
            W, base, left, right, small, first, k, R, near,
            great: [right - (small ? (first ? 32 : 26) : 58), base - (small ? (first ? 41 : 43) : 45)] as Spot,
            tunnel: (small ? [first ? 53 : 73, base - (first ? 17 : 14)] : [left + (first ? 78 : 118), base - (first ? 24 : 26)]) as Spot, T: small ? 7 : 11,
            wheel: (small ? [83, base - 14] : [left + 136, base - 14]) as Spot,
            net: (small ? [right - 10, base - 13] : [right - 15, base - 15]) as Spot, N: small ? 8 : 12,
        }
    }
    type Plan = ReturnType<typeof plan>
    const ring = (d: Plan) => (d.small ? 13 : 21)

    const paintSky = (info: Info, d: Plan) => sheet(d.W, d.base + 10, ctx => {
        const { W, base, first, great, left } = d, H = base + 10, gas = GAS[info.page] ?? GAS[0], image = ctx.createImageData(W, H), out = new Uint32Array(image.data.buffer), size = d.small ? 0.7 : 1
        for (let y = 0; y < H; y++) for (let x = 0; x < W; x++) {
            // The hole bends the light of what is behind it.
            const [sx, sy] = first ? behind(x, y, great[0], great[1], ring(d)) : [x, y], u = (sx - left) / size, v = (sy - base) / size
            const band = Math.exp(-(((v + 44 + u * 0.16 - Math.sin(u * 0.02 + info.page) * 9) / 26) ** 2)), cloud = fbm(u * 0.021 + info.page * 7, v * 0.034 + 20, 4, info.page + 3), dust = fbm(u * 0.045 + 60, v * 0.07, 3, info.page + 41)
            const light = clamp((cloud * 1.42 - 0.33) * (0.38 + band * 0.85) - Math.max(0, dust - 0.56) * 1.5 * band) * clamp((H - y) / 24), i = step(light < 0.55 ? light : 0.55 + (light - 0.55) * 0.5, 6, x, y)
            // The light of the disc lies on the gas around it.
            const far = first ? Math.hypot(x - great[0], (y - great[1]) * 1.55) / ring(d) : 9, lit = far < 3.6 ? step(Math.pow(1 - far / 3.6, 1.7) * (0.15 + cloud * 1.5), 5, x, y) : -1
            out[y * W + x] = ink(lit >= 0 ? WARMTH[Math.min(3, lit)] : i < 0 ? DEEP : gas[Math.min(4, i)])
        }
        ctx.putImageData(image, 0, 0)
        for (let i = 0; i < (W * base) / 95; i++) { const x = hash(i, 1, info.page) * W, y = hash(i, 2, info.page) * H, [a, b, c, e, far] = first ? bend(x, y, great[0], great[1], ring(d)) : [x, y, 0, 0, 0], v = hash(i, 3); ctx.fillStyle = v > 0.8 ? '#8a94c8' : v > 0.4 ? '#565e92' : '#383e6c'; ctx.fillRect(Math.round(a), Math.round(b), 1, 1); if (far > 0.3) ctx.fillRect(Math.round(c), Math.round(e), 1, 1) }
        if (info.page === 5) pillars(ctx, d)
    })

    // ---- What is great in the sky of each section. ----
    function hole(ctx: Ctx, info: Info, d: Plan, t: number) {
        const size = d.small ? 1.75 : 2.9, w = Math.ceil(size * 38), h = Math.ceil(size * 25), view = rays([w, h, size].join(), () => look(w, h, w / 2, h / 2, size, 0.1, -0.12))
        if (field.length !== w * h || !art) { field = new Float32Array(w * h); const canvas = sheet(w, h, () => {}), own = canvas.getContext('2d'); if (!own) return; art = { canvas, ctx: own, image: own.createImageData(w, h) } }
        glow(view, field, t, 0.55, info.gap >= 0 ? 0.8 : 1.2, 1.1); art.image.data.fill(0); set(view, field, art.image.data); art.ctx.putImageData(art.image, 0, 0)
        const x = Math.round(d.great[0] - w / 2), y = Math.round(d.great[1] - h / 2)
        ctx.drawImage(art.canvas, x, y)
    }
    const STARS = shades('#24345c', '#3c5c94', '#6c94cc', '#b0ccf0', '#fff0cc', '#ffffff')
    function galaxy(ctx: Ctx, d: Plan, t: number) {
        const w = Math.round(124 * d.k), h = Math.round(66 * d.k), R = 58 * d.k, lean = -0.3, c = Math.cos(lean), s = Math.sin(lean), turn = t * 0.035
        sky(ctx, Math.round(d.great[0] - w / 2), Math.round(d.great[1] - h / 2), w, h, (x, y) => {
            const a = x - w / 2, b = y - h / 2, u = a * c + b * s, v = (b * c - a * s) / 0.4, r = Math.hypot(u, v) / R; if (r > 1) return 0
            const angle = Math.atan2(v, u) - turn, arm = Math.pow(0.5 + 0.5 * Math.cos(angle * 2 - Math.log(r + 0.05) * 5.4), 2.2), core = Math.exp(-((r / 0.13) ** 2)), grit = noise(Math.cos(angle) * r * 26 + 40, Math.sin(angle) * r * 26 + 40, 5)
            const light = core * 1.1 + Math.exp(-r * 2.3) * (0.16 + arm * 0.95) * (0.45 + grit) * (1 - r * r * 0.7), i = step(light, 6, x, y); if (i < 0) return 0
            // Young stars shine blue and pink in the arms, the middle is old and warm.
            return i < 3 && arm > 0.6 && grit > 0.72 ? ROSE : STARS[i]
        })
        for (let i = 0; i < 26; i++) { const r = Math.pow(hash(i, 4), 0.7) * R, a = Math.log(r / R + 0.05) * 2.7 + (i % 2) * Math.PI + (hash(i, 5) - 0.5) * 0.7 + turn, u = Math.cos(a) * r, v = Math.sin(a) * r * 0.4; if (Math.floor(t * 1.4 + hash(i, 6) * 9) % 6) { ctx.fillStyle = i % 4 ? '#eaf4ff' : '#ffc8d8'; ctx.fillRect(Math.round(d.great[0] + u * c - v * s), Math.round(d.great[1] + v * c + u * s), 1, 1) } }
    }
    const ROSE = ink(rgb('#c86a94'))
    const GIANT = [shades('#141c30', '#2c5a64', '#4a9690', '#8ad0b4', '#d8f8dc'), shades('#141c30', '#24505e', '#3c8084', '#6cb8a8', '#b8ecd0'), shades('#141c30', '#5c5a54', '#a89470', '#e0cc98', '#fff4cc')], RINGS = shades('#3c4a54', '#6c7c78', '#a8a890', '#dcd4ac', '#fff8d8')
    function giant(ctx: Ctx, d: Plan, t: number) {
        const R = Math.round(27 * d.k), O = Math.round(R * 2.15), w = O * 2 + 1, h = Math.round(R * 2.5), cx = O, cy = h / 2, tilt = 0.3, c = Math.cos(-0.24), s = Math.sin(-0.24)
        const moon = (i: number) => { const a = t * (0.09 - i * 0.02) + i * 2.3, far = R * (1.75 + i * 0.4); return [d.great[0] + Math.cos(a) * far * c - Math.sin(a) * far * 0.2 * s, d.great[1] + Math.cos(a) * far * s * -1 + Math.sin(a) * far * 0.2, Math.sin(a), 2 + (i % 2)] }
        const show = (i: number) => { const [x, y, , r] = moon(i); for (let b = -r; b <= r; b++) for (let a = -r; a <= r; a++) if (Math.hypot(a, b) < r + 0.3) { ctx.fillStyle = a - b > 0 ? ['#f0e8d8', '#c8b8a8', '#ffd0a0'][i] : ['#7c84a0', '#6c6478', '#a86c58'][i]; ctx.fillRect(Math.round(x + a), Math.round(y + b), 1, 1) } }
        for (let i = 0; i < 3; i++) if (moon(i)[2] < 0) show(i)
        sky(ctx, Math.round(d.great[0] - cx), Math.round(d.great[1] - cy), w, h, (x, y) => {
            const a = x - cx, b = y - cy, u = a * c + b * s, v = b * c - a * s, q = Math.hypot(u, v), r = Math.hypot(u, v / tilt) / R, onRing = r > 1.28 && r < 2.1 && Math.abs(r - 1.72) > 0.035
            // The near half of the rings hides the ball, the ball hides the far half.
            if (onRing && (v > 0 || q > R)) { const shadow = v < 0 && u < -R * 0.1 && Math.abs(v / tilt + R * 1.2) < R * 0.9 && Math.abs(u + R * 0.8) < R * 0.55, i = step((0.42 + noise(r * 21, 3, 2) * 0.6) * (shadow ? 0.25 : 1), 5, x, y); return i < 0 ? 0 : RINGS[i] }
            if (q > R) return 0
            const z = Math.sqrt(1 - (q / R) ** 2), lon = Math.asin(clamp(u / Math.sqrt(R * R - v * v + 0.1), -1, 1)) * 14 + t * 1.1, wavy = v + (noise(lon * 0.22, v * 0.4, 4) - 0.5) * 3.4, belt = noise(wavy * 0.36 + 20, 1, 9)
            const eye = Math.hypot((((lon + 60) % 88) - 44) * 0.5, (v - R * 0.32) * 1.3), kind = eye < 4.4 ? 2 : belt > 0.62 ? 2 : belt > 0.42 ? 0 : 1, under = Math.abs(v / tilt - R * 1.6) < R * 0.36 && v > 0 ? 0.62 : 1
            const light = clamp((u / R) * 0.55 - (v / R) * 0.42 + z * 0.62) * 1.12 * under + 0.03, i = Math.max(0, step(light, 5, x, y)); return GIANT[kind][i]
        })
        for (let i = 0; i < 3; i++) if (moon(i)[2] >= 0) show(i)
    }
    const GASES = shades('#122c5c', '#1f56a0', '#3c94dc', '#8ad4ff', '#f0fcff'), DUST = shades('#34283c', '#6c4c50', '#b08468', '#f0cc98', '#fffaf0')
    function comet(ctx: Ctx, d: Plan, t: number) {
        const { great, k } = d, w = Math.round(172 * k), h = Math.round(74 * k), x0 = w - 24 * k, y0 = h - 16 * k + Math.sin(t * 0.3), c = Math.cos(0.36), s = Math.sin(0.36)
        sky(ctx, Math.round(great[0] + 46 * k - w), Math.round(great[1] + 26 * k - h), w, h, (x, y) => {
            // Along the tails and across them. Gas runs straight away from the sun, dust falls behind in an arc.
            const a = (x0 - x) / k, b = (y0 - y) / k, u = a * c + b * s, v = b * c - a * s, r = Math.hypot(a, b), head = Math.exp(-r / 3.4) * 1.7 + Math.exp(-r / 9) * 0.35
            if (u < -14) return 0
            const far = Math.max(0, u), run = noise(u * 0.09 + t * 1.5, v * 0.55 + 20, 3), fine = noise(u * 0.05 + t * 2.4, v * 1.5 + 9, 5)
            const gas = u > -2 ? Math.exp(-((v - 1) ** 2) / (2 + far * 0.16)) * Math.exp(-far / 74) * (0.35 + fine * 0.95) : 0, low = v + 1.5 + far * far * 0.0021, dust = u > -2 ? Math.exp(-(low ** 2) / (3 + far * 0.62)) * Math.exp(-far / 58) * (0.4 + run * 0.85) : 0
            const i = step(Math.max(gas, dust, 0) + head, 5, x, y); return i < 0 ? 0 : (gas > dust * 0.85 && r > 5 ? GASES : DUST)[i]
        })
        ctx.drawImage(sprite('comet'), Math.round(great[0] + 46 * k - w + x0) - 2, Math.round(great[1] + 26 * k - h + y0) - 2)
        // Entries of a journal: small ones fall now and then.
        for (let i = 0; i < 4; i++) { const f = (t * 0.22 + i * 0.29) % 1.6; if (f > 0.5) continue; const n = Math.floor(t * 0.22 + i * 0.29) * 7 + i, sx = lerp(d.left + 60 * k, d.right, hash(n, 8)), sy = hash(n, 9) * d.base * 0.4; for (let q = 0; q < 9; q++) { const m = f * 90 - q * 1.6; if (m < 0) continue; ctx.fillStyle = `rgb(230 244 255 / ${(1 - q / 9) * (1 - f * 2)})`; ctx.fillRect(Math.round(sx + m * 0.9), Math.round(sy + m * 0.4), 1, 1) } }
    }
    const SUN = shades('#8a3418', '#d8602c', '#ff9a40', '#ffcc68', '#fff0b0', '#ffffff')
    function system(ctx: Ctx, info: Info, d: Plan, t: number) {
        const [cx, cy] = d.great, k = d.k, count = clamp(info.online, 0, 9), tones = [['#9ad8ff', '#3c74b8'], ['#ffc080', '#a8583c'], ['#b0f0a8', '#3c8a5c'], ['#ffa0a0', '#a03c5c'], ['#e0c8ff', '#7454b0'], ['#fff0b8', '#b88c44'], ['#a0f4e4', '#348890'], ['#ffd0e4', '#b05c84'], ['#d8e0f4', '#6c7ca4']]
        const orbit = (i: number) => lerp(18, 60, i / Math.max(3, count - 1)) * k
        const place = (i: number): [number, number, number] => { const far = orbit(i), a = i * 2.4 + 0.6 + t * 0.5 * Math.pow(far / (18 * k), -1.5); return [cx + Math.cos(a) * far, cy + Math.sin(a) * far * 0.4 - Math.cos(a) * far * 0.16, Math.sin(a)] }
        for (let i = 0; i < count; i++) { const far = orbit(i); for (let q = 0; q < far * 6; q++) { if (q % 5 > 2) continue; const a = (q / (far * 6)) * TAU; ctx.fillStyle = Math.sin(a) > 0 ? '#a8805c' : '#5c4648'; ctx.fillRect(Math.round(cx + Math.cos(a) * far), Math.round(cy + Math.sin(a) * far * 0.4 - Math.cos(a) * far * 0.16), 1, 1) } }
        // One planet for every device that is in the network; the sun is the router.
        const ball = (i: number) => {
            const [x, y, up] = place(i), r = ([3, 4.4, 3.6, 5][i % 4] + up * 0.5) * (d.small ? 0.7 : 1), toX = cx - x, toY = cy - y, l = Math.hypot(toX, toY) || 1
            for (let b = -6; b <= 6; b++) for (let a = -6; a <= 6; a++) if (Math.hypot(a, b) <= r) { const lit = (a * toX + b * toY) / l / r + (((a + b) & 1) ? 0.12 : -0.12); ctx.fillStyle = lit > 0.45 ? '#ffffff' : lit > -0.2 ? tones[i % 9][0] : lit > -0.7 ? tones[i % 9][1] : '#241a28'; ctx.fillRect(Math.round(x) + a, Math.round(y) + b, 1, 1) }
            if (i % 4 === 3) for (let q = 0; q < 60; q++) { const a = (q / 60) * TAU, u = Math.cos(a) * r * 1.9, v = Math.sin(a) * r * 0.5; if (v < 0 && Math.hypot(u, v) < r + 0.6) continue; ctx.fillStyle = v < 0 ? '#a88c78' : '#ffe8c0'; ctx.fillRect(Math.round(x + u), Math.round(y + v - u * 0.25), 1, 1) }
        }
        for (let i = 0; i < count; i++) if (place(i)[2] < 0) ball(i)
        const R = 9 * k, S = Math.round(R + 13)
        sky(ctx, Math.round(cx) - S, Math.round(cy) - S, S * 2 + 1, S * 2 + 1, (x, y) => { const a = x - S, b = y - S, q = Math.hypot(a, b), hot = noise(a * 0.4 + t * 0.5, b * 0.4 - t * 0.3, 6); if (q > R) { const ray = Math.pow(clamp(1 - (q - R) / (7 + noise(Math.atan2(b, a) * 3 + 9, t * 0.5, 4) * 5)), 1.5) * 0.45, i = step(ray, 6, x, y); return i < 0 ? 0 : SUN[Math.min(2, i)] } return SUN[clamp(step(1.12 - (q / R) ** 3 * 0.5 - (hot - 0.5) * 0.5, 6, x, y), 2, 5)] })
        for (let i = 0; i < count; i++) if (place(i)[2] >= 0) ball(i)
    }
    /** Pillars of dust; stars that have just been born shine on their edges. */
    function pillars(ctx: Ctx, d: Plan) {
        const { great, k, base } = d, w = Math.round(116 * k), x0 = Math.round(great[0] - w / 2), H = base + 10
        for (let y = 0; y < H; y++) for (let x = 0; x < w; x++) {
            // How deep in the dust a place is; the difference towards the light shows which side of a fold it is on.
            const depth = (u: number, v: number) => {
                const wave = (fbm(u * 0.045, v * 0.05, 3, 12) - 0.5) * 34, rough = (fbm(u * 0.21, v * 0.17, 3, 15) - 0.5) * 11; let deep = -9
                for (const [cx, top, wide, lean] of [[30, -33, 8, 0.2], [44, -17, 4, 0.1], [66, -20, 7, 0.02], [92, -3, 8, -0.06]]) { const down = v - top + wave * 0.2; deep = Math.max(deep, down < 0 ? -9 : wide * Math.min(1, Math.sqrt(down / 8)) + down * 0.12 - Math.abs(u - cx + wave * 0.4 + down * lean) + rough) }
                return deep
            }
            const u = x / k, v = (y - great[1]) / k, deep = depth(u, v), fade = clamp((H - y) / 24); if (deep < 0 || BAYER[(y & 3) * 4 + (x & 3)] / 16 > fade) continue
            const slope = deep - depth(u + 1.6, v - 2.2), folds = (fbm(u * 0.13 + 8, v * 0.1 - u * 0.05, 3, 19) - 0.5) * 1.5, light = clamp(0.24 + folds + slope * 0.1) * 0.62 + (slope > 0 ? Math.exp(-deep / 2.3) * 0.85 : Math.exp(-deep / 1.1) * 0.35), i = clamp(step(light, 6, x, y), 0, 5)
            ctx.fillStyle = ['#160e1c', '#301a2a', '#54283a', '#8c4a40', '#d8905c', '#ffe4b0'][i]; ctx.fillRect(x0 + x, y, 1, 1)
        }
    }
    const BEAM = shades('#2c1c64', '#5438a8', '#8a6ae0', '#c0b0ff', '#ffffff')
    function pulsar(ctx: Ctx, d: Plan, t: number) {
        // A star that turns like a lighthouse; rings run out with every turn.
        const [cx, cy] = d.great, k = d.k, w = Math.round(120 * k), h = Math.round(86 * k), beat = t * 1.5, a = 0.62, dx = Math.sin(a) * Math.cos(beat), dy = -Math.cos(a), l = Math.hypot(dx, dy), near = Math.sin(a) * Math.sin(beat), flash = Math.pow(Math.max(0, near / Math.sin(a)), 6)
        sky(ctx, Math.round(cx - w / 2), Math.round(cy - h / 2), w, h, (x, y) => {
            const u = (x - w / 2) / k, v = (y - h / 2) / k, along = (u * dx + v * dy) / l, off = Math.abs(u * dy - v * dx) / l, far = Math.abs(along), r = Math.hypot(u, v), flat = Math.hypot(u, v / 0.3)
            const front = along * near > 0, cone = Math.max(0, 1 - off / (1.4 + far * 0.13)) * Math.exp(-far / 30) * (front ? 1.15 : 0.7), wave = Math.max(0, 1 - Math.abs(((flat - t * 13 + 400) % 20) - 10) / 1.6) * Math.exp(-flat / 26) * 0.62
            const light = cone + wave + Math.exp(-r / 2.6) * (1 + flash) + flash * Math.exp(-r / 9) * 0.6, i = step(light, 5, x, y); return i < 0 ? 0 : BEAM[i]
        })
    }
    const STAR = shades('#4c1418', '#8a2c1c', '#c84c20', '#f07c2c', '#ffb44c', '#ffe08c')
    function furnace(ctx: Ctx, d: Plan, t: number) {
        // An old red star; a ring is being built round it.
        const [cx, cy] = [d.great[0] + 8 * d.k, d.great[1] + 4 * d.k], R = Math.round(33 * d.k), S = R + Math.round(13 * d.k), c = Math.cos(-0.32), s = Math.sin(-0.32)
        const band = (front: boolean) => {
            const far = R * 1.6, n = Math.round(far * 7)
            for (let i = 0; i < n; i++) {
                const f = i / n, a = f * TAU + t * 0.025, up = Math.sin(a); if (up > 0 !== front) continue
                // A third of it is still only a lattice.
                const u = Math.cos(a) * far, v = up * far * 0.25, x = Math.round(cx + u * c - v * s), y = Math.round(cy + v * c + u * s), high = Math.round((front ? 3.4 : 2) + up * 1.4), bare = f > 0.62, seam = Math.floor(f * 72) !== Math.floor((f - 1 / n) * 72)
                if (bare) { ctx.fillStyle = front ? '#8a7488' : '#544458'; ctx.fillRect(x, y - high, 1, 1); ctx.fillRect(x, y + 1, 1, 1); if (seam) ctx.fillRect(x, y - high, 1, high + 2); if (seam && Math.floor(t * 3 + f * 90) % 9 === 0) { ctx.fillStyle = '#dffaff'; ctx.fillRect(x - 1, y - high, 2, 2) } continue }
                ctx.fillStyle = seam ? '#1c1626' : front ? '#4c4260' : '#382c40'; ctx.fillRect(x, y - high, 1, high + 2); ctx.fillStyle = front ? '#ffc07a' : '#b8603c'; ctx.fillRect(x, y - high, 1, 1); if (!seam && Math.floor(f * 216) % 3 === 1) { ctx.fillStyle = front ? '#ffe8a8' : '#c88a54'; ctx.fillRect(x, y - high + 2, 1, 1) }
            }
        }
        band(false)
        sky(ctx, Math.round(cx) - S, Math.round(cy) - S, S * 2 + 1, S * 2 + 1, (x, y) => {
            const a = x - S, b = y - S, q = Math.hypot(a, b), angle = Math.atan2(b, a)
            if (q > R) { const tongue = noise(Math.cos(angle) * 4 + 9, Math.sin(angle) * 4 + 9 + t * 0.12, 8), high = 3 + Math.max(0, tongue - 0.5) * 26 * d.k, i = step(clamp(1 - (q - R) / high) * 0.62 * (0.6 + noise(a * 0.35, b * 0.35 + t, 5) * 0.8), 6, x, y); return i < 0 ? 0 : STAR[Math.min(3, i)] }
            const z = Math.sqrt(1 - (q / R) ** 2 * 0.96), px = a / (0.5 + z * 0.5), py = b / (0.5 + z * 0.5), boil = noise(px * 0.26 + t * 0.14, py * 0.26, 3) * 0.6 + noise(px * 0.62 - t * 0.2, py * 0.62 + t * 0.1, 7) * 0.4, spot = noise(px * 0.1 + 30 + t * 0.02, py * 0.12, 11)
            return STAR[clamp(step(0.3 + z * 0.5 + (boil - 0.5) * 0.85 - (spot > 0.68 ? 0.34 : 0), 6, x, y), 0, 5)]
        })
        band(true)
    }

    // ---- The stops of the way. ----
    const WEB = shades('#0a2236', '#11465e', '#1a7682', '#46c0ac', '#c8fff0'), LOST = shades('#1a0c18', '#34141e', '#5c1c24', '#94302c', '#e0583c')
    /** A tunnel in space, held open by a frame: a ball in which another sky is seen. */
    function mouth(ctx: Ctx, d: Plan, t: number, shut: boolean) {
        const [cx, cy] = d.tunnel, R = shut ? d.T * (0.62 + 0.05 * Math.sin(t * 9)) : d.T + 0.3 * Math.sin(t * 1.3), S = d.T + 2, tones = shut ? LOST : WEB, F = d.T + 2.6, beat = Math.floor(t * 3), n = Math.round(F * 7)
        // The frame: a thin ring of plates with four machines on it.
        for (let i = 0; i < n; i++) { const a = (i / n) * TAU + t * 0.05, x = Math.round(cx + Math.cos(a) * F), y = Math.round(cy + Math.sin(a) * F); if ((i / n) * 24 % 3 < 0.5) continue; ctx.fillStyle = Math.sin(a) < -0.2 ? '#c8d4f0' : Math.sin(a) < 0.5 ? '#7c8ab8' : '#4a5480'; ctx.fillRect(x, y, 1, 1) }
        tunnel(ctx, Math.round(cx) - S, Math.round(cy) - S, S * 2 + 1, S * 2 + 1, (x, y) => {
            const a = x - S, b = y - S, q = Math.hypot(a, b) / R; if (q > 1.02) return 0
            if (q > 0.93) return tones[shut ? 4 : a - b > -R * 0.6 ? 4 : 3]
            // The nearer to the edge, the more of the other sky is drawn together there: stars become arcs.
            const angle = Math.atan2(b, a), pull = 0.5 / Math.pow(1.03 - q * q, 0.8), u = a * pull + t * 0.7, v = b * pull, mist = fbm(u * 0.17 + 5, v * 0.17 + 7, 3, 23), arcs = noise(angle * 3.2 + 20 + Math.sin(t * 0.2), q * 17 - t * 0.6, 9)
            // Far away in the middle a small galaxy turns.
            const swirl = q < 0.42 ? Math.exp(-q * 6) * (0.6 + 0.6 * Math.cos(angle * 2 - q * 9 - t * 0.8)) * 1.5 : 0, light = mist * 1.15 - 0.34 + Math.max(0, q - 0.45) * (arcs - 0.32) * 3.1 + swirl
            return tones[clamp(step(light, 5, x, y), 0, 4)]
        })
        for (let i = 0; i < 4; i++) { const a = Math.PI / 4 + (i * Math.PI) / 2, x = Math.round(cx + Math.cos(a) * (F + 0.6)), y = Math.round(cy + Math.sin(a) * (F + 0.6)); ctx.fillStyle = '#39426c'; ctx.fillRect(x - 1, y - 1, 4, 4); ctx.fillStyle = '#9aa8d4'; ctx.fillRect(x - 1, y - 1, 3, 3); ctx.fillStyle = '#e4ecff'; ctx.fillRect(x - 1, y - 1, 3, 1); ctx.fillStyle = shut ? (beat % 2 ? '#ff6a5a' : '#6c2028') : (beat + i) % 4 ? '#5cf0b8' : '#ffffff'; ctx.fillRect(x, y, 1, 1) }
    }
    /** A flag on a mast in the wind of the sun. */
    function pennant(ctx: Ctx, i: number, flag: string, x: number, y: number, t: number, alpha = 1) {
        x = Math.round(x); y = Math.round(y); ctx.fillStyle = '#c8d4f0'; ctx.fillRect(x, y - 13, 1, 13); ctx.fillStyle = '#ffd060'; ctx.fillRect(x, y - 14, 1, 1); if (!flag) return
        const image = flags[i](flag, () => smallFlag(flag, 14, 10)); ctx.globalAlpha = alpha
        for (let c = 0; c < 14; c++) { const dy = Math.round(Math.sin(c * 0.5 - t * 4) * Math.min(1, c / 4) * 0.9); ctx.drawImage(image, c, 0, 1, 10, x + 1 + c, y - 13 + dy, 1, 10) } ctx.globalAlpha = 1
    }
    /** A station: a wheel that turns to have weight in it. */
    function wheel(ctx: Ctx, d: Plan, t: number, front: boolean, dead: boolean) {
        const [cx, cy] = d.wheel, A = d.small ? 9 : 13, B = A * 0.4, p = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), w, h) }
        const n = A * 6; for (let i = 0; i < n; i++) { const a = (i / n) * TAU, up = Math.sin(a); if (up > 0 !== front) continue; const x = cx + Math.cos(a) * A, y = cy + up * B, lit = ((a + t * 0.25) * 14) / TAU % 1 < 0.5; p(x, y - 1, 1, 1, front ? '#f4f6ff' : '#8a94bc'); p(x, y, 1, 2, front ? (lit && !dead ? '#ffd878' : '#a8b4d8') : lit && !dead ? '#c89850' : '#5c6690'); p(x, y + 2, 1, 1, front ? '#6c78a4' : '#3c4468') }
        if (front) return
        for (let i = 0; i < 4; i++) { const a = t * 0.25 + (i * TAU) / 4; for (let q = 3; q < A; q++) p(cx + Math.cos(a) * q, cy + Math.sin(a) * q * 0.4 + 0.5, 1, 1, '#7c88b4') }
        p(cx - 2, cy - 5, 5, 10, '#b8c4e4'); p(cx + 1, cy - 5, 2, 10, '#6c78a4'); p(cx - 2, cy - 5, 5, 1, '#ffffff'); p(cx - 1, cy + 5, 3, 2, '#8a98c4'); p(cx - 1, cy - 2, 2, 1, dead ? '#ff6a5a' : '#8ae4ff'); p(cx - 1, cy + 1, 2, 1, dead ? '#6c2028' : '#8ae4ff')
    }
    const SEA = shades('#081630', '#0f2c5c', '#17498c', '#2470b8'), LAND = shades('#10304c', '#1c5c70', '#2c8c8c', '#5cc4a8'), NET = shades('#1c5c94', '#38a0d8', '#8ae4ff')
    /** The internet: a world in a net of light. */
    function globe(ctx: Ctx, d: Plan, t: number) {
        const [cx, cy] = d.net, R = d.N, S = R + 3, c = Math.cos(0.36), s = Math.sin(0.36)
        cities(ctx, cx - S, cy - S, S * 2 + 1, S * 2 + 1, (x, y) => {
            const a = x - S, b = y - S, q = Math.hypot(a, b); if (q > R + 2.6) return 0
            if (q > R + 0.3) return BAYER[(y & 3) * 4 + (x & 3)] < (q < R + 1.3 ? 11 : 4) && a - b > -R * 0.9 ? AIR : 0
            const z = Math.sqrt(Math.max(0, R * R - q * q)), u = a * c + b * s, v = b * c - a * s, lat = Math.asin(clamp(v / R, -1, 1)), lon = Math.atan2(u, z) + t * 0.22, light = clamp((a / R) * 0.5 - (b / R) * 0.3 + (z / R) * 0.62), k = clamp(step(light, 4, x, y), 0, 3)
            const near = (value: number, every: number, wide: number) => Math.abs(value / every - Math.round(value / every)) * every < wide, meridian = near(lon, TAU / 10, 0.62 / Math.max(2, Math.hypot(u, z))), parallel = near(lat, 0.52, 0.62 / R)
            if (meridian && parallel) return KNOT
            if (meridian || parallel) return NET[clamp(k, 0, 2)]
            const ground = noise(Math.cos(lon) * Math.cos(lat) * 2.2 + 9, Math.sin(lon) * Math.cos(lat) * 2.2 + lat * 1.4 + 9, 4) > 0.54
            return ground && hash(Math.floor(lon * 7), Math.floor(lat * 7), 3) > 0.74 ? KNOT : (ground ? LAND : SEA)[k]
        })
        // Letters fly over it from town to town.
        for (let i = 0; i < 4; i++) { const f = (t * 0.35 + i / 4) % 1, a0 = i * 1.9 + 0.4, a1 = a0 + 1.9, x0 = Math.cos(a0) * R * 0.8, y0 = Math.sin(a0) * R * 0.7, x1 = Math.cos(a1) * R * 0.8, y1 = Math.sin(a1) * R * 0.7; for (let q = 0; q <= 12; q++) { const k = q / 12, high = 1 + Math.sin(k * Math.PI) * 0.62, px = cx + lerp(x0, x1, k) * high, py = cy + lerp(y0, y1, k) * high; if (k <= f) { ctx.fillStyle = f - k < 0.12 ? '#ffffff' : `rgb(255 214 130 / ${0.75 * (1 - f)})`; ctx.fillRect(Math.round(px), Math.round(py), 1, 1) } } }
    }
    const AIR = ink(rgb('#5ac0ff'), 170), KNOT = ink(rgb('#fff2b8'))
    const cross = (ctx: Ctx, x: number, y: number, t: number) => { const hot = Math.floor(t * 4) % 2 ? '#ff6a5a' : '#c02c3c'; x = Math.round(x); y = Math.round(y); for (const [spread, colour] of [[1, '#2a0812'], [0, hot]] as const) { ctx.fillStyle = colour; for (let q = -5; q <= 5; q++) { ctx.fillRect(x + q - spread, y + q - spread, 2 + spread * 2, 1 + spread * 2); ctx.fillRect(x + q - spread, y - q - spread, 2 + spread * 2, 1 + spread * 2) } } }

    const SEAS = shades('#0a2444', '#123c6c', '#1c5c98', '#2c84c4', '#58b8e4', '#a8e8fc'), FOAM = ink([255, 255, 255]), SPRAY = ink(rgb('#c8f0ff'))
    /** A world without land: waves as high as mountains run round it. */
    function ocean(ctx: Ctx, cx: number, cy: number, R: number, t: number) {
        const S = R + 17, waves = [[0.3, 15, 0.95], [2.5, 10, 0.8], [4.3, 13, 0.9]].map(([start, tall, long]) => [start + t * 0.13, (tall * R) / 17, long])
        water(ctx, Math.round(cx) - S, Math.round(cy) - S, S * 2 + 1, S * 2 + 1, (x, y) => {
            const u = x - S, v = y - S, d = Math.hypot(u, v); if (d > S) return 0
            const a = Math.atan2(u, -v), light = clamp(0.5 + (u / S) * 0.62 - (v / S) * 0.3)
            for (const [crest, tall, long] of waves) {
                // The back of a wave is long, its front hangs over; the lip breaks into foam.
                const ahead = ((a - crest + Math.PI * 41) % TAU) - Math.PI, up = d - R; if (ahead < -long || ahead > 0.36) continue
                const top = ahead < 0 ? tall * Math.pow(1 + ahead / long, 1.7) : tall * (1 - (ahead / 0.36) ** 2 * 0.42), low = ahead < 0.05 ? -9 : tall * (0.2 + ahead * 1.75), deep = top - up
                if (deep < 0) { if (deep > -2.5 && ahead > -0.16 && hash(x, y, Math.floor(t * 9)) > 0.74) return SPRAY; continue }
                if (up < low || up < -2) continue
                if (deep < (ahead > -0.22 ? 1.8 : 0.9) || (ahead > 0.05 && up < low + 1.1)) return FOAM
                const line = noise(ahead * 9 - t * 0.5, up * 0.75, 4), i = clamp(step(0.28 + light * 0.3 + (up / tall) * 0.42 + (line > 0.62 ? 0.2 : 0), 6, x, y), 0, 5); return SEAS[i]
            }
            const ripple = Math.sin(a * 11 + t * 1.3) * 0.5; if (d > R + ripple) return 0; if (d > R + ripple - 0.9) return light > 0.4 ? FOAM : SEAS[4]
            // Storms turn on its face.
            const z = Math.sqrt(Math.max(0, 1 - (d / R) ** 2)); let cloud = 0; for (const [sx, sy, wide, turn] of [[-0.3, -0.15, 0.62, 1], [0.42, 0.45, 0.4, -1]]) { const p = (u / R - sx) / wide, q = (v / R - sy) / wide, far = Math.hypot(p, q); if (far < 1) cloud = Math.max(cloud, (0.5 + 0.5 * Math.cos(Math.atan2(q, p) * 2 * turn - Math.log(far + 0.06) * 4.4 + t * 0.5)) * (1 - far)) }
            if (cloud > 0.5) return light > 0.42 ? FOAM : SEAS[4]
            return SEAS[clamp(step(light * 0.62 + z * 0.22 + (noise(u * 0.3 + t * 0.3, v * 0.7, 6) - 0.5) * 0.3 + cloud * 0.5, 6, x, y), 0, 5)]
        })
    }

    const SUNS: [number, number, number][] = [[0.8, 0.35, 0.55], [0.5, 0.6, 0.7], [0.7, 0.5, 0.6], [0.8, 0.3, 0.6], [0.85, 0.25, 0.5], [0.5, 0.7, 0.6], [0.75, 0.4, 0.5], [0.8, 0.35, 0.5]]
    return {
        pointer: 'waves',
        tile: info => {
            const p = cell(info), n = 128, gas = GAS[info.page] ?? GAS[0]
            return { size: n * p, image: sheet(n * p, n * p, ctx => {
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(sheet(n, n, inner => {
                    inner.fillStyle = `rgb(${DEEP.join(' ')})`; inner.fillRect(0, 0, n, n)
                    // Thin clouds whose edges meet when the tile repeats.
                    for (let y = 0; y < n; y++) for (let x = 0; x < n; x++) { const i = step((seamless(x, y, n, 0.028, 0.04, 3, info.page + 60) - 0.47) * 2.1, 3, x, y); if (i >= 0) { inner.fillStyle = `rgb(${mix(DEEP, gas[1], i ? 0.72 : 0.42).map(Math.round).join(' ')})`; inner.fillRect(x, y, 1, 1) } }
                    for (let i = 0; i < 90; i++) { const v = hash(i, 5); inner.fillStyle = v > 0.86 ? '#6c76ac' : v > 0.5 ? '#3a4070' : '#232848'; inner.fillRect(Math.floor(hash(i, 6) * n), Math.floor(hash(i, 7) * n), 1, 1) }
                    for (const [x, y] of [[23, 34], [97, 88]]) twinkle(inner, x, y, 1, '#4c5690')
                }), 0, 0, n * p, n * p)
            }) }
        },
        top: {
            fps: 15,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t, since) {
                const d = plan(info), { W, base, first, near, R } = d, key = [info.w, info.base, info.left, info.right, info.page, info.phone].join(), dead = info.gap >= 0, shut = info.gap === 1, beat = Math.floor(t * 4)
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info, d)), 0, 0)
                // Bright stars drift by; near the hole they run round it.
                for (let i = 0; i < W / 5; i++) {
                    const x = (hash(i, 11, info.page) * (W + 20) + t * (first ? 0.7 : 0.25)) % (W + 20) - 10, y = hash(i, 12, info.page) * (base - 6), on = Math.floor(t * 2 + hash(i, 13) * 40) % 11, colour = on ? ['#ffffff', '#ffe8c4', '#c4dcff'][i % 3] : '#7c86bc', big = i % 9 === 0 && on > 2 ? 1 : 0
                    if (!first) { twinkle(ctx, Math.round(x), Math.round(y), big, colour); continue }
                    const [a, b, c, e, far] = bend(x, y, d.great[0], d.great[1], ring(d)); twinkle(ctx, Math.round(a), Math.round(b), far > 0.2 ? 0 : big, colour); if (far > 0.45) r(c, e, 1, 1, '#aab4e4')
                }
                if (first) hole(ctx, info, d, t); else if (info.page === 1) galaxy(ctx, d, t); else if (info.page === 2) giant(ctx, d, t); else if (info.page === 3) comet(ctx, d, t); else if (info.page === 4) system(ctx, info, d, t); else if (info.page === 6) pulsar(ctx, d, t); else if (info.page === 7) furnace(ctx, d, t)

                // ---- The way: out along the upper side, back along the lower one.
                const proxy = info.road.length > 3, P = near, M = d.tunnel, S = d.wheel, N = d.net, pad: Spot = [P[0], P[1] - R - 10]
                const { way, half } = ways(key + info.road.length, () => { const way = track(first ? [pad, [P[0] + 1, pad[1] - 7], [P[0] + 16 * d.k, pad[1] - 8], [M[0] - 16 * d.k, M[1] - 2], M, [M[0] + 18 * d.k, M[1] + 2], ...(proxy ? [[S[0] - 10 * d.k, S[1] - 2], [S[0] + 14 * d.k, S[1] - 3]] as Spot[] : []), [N[0] - 24 * d.k, N[1] - 14 * d.k], [N[0] - 2, N[1] - d.N - 11], [N[0] + d.N + 8, N[1] - 3], [N[0], N[1] + d.N + 4], [N[0] - 26 * d.k, N[1] + 6 * d.k], ...(proxy ? [[S[0], S[1] + 10 * d.k]] as Spot[] : []), [M[0] + 16 * d.k, M[1] + 11 * d.k], M, [M[0] - 18 * d.k, M[1] + 3], [P[0] + 24 * d.k, pad[1] + 6], [P[0] + 9 * d.k, pad[1] - 6], pad] : [pad, [P[0] + 1, pad[1] - 7], [P[0] + 18 * d.k, pad[1] - 9], [M[0] - 30 * d.k, M[1] - 8], M, [M[0] - 26 * d.k, M[1] + 12 * d.k], [P[0] + 28 * d.k, pad[1] + 9], [P[0] + 10 * d.k, pad[1] - 6], pad]); return { way, half: way.reduce((far, p, i) => (p[0] > way[far][0] ? i : far), 0) } })
                const n = way.length, at = (stop: Spot) => { let best = 0, low = 1e9; for (let i = 0; i < half; i++) { const q = Math.hypot(way[i][0] - stop[0], way[i][1] - stop[1]); if (q < low) { low = q; best = i } } return best }
                // The rocket waits before the stop that does not answer. Only the home page shows what lies behind the tunnel.
                const stuck = dead && (first || shut), end = stuck ? Math.max(8, at(info.gap === 1 ? M : info.gap === 2 && proxy ? S : N) - 20) : n - 1
                for (let i = 0; i < n; i += 1) if ((i + n * 4 - Math.floor(t * 5)) % 6 < 2 && (i < end || !stuck)) { const [x, y] = way[i]; if (Math.hypot(x - P[0], y - P[1]) > R + 5) r(x, y, 1, 1, i < half ? 'rgb(150 200 255 / 0.55)' : 'rgb(255 196 120 / 0.4)') }

                // Where the rocket is: it stands at home, flies out and comes back; a quick server makes it hurry.
                const T = tripTime(info, 40, 20), cycle = (t + T * 0.24) % T, wait = T * 0.14, gone = clamp((cycle - wait) / (T - wait)), flies = open(info) && !stuck, i = stuck ? end : flies ? Math.min(n - 1, Math.floor(ease(gone) * 0.4 * n + gone * 0.6 * n)) : 0
                const [x, y] = way[i], [ax, ay] = way[Math.max(0, i - 2)], [bx, by] = way[Math.min(n - 1, i + 3)], away = Math.hypot(x - M[0], y - M[1]), inside = !shut && away < d.T - 1, landed = i < 7 || i > n - 7, angle = landed ? -Math.PI / 2 : stuck ? Math.atan2(way[end][1] - way[end - 8][1], way[end][0] - way[end - 8][0]) : Math.atan2(by - ay, bx - ax), hx = Math.cos(angle), hy = Math.sin(angle)
                const bob = stuck ? Math.sin(t * 1.6) * 1.4 : 0, burning = flies && gone > 0 && gone < 1
                const fly = () => {
                    if (inside) return
                    // The beam of its lamp goes first.
                    const swing = stuck ? Math.sin(t * 1.1) * 0.6 : 0, lx = Math.cos(angle + swing), ly = Math.sin(angle + swing)
                    if (!landed || !flies) for (let q = 9; q < 25; q++) for (let s = -(q - 7) * 0.34; s <= (q - 7) * 0.34; s++) { const px = Math.round(x + lx * q - ly * s), py = Math.round(y + bob + ly * q + lx * s); if ((px + py) & 1) r(px, py, 1, 1, `rgb(255 240 170 / ${0.5 * (1 - q / 25)})`) }
                    if (burning) for (let q = 0; q < 11; q++) { const f = (t * 3 + q / 11) % 1, s = (hash(q, 3) - 0.5) * 3 * f; r(x - hx * (8 + f * 9) - hy * s, y - hy * (8 + f * 9) + hx * s, f < 0.4 ? 2 : 1, f < 0.4 ? 2 : 1, f < 0.25 ? '#fff6c8' : f < 0.55 ? '#ffb040' : f < 0.8 ? '#e0502c' : '#6c4060') }
                    ctx.drawImage(rocket(angle), Math.round(x) - 10, Math.round(y + bob) - 10)
                }

                // ---- Worlds and stops, from the far ones to the near ones.
                const swing = first ? 0.22 * Math.sin(t * 0.12) + 0.05 : t * 0.05, own = worlds(key, () => { const ground = GROUND[info.page] ?? GROUND[0]; return world(R, 18, ground, SUNS[info.page] ?? SUNS[0], info.page + 2, ground.build, ground.face) }), behindNet = first && i > half - 3 && x > N[0] + 2
                if (behindNet) fly()
                if (first) {
                    if (proxy) { wheel(ctx, d, t, false, dead && info.gap <= 2) }
                    ctx.globalAlpha = dead ? 0.5 : 1; globe(ctx, d, t); ctx.globalAlpha = 1
                    for (let q = 0; q < 3; q++) { const a = t * (0.5 + q * 0.13) + q * 2.1, up = Math.sin(a), far = d.N + 6 + q * 2; if (up > -0.2 || Math.abs(Math.cos(a)) * far > d.N) r(N[0] + Math.cos(a) * far, N[1] + up * far * 0.34 - Math.cos(a) * (q - 1) * 4, 2, 1, q % 2 ? '#ffe08a' : '#c8f4ff') }
                }
                mouth(ctx, d, t, shut); pennant(ctx, 0, info.road[1]?.flag ?? '', M[0], M[1] - d.T - 2, t, shut ? 0.5 : 1)
                if (!behindNet && !landed) fly()
                if (first && proxy) { wheel(ctx, d, t, true, dead && info.gap <= 2); pennant(ctx, 1, info.road[2]?.flag ?? '', S[0], S[1] - 5, t, dead && info.gap <= 2 ? 0.5 : 1) }
                if (landed) fly()
                /** Satellites, one for every device in the network: half of the way they are behind the moon. */
                const swarm = (back: boolean) => { const count = clamp(info.online, 0, 12); for (let q = 0; q < count; q++) { const a = t * (0.32 - (q % 3) * 0.05) + (q / count) * TAU, far = R + 17 + (q % 3) * 3, lean = [-0.5, 0.35, 0.05][q % 3], up = Math.sin(a) * far * 0.34, px = Math.round(P[0] + Math.cos(a) * far * Math.cos(lean) - up * Math.sin(lean)), py = Math.round(P[1] + Math.cos(a) * far * Math.sin(lean) + up * Math.cos(lean)); if (Math.sin(a) < 0 !== back) continue; r(px - 4, py, 3, 2, back ? '#24407c' : '#4c86e0'); r(px + 2, py, 3, 2, back ? '#24407c' : '#4c86e0'); r(px - 1, py - 1, 3, 3, back ? '#8a94b4' : '#f0f4ff'); r(px, py - 2, 1, 1, (beat + q) % 5 ? '#6af0a0' : '#ffffff') } }
                if (info.page === 4) swarm(true)
                if (info.page === 1) ocean(ctx, P[0], P[1], R, t); else own.draw(ctx, P[0], P[1], swing)
                if (info.page === 4) swarm(false)
                if (stuck) { const [cx, cy] = info.gap === 1 ? M : info.gap === 2 && proxy ? S : N; cross(ctx, cx, cy, t) }

                // ---- What moves on the world itself.
                const on = (sx: number, sy: number) => own.spot(P[0], P[1], swing, sx, sy), L = Math.round(TAU * R)
                const smoke = (sx: number, sy: number, colour = '230 230 250') => { for (let q = 0; q < 5; q++) { const f = (t * 0.4 + q / 5) % 1, [px, py] = on(sx + Math.sin(f * 5 + q) * 1.2, sy + f * 11); r(px, py, 1 + f * 2, 1 + f * 2, `rgb(${colour} / ${0.55 * (1 - f)})`) } }
                if (info.page === 5) {
                    // Wind carries sand off the edge of the world.
                    for (let q = 0; q < 26; q++) { const f = (t * 0.1 + hash(q, 1)) % 1, a = hash(q, 2) * TAU + f * 1.1, far = R + 1 + hash(q, 3) * 5 + f * f * 12; r(P[0] + Math.sin(a) * far, P[1] - Math.cos(a) * far, 2, 1, `rgb(255 200 150 / ${0.75 * (1 - f)})`) }
                } else if (info.page === 6) {
                    // The dish listens to the star.
                    const [bx0, by0] = on(L * 0.29, 0), [tx, ty] = on(L * 0.29, 8), a = Math.sin(t * 0.4) * 0.5 - 0.5; for (let q = 0; q <= 8; q++) r(lerp(bx0, tx, q / 8), lerp(by0, ty, q / 8), 1, 1, '#c8d4ec'); for (let q = -6; q <= 6; q++) { const px = tx - Math.sin(a) * q * 0.9 + Math.cos(a) * (q * q) * 0.09, py = ty + Math.cos(a) * q * 0.9 + Math.sin(a) * (q * q) * 0.09; r(px, py, 2, 2, q < 0 ? '#f4f8ff' : '#a8b4d4') } r(tx + Math.cos(a) * 5, ty + Math.sin(a) * 5, 2, 2, beat % 3 ? '#8affc8' : '#ffffff')
                } else if (info.page === 7) {
                    smoke(L * 0.2 + 1, 13, '200 190 210'); smoke(L * 0.8 + 1, 13, '200 190 210')
                    for (const [k, size, way0] of [[0.42, 7, 1], [0.9, 5.5, -1]] as const) { const [gx, gy] = on(L * k, size * 0.35), a0 = t * 0.7 * way0; for (let b = -9; b <= 9; b++) for (let a = -9; a <= 9; a++) { const q = Math.hypot(a, b), tooth = Math.cos((Math.atan2(b, a) - a0) * 9) > 0; if (q > size + (tooth ? 1.6 : 0) || q < 1.6 || Math.hypot(gx + a - P[0], gy + b - P[1]) < R) continue; r(gx + a, gy + b, 1, 1, q > size - 0.6 ? '#ffc878' : q < 3 ? '#a8683c' : (a - b) > 0 ? '#d8944c' : '#9a5c38') } }
                }
                // A section opens with a ring that runs through the sky.
                if (since < 0.45 && !info.still) { const f = since / 0.45, far = f * W * 0.6; for (let q = 0; q < 200; q++) { const a = (q / 200) * TAU, px = d.great[0] + Math.cos(a) * far, py = d.great[1] + Math.sin(a) * far * 0.62; if (py < base) r(px, py, 1, 1, `rgb(190 220 255 / ${0.7 * (1 - f)})`) } }
            },
        },
        // The page ends on the ground of a small world: a camp by the fire, the rocket stands behind the pines.
        bottom: {
            fps: 8,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), left = Math.round(info.left / p), right = Math.round(info.right / p), low = info.phone ? 34 : 9, mid = info.phone ? W / 2 : (left + right) / 2, bow = info.phone ? 0.0016 : 0.00042
                const fire = Math.round(info.phone ? right - 50 : right - 78), ground = (x: number) => { const camp = ease(1.6 - Math.abs(x - fire) / 30); return Math.round(H - low - 9 + lerp((x - mid) ** 2 * bow, (fire - mid) ** 2 * bow, camp) + (noise(x * 0.09, 3, 6) - 0.5) * 3 * (1 - camp)) }
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                ctx.imageSmoothingEnabled = false
                for (let i = 0; i < W / 7; i++) { const on = Math.floor(t * 1.6 + hash(i, 3) * 30) % 8; twinkle(ctx, Math.floor(hash(i, 1) * W), Math.floor(hash(i, 2) * (H - low - 26)), i % 8 === 0 && on > 2 ? 1 : 0, on ? ['#e8ecff', '#ffe8c4', '#a8c4ff'][i % 3] : '#4c5688') }
                ctx.drawImage(camp([W, H, left, right, info.phone].join(), () => sheet(W, H, inner => {
                    const q = (x: number, y: number, w: number, h: number, colour: string) => { inner.fillStyle = colour; inner.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                    const tree = (x: number, h: number, dark: string, pale: string) => { const g = ground(x) + 1; q(x, g - 3, 1, 3, '#3a2434'); for (let y = 0; y < h; y++) { const half = Math.floor(((y % 4) + 1) * 0.55 + (y / h) * h * 0.2); q(x - half, g - 2 - h + y, half * 2 + 1, 1, dark); q(x + 1, g - 2 - h + y, half, 1, pale) } }
                    for (let i = 0; i < W / 9; i++) { const x = Math.floor(hash(i, 41) * W); if (Math.abs(x - fire) > 34) tree(x, 9 + Math.floor(hash(i, 42) * 9), '#101a34', '#16264a') }
                    for (let x = 0; x < W; x++) { const g = ground(x), warm = clamp(1 - Math.abs(x - fire) / 40); q(x, g, 1, H - g, '#1a2242'); q(x, g, 1, 1, warm > 0.45 ? '#c8a060' : warm > 0.12 ? '#5c7a5c' : '#3a6a5c'); q(x, g + 1, 1, 2, warm > 0.35 ? '#6c5848' : '#264a50'); if (hash(x, 43) > 0.75) q(x, g - 1, 1, 1, warm > 0.3 ? '#e0b868' : '#3a6a5c'); for (let y = g + 4; y < H; y += 3) if (hash(x >> 1, y, 9) > 0.92) q(x, y, 2, 1, '#2c3660') }
                    for (let i = 0; i < W / 22; i++) { const x = Math.floor(hash(i, 51) * W); if (Math.abs(x - fire) > 26 && Math.abs(x - fire + 52) > 14) tree(x, 13 + Math.floor(hash(i, 52) * 10), '#173850', '#23566a') }
                    // The tent and a log.
                    const g = ground(fire + 28), x = fire + 15
                    for (let y = 0; y < 15; y++) { q(x + 14 - y, g - 14 + y, y, 1, y % 5 === 4 ? '#d08838' : '#f0ac54'); q(x + 14, g - 14 + y, y, 1, y % 5 === 4 ? '#6c3834' : '#8a4a3c'); q(x + 14 - y, g - 14 + y, 1, 1, '#ffd890') } for (let y = 0; y < 9; y++) q(x + 12 - (y >> 2), g - 8 + y, 3 + (y >> 2), 1, '#3c1c2c'); q(x + 13, g - 16, 1, 3, '#c8d4f0'); q(x + 14, g - 16, 4, 2, '#ff6a5a')
                    q(fire - 21, g - 3, 15, 4, '#6c4030'); q(fire - 21, g - 3, 15, 1, '#b07c50'); q(fire - 21, g - 1, 15, 1, '#54303a'); q(fire - 22, g - 2, 1, 2, '#e8bc88'); for (const [dx, w] of [[-6, 3], [4, 3], [-2, 2]]) q(fire + dx, g, w, 1, '#8a88a8')
                })), 0, 0)
                // The rocket has landed; its lamp still turns.
                const px = fire - (info.phone ? 36 : 52), g = ground(px) + 1, turn = Math.sin(t * 0.7); ctx.drawImage(rocket(-Math.PI / 2), px - 10, g - 19)
                for (let q = 2; q < 40; q++) for (let s = -q * 0.16; s <= q * 0.16; s++) { const x = Math.round(px + (turn > 0 ? 1 : -1) * q), y = Math.round(g - 17 + s - q * 0.12); if ((x + y) & 1) r(x, y, 1, 1, `rgb(255 240 170 / ${0.34 * (1 - q / 40) * Math.abs(turn)})`) }
                // The fire; the pilot sits by it.
                const f0 = ground(fire); halo(ctx, fire, f0 - 6, 27 + Math.sin(t * 5), 'rgb(255 160 70 / 0.15)', 1.05); halo(ctx, fire, f0 - 5, 13, 'rgb(255 190 90 / 0.24)', 1.2)
                blaze(ctx, fire, f0, 4, 12, t); r(fire - 4, f0 - 1, 9, 1, '#8a4c2c'); r(fire - 3, f0 - 2, 2, 1, '#b8683c'); r(fire + 2, f0 - 2, 2, 1, '#b8683c')
                ctx.drawImage(sprite('pilot'), fire - 20, f0 - 13); if (Math.floor(t * 1.4) % 5 < 4) r(fire - 11, f0 - 9 - (Math.floor(t * 1.4) % 5), 1, 1, 'rgb(230 240 255 / 0.5)')
            },
        },
        dial: pet(),
    }
}
