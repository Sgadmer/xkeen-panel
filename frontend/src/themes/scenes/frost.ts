import { clamp, hash, noise, TAU, type Ctx } from './kit'
import type { Draw } from './places'
import { BAYER, haze } from './sprites'

// Places in the storm: iron that keeps the warmth, a hut under a drift, a train that waits for the line to be
// cleared, a mast that calls the world. `x` is the left edge, `g` the level of the snow; the wind comes from the right.

const SNOW = '#eef3f8', SHADE = '#b8c6d6', BLUE = '#8c9eb6', IRON = ['#a4b0bc', '#747f8c', '#515b67', '#363e48', '#20262e'], RUST = ['#b07048', '#7c4a34', '#4c3028'], WOOD = ['#a87c54', '#7c583c', '#543a2c', '#36261f'], EMBER = ['#fff0b0', '#ffc45c', '#ff8c30', '#c84c1c']
const lit = (d: Draw, x: number, y: number, w: number, h: number, on = true) => { d.lamp(x, y, w, h, on ? EMBER[1] : '#242c38', on ? '#ffc878' : '#5c6c7c'); if (on) d.lamp(x, y, 1, 1, EMBER[0]) }
/** A drift that the wind has laid against something: steep to the right, long to the left. */
export function drift(d: Draw, x: number, g: number, w: number, h: number, seed = 1) {
    for (let q = 0; q < w; q++) { const u = q / w, high = Math.round(h * Math.pow(Math.sin(Math.pow(u, 1.5) * Math.PI), 0.9) + (noise(q * 0.3, seed, 4) - 0.5) * 1.4); if (high < 1) continue; d.r(x + q, g - high, 1, high, SNOW); if (high > 2) d.r(x + q, g - high + 2, 1, high - 2, u > 0.66 ? BLUE : SHADE) }
}
const icicles = (d: Draw, x: number, y: number, w: number, seed: number) => { for (let q = 0; q < w; q++) { const h = hash(q, seed, 5) > 0.5 ? 1 + Math.floor(hash(q, seed, 6) * 4) : 0; if (h) d.r(x + q, y, 1, h, q % 2 ? '#d4e6f4' : '#9cb8d0') } }
/** Plates of iron, riveted: lit from the left, dark to the right. */
function plates(d: Draw, x: number, y: number, w: number, h: number, seed = 1) {
    for (let q = 0; q < w; q++) { const u = (q + 0.5) / w, k = u < 0.08 ? 1 : u < 0.3 ? 0 : u < 0.56 ? 1 : u < 0.82 ? 2 : 3; d.r(x + q, y, 1, h, IRON[k]) }
    for (let q = 0; q < h; q += 6) { d.r(x, y + q, w, 1, IRON[3]); for (let a = 1; a < w; a += 4) d.r(x + a, y + q + 1, 1, 1, a < w * 0.5 ? IRON[0] : IRON[2]) }
    for (let i = 0; i < (w * h) / 60; i++) d.r(x + 1 + Math.floor(hash(i, seed, 8) * (w - 3)), y + Math.floor(hash(i, seed, 9) * h), 2, 1 + Math.floor(hash(i, seed, 7) * 3), RUST[1 + (i % 2)])
}

