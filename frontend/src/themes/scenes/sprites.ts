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
