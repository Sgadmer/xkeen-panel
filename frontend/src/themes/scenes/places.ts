import { clamp, css, hash, mix, noise, rgb, type Ctx, type RGB } from './kit'
import { BAYER, type Pen } from './sprites'

// Places along the road of the Far Pass: a shelter dug into a hill, a bunker that grows out of the rock,
// a white city behind its wall, a ring that opens the way to the world. All of them are drawn for this
// panel; the mood is that of real white concrete: vaults in Arctic mountains, shells and slabs of the south.
// `x` is the left edge, `g` the level of the road.

/** `r` paints in the light of the hour, `lamp` what shines by itself. */
export type Draw = { r: Pen; lamp: (x: number, y: number, w: number, h: number, night: string, day?: string) => void; night: boolean }
export type Soil = { near: [string, string]; rock: [string, string, string]; moss: string; white: boolean }

export const draw = (ctx: Ctx, r: Pen, night: boolean): Draw => ({ r, night, lamp: (x, y, w, h, dark, day = dark) => { ctx.fillStyle = night ? dark : day; ctx.fillRect(Math.round(x), Math.round(y), w, h) } })

/** White concrete from the light to the shade; the last one is an opening. */
const C = ['#ffffff', '#eaedf9', '#c9cfe6', '#9ba3c7', '#6c739c', '#343a5c'], WARM = '#ffdc80', MINT = '#8ff0d0'
const glass = (d: Draw, x: number, y: number, w: number, h: number, lit = true) => d.lamp(x, y, w, h, lit ? WARM : '#262a48', '#8fc4e4')

/** A mound of the land itself: rock in it, moss or snow on it. */
function mound(d: Draw, x: number, g: number, w: number, h: number, soil: Soil, seed: number) {
    for (let i = 0; i < w; i++) {
        const u = (i + 0.5) / w, top = Math.round(h * Math.pow(Math.sin(u * Math.PI), 0.62) + (noise(i * 0.24, seed, 3) - 0.5) * 4 * Math.sin(u * Math.PI))
        if (top < 1) continue
        d.r(x + i, g - top, 1, top, u < 0.62 ? soil.near[0] : soil.near[1])
        for (let y = 3; y < top; y++) if (noise(i * 0.33, y * 0.42, seed + 5) > 0.66) d.r(x + i, g - top + y, 1, 1, soil.rock[u < 0.5 ? 1 : 2])
        d.r(x + i, g - top, 1, soil.white ? 3 : 1 + Math.floor(hash(i, seed) * 2), soil.white ? '#f2f5ff' : soil.moss)
    }
}

/** A smooth white shell; light comes from the upper left. */
function shell(d: Draw, cx: number, g: number, R: number, H: number, ribs: number[] = []) {
    const edge = (y: number) => R * Math.sqrt(Math.max(0, 1 - ((y + 0.5) / H) ** 2))
    for (let y = 0; y < H; y++) for (let x = -R; x <= R; x++) {
        const far = edge(y); if (Math.abs(x) > far) continue
        const shade = 1.5 + (x / R) * 1.7 - (y / H) * 1.5, k = clamp(Math.floor(shade + BAYER[(y % 4) * 4 + ((x + 64) % 4)] / 16), 0, 3)
        d.r(cx + x, g - 1 - y, 1, 1, ribs.some(rib => Math.round(rib * far) === x) ? C[Math.min(4, k + 1)] : Math.abs(x) + 1 > far && x < 0 ? C[0] : C[k])
    }
}