// ---- The stops of the way. ----
/** Home: a hut of logs, half under the snow, a light in its window. */
export function hut(d: Draw, x: number, g: number) {
    const { r } = d
    r(x + 29, g - 31, 3, 13, IRON[2]); r(x + 29, g - 31, 1, 13, IRON[1]); r(x + 28, g - 32, 5, 1, IRON[1])
    r(x + 3, g - 16, 34, 16, WOOD[1]); for (let y = 1; y < 16; y += 3) { r(x + 3, g - y, 34, 1, WOOD[2]); r(x + 3, g - y - 2, 24, 1, WOOD[0]); r(x + 2, g - y - 2, 2, 2, '#c89c70'); r(x + 36, g - y - 2, 2, 2, WOOD[2]) } r(x + 27, g - 16, 10, 16, WOOD[2]); for (let y = 1; y < 16; y += 3) r(x + 27, g - y, 10, 1, WOOD[3])
    r(x + 6, g - 13, 9, 8, WOOD[3]); lit(d, x + 7, g - 12, 7, 6); r(x + 10, g - 12, 1, 6, WOOD[3]); r(x + 7, g - 9, 7, 1, WOOD[3]); r(x + 5, g - 5, 11, 1, SNOW)
    r(x + 18, g - 13, 8, 13, WOOD[3]); r(x + 19, g - 12, 6, 12, WOOD[1]); r(x + 21, g - 12, 1, 12, WOOD[2]); r(x + 23, g - 12, 1, 12, WOOD[2]); d.lamp(x + 24, g - 6, 1, 1, EMBER[1])
    // The roof: a thick cap of snow, blown over the left edge.
    for (let k = 0; k < 10; k++) { const from = x - 1 + k * 1.5, to = x + 41 - k * 1.7; r(from, g - 17 - k, to - from, 1, k < 2 ? WOOD[3] : SNOW); if (k > 1) { r(to - 8, g - 17 - k, 8, 1, SHADE); r(to - 2, g - 17 - k, 2, 1, BLUE) } } r(x + 13, g - 27, 16, 1, SNOW); r(x - 3, g - 20, 5, 3, SNOW); r(x - 4, g - 18, 3, 3, SHADE); icicles(d, x - 1, g - 15, 40, 3)
    // Firewood under the wall, an axe in a stump.
    for (let row = 0; row < 3; row++) for (let q = 0; q < 4 - row; q++) { r(x + 38 + q * 3 + row * 1.5, g - 3 - row * 3, 3, 3, WOOD[1]); r(x + 39 + q * 3 + row * 1.5, g - 2 - row * 3, 1, 1, '#d8b088') } r(x + 38, g - 10, 7, 1, SNOW); drift(d, x + 24, g + 1, 26, 5, 4); drift(d, x - 8, g + 1, 22, 6, 6)
}
/** The VPN: a tower of iron with a fire in it; everybody keeps warm round it. */
export function furnace(d: Draw, x: number, g: number, t = -1, works = true) {
    const { r, lamp } = d
    if (t < 0) {
        // Pipes run down from the drums and away under the snow.
        for (const [side, far, top] of [[-1, 24, 26], [1, 24, 26], [-1, 18, 40], [1, 18, 40]] as const) { const px = x + 25 + side * far; r(Math.min(px, x + 25), g - top, far, 3, IRON[side < 0 ? 1 : 3]); r(Math.min(px, x + 25), g - top, far, 1, IRON[side < 0 ? 0 : 2]); r(px - 1, g - top, 4, top, IRON[side < 0 ? 1 : 3]); r(px - 1, g - top, 1, top, IRON[side < 0 ? 0 : 2]); for (let y = 6; y < top; y += 9) r(px - 2, g - y, 6, 2, IRON[2]) }
        plates(d, x + 5, g - 9, 41, 9, 1); plates(d, x + 10, g - 30, 31, 21, 2); plates(d, x + 14, g - 45, 23, 15, 3); plates(d, x + 19, g - 56, 13, 11, 4)
        // Rings of a gallery, a cap; snow does not stay on hot iron, only on the rails.
        for (const [dx, y, w] of [[7, 31, 37], [11, 46, 29], [17, 57, 17]]) { r(x + dx, g - y, w, 2, IRON[3]); r(x + dx, g - y, w, 1, IRON[0]); for (let q = 0; q < w; q += 3) r(x + dx + q, g - y - 3, 1, 3, IRON[2]); r(x + dx, g - y - 3, w, 1, IRON[1]) }
        // The gate, steps, a plate with a sign.
        r(x + 19, g - 11, 13, 11, IRON[4]); for (let q = 0; q < 11; q += 2) lamp(x + 20 + q, g - 10, 1, 8, EMBER[q % 4 ? 1 : 2], '#ff9c4c'); r(x + 18, g - 12, 15, 1, IRON[0]); for (let q = 0; q < 4; q++) r(x + 15 - q * 2, g - 4 + q, 21 + q * 4, 1, IRON[q % 2 ? 1 : 2])
        ;['.#####.', '#######', '#####.#', '####.##', '#.#.###', '##.####', '.#####.', '..###..', '...#...'].forEach((row, y) => [...row].forEach((mark, q) => { if (mark === '#') lamp(x + 21.5 + q, g - 26 + y, 1, 1, works ? '#5cd890' : '#5a4448'); else if (y > 1 && y < 6) lamp(x + 21.5 + q, g - 26 + y, 1, 1, works ? '#ffffff' : '#5a4448') }))
        drift(d, x - 6, g + 1, 18, 4, 8); drift(d, x + 40, g + 1, 20, 3, 9); return
    }
    // Fire behind the slits: it breathes.
    const breath = 0.5 + 0.5 * Math.sin(t * 1.7), hot = (k: number) => EMBER[k > 0.75 ? 0 : k > 0.45 ? 1 : k > 0.2 ? 2 : 3]
    for (const [dx, y, w, step] of [[16, 42, 19, 3], [16, 38, 19, 3], [16, 34, 19, 3], [21, 52, 9, 2], [21, 49, 9, 2]]) for (let q = 0; q < w; q += step) { const u = q / w, k = noise(q * 0.7 + t * 1.4, y + t * 2, 3) * 0.7 + breath * 0.3; lamp(x + dx + q, g - y, step - 1, 2, hot(k * (u > 0.75 ? 0.6 : 1))) }
}
/** The proxy: a halt where the train has stopped; the signal tells whether the line is free. */
export function halt(d: Draw, x: number, g: number, free: boolean) {
    const { r, lamp } = d
    // The locomotive: a boiler, a cab with a light, a plough in front.
    r(x + 8, g - 21, 13, 17, IRON[3]); r(x + 8, g - 21, 1, 17, IRON[1]); r(x + 6, g - 24, 17, 3, IRON[2]); r(x + 6, g - 25, 17, 2, SNOW); r(x + 10, g - 18, 7, 6, IRON[4]); lit(d, x + 11, g - 17, 5, 4); r(x + 8, g - 8, 13, 1, '#a83c34')
    for (let y = 0; y < 12; y++) r(x + 21, g - 18 + y, 27, 1, IRON[y < 2 ? 1 : y < 4 ? 0 : y < 7 ? 2 : y < 10 ? 3 : 4]); for (const q of [27, 34, 41]) { r(x + q, g - 18, 1, 12, IRON[1]) } r(x + 26, g - 22, 5, 4, IRON[2]); r(x + 25, g - 23, 7, 1, IRON[0]); r(x + 39, g - 27, 5, 9, IRON[3]); r(x + 39, g - 27, 1, 9, IRON[1]); r(x + 38, g - 28, 7, 2, IRON[1]); r(x + 48, g - 17, 2, 10, IRON[2])
    lamp(x + 49, g - 16, 3, 3, EMBER[0], '#fff4d0'); for (let y = 0; y < 9; y++) r(x + 49, g - 9 + y, 3 + y, 1, y < 2 ? IRON[0] : IRON[y < 6 ? 2 : 3]); r(x + 6, g - 6, 44, 2, '#8c342e'); r(x + 6, g - 6, 44, 1, '#c85444')
    for (const q of [11, 20, 29, 38]) for (let b = -3; b <= 3; b++) for (let a = -3; a <= 3; a++) { const w = Math.hypot(a, b); if (w < 3.5) r(x + q + a, g - 3 + b, 1, 1, w > 2.4 ? IRON[4] : w < 1 ? IRON[0] : a + b < 0 ? '#a83c34' : '#6c2824') } r(x + 11, g - 3, 28, 1, IRON[1])
    r(x + 26, g - 19, 14, 1, SNOW); drift(d, x + 46, g + 1, 24, 6, 5); drift(d, x - 6, g + 1, 18, 4, 7)
    // The signal: its arm is up while the line is free.
    r(x - 4, g - 33, 2, 33, IRON[2]); r(x - 4, g - 33, 1, 33, IRON[0]); for (let y = 4; y < 30; y += 4) r(x - 6, g - y, 6, 1, IRON[2]); for (let q = 0; q < 10; q++) r(x - 14 + q, g - 30 - (free ? Math.round((9 - q) * 0.62) : 0), 1, 3, q % 5 < 2 ? '#ffffff' : '#d8483c'); lamp(x - 2, g - 31, 2, 2, free ? '#6cf0a0' : '#ff5a4c')
}
/** The internet: a mast on a rock, it calls the world; the waves are drawn by the scene. */
export const AERIAL = { x: 25, y: 57 }
export function mast(d: Draw, x: number, g: number) {
    const { r, lamp } = d
    for (let q = 0; q < 52; q++) { const u = (q + 0.5) / 52, h = Math.round(9 * Math.pow(Math.sin(u * Math.PI), 0.7) + (noise(q * 0.3, 7, 2) - 0.5) * 3); r(x + q, g - h, 1, h, u < 0.55 ? '#5c6878' : '#3f4a58'); r(x + q, g - h, 1, 2, SNOW) }
    for (let y = 0; y < 48; y++) { const half = 7 * (1 - y / 50) + 1; r(x + 25 - half, g - 8 - y, 1, 1, IRON[0]); r(x + 25 + half, g - 8 - y, 1, 1, IRON[2]); if (y % 7 === 0) r(x + 25 - half, g - 8 - y, half * 2, 1, IRON[1]); const k = (y % 7) / 7, a = half * 2 * k; r(x + 25 - half + a, g - 8 - y, 1, 1, IRON[2]); r(x + 25 + half - a, g - 8 - y, 1, 1, IRON[3]) }
    r(x + 25, g - 60, 1, 5, IRON[0]); for (const [y, w] of [[38, 9], [46, 6]]) { r(x + 25 - w, g - y, w * 2, 1, IRON[1]); for (const q of [-w, w]) r(x + 25 + q, g - y - 2, 1, 4, IRON[0]) }
    // A dish on the side, a hut with a light at the foot.
    for (let q = -6; q <= 6; q++) { const deep = Math.round(((36 - q * q) / 36) * 3); r(x + 34 - deep, g - 28 + q, deep + 2, 1, q < 0 ? '#dfe7ee' : '#9cacbc'); r(x + 35, g - 28 + q, 1, 1, '#ffffff') } r(x + 36, g - 28, 4, 1, IRON[1]); lamp(x + 40, g - 29, 1, 2, '#6cd8ff'); r(x + 6, g - 17, 14, 10, WOOD[1]); r(x + 15, g - 17, 5, 10, WOOD[2]); for (let y = 8; y < 17; y += 3) r(x + 6, g - y, 14, 1, WOOD[3]); r(x + 4, g - 19, 18, 2, SNOW); r(x + 6, g - 20, 13, 1, SNOW); lit(d, x + 8, g - 14, 4, 3); icicles(d, x + 5, g - 17, 16, 9); drift(d, x + 34, g + 1, 26, 6, 11)
}

