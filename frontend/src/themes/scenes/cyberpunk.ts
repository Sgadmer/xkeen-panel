import { clamp, css, dense, drawFlag, ease, fbm, glow, hash, keep, lerp, linear, random, sheet, soften, TAU, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'

// A wet street at night: signs, traffic in the air, a hologram of the open
// section above the roofs, and all of it once more in the asphalt.

const CYAN: RGB = [41, 230, 245], RED: RGB = [255, 72, 84], YELLOW: RGB = [252, 238, 10], PINK: RGB = [255, 42, 120]
const NEON: RGB[] = [CYAN, PINK, YELLOW, [120, 255, 170], [180, 110, 255], [255, 130, 60]]
// Neon pictures of the signs, each in a square of 16 around its middle.
const NEONS = {
    bowl: 'M-7 0H7C7 5 4 7 0 7S-7 5-7 0ZM-3-2 4-8M1-2 7-7',
    cup: 'M-6-2H4V3C4 5.500 2.500 7 0 7H-2C-4.500 7-6 5.500-6 3ZM4-.5H5.500C7.500-.5 7.500 4 4 4M-3-4.500C-4-6-2-6.500-3-8M1-4.500C0-6 2-6.500 1-8',
    fish: 'M-7.500 0C-4-5 1-5 4 0 1 5-4 5-7.500 0ZM4 0 7.500-4V4ZM-4-1V-.9',
    heart: 'M0 6C-9 0-6-7 0-2.500 6-7 9 0 0 6Z',
    star: 'M0-7 2-2.300 7-2 3 1.200 4.500 6.300 0 3.300-4.500 6.300-3 1.200-7-2-2-2.300Z',
    key: 'M-7-3.500A3.500 3.500 0 1 0 0-3.500 3.500 3.500 0 1 0-7-3.500M-1-1 7 7M3.500 3.500 5.500 1.500',
    bolt: 'M2-8-5 1H0L-2 8 5-1H0Z',
    cross: 'M-2.500-7H2.500V-2.500H7V2.500H2.500V7H-2.500V2.500H-7V-2.500H-2.500Z',
    eye: 'M-8 0C-4-6 4-6 8 0 4 6-4 6-8 0ZM-2.500 0A2.500 2.500 0 1 0 2.500 0 2.500 2.500 0 1 0-2.500 0',
    moon: 'M2-7A7 7 0 1 0 7 4 6 6 0 0 1 2-7Z',
    film: 'M-7-4H3V4H-7ZM3-1 7-3.500V3.500L3 1',
    down: 'M0-7V6M-5 1 0 6.500 5 1',
}
const SIGNS: (keyof typeof NEONS)[][] = [['bowl', 'fish', 'down'], ['key', 'moon'], ['bolt', 'eye', 'down'], ['fish', 'bowl'], ['moon', 'star', 'moon'], ['cross', 'heart'], ['cup', 'down'], ['eye', 'star'], ['film', 'heart', 'star'], ['key', 'bolt'], ['cup', 'heart', 'down'], ['film', 'star']]
const neon = (ctx: Ctx, name: keyof typeof NEONS, x: number, y: number, size: number) => {
    ctx.save(); ctx.translate(x, y); ctx.scale(size / 16, size / 16)
    ctx.lineWidth = 1.7 * (16 / size) * 0.8; ctx.lineCap = 'round'; ctx.lineJoin = 'round'
    ctx.stroke(new Path2D(NEONS[name])); ctx.restore()
}

type V3 = [number, number, number]
type Wire = V3[][]

const ring = (r: number, z = 0, n = 28, x = 0, y = 0): V3[] => Array.from({ length: n + 1 }, (_, i) => [x + Math.cos((i / n) * TAU) * r, y + Math.sin((i / n) * TAU) * r, z])
/** A flat outline given thickness: front, back and the ribs between them. */
const solid = (line: [number, number][], depth = 0.22): Wire => [
    [...line, line[0]].map(([x, y]) => [x, y, -depth] as V3), [...line, line[0]].map(([x, y]) => [x, y, depth] as V3),
    ...line.map(([x, y]) => [[x, y, -depth], [x, y, depth]] as V3[]),
]
const box = (x: number, y: number, w: number, h: number, depth = 0.12) => solid([[x, y], [x + w, y], [x + w, y + h], [x, y + h]], depth)

const HOLOGRAMS: Wire[] = [
    [...solid([[0, -1], [0.78, -0.74], [0.74, 0.1], [0.42, 0.66], [0, 1], [-0.42, 0.66], [-0.74, 0.1], [-0.78, -0.74]]), [[-0.34, 0.02, 0.24], [-0.08, 0.3, 0.24], [0.4, -0.32, 0.24]], [[-0.34, 0.02, -0.24], [-0.08, 0.3, -0.24], [0.4, -0.32, -0.24]]],
    [...box(-0.9, -0.9, 0.78, 0.78), ...box(0.12, -0.9, 0.78, 0.78), ...box(-0.9, 0.12, 0.78, 0.78), ...box(0.12, 0.12, 0.78, 0.78)],
    [], // the globe, drawn apart
    [...box(-0.74, -1, 1.48, 2, 0.08), ...[-0.62, -0.3, 0.02, 0.34, 0.66].map((y, i) => [[-0.5, y, 0.1], [[0.5, 0.2, 0.42, -0.04, 0.3][i], y, 0.1]] as V3[]), ...[-0.62, -0.3, 0.02, 0.34, 0.66].map((y, i) => [[-0.5, y, -0.1], [[0.5, 0.2, 0.42, -0.04, 0.3][i], y, -0.1]] as V3[])],
    [...box(-1, -0.72, 1.5, 0.96, 0.05), [[-0.5, 0.24, 0], [-0.62, 0.56, 0], [0.1, 0.56, 0], [0, 0.24, 0]], ...box(0.5, -0.3, 0.52, 1.02, 0.05), [[0.68, 0.6, 0.06], [0.84, 0.6, 0.06]]],
    [[[0, 1, 0], [0, 0.1, 0], [-0.62, -0.5, 0], [-0.62, -0.92, 0]], [[-0.84, -0.7, 0], [-0.62, -0.98, 0], [-0.4, -0.7, 0]], [[0, 0.1, 0], [0.62, -0.5, 0], [0.62, -0.92, 0]], [[0.4, -0.7, 0], [0.62, -0.98, 0], [0.84, -0.7, 0]], ring(0.14, 0, 16, 0, 0.1), [[0, 1, 0.2], [0, 0.1, 0.2], [0.62, -0.5, 0.2]], [[0, 1, -0.2], [0, 0.1, -0.2], [-0.62, -0.5, -0.2]]],
    [ring(0.96), ring(0.7), [[-1, 0, 0], [-0.44, 0, 0], [-0.28, -0.42, 0], [-0.06, 0.56, 0], [0.14, -0.7, 0], [0.32, 0.2, 0], [0.44, 0, 0], [1, 0, 0]]],
    [...solid(Array.from({ length: 48 }, (_, i) => { const a = (i / 48) * TAU, r = [0.72, 0.74, 0.96, 0.98, 0.96, 0.74][i % 6]; return [Math.cos(a) * r, Math.sin(a) * r] as [number, number] }), 0.16).slice(0, 2), ring(0.36, 0.16), ring(0.36, -0.16)],
]

// Land as rough outlines, longitude and latitude; enough for a globe of dots.
const LANDS: [number, number][][] = [
    [[-168, 66], [-140, 70], [-110, 72], [-82, 74], [-62, 60], [-54, 48], [-70, 42], [-76, 34], [-81, 26], [-90, 29], [-97, 26], [-97, 18], [-88, 16], [-83, 9], [-92, 14], [-106, 21], [-115, 31], [-124, 40], [-124, 49], [-138, 59], [-158, 57]],
    [[-50, 60], [-22, 70], [-20, 81], [-58, 82], [-68, 76], [-54, 68]],
    [[-78, 8], [-62, 10], [-50, 1], [-35, -6], [-39, -18], [-48, -27], [-58, -38], [-66, -48], [-70, -54], [-74, -44], [-71, -20], [-80, -4]],
    [[-10, 36], [-9, 43], [-1, 46], [-4, 48], [3, 51], [8, 57], [5, 60], [14, 68], [28, 71], [44, 67], [60, 69], [80, 73], [105, 77], [140, 73], [170, 70], [180, 66], [163, 60], [155, 52], [142, 58], [135, 44], [128, 38], [122, 40], [121, 30], [110, 21], [106, 11], [100, 14], [98, 8], [103, 2], [98, 16], [90, 22], [80, 15], [77, 8], [72, 20], [66, 25], [57, 26], [52, 16], [43, 13], [35, 28], [36, 36], [27, 37], [23, 38], [19, 42], [13, 45], [16, 39], [11, 43], [3, 42], [-1, 38]],
    [[-6, 50], [1, 52], [-2, 58], [-6, 57]], [[-9, 52], [-6, 55], [-10, 54]],
    [[-17, 15], [-16, 24], [-6, 35], [10, 37], [20, 32], [32, 31], [36, 22], [43, 12], [51, 12], [40, -3], [40, -15], [33, -27], [26, -34], [18, -34], [12, -17], [9, 0], [8, 5], [-8, 5]],
    [[44, -25], [50, -15], [47, -13], [43, -21]], [[114, -22], [122, -17], [131, -12], [137, -12], [142, -11], [146, -19], [153, -27], [150, -37], [140, -38], [131, -32], [116, -35]],
    [[130, 32], [136, 34], [141, 36], [142, 43], [138, 37], [132, 35]], [[96, 5], [106, -6], [115, -8], [104, 1]], [[109, 1], [117, 7], [118, -2], [111, -3]], [[131, -1], [145, -5], [150, -10], [138, -8]], [[167, -46], [174, -36], [178, -38], [171, -44]],
]
const PLACES: Record<string, [number, number]> = { RU: [37, 56], NL: [5, 52], DE: [9, 51], SE: [18, 59], FI: [25, 60], NO: [11, 60], GB: [0, 51], FR: [2, 48], US: [-77, 39], CA: [-79, 44], PL: [21, 52], CZ: [14, 50], AT: [16, 48], CH: [8, 47], IT: [12, 42], ES: [-4, 40], TR: [29, 41], KZ: [71, 51], JP: [139, 36], SG: [104, 1], HK: [114, 22], KR: [127, 37], IN: [77, 28], AE: [55, 25], IL: [35, 32], LV: [24, 57], LT: [25, 55], EE: [25, 59], UA: [30, 50], RO: [26, 44], BG: [23, 43], HU: [19, 47], AU: [151, -34], BR: [-47, -23], IE: [-6, 53], DK: [12, 56], BE: [4, 51], RS: [20, 45], MD: [29, 47], AM: [44, 40], GE: [45, 42], TH: [100, 14], VN: [106, 11], TW: [121, 25] }

function land() {
    const dots: [number, number][] = []
    for (let lat = -56; lat <= 80; lat += 5.5) {
        const count = Math.max(6, Math.round(66 * Math.cos((lat * Math.PI) / 180)))
        for (let i = 0; i < count; i++) {
            const lon = -180 + (i / count) * 360
            if (LANDS.some(shape => { let inside = false; for (let a = 0, b = shape.length - 1; a < shape.length; b = a++) { const [x1, y1] = shape[a], [x2, y2] = shape[b]; if (y1 > lat !== y2 > lat && lon < ((x2 - x1) * (lat - y1)) / (y2 - y1) + x1) inside = !inside } return inside })) dots.push([lon, lat])
        }
    }
    return dots
}

export default function cyberpunk(): Scene {
    const city = keep<HTMLCanvasElement>()
    const wet = keep<HTMLCanvasElement>()
    const stall = keep<HTMLCanvasElement>()
    let dots: [number, number][] | undefined

    /** Where the projector stands. */
    const spot = (info: Info) => (info.phone ? info.w - 62 : lerp(info.left, info.right, 0.61))

    const paintCity = (info: Info, k: number) => sheet(info.w * k, info.base * k, ctx => {
        ctx.setTransform(k, 0, 0, k, 0, 0)
        const { w, base, phone } = info
        ctx.fillStyle = linear(ctx, 0, 0, 0, base, [[0, '#090715'], [0.42, '#1b0d30'], [0.76, '#521648'], [1, '#a02a50']])
        ctx.fillRect(0, 0, w, base)
        // Smog lit from below.
        for (let i = 0; i < 16; i++) { const x = hash(i, 1) * w; ctx.save(); ctx.translate(x, base * lerp(0.62, 0.95, hash(i, 2))); ctx.scale(2.6, 1); glow(ctx, 0, 0, lerp(50, 120, hash(i, 3)), i % 3 ? [200, 50, 110] : [40, 130, 170], 0.13); ctx.restore() }
        const rows: [number, number, number, number, string, number][] = [
            [7, 0.62, 26, 60, '#1c0f2c', 0.35], [19, 0.5, 34, 82, '#130b20', 0.45], [31, 0.34, 46, 110, '#0a0712', 0.5],
        ]
        for (const [seed, tall, narrow, broad, colour, share] of rows) {
            const next = random(seed)
            for (let x = -20; x < w;) {
                const bw = lerp(narrow, broad, next()), bh = base * tall * lerp(0.5, 1.15, next()), top = base - bh
                ctx.fillStyle = colour
                ctx.fillRect(x, top, bw, bh)
                const kind = next()
                if (kind < 0.3) { ctx.fillRect(x + bw * 0.2, top - 9, bw * 0.6, 10); ctx.fillRect(x + bw * 0.44, top - 26, 1.6, 18) } else if (kind < 0.5) { ctx.beginPath(); ctx.moveTo(x, top); ctx.lineTo(x + bw * 0.7, top - 12); ctx.lineTo(x + bw, top); ctx.fill() } else if (kind < 0.62) ctx.fillRect(x + 4, top - 5, bw - 8, 6)
                const tint = NEON[Math.floor(next() * NEON.length)]
                for (let y = top + 7; y < base - 4; y += seed === 7 ? 6 : 8) for (let i = x + 5; i < x + bw - 5; i += seed === 7 ? 5 : 7) {
                    const v = next()
                    if (v > share) continue
                    ctx.fillStyle = v < 0.03 ? css(tint, 0.95) : v < share * 0.4 ? 'rgb(255 214 150 / 0.55)' : 'rgb(120 150 210 / 0.16)'
                    ctx.fillRect(i, y, seed === 7 ? 2 : 3, seed === 7 ? 2.4 : 3.6)
                }
                if (seed === 31 && next() > 0.4) { ctx.fillStyle = css(tint, 0.9); ctx.fillRect(x + (next() > 0.5 ? 0 : bw - 1.4), top + 6, 1.4, bh * 0.7) }
                x += bw + next() * 7
            }
        }
        // Signs on the near houses.
        const from = phone ? 6 : info.left, room = (phone ? w : info.right) - from
        const count = phone ? 4 : 8, clear = spot(info)
        for (let i = 0; i < count; i++) {
            const pictures = SIGNS[(i * 5 + info.page * 3) % SIGNS.length], colour = NEON[(i * 2 + info.page) % NEON.length]
            const x = from + ((i + 0.5 + (hash(i, 9, info.page) - 0.5) * 0.4) / count) * room
            const upright = i % 2 === 0
            if (Math.abs(x - clear) < (upright ? 44 : 74)) continue
            ctx.save()
            ctx.translate(x, base - (upright ? 14 : lerp(34, 58, hash(i, 10))))
            const shown = upright ? pictures : pictures.slice(0, 2), step = 21
            const hh = upright ? shown.length * step + 6 : 25, ww = upright ? 25 : shown.length * step + 8
            const y0 = upright ? -hh : -hh / 2
            glow(ctx, 0, y0 + hh / 2, Math.max(hh, ww) * 1.1, colour, 0.3)
            ctx.fillStyle = 'rgb(8 6 14 / 0.86)'; ctx.fillRect(-ww / 2, y0, ww, hh)
            ctx.strokeStyle = css(colour, 0.95); ctx.lineWidth = 1.4; ctx.strokeRect(-ww / 2, y0, ww, hh)
            ctx.strokeStyle = css([lerp(colour[0], 255, 0.55), lerp(colour[1], 255, 0.55), lerp(colour[2], 255, 0.55)])
            ctx.shadowColor = css(colour); ctx.shadowBlur = 8 * k
            shown.forEach((name, n) => { const at = (n - (shown.length - 1) / 2) * step; neon(ctx, name, upright ? 0 : at, y0 + hh / 2 + (upright ? at : 0), 15) })
            ctx.restore()
        }
        // The title keeps a calm corner of the sky.
        const quiet = ctx.createRadialGradient(info.left + 150, 50, 0, info.left + 150, 50, phone ? 230 : 420)
        quiet.addColorStop(0, 'rgb(6 5 12 / 0.72)'); quiet.addColorStop(1, 'rgb(6 5 12 / 0)')
        ctx.fillStyle = quiet; ctx.fillRect(0, 0, w, base)
    })

    const project = (p: V3, angle: number, tilt: number): V3 => {
        const x = p[0] * Math.cos(angle) + p[2] * Math.sin(angle), z = -p[0] * Math.sin(angle) + p[2] * Math.cos(angle)
        return [x, p[1] * Math.cos(tilt) - z * Math.sin(tilt), p[1] * Math.sin(tilt) + z * Math.cos(tilt)]
    }

    const hologram = (ctx: Ctx, info: Info, x: number, y: number, size: number, t: number, grow: number) => {
        const lost = info.tone === 'bad'
        const slip = Math.sin(t * 1.7) > (lost ? 0.1 : 0.97) || Math.sin(t * 0.83 + 2) > 0.985 ? (hash(Math.floor(t * 24)) - 0.5) * (lost ? 34 : 14) : 0
        const flicker = 0.82 + 0.18 * Math.sin(t * 31) * Math.sin(t * 7)
        // The cone from the projector on the roof.
        ctx.fillStyle = linear(ctx, 0, y - size, 0, info.base - 18, [[0, 'rgb(41 230 245 / 0.02)'], [1, 'rgb(41 230 245 / 0.22)']])
        ctx.beginPath(); ctx.moveTo(x - 5, info.base - 16); ctx.lineTo(x - size * 1.15, y - size * 0.5); ctx.lineTo(x + size * 1.15, y - size * 0.5); ctx.lineTo(x + 5, info.base - 16); ctx.fill()
        glow(ctx, x, info.base - 16, 22, CYAN, 0.7)
        ctx.save()
        ctx.beginPath(); ctx.rect(x - size * 1.6, y - size * 1.3, size * 3.2, size * 2.6 * grow); ctx.clip()
        ctx.globalCompositeOperation = 'lighter'
        const angle = t * 0.55
        const draw = (dx: number, colour: RGB, alpha: number) => {
            if (info.page === 2) {
                dots ??= land()
                for (const [lon, lat] of dots) {
                    const a = (lon * Math.PI) / 180 + angle, b = (lat * Math.PI) / 180
                    const px = Math.cos(b) * Math.sin(a), pz = Math.cos(b) * Math.cos(a), py = -Math.sin(b)
                    ctx.fillStyle = css(colour, alpha * (pz > 0 ? 0.4 + pz * 0.6 : 0.12))
                    const r = pz > 0 ? 2.1 : 1.3
                    ctx.fillRect(x + dx + px * size - r / 2, y + py * size - r / 2, r, r)
                }
                ctx.strokeStyle = css(colour, alpha * 0.55); ctx.lineWidth = 1
                ctx.beginPath(); ctx.arc(x + dx, y, size * 1.02, 0, TAU); ctx.stroke()
                ctx.beginPath(); ctx.ellipse(x + dx, y, size * 1.28, size * 0.3, -0.35, 0, TAU); ctx.stroke()
                return
            }
            ctx.lineWidth = 1.5; ctx.lineJoin = 'round'
            for (const line of HOLOGRAMS[info.page] ?? HOLOGRAMS[0]) {
                ctx.beginPath()
                let deep = 0
                line.forEach((p, i) => { const [px, py, pz] = project(p, angle, 0.16); deep += pz; ctx[i ? 'lineTo' : 'moveTo'](x + dx + px * size, y + py * size) })
                ctx.strokeStyle = css(colour, alpha * clamp(0.72 + (deep / line.length) * 0.5, 0.22, 1))
                ctx.stroke()
            }
        }
        draw(-2.2 + slip, PINK, 0.62 * flicker); draw(2.2 - slip, lost ? RED : CYAN, 0.95 * flicker); draw(0, lost ? [170, 60, 60] : [120, 150, 160], 0.3)
        if (info.page === 2 && PLACES[info.code]) {
            const point = ([lon, lat]: [number, number]): V3 => { const a = (lon * Math.PI) / 180 + angle, b = (lat * Math.PI) / 180; return [Math.cos(b) * Math.sin(a), -Math.sin(b), Math.cos(b) * Math.cos(a)] }
            const p = point(PLACES[info.code])
            if (p[2] > -0.1) { glow(ctx, x + p[0] * size, y + p[1] * size, 9 + Math.sin(t * 5) * 3, YELLOW, 0.95); ctx.fillStyle = css(YELLOW); ctx.fillRect(x + p[0] * size - 1.5, y + p[1] * size - 1.5, 3, 3); ctx.strokeStyle = css(YELLOW, 0.8); ctx.beginPath(); ctx.moveTo(x + p[0] * size, y + p[1] * size); ctx.lineTo(x + p[0] * size + 16, y + p[1] * size - 16); ctx.lineTo(x + p[0] * size + 34, y + p[1] * size - 16); ctx.stroke(); ctx.globalCompositeOperation = 'source-over'; drawFlag(ctx, info.flag, x + p[0] * size + 44, y + p[1] * size - 15, 15) }
        }
        ctx.globalCompositeOperation = 'source-over'
        ctx.fillStyle = 'rgb(8 5 16 / 0.34)'
        for (let yy = y - size * 1.3 + ((t * 9) % 4); yy < y + size * 1.3; yy += 4) ctx.fillRect(x - size * 1.6, yy, size * 3.2, 1.3)
        ctx.restore()
    }

    return {
        top: {
            fps: 30,
            extra: 230,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, h, base, phone } = info
                const key = [w, base, info.left, info.right, info.page, k].join()
                const image = city(key, () => paintCity(info, k))
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(image, 0, 0)
                // The same city in the wet asphalt: stretched, broken by ripples, sinking into the dark.
                ctx.drawImage(wet(key, () => sheet(image.width, (h - base) * k, inner => {
                    inner.drawImage(soften(sheet(image.width, (h - base) * k, strips => {
                        const rows = Math.round(h - base)
                        for (let y = 0; y < rows; y += 2) {
                            const from = clamp(1 - (y * 1.02) / Math.min(base, rows * 0.9), 0, 1) * base
                            const shift = (fbm(y * 0.09, 1, 3, 5) - 0.5) * (4 + y * 0.12)
                            strips.drawImage(image, 0, Math.max(0, from * k - 3 * k), image.width, 3 * k, shift * k, y * k, image.width, 3 * k)
                        }
                    }), Math.round(k + 1)), 0, 0)
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = linear(inner, 0, 0, 0, h - base, [[0, 'rgb(7 7 14 / 0.26)'], [0.5, 'rgb(7 7 14 / 0.66)'], [1, 'rgb(7 7 14 / 1)']])
                    inner.fillRect(0, 0, w, h - base)
                })), 0, base * k)
                ctx.setTransform(k, 0, 0, k, 0, 0)

                // The blocks go dark one after another when the line is cut.
                if (info.tone === 'bad') {
                    ctx.fillStyle = 'rgb(5 4 9 / 0.5)'; ctx.fillRect(0, 0, w, base)
                    for (let i = 0; i < w / 90; i++) if (hash(i, Math.floor(t * 1.3 + i * 0.37), 6) > 0.45) { ctx.fillStyle = 'rgb(5 4 9 / 0.55)'; ctx.fillRect(i * 90, 0, 90, h) }
                }
                // Traffic in three lanes.
                if (info.tone !== 'bad') for (let i = 0; i < (phone ? 6 : 12); i++) {
                    const lane = i % 3, way = lane === 1 ? -1 : 1, speed = lerp(26, 70, hash(i, 21))
                    const x = (((hash(i, 22) * w + t * speed * way) % (w + 120)) + w + 120) % (w + 120) - 60
                    const y = base * (0.24 + lane * 0.1) + Math.sin(t * 0.7 + i) * 3
                    ctx.fillStyle = linear(ctx, x - 26 * way, 0, x, 0, [[0, 'rgb(255 80 60 / 0)'], [1, way > 0 ? 'rgb(255 70 60 / 0.7)' : 'rgb(190 235 255 / 0.7)']])
                    ctx.fillRect(Math.min(x, x - 26 * way), y, 26, 1.2)
                    ctx.fillStyle = way > 0 ? '#ffd9c8' : '#e8fbff'; ctx.fillRect(x - 1.5, y - 0.6, 3.4, 2.2)
                }
                const size = phone ? 34 : 50
                hologram(ctx, info, spot(info), base - 26 - size - (phone ? 12 : 20), size, t, ease(since / 0.3))
                // A dying tube, somewhere.
                if (Math.sin(t * 3.1) > 0.4 || Math.sin(t * 17) > 0.6) glow(ctx, phone ? 60 : info.left + 330, base - 30, 40, PINK, 0.24)

                // Rain, its splashes on the kerb, rings in the puddles.
                ctx.strokeStyle = 'rgb(170 215 255 / 0.3)'; ctx.lineWidth = 0.8
                ctx.beginPath()
                for (let i = 0; i < (phone ? 60 : 150); i++) {
                    const fall = (hash(i, 31) + t * lerp(1.5, 2.6, hash(i, 32))) % 1, x = (hash(i, 33) * (w + 80) - fall * 34 + w) % (w + 40)
                    const y = fall * (base + 30) - 20, long = lerp(9, 22, hash(i, 34))
                    ctx.moveTo(x, y); ctx.lineTo(x - long * 0.16, y + long)
                }
                ctx.stroke()
                ctx.fillStyle = 'rgb(200 235 255 / 0.6)'
                for (let i = 0; i < (phone ? 18 : 46); i++) { const step = Math.floor(t * 7 + hash(i, 41) * 9), x = hash(step, i, 3) * w; ctx.fillRect(x, base - 1 - (step % 2) * 2, 1.3, 1.3); ctx.fillRect(x + 3, base - 2, 1, 1) }
                ctx.lineWidth = 0.8
                for (let i = 0; i < (phone ? 7 : 20); i++) {
                    const life = (t * 0.8 + hash(i, 51)) % 1, step = Math.floor(t * 0.8 + hash(i, 51))
                    const x = hash(step, i, 7) * w, y = base + 10 + hash(step, i, 8) * 150
                    ctx.strokeStyle = `rgb(150 225 255 / ${0.34 * (1 - life)})`
                    ctx.beginPath(); ctx.ellipse(x, y, life * 16, life * 4.6, 0, 0, TAU); ctx.stroke()
                }
                ctx.fillStyle = css(info.tone === 'bad' ? RED : CYAN, 0.5); ctx.fillRect(0, base - 0.6, w, 1)
            },
        },
        // The end of the street: a noodle stall that never closes, and its regular.
        bottom: {
            fps: 20,
            height: 250,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 72 : 0, floor = h - nav - 22
                const x = phone ? w - 200 : info.right - 330
                ctx.setTransform(k, 0, 0, k, 0, 0)
                glow(ctx, x + 90, floor - 50, 210, [255, 150, 70], 0.26)
                glow(ctx, x + 90, floor + 10, 150, [255, 120, 60], 0.24)
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(stall([k].join(), () => sheet(220 * k, 150 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    const y = 128
                    inner.fillStyle = '#0a0810'; inner.fillRect(8, y - 96, 170, 96)
                    inner.fillStyle = linear(inner, 0, y - 80, 0, y - 28, [[0, '#ffcf8a'], [1, '#d8702c']]); inner.fillRect(16, y - 78, 154, 50)
                    // Shelves, bottles, the cook.
                    inner.fillStyle = '#5a2a14'; inner.fillRect(16, y - 60, 154, 2)
                    for (let i = 0; i < 17; i++) { inner.fillStyle = ['#3a1a10', '#7a3018', '#2c3a30', '#a04a20'][i % 4]; inner.fillRect(20 + i * 8.8, y - 60 - 8 - (i % 3) * 2, 4.6, 8 + (i % 3) * 2) }
                    inner.fillStyle = '#1c0f12'; inner.beginPath(); inner.arc(112, y - 52, 8, 0, TAU); inner.fill(); inner.fillRect(98, y - 45, 28, 20); inner.fillStyle = '#f0e6d8'; inner.fillRect(104, y - 63, 16, 6)
                    inner.fillStyle = '#120c14'; inner.fillRect(8, y - 30, 170, 30); inner.fillStyle = '#3a1c14'; inner.fillRect(4, y - 33, 178, 5)
                    // The curtain, the pictures on the roof, a sign that is always lit.
                    for (let i = 0; i < 5; i++) { inner.fillStyle = i % 2 ? '#8a1626' : '#a81c2e'; inner.fillRect(16 + i * 31, y - 80, 29.6, 17) }
                    inner.fillStyle = '#120c14'; inner.beginPath(); inner.moveTo(-0, y - 88); inner.lineTo(186, y - 88); inner.lineTo(178, y - 104); inner.lineTo(10, y - 104); inner.fill()
                    inner.strokeStyle = '#ffd9a8'; (['fish', 'cup', 'bowl', 'cup', 'fish'] as const).forEach((name, i) => neon(inner, name, 26 + i * 18, y - 96, 10))
                    inner.strokeStyle = css(YELLOW); inner.shadowColor = css(YELLOW); inner.shadowBlur = 10 * k; inner.lineWidth = 1.6; inner.strokeRect(130, y - 126, 32, 22); inner.strokeStyle = '#fffbd0'; neon(inner, 'bowl', 146, y - 115, 15)
                    inner.shadowBlur = 0
                    // A guest under an umbrella.
                    inner.fillStyle = '#07060b'; inner.beginPath(); inner.arc(58, y - 46, 6.5, 0, TAU); inner.fill(); inner.beginPath(); inner.moveTo(45, y); inner.lineTo(48, y - 34); inner.quadraticCurveTo(58, y - 42, 68, y - 34); inner.lineTo(71, y); inner.fill()
                    inner.fillStyle = '#c81e4a'; inner.beginPath(); inner.moveTo(26, y - 56); inner.quadraticCurveTo(58, y - 92, 90, y - 56); inner.quadraticCurveTo(82, y - 62, 74, y - 56); inner.quadraticCurveTo(66, y - 62, 58, y - 56); inner.quadraticCurveTo(50, y - 62, 42, y - 56); inner.quadraticCurveTo(34, y - 62, 26, y - 56); inner.fill()
                    inner.fillStyle = '#07060b'; inner.fillRect(57.4, y - 74, 1.2, 40); inner.fillRect(84, y - 14, 14, 2); inner.fillRect(90, y - 12, 2, 12); inner.fillRect(136, y - 14, 14, 2); inner.fillRect(142, y - 12, 2, 12)
                })), x * k, (floor - 128) * k)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                // Lanterns, steam from the pot, light on the wet stones.
                for (let i = 0; i < 3; i++) { const lx = x + 4 + i * 88, ly = floor - 74 + Math.sin(t * 1.2 + i) * 1.4; glow(ctx, lx, ly, 30, [255, 90, 50], 0.42 + 0.06 * Math.sin(t * 11 + i)); ctx.fillStyle = '#ff6a3c'; ctx.beginPath(); ctx.ellipse(lx, ly, 6, 8, 0, 0, TAU); ctx.fill(); ctx.fillStyle = '#ffd0a0'; ctx.fillRect(lx - 1, ly - 5, 2, 10) }
                for (let i = 0; i < 8; i++) { const a = (t * 0.22 + i / 8) % 1; glow(ctx, x + 126 + Math.sin(a * 7 + i) * 7 + a * 12, floor - 34 - a * 84, 5 + a * 17, [255, 220, 190], 0.22 * Math.sin(a * Math.PI)) }
                ctx.fillStyle = '#0a0a12'; ctx.fillRect(0, floor, w, h - floor)
                for (let i = 0; i < 26; i++) { const lx = x + hash(i, 61) * 190 - 8, long = 8 + hash(i, 62) * 20; ctx.fillStyle = `rgb(255 ${130 + hash(i, 63) * 80} 80 / ${0.1 + 0.12 * Math.abs(Math.sin(t * 1.4 + i))})`; ctx.fillRect(lx, floor + 1, 2 + hash(i, 64) * 5, long) }
                ctx.fillStyle = css(PINK, 0.35); ctx.fillRect(0, floor, w, 1)
                // A cat waits for leftovers.
                const cx = x + (phone ? -34 : 214), tail = Math.sin(t * 1.8) * 5
                ctx.fillStyle = '#05050a'
                ctx.beginPath(); ctx.ellipse(cx, floor - 9, 8, 9, 0, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.arc(cx + 5, floor - 21, 6, 0, TAU); ctx.fill()
                ctx.beginPath(); ctx.moveTo(cx, floor - 24); ctx.lineTo(cx + 1, floor - 31); ctx.lineTo(cx + 5, floor - 26); ctx.lineTo(cx + 9, floor - 31); ctx.lineTo(cx + 10, floor - 23); ctx.fill()
                ctx.strokeStyle = '#05050a'; ctx.lineWidth = 3; ctx.lineCap = 'round'; ctx.beginPath(); ctx.moveTo(cx - 6, floor - 3); ctx.quadraticCurveTo(cx - 20, floor - 2, cx - 17, floor - 14 + tail); ctx.stroke()
                if (Math.sin(t * 0.9) > -0.93) { ctx.fillStyle = '#d8ff5a'; ctx.fillRect(cx + 2.4, floor - 22, 1.8, 1.8); ctx.fillRect(cx + 7, floor - 22, 1.8, 1.8) }
            },
        },
        // A breach window: codes run by, a bracket hunts for the right one.
        dial: {
            fps: 8,
            height: 132,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h } = info
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const cols = 6, rows = 5, cw = w / cols, ch = (h - 22) / rows
                ctx.fillStyle = css(RED, 0.16); ctx.fillRect(0, 0, w, 16)
                for (let i = 0; i < 16; i++) { ctx.fillStyle = css(RED, i <= Math.floor(t * 5) % 20 ? 1 : 0.22); ctx.fillRect(6 + (i * (w - 12)) / 16, 5, (w - 12) / 16 - 3, 6) }
                ctx.textBaseline = 'middle'
                const trip = tripTime(info, 2.4, 0.8), step = Math.floor(t / trip), row = step % rows, col = Math.floor(hash(step, 5) * cols)
                ctx.fillStyle = css(YELLOW, 0.1)
                if (step % 2) ctx.fillRect(0, 22 + row * ch, w, ch); else ctx.fillRect(col * cw, 22, cw, h - 22)
                ctx.textAlign = 'center'; ctx.font = "600 13px 'XKP Tektur', sans-serif"
                const codes = ['1C', '55', 'BD', 'E9', '7A', 'FF']
                for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
                    const churn = Math.floor(t * 0.5 + hash(x, y, 8) * 9)
                    const hot = x === col && y === row
                    ctx.fillStyle = hot ? css(YELLOW) : hash(x, y, churn) > 0.88 ? css(CYAN) : css([150, 190, 120], 0.55)
                    ctx.fillText(codes[Math.floor(hash(x, y, churn + 40) * codes.length)], x * cw + cw / 2, 22 + y * ch + ch / 2)
                    if (hot) { ctx.strokeStyle = css(CYAN); ctx.lineWidth = 1.2; ctx.strokeRect(x * cw + 2, 22 + y * ch + 1, cw - 4, ch - 2) }
                }
            },
        },
    }
}