/** A white house with round shoulders: a lit face, a side in the shade, lines of light for windows. */
function slab(d: Draw, x: number, g: number, w: number, h: number, seed: number) {
    const side = Math.max(2, Math.round(w * 0.32))
    for (let y = 0; y < h; y++) {
        const cut = y === h - 1 ? 2 : y > h - 4 ? 1 : 0
        d.r(x + cut, g - 1 - y, w - cut * 2, 1, C[1]); d.r(x + w - side, g - 1 - y, side - cut, 1, C[2])
        if (y % 7 === 5 && y < h - 4) d.r(x + 1, g - 1 - y, w - 2, 1, C[2])
    }
    d.r(x + 2, g - h, w - 4, 1, C[0]); d.r(x, g - h + 3, 1, h - 3, C[0]); d.r(x + w - 1, g - h + 3, 1, h - 3, C[3])
    d.lamp(x + w - side, g - h + 4, 1, h - 8, MINT, '#7ad8c8')
    for (let y = 7; y < h - 5; y += 3) for (let q = 0; q < w - side - 3; q += 3) if (hash(q, y, seed) > 0.42) glass(d, x + 2 + q, g - y - 1, 2, 1, hash(q, y, seed + 9) > 0.3)
}

const wall = (d: Draw, x: number, g: number, w: number, h: number) => {
    d.r(x, g - h, w, h, C[1]); d.r(x, g - h, w, 1, C[0]); d.r(x, g - 2, w, 2, C[3]); d.r(x, g - 3, w, 1, C[2]); d.r(x + w - 1, g - h, 1, h, C[3])
    for (let q = 7; q < w - 2; q += 8) d.r(x + q, g - h + 1, 1, h - 3, C[2])
}

/** Home: a shelter under a hill, a round hatch with light behind it. */
export function shelter(d: Draw, x: number, g: number, soil: Soil) {
    mound(d, x - 6, g, 52, 21, soil, 3)
    // Short pipes and an aerial stand on the hill.
    for (const [dx, h] of [[9, 25], [13, 23]]) { d.r(x + dx, g - h, 2, 7, C[2]); d.r(x + dx, g - h, 1, 7, C[1]); d.r(x + dx - 1, g - h, 4, 1, C[0]) } d.r(x + 31, g - 27, 1, 11, C[3]); d.r(x + 29, g - 24, 5, 1, C[3]); d.lamp(x + 31, g - 28, 1, 1, MINT)
    // The front: a low arch of concrete with wings that hold the earth.
    for (let i = 0; i < 40; i++) { const u = Math.abs(i - 19.5) / 20, h = u < 0.68 ? Math.round(14 - u * u * 3) : Math.round(13 - (u - 0.68) * 34); if (h < 1) continue; d.r(x + i, g - h, 1, h, i < 27 ? C[1] : C[2]); d.r(x + i, g - h, 1, 1, C[0]); d.r(x + i, g - 1, 1, 1, C[3]) }
    for (const dx of [7, 32]) d.r(x + dx, g - 11, 1, 10, C[3])
    for (let b = -6; b <= 6; b++) for (let a = -6; a <= 6; a++) { const q = Math.hypot(a, b); if (q > 6.2) continue; const px = x + 19 + a, py = g - 7 + b; if (q > 5.1) d.r(px, py, 1, 1, a + b < 0 ? C[3] : C[2]); else if (q > 4.2) d.r(px, py, 1, 1, C[5]); else d.lamp(px, py, 1, 1, a + b < -2 ? '#fff4c8' : a + b < 3 ? WARM : '#f0a850', a + b < -2 ? '#fff0c0' : a + b < 3 ? '#ffd884' : '#e8a858') }
    d.r(x + 19, g - 11, 1, 9, C[5]); d.r(x + 15, g - 7, 9, 1, C[5])
    glass(d, x + 10, g - 8, 2, 3); d.lamp(x + 27, g - 9, 3, 1, MINT, '#58c8b0'); d.r(x + 27, g - 7, 3, 1, C[3]); d.r(x + 27, g - 5, 2, 1, C[3])
}