// ---- Trees bent by the wind. ----
export function pine(d: Draw, x: number, g: number, h: number, bend = 0.16) {
    for (let y = 0; y < h; y++) {
        const k = 1 - y / h, cx = x - Math.pow(k, 1.6) * h * bend, tier = (y % 5) / 5, half = 0.4 + (y / h) * h * 0.2 + tier * 1.6
        d.r(cx - half * 1.25, g - h + y, half * 2, 1, tier < 0.3 ? '#34505a' : '#22383f'); d.r(cx, g - h + y, half * 0.75, 1, '#172a31')
        // The side that looks to the wind is white.
        if (tier < 0.42 && y > 1) d.r(cx + half * 0.1, g - h + y, Math.max(1, half * 0.72), 1, tier < 0.2 ? SNOW : SHADE)
    }
    d.r(x, g - 2, 2, 2, WOOD[3])
}
export function snag(d: Draw, x: number, g: number, h: number, crow = true) {
    const { r } = d; for (let y = 0; y < h; y++) r(x + Math.sin(y * 0.24) * 1.2 - (y / h) * 3, g - y - 1, y < h * 0.4 ? 3 : y < h * 0.8 ? 2 : 1, 1, y % 3 ? WOOD[2] : WOOD[3])
    for (const [at, side, long] of [[0.45, -1, 9], [0.6, 1, 7], [0.75, -1, 6], [0.86, 1, 4]]) for (let q = 0; q < long; q++) { const px = x + 1 - at * 3 + side * q, py = g - at * h - q * 0.62; r(px, py, 1, 1, WOOD[2]); r(px, py - 1, 1, 1, SNOW) }
    if (crow) { const px = x - 11, py = g - h * 0.45 - 9; r(px, py, 4, 3, '#161a20'); r(px + 3, py - 1, 2, 2, '#161a20'); r(px + 5, py, 1, 1, '#8a7a5c'); r(px - 2, py + 1, 2, 1, '#161a20'); d.lamp(px + 4, py - 1, 1, 1, '#ffffff') }
}

