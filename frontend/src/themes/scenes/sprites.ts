import { drawFlag, ramp, sheet, type Ctx, type RGB } from './kit'

// What the worlds made of points have in common: sprites, letters, small flags, the light of the day.

export type Light = { top: RGB; low: RGB; tint: RGB; shade: number; night: boolean }

export function light(hour: number): Light {
    const at = hour / 24
    const top = ramp([[0, '#0b1030'], [0.2, '#141a48'], [0.27, '#4a4a94'], [0.37, '#4aa3e8'], [0.62, '#3c93e6'], [0.75, '#5a63b8'], [0.82, '#4b3a86'], [0.9, '#151a44'], [1, '#0b1030']], at)
    const low = ramp([[0, '#27306b'], [0.2, '#3f3c7c'], [0.27, '#f29a76'], [0.37, '#bfe9ff'], [0.62, '#a8e0ff'], [0.75, '#ffc48a'], [0.82, '#ff8a5c'], [0.9, '#5a3a7a'], [1, '#27306b']], at)
    const shade = ramp([[0, '#8c0000'], [0.2, '#800000'], [0.27, '#400000'], [0.35, '#000000'], [0.7, '#000000'], [0.82, '#440000'], [0.9, '#780000'], [1, '#8c0000']], at)[0] / 255
    return { top, low, tint: ramp([[0, '#1b2050'], [0.24, '#53305c'], [0.3, '#ff9a70'], [0.7, '#ff9a70'], [0.84, '#8a2f50'], [1, '#1b2050']], at), shade, night: hour < 6.5 || hour > 19 }
}

export const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]

export type Sprites = Record<string, { rows: string[]; colours: Record<string, string> }>
/** Paints sprites from letters, each once; `tone` changes the colours, `key` names the change. */
export function painter(sprites: Sprites) {
    const cache = new Map<string, HTMLCanvasElement>()
    return (name: string, tone?: (hex: string) => string, key = '') => {
        const id = name + key
        let image = cache.get(id)
        if (!image) {
            const { rows, colours } = sprites[name]
            image = sheet(Math.max(...rows.map(row => row.length)), rows.length, ctx => rows.forEach((row, y) => [...row].forEach((mark, x) => {
                if (!colours[mark]) return
                ctx.fillStyle = tone ? tone(colours[mark]) : colours[mark]
                ctx.fillRect(x, y, 1, 1)
            })))
            if (cache.size > 60) cache.clear()
            cache.set(id, image)
        }
        return image
    }
}

/** A colour as a whole number, the way a picture keeps its points. */
export const ink = (c: RGB, alpha = 255) => ((alpha << 24) | ((c[2] & 255) << 16) | ((c[1] & 255) << 8) | (c[0] & 255)) >>> 0
/** One colour through more and more haze, in 41 steps: for pictures that are filled point by point. */
export const haze = (tone: (hex: string, k: number) => string, hex: string) => Uint32Array.from({ length: 41 }, (_, i) => { const [r, g, b] = tone(hex, i / 40).match(/\d+/g)!.map(Number); return ink([r, g, b]) })

/** Remembers what a change of colours has given: a picture asks for the same few thousands of times. */
export function remember(change: (hex: string, k: number) => string) {
    const known = new Map<string, string>()
    return (hex: string, k = 0) => { const step = Math.round(k * 40), key = hex + step; let colour = known.get(key); if (colour === undefined) known.set(key, (colour = change(hex, step / 40))); return colour }
}

export type Pen = (x: number, y: number, w: number, h: number, colour: string) => void
export const pen = (ctx: Ctx, tone: (hex: string) => string): Pen => (x, y, w, h, colour) => {
    ctx.fillStyle = tone(colour)
    ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h))
}

export function smallFlag(flag: string, w = 12, h = 9) {
    const large = sheet(72, 72, ctx => drawFlag(ctx, flag, 36, 38, 64))
    return sheet(w, h, ctx => { ctx.imageSmoothingQuality = 'high'; ctx.drawImage(large, 2, 13, 68, 48, 0, 0, w, h) })
}

// A star of one point, or a cross of five.
export function twinkle(ctx: Ctx, x: number, y: number, size: number, colour: string) {
    ctx.fillStyle = colour
    ctx.fillRect(x - size, y, size * 2 + 1, 1)
    if (size) ctx.fillRect(x, y - size, 1, size * 2 + 1)
}

/** Light round a lamp or a fire: single points, fewer and fewer of them outwards. */
export function halo(ctx: Ctx, x: number, y: number, R: number, colour: string, strength: number, flat = 1) {
    ctx.fillStyle = colour; x = Math.round(x); y = Math.round(y)
    for (let b = -Math.round(R * flat); b <= R * flat; b++) for (let a = -Math.round(R); a <= R; a++) { const k = 1 - Math.hypot(a, b / flat) / R; if (k > 0 && k * k * strength > (BAYER[((y + b) & 3) * 4 + ((x + a) & 3)] + 0.5) / 16) ctx.fillRect(x + a, y + b, 1, 1) }
}

/** A fire that stands on `y`: tongues of different height, the hottest inside. */
export function blaze(ctx: Ctx, x: number, y: number, wide: number, tall: number, t: number, colours = ['#fff6c8', '#ffd05a', '#ff9a30', '#e4502a']) {
    for (let a = -wide; a <= wide; a++) {
        const u = a / (wide + 0.6), lick = 0.5 + 0.5 * Math.sin(t * 7.3 + a * 1.9) * Math.sin(t * 4.1 - a * 2.7 + 1), high = Math.round(tall * Math.pow(1 - u * u, 0.8) * (0.55 + 0.45 * lick)), sway = (b: number) => Math.round(Math.sin(t * 3.1 + b * 0.5) * (b / tall) * 1.3)
        for (let b = 0; b < high; b++) { const k = b / tall + Math.abs(u) * 0.55 + (b > high - 2 ? 0.25 : 0); ctx.fillStyle = colours[k < 0.32 ? 0 : k < 0.56 ? 1 : k < 0.84 ? 2 : 3]; ctx.fillRect(Math.round(x) + a + sway(b), Math.round(y) - 1 - b, 1, 1) }
    }
    // Sparks go up from it.
    for (let i = 0; i < 4; i++) { const f = (t * 0.45 + i / 4) % 1; ctx.fillStyle = f < 0.6 ? colours[2] : '#8a4838'; ctx.fillRect(Math.round(x + Math.sin(f * 6 + i * 2.4) * (wide + 1)), Math.round(y - tall - f * tall * 2), 1, 1) }
}

export type Draw = { ctx: Ctx; r: Pen; night: boolean }
/** A mushroom of any height; `x` is its left edge, `g` the ground. */
export function mushroom(d: Draw, x: number, g: number, h: number, cap: string, spots: string) {
    const { ctx, r } = d
    const w = Math.round(h * 0.9)
    r(x + w / 2 - 2, g - h + 4, 4, h - 4, '#cfe8e0')
    for (let y = 0; y < Math.round(h * 0.42); y++) {
        const half = Math.round(Math.sqrt(1 - (1 - y / (h * 0.42)) ** 2) * w / 2)
        ctx.fillStyle = cap; ctx.fillRect(Math.round(x + w / 2 - half), g - h + y, half * 2, 1)
    }
    ctx.fillStyle = spots
    ctx.fillRect(Math.round(x + w * 0.3), g - h + 2, 2, 2); ctx.fillRect(Math.round(x + w * 0.62), g - h + 3, 2, 1)
}