/** The VPN: a blade of concrete stands out of the rock; its upper part is a mosaic of light. */
export function bunker(d: Draw, x: number, g: number, soil: Soil, t = -1) {
    if (t < 0) {
        mound(d, x - 8, g, 66, 24, soil, 11)
        // The gallery runs back into the hill.
        for (let i = 0; i < 24; i++) { const h = Math.round(25 - i * 0.62); d.r(x + 29 + i, g - h, 1, h - Math.round(i * 0.5), i % 6 === 5 ? C[4] : C[3]); d.r(x + 29 + i, g - h, 1, 1, C[2]) }
        mound(d, x + 34, g, 30, 13, soil, 17)
        for (let y = 0; y < 32; y++) { const a = x + 13 + Math.floor(y * 0.09), b = x + 30 - Math.floor(y * 0.06); d.r(a, g - 1 - y, b - a, 1, C[1]); d.r(b - 4, g - 1 - y, 4, 1, C[2]); d.r(b - 1, g - 1 - y, 1, 1, C[3]); d.r(a, g - 1 - y, 1, 1, C[0]) }
        d.r(x + 16, g - 33, 12, 1, C[0]); d.r(x + 17, g - 29, 9, 11, C[5]); for (const y of [15, 8]) d.r(x + 14, g - y, 14, 1, C[2])
        // The gate and the walls beside it.
        d.r(x + 16, g - 12, 11, 12, C[3]); d.r(x + 17, g - 11, 9, 11, C[5]); d.lamp(x + 17, g - 12, 9, 1, '#c8fff0', '#6ad8c0'); d.lamp(x + 18, g - 3, 7, 3, '#e8b860', '#a88454'); d.lamp(x + 19, g - 6, 5, 3, '#a87c44', '#6c5c50')
        for (let i = 0; i < 14; i++) { const h = Math.round(4 + (i / 13) * 5); d.r(x - 1 + i, g - h, 1, h, C[1]); d.r(x - 1 + i, g - h, 1, 1, C[0]); d.r(x + 43 - i, g - h, 1, h, C[2]); d.r(x + 43 - i, g - h, 1, 1, C[1]) } d.r(x - 1, g - 1, 44, 1, C[3])
        return
    }
    // Pieces of glass flare up one after another.
    for (let b = 0; b < 10; b++) for (let a = 0; a < 8; a++) { const odd = (a + b) & 1, wave = Math.sin(t * 1.4 + a * 0.9 + b * 0.6 + hash(a, b) * 5); d.lamp(x + 17.5 + a, g - 28.5 + b, 1, 1, wave > 0.72 ? '#ffffff' : wave > 0.1 ? (odd ? MINT : '#b8fff0') : odd ? '#3c9c98' : '#4a86c0', wave > 0.72 ? '#ffffff' : wave > 0.1 ? (odd ? '#a0f4e0' : '#d8fff6') : odd ? '#52b8ac' : '#6aa4d8') }
}

/** The proxy: a white city behind a wall. */
export function city(d: Draw, x: number, g: number) {
    slab(d, x + 3, g - 6, 10, 19, 1); slab(d, x + 15, g - 6, 12, 32, 2); slab(d, x + 55, g - 6, 9, 15, 4); slab(d, x + 42, g - 6, 11, 26, 3)
    // A bridge joins the high houses, a shell stands between them.
    d.r(x + 27, g - 26, 15, 4, C[1]); d.r(x + 27, g - 26, 15, 1, C[0]); d.r(x + 27, g - 23, 15, 1, C[3]); for (let q = 0; q < 14; q += 3) glass(d, x + 28 + q, g - 25, 2, 1)
    d.lamp(x + 18, g - 39, 6, 1, MINT, '#7ad8c8')
    shell(d, x + 34, g - 6, 11, 14, [-0.55, 0, 0.55]); for (let q = -8; q <= 8; q += 2) glass(d, x + 34 + q, g - 11, 1, 2, q % 4 === 0)
    wall(d, x, g, 68, 10)
    d.r(x + 26, g - 13, 16, 13, C[2]); d.r(x + 26, g - 13, 16, 1, C[0]); d.r(x + 26, g - 13, 1, 13, C[0]); d.r(x + 41, g - 13, 1, 13, C[3]); d.r(x + 29, g - 9, 10, 9, C[5]); d.lamp(x + 29, g - 10, 10, 1, MINT, '#6ad8c0'); d.lamp(x + 30, g - 4, 8, 4, '#d8a858', '#8c7660')
    for (const dx of [6, 14, 48, 56]) d.lamp(x + dx, g - 7, 4, 1, MINT, '#7ad8c8'); for (const dx of [3, 63]) d.r(x + dx, g - 6, 2, 3, '#ff9a4a')
}