// ---- What a section has of its own beside the way. ----
/** Services: a caravan of sledges behind an iron tractor. */
export function caravan(d: Draw, x: number, g: number) {
    const { r, lamp } = d
    for (const [dx, w, kind] of [[0, 21, 0], [25, 19, 1]]) { r(x + dx, g - 5, w, 2, WOOD[1]); r(x + dx, g - 5, w, 1, WOOD[0]); r(x + dx + 2, g - 3, 1, 2, WOOD[2]); r(x + dx + w - 3, g - 3, 1, 2, WOOD[2]); r(x + dx - 1, g - 1, w + 3, 1, IRON[1]); if (kind) { for (let q = 0; q < 15; q++) { const h = Math.round(9 * Math.sqrt(1 - ((q - 7) / 8) ** 2)); r(x + dx + 2 + q, g - 5 - h, 1, h, q < 9 ? '#8c9c74' : '#5c6c50'); r(x + dx + 2 + q, g - 5 - h, 1, 2, SNOW) } for (const q of [6, 12]) r(x + dx + q, g - 13, 1, 8, WOOD[3]) } else for (const [a, b, c, h, colour] of [[1, 0, 9, 8, '#a87c50'], [11, 0, 8, 6, '#7c8c9c'], [4, 8, 8, 6, '#b0583c']] as const) { r(x + dx + a, g - 5 - b - h, c, h, colour); r(x + dx + a + c - 2, g - 5 - b - h, 2, h, WOOD[3]); r(x + dx + a, g - 5 - b - h, c, 1, SNOW); r(x + dx + a + 2, g - 5 - b - h + 2, 1, h - 3, WOOD[3]) } r(x + dx + w, g - 4, 5, 1, IRON[3]) }
    const q = x + 49; r(q, g - 17, 10, 13, '#a8542c'); r(q + 7, g - 17, 3, 13, '#74382a'); r(q - 1, g - 19, 13, 2, IRON[2]); r(q - 1, g - 20, 13, 1, SNOW); lit(d, q + 2, g - 15, 5, 4); r(q + 10, g - 12, 13, 8, IRON[2]); r(q + 10, g - 12, 13, 1, IRON[0]); for (let a = 0; a < 4; a++) r(q + 12 + a * 3, g - 10, 1, 5, IRON[4]); r(q + 18, g - 18, 3, 6, IRON[3]); r(q + 17, g - 19, 5, 1, IRON[1]); lamp(q + 23, g - 11, 2, 2, EMBER[0], '#fff4d0'); r(q - 2, g - 5, 27, 5, IRON[4]); for (let a = 0; a < 5; a++) { r(q + a * 5, g - 4, 3, 3, IRON[1]); r(q + 1 + a * 5, g - 3, 1, 1, IRON[4]) } r(q - 2, g - 5, 27, 1, IRON[1])
}
/** Servers: boilers in a row, joined by a pipe; gauges, slits of fire. */
export function boilers(d: Draw, x: number, g: number, seed: number) {
    const { r, lamp } = d
    for (const [i, dx, w, h] of [[0, 0, 15, 21], [1, 18, 17, 29], [2, 38, 15, 24], [3, 56, 13, 18]]) {
        plates(d, x + dx, g - h, w, h, seed + i); for (let q = 0; q < w; q++) { const top = Math.round(Math.sqrt(1 - ((q - (w - 1) / 2) / (w / 2 + 0.4)) ** 2) * 4); r(x + dx + q, g - h - top, 1, top, IRON[q < w * 0.5 ? 1 : 2]); if (q < w - 3) r(x + dx + q, g - h - top - 1, 1, 2, SNOW) }
        r(x + dx + 2, g - 8, w - 5, 6, IRON[4]); for (let q = 0; q < w - 6; q += 2) lamp(x + dx + 2.5 + q, g - 7, 1, 4, EMBER[(q + i) % 3 ? 1 : 2], '#ff9c4c'); r(x + dx + 3, g - h + 4, 6, 6, IRON[4]); lamp(x + dx + 4, g - h + 5, 4, 4, '#f4ecd0', '#f4ecd0'); lamp(x + dx + 5 + (i % 2), g - h + 6, 1, 2, '#c83c2c', '#c83c2c'); for (let y = 0; y < h - 22; y += 3) for (let q = 0; q < w - 7; q += 2) if (hash(q, y, seed + i) > 0.3) lamp(x + dx + 3 + q, g - h + 13 + y, 1, 1, hash(q, y, seed) > 0.6 ? '#6cf0b0' : '#ffb84c'); r(x + dx + (w >> 1), g - h - 10, 3, 7, IRON[3]); r(x + dx + (w >> 1) - 1, g - h - 11, 5, 1, IRON[1])
    }
    r(x + 4, g - 12, 60, 2, RUST[0]); r(x + 4, g - 11, 60, 1, RUST[1]); for (const q of [16, 36, 54]) { r(x + q, g - 14, 1, 5, IRON[1]); r(x + q - 1, g - 15, 3, 1, '#c83c2c') } drift(d, x + 58, g + 1, 22, 5, seed)
}
/** The journal: a small plane that has come down long ago; its recorder still blinks. */
export function wreck(d: Draw, x: number, g: number) {
    const { r, lamp } = d
    // The body lies nose down in a drift, the tail stands out of it.
    for (let q = 0; q < 52; q++) { const u = q / 52, up = Math.round(u * 13), h = Math.round(13 - u * 8.5), y = g - 3 - up - h; r(x + 60 - q - 8, y, 1, h, u < 0.3 ? '#c8643c' : '#d8dfe4'); r(x + 52 - q, y, 1, 2, '#ffffff'); r(x + 52 - q, y + Math.round(h * 0.62), 1, Math.round(h * 0.38), u < 0.3 ? '#7c3c2c' : '#94a4b0'); if (q % 7 === 0) r(x + 52 - q, y, 1, h, '#8494a0'); r(x + 52 - q, y + Math.round(h * 0.5), 1, 1, '#c8643c') }
    for (let q = 0; q < 12; q++) r(x + 1 + q * 0.5, g - 33 + q, 7 - q * 0.3, 1, q < 4 ? '#c8643c' : '#d8dfe4'); r(x + 1, g - 33, 7, 1, '#ffffff'); r(x - 4, g - 21, 13, 2, '#d8dfe4'); r(x - 4, g - 21, 13, 1, '#ffffff')
    r(x + 40, g - 18, 9, 6, '#26303a'); r(x + 41, g - 17, 3, 4, '#7ca0b4'); r(x + 45, g - 17, 3, 4, '#5c8094'); for (const q of [22, 28, 34]) { r(x + q, g - 19 + (34 - q) * -0.24, 3, 3, '#26303a'); r(x + q, g - 19 + (34 - q) * -0.24, 1, 1, '#9cc0d0') }
    // A broken wing, the propeller, a box with a light.
    for (let q = 0; q < 26; q++) r(x + 14 + q, g - 9 - Math.round(q * 0.35), 1, 3, q % 8 === 7 ? '#8494a0' : '#e8eef2'); r(x + 14, g - 9, 2, 3, '#5c6c78'); r(x + 56, g - 17, 2, 17, IRON[2]); r(x + 56, g - 17, 1, 17, IRON[0]); r(x + 55, g - 9, 4, 3, '#c8643c'); r(x + 66, g - 6, 8, 5, '#e8743c'); r(x + 66, g - 4, 8, 1, '#ffffff'); r(x + 72, g - 6, 2, 5, '#a84c2c'); lamp(x + 69, g - 8, 2, 2, '#ff5a4c'); drift(d, x + 30, g + 1, 38, 8, 6); drift(d, x + 2, g + 1, 24, 4, 3)
}
/** Devices: round huts; a light for everybody who is in the network. */
export function camp(d: Draw, x: number, g: number, on: () => boolean) {
    const { r } = d
    for (const [dx, R, colour, dark] of [[0, 11, '#b8a488', '#7c6c5c'], [25, 12, '#8ca0a8', '#5c6c78'], [51, 11, '#b08468', '#745444']] as const) {
        for (let q = -R; q <= R; q++) { const h = Math.round(R * 1.15 * Math.sqrt(1 - (q / (R + 0.6)) ** 2)); r(x + dx + R + q, g - h, 1, h, q < R * 0.3 ? colour : dark); r(x + dx + R + q, g - h, 1, 2 + (q > 2 ? 1 : 0), SNOW); if (q % 5 === 0) r(x + dx + R + q, g - h + 3, 1, h - 3, dark) } r(x + dx + 1, g - 5, R * 2 - 1, 1, '#4c3c34')
        const a = on(), b = on(); r(x + dx + 3, g - 9, 6, 6, '#3c2c28'); lit(d, x + dx + 4, g - 8, 4, 4, a); r(x + dx + R + 2, g - 9, 7, 9, '#3c2c28'); lit(d, x + dx + R + 3, g - 8, 5, 4, b); r(x + dx + R + 3, g - 4, 5, 4, '#6c4c3c'); r(x + dx + R - 3, g - R * 1.15 - 6, 2, 6, IRON[2]); r(x + dx + R - 4, g - R * 1.15 - 7, 4, 1, IRON[0])
    }
    drift(d, x + 18, g + 1, 16, 4, 2); drift(d, x + 68, g + 1, 18, 5, 5)
}
/** Exclusions: a trestle over a gap, a sign with two arms. */
export function trestle(d: Draw, x: number, g: number) {
    const { r, lamp } = d
    for (let q = 0; q < 66; q++) { const gap = q > 25 && q < 36; if (!gap || q % 3 === 0) { r(x + q, g - 20 + (gap ? Math.round(Math.sin(q) * 2 + 2) : 0), 1, 2, WOOD[1]); if (!gap) r(x + q, g - 21, 1, 1, SNOW) } } for (const q of [3, 15, 24, 38, 50, 62]) { r(x + q, g - 18, 2, 18, WOOD[2]); r(x + q, g - 18, 1, 18, WOOD[1]) } for (const [a, b] of [[3, 15], [38, 50], [50, 62]]) for (let k = 0; k <= 16; k++) { r(x + a + ((b - a) * k) / 16, g - 17 + k, 1, 1, WOOD[2]); r(x + b - ((b - a) * k) / 16, g - 17 + k, 1, 1, WOOD[3]) }
    r(x + 75, g - 24, 2, 24, WOOD[2]); for (let q = 0; q < 5; q++) { const tip = Math.min(q, 4 - q); lamp(x + 62 - tip, g - 23 + q, 13 + tip, 1, '#ff9c4c', '#e08850'); lamp(x + 77, g - 15 + q, 11 + tip, 1, '#6cc8e8', '#5cacc8') } r(x + 62, g - 24, 13, 1, SNOW); r(x + 77, g - 16, 12, 1, SNOW); r(x + 74, g - 26, 4, 2, SNOW); for (let q = 0; q < 14; q++) r(x + 25 + q * 0.8, g - 1 + Math.sin(q) * 1.4, 2, 2, '#4c7c9c'); drift(d, x - 4, g + 1, 18, 5, 4)
}
/** Diagnostics: a weather post; the cups and the balloon are drawn by the scene. */
export const VANE = { x: 62, y: 33 }, FLOAT = { x: 40, y: 12 }
export function weather(d: Draw, x: number, g: number, temp: number) {
    const { r, lamp } = d
    for (const q of [3, 14]) r(x + q, g - 11, 1, 11, IRON[1]); r(x, g - 24, 18, 14, '#e4eaee'); r(x + 13, g - 24, 5, 14, '#a4b4c0'); for (let y = 0; y < 11; y += 2) r(x + 2, g - 22 + y, 11, 1, '#94a4b0'); r(x - 2, g - 27, 22, 3, '#c4d0d8'); r(x - 2, g - 28, 22, 2, SNOW); icicles(d, x - 1, g - 24, 20, 4)
    // How warm the router is.
    r(x + 24, g - 29, 7, 29, '#20262e'); r(x + 25, g - 28, 5, 24, '#f0f4f6'); const h = Math.round(clamp((temp < 0 ? 40 : temp) / 90) * 21); lamp(x + 27, g - 5 - h, 1, h, temp >= 75 ? '#ff3a20' : '#ff7a3c', '#f05c30'); lamp(x + 26, g - 6, 3, 3, temp >= 75 ? '#ff3a20' : '#ff7a3c', '#f05c30'); for (let y = 0; y < 22; y += 4) r(x + 28, g - 26 + y, 2, 1, '#5c6c78'); r(x + 23, g - 30, 9, 2, SNOW)
    r(x + 36, g - 12, 9, 12, IRON[2]); r(x + 36, g - 12, 9, 1, IRON[0]); r(x + 42, g - 12, 3, 12, IRON[3]); lamp(x + 38, g - 9, 3, 1, '#6cf0b0'); lamp(x + 38, g - 7, 3, 1, '#ffb84c'); r(x + VANE.x, g - VANE.y, 2, VANE.y, IRON[2]); r(x + VANE.x, g - VANE.y, 1, VANE.y, IRON[0]); for (const y of [10, 20]) { r(x + VANE.x - 5, g - y, 12, 1, IRON[2]) } drift(d, x + 46, g + 1, 18, 4, 3); drift(d, x + 66, g + 1, 18, 5, 8)
}
/** Settings: a workshop under a round iron roof, a fire and a wheel in it. */
export const WHEEL = { x: 47, y: 13 }
export function forge(d: Draw, x: number, g: number) {
    const { r, lamp } = d
    for (let q = 0; q < 64; q++) { const h = Math.round(30 * Math.sqrt(1 - ((q - 31.5) / 32.4) ** 2)); r(x + q, g - h, 1, h, q % 6 === 5 ? IRON[3] : q < 40 ? IRON[1] : IRON[2]); r(x + q, g - h, 1, q > 34 ? 4 : 2, SNOW); if (q > 34) r(x + q, g - h + 3, 1, 1, SHADE) }
    for (let q = 0; q < 50; q++) { const h = Math.round(22 * Math.sqrt(1 - ((q - 24.5) / 25.4) ** 2)); r(x + 7 + q, g - h, 1, h, '#1c1a20') } r(x + 7, g - 1, 50, 1, '#4c3c34'); lamp(x + 13, g - 13, 13, 13, '#4c2c24', '#4c2c24'); for (let y = 0; y < 3; y++) lamp(x + 15, g - 4 - y, 9, 1, EMBER[2 - y]); lamp(x + 16, g - 8, 7, 1, EMBER[3]); r(x + 18, g - 24, 4, 11, IRON[2]); r(x + 17, g - 38, 5, 12, IRON[3]); r(x + 16, g - 39, 7, 1, IRON[0]); r(x + 30, g - 5, 9, 2, IRON[0]); r(x + 32, g - 3, 5, 3, IRON[2]); r(x + 52, g - 9, 4, 9, WOOD[1]); drift(d, x + 58, g + 1, 22, 6, 9); drift(d, x - 6, g + 1, 16, 4, 2)
}
/** A small camp by the way: a sledge, barrels. */
export function stop(d: Draw, x: number, g: number) {
    const { r } = d; snag(d, x + 58, g, 30); r(x + 6, g - 7, 19, 2, WOOD[1]); r(x + 6, g - 7, 19, 1, WOOD[0]); r(x + 4, g - 1, 24, 1, WOOD[0]); r(x + 27, g - 4, 2, 3, WOOD[0]); for (const q of [8, 21]) r(x + q, g - 5, 1, 4, WOOD[2]); r(x + 8, g - 13, 9, 6, '#6c7c5c'); r(x + 14, g - 13, 3, 6, '#48563f'); r(x + 18, g - 11, 6, 4, '#8c5c3c'); r(x + 8, g - 14, 9, 1, SNOW); r(x + 18, g - 12, 6, 1, SNOW)
    for (const [dx, h] of [[35, 10], [42, 8]]) { r(x + dx, g - h, 6, h, RUST[0]); r(x + dx + 4, g - h, 2, h, RUST[2]); for (const y of [2, 6]) r(x + dx, g - h + y, 6, 1, RUST[1]); r(x + dx, g - h - 1, 6, 2, SNOW) } drift(d, x + 44, g + 1, 24, 6, 7)
}

/** Ranges and woods in the snowy haze: a strip that repeats. `fog` paints a colour through so much of the haze. */
export function ridge(ctx: Ctx, L: number, H: number, page: number, fog: (hex: string, k: number) => string, kind: 'far' | 'mid') {
    const far = kind === 'far', u = (x: number) => (x / L) * TAU, high = (x: number) => (far ? Math.pow(Math.abs(Math.sin(u(x) * 2.5 + page * 1.7)), 1.3) * 0.5 + Math.abs(Math.sin(u(x) * 5 + page)) * 0.26 + 0.14 + (noise(x * 0.24, page, 9) - 0.5) * 0.16 : 0.34 + Math.sin(u(x) * 3 + page) * 0.12 + Math.sin(u(x) * 8 + 1) * 0.06)
    const put = (x: number, y: number, w: number, h: number, colour: string, k: number) => { ctx.fillStyle = fog(colour, k); ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
    const [dark, half, white, crest, cool] = ['#4c5c70', '#7c8ca0', '#dfe8f0', '#f0f5fa', '#c0ccd8'].map(hex => haze(fog, hex)), rest = far ? 0 : ctx.getTransform().f, image = ctx.createImageData(L, H), out = new Uint32Array(image.data.buffer)
    for (let x = 0; x < L; x++) {
        const top = Math.round(H * (1 - high(x))), slope = high(x + 1.5) - high(x - 1.5)
        for (let y = Math.max(0, top); y < H; y++) { const deep = (y - top) / H, k = far ? 0.44 + deep * 0.62 : 0.2 + deep * 0.72, step = Math.floor(clamp(k) * 8 + BAYER[(y & 3) * 4 + (x & 3)] / 16) * 5; let colour = deep < 0.05 ? crest : cool; if (far) { const rock = noise(x * 0.34, y * 0.24, page + 4) + slope * 6; colour = rock > 0.72 ? dark : rock > 0.5 ? half : white } out[y * L + x] = colour[Math.min(40, step)] }
    }
    // The nearer strip has room above its hills: points are put past any shift of the drawing.
    ctx.putImageData(image, 0, rest)
    if (far) return
    // Black woods stand up to their knees in the haze.
    for (let i = 0; i < 90; i++) { const x = Math.floor(hash(i, 21, page) * L), g = Math.round(H * (1 - high(x))) + 1 + Math.floor(hash(i, 5) * 6), h = 7 + Math.floor(hash(i, 22) * 11); for (let y = 0; y < h; y++) { const half = 0.3 + (y / h) * h * 0.17 + (y % 4) * 0.34, k = 1 - y / h, cx = x - Math.pow(k, 1.6) * h * 0.14, f = 0.18 + (y / h) * 0.34; put(cx - half, g - h + y, half * 2 + 1, 1, '#1f3038', f); if (y % 4 < 2) put(cx + half * 0.2, g - h + y, half, 1, '#dbe5ee', f) } }
}