/** The internet: a white ring that stands on the road; the globe turns in the middle of it. */
export const RING = { x: 26, y: 27, R: 21 }
export function ring(d: Draw, x: number, g: number) {
    const { R } = RING, cx = x + RING.x, cy = g - RING.y
    for (let b = -R; b <= R; b++) for (let a = -R; a <= R; a++) {
        const q = Math.hypot(a, b); if (q > R + 0.3 || q < R - 5.2) continue
        // Its outer face is lit from the upper left, the inner one from below.
        const angle = Math.atan2(b, a), inside = q < R - 3.4, shade = (inside ? 2.6 - ((a + b) / R) * 0.9 : 1.2 + ((a + b) / R) * 1.25), k = clamp(Math.floor(shade + BAYER[((b + 64) % 4) * 4 + ((a + 64) % 4)] / 16), 0, 4)
        d.r(cx + a, cy + b, 1, 1, C[k])
        if (Math.abs(q - R + 2.6) < 0.5 && ((angle + 7) * 4) % 1 > 0.22) d.lamp(cx + a, cy + b, 1, 1, MINT, '#6cd8c4')
    }
    // The foot: steps with a door on each side.
    for (let i = 0; i < 52; i++) { const u = Math.abs(i - 25.5) / 26, h = u < 0.5 ? 8 : u < 0.76 ? 6 : 3; d.r(x + i, g - h, 1, h, i < 32 ? C[1] : C[2]); d.r(x + i, g - h, 1, 1, C[0]); d.r(x + i, g - 1, 1, 1, C[3]) }
    for (const dx of [17, 31]) { d.r(x + dx, g - 6, 4, 6, C[5]); d.lamp(x + dx, g - 7, 4, 1, MINT, '#6ad8c0'); d.lamp(x + dx + 1, g - 3, 2, 3, WARM, '#c8a868') } d.lamp(x + 23, g - 4, 6, 1, WARM, '#e8c070')
}

/** A white city far away, half in the haze. */
export function skyline(ctx: Ctx, x: number, foot: number, high: number, haze: RGB, tone: (c: RGB) => RGB, night: boolean, seed: number) {
    const paint = (hex: string, fog: number) => css(tone(mix(rgb(hex), haze, fog)))
    for (const [back, fog] of [[1, 0.52], [0, 0.26]] as const) for (let i = 0; i < 9; i++) {
        const w = 3 + Math.floor(hash(i, seed, 1 + back) * 4), u = Math.abs(i - 4) / 5, h = Math.round(high * (1 - u * 0.62) * (0.5 + hash(i, seed, 3 + back) * 0.5) * (back ? 1 : 0.76)), px = Math.round(x + i * 5.4 + back * 2.5)
        for (let y = 0; y < h; y++) { const cut = y > h - 2 ? 1 : 0; ctx.fillStyle = paint(C[1], fog); ctx.fillRect(px + cut, foot - 1 - y, w - cut * 2, 1); ctx.fillStyle = paint(C[3], fog); ctx.fillRect(px + w - 1 - cut, foot - 1 - y, 1, 1) }
        ctx.fillStyle = paint(C[0], fog); ctx.fillRect(px, foot - h + 1, 1, h - 1)
        for (let y = 3; y < h - 1; y += 2) if (hash(i, y, seed + 7) > 0.45) { ctx.fillStyle = night ? (hash(i, y, 8) > 0.3 ? '#ffdc80' : MINT) : paint('#7a9cc4', fog); ctx.fillRect(px + 1, foot - 1 - y, Math.max(1, w - 3), 1) }
    }
    // A shell in front of them.
    for (let a = -8; a <= 8; a++) { const h = Math.round(7 * Math.sqrt(1 - (a / 8.6) ** 2)); ctx.fillStyle = paint(a < 3 ? C[1] : C[2], 0.2); ctx.fillRect(Math.round(x) + 24 + a, foot - h, 1, h); ctx.fillStyle = paint(C[0], 0.2); ctx.fillRect(Math.round(x) + 24 + a, foot - h, 1, 1) }
}

/** What a section has of its own beside the road. */
export function props(d: Draw, page: number, x: number, g: number, seed: number, lit: () => boolean) {
    const { r } = d
    if (page === 1) {
        // Cargo: a shell with an open gate, boxes in front of it.
        shell(d, x + 44, g, 17, 18, [-0.6, 0.6]); r(x + 35, g - 11, 18, 11, C[3]); r(x + 36, g - 10, 16, 10, C[5]); d.lamp(x + 36, g - 11, 16, 1, '#ffb45a', '#ff9a4a'); d.lamp(x + 38, g - 4, 12, 4, '#c08a4c', '#7c6a5c')
        for (const [dx, dy, w, colour] of [[0, 0, 17, '#e4e8f6'], [18, 0, 15, '#ff9a4a'], [5, 8, 17, '#58b8b0']] as const) { const own = rgb(colour); r(x + dx, g - dy - 8, w, 8, colour); for (let i = 2; i < w - 1; i += 3) r(x + dx + i, g - dy - 7, 1, 6, css(mix(own, [40, 40, 90], 0.24)).replace(/rgb\((\d+) (\d+) (\d+).*/, (_, a, b, c) => '#' + [a, b, c].map(v => (+v).toString(16).padStart(2, '0')).join(''))); r(x + dx, g - dy - 8, w, 1, '#ffffff'); r(x + dx + w - 1, g - dy - 8, 1, 8, C[3]) }
    } else if (page === 2) {
        // Servers: white pillars, rows of lights in each.
        for (const [dx, w, h] of [[2, 11, 22], [17, 13, 31], [34, 11, 26], [49, 10, 18]]) { slab(d, x + dx, g, w, h, seed + dx); r(x + dx + 2, g - h + 4, w - 6, h - 9, C[5]); for (let y = 0; y < h - 10; y += 2) for (let q = 0; q < w - 7; q++) { const v = hash(q + dx, y, seed); if (v > 0.3) d.lamp(x + dx + 2.5 + q, g - h + 5 + y, 1, 1, v > 0.86 ? '#ffb45a' : v > 0.6 ? MINT : '#5a9ce0') } }
    } else if (page === 3) {
        // The archive: tablets with lines of writing stand out of the ground.
        for (let i = 0; i < 5; i++) { const h = 14 + Math.floor(hash(i, seed) * 10), px = x + i * 13; r(px, g - h, 10, h, C[1]); r(px + 7, g - h, 3, h, C[2]); r(px, g - h, 1, h, C[0]); r(px + 1, g - h - 1, 8, 1, C[0]); r(px + 9, g - h + 1, 1, h - 1, C[3]); for (let q = 0; q < h - 6; q += 2) r(px + 2, g - h + 2 + q, 3 + Math.floor(hash(i, q, seed) * 4), 1, q % 6 ? C[3] : C[4]); d.lamp(px + 1, g - 2, 8, 1, MINT, '#7ad8c8') }
    } else if (page === 4) {
        // Devices: capsules, a light in the window of each that is in the network.
        for (let i = 0; i < 4; i++) { const px = x + i * 17, py = g - (i % 2 ? 3 : 0); r(px + 2, py - 13, 11, 13, C[1]); r(px, py - 10, 15, 9, C[1]); r(px + 11, py - 12, 4, 11, C[2]); r(px + 14, py - 9, 1, 7, C[3]); r(px + 3, py - 14, 8, 1, C[0]); r(px, py - 9, 1, 6, C[0]); r(px + 2, py - 10, 8, 6, C[4]); glass(d, px + 3, py - 9, 6, 4, lit()); r(px + 2, py - 1, 11, 1, C[4]); if (i % 2) for (const q of [3, 11]) r(px + q, py, 1, 3, C[3]) }
    } else if (page === 5) {
        // Ways apart: panels of light on a post, a white bridge aside.
        r(x + 13, g - 25, 2, 25, C[2]); r(x + 13, g - 25, 1, 25, C[0]); for (let i = 0; i < 5; i++) { d.lamp(x + 1 - Math.min(i, 4 - i), g - 24 + i, 11 + Math.min(i, 4 - i), 1, i % 2 ? '#ffc07a' : '#ff9a4a'); d.lamp(x + 16, g - 16 + i, 11 + Math.min(i, 4 - i), 1, i % 2 ? '#b8fff0' : '#5cd8b4') }
        for (let i = 0; i < 40; i++) { const u = (i - 19.5) / 20, y = Math.round((1 - u * u) * 12); r(x + 32 + i, g - y - 2, 1, 3, C[1]); r(x + 32 + i, g - y - 2, 1, 1, C[0]); r(x + 32 + i, g - y, 1, 1, C[3]); if (i % 5 === 2) { r(x + 32 + i, g - y - 6, 1, 4, C[2]); r(x + 32 + i, g - y + 1, 1, Math.max(0, y - 1), C[2]) } if (i % 5 !== 2) r(x + 32 + i, g - y - 6, 1, 1, C[1]) }
    } else if (page === 6) {
        // The station: a shell with a screen, the pulse of the line on it.
        shell(d, x + 40, g, 16, 19, [-0.8, 0.8]); r(x + 30, g - 13, 20, 9, C[4]); r(x + 31, g - 12, 18, 7, '#16203a'); ;[0, 0, 0, 0, 0, -1, 1, 3, -2, -3, 0, 0, 0, 0, -1, 0, 0, 0].forEach((v, i) => d.lamp(x + 31 + i, g - 9 - v, 1, 1, MINT, '#8ff0d0')); r(x + 56, g - 21, 1, 21, C[3]); d.lamp(x + 55, g - 23, 3, 2, '#ff8a6a')
    } else if (page === 7) {
        // The workshop: a low hall, fire of the forge inside, a wheel over the gate.
        wall(d, x, g, 46, 17); r(x - 2, g - 19, 50, 3, C[1]); r(x - 2, g - 19, 50, 1, C[0]); r(x - 2, g - 17, 50, 1, C[3]); r(x + 5, g - 13, 16, 13, C[4]); r(x + 6, g - 12, 14, 12, '#1c1828'); d.lamp(x + 8, g - 5, 10, 4, '#ff9a3c'); d.lamp(x + 9, g - 6, 8, 1, '#ffd878'); d.lamp(x + 10, g - 8, 6, 2, '#c8502c'); glass(d, x + 26, g - 12, 6, 4); glass(d, x + 35, g - 12, 6, 4); d.lamp(x + 26, g - 6, 15, 1, '#ffb45a', '#ff9a4a')
        for (let b = -5; b <= 5; b++) for (let a = -5; a <= 5; a++) { const q = Math.hypot(a, b), tooth = Math.cos(Math.atan2(b, a) * 8) > 0.1; if (q < 1.6 || q > (tooth ? 5.4 : 4)) continue; r(x + 13 + a, g - 23 + b, 1, 1, a + b < 0 ? C[1] : C[3]) }
    } else {
        // A cairn that somebody left, and a beacon.
        r(x + 8, g - 2, 7, 2, '#8a88a8'); r(x + 9, g - 4, 5, 2, '#a4a2c0'); r(x + 10, g - 6, 4, 2, '#7e7c9e'); r(x + 11, g - 7, 2, 1, '#b8b6d4')
        r(x + 40, g - 15, 5, 15, C[1]); r(x + 40, g - 15, 1, 15, C[0]); r(x + 44, g - 15, 1, 15, C[3]); r(x + 41, g - 16, 3, 1, C[0]); d.lamp(x + 41, g - 12, 3, 1, MINT, '#58c8b0'); d.lamp(x + 41, g - 10, 3, 1, MINT, '#58c8b0'); r(x + 38, g - 1, 9, 1, C[3])
    }
}
