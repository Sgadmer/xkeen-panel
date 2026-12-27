import { clamp, hash, noise, TAU, type Ctx } from './kit'
import type { Draw } from './places'
import { BAYER, halo, haze } from './sprites'

// The town of the winter holiday, as on an old postcard: steep roofs under snow, timber in the walls,
// light in the windows. `x` is the left edge, `g` the level of the snow.

const SNOW = '#f6f9ff', COOL = '#c4d2f2', DEEP = '#90a4d8', WARM = '#ffd36a', GLOW = '#fff0b4'
export const BULBS = ['#ff5a4c', '#ffc93c', '#58d878', '#5ab4ff', '#ff8ad0']

const pane = (d: Draw, x: number, y: number, w: number, h: number, lit = true) => { d.lamp(x, y, w, h, lit ? WARM : '#28305c', lit ? '#ffe0a0' : '#7c9cc8'); if (lit) d.lamp(x, y, 1, 1, GLOW) }
const icicles = (d: Draw, x: number, y: number, w: number, seed: number) => { for (let q = 0; q < w; q++) { const h = hash(q, seed, 5) > 0.55 ? 1 + Math.floor(hash(q, seed, 6) * 3) : 0; if (h) d.r(x + q, y, 1, h, q % 2 ? '#d8ecff' : '#a8c8f0') } }
/** Bulbs along a line that hangs down a little. */
export function string(d: Draw, x0: number, y0: number, x1: number, y1: number, sag: number, step = 3) { const n = Math.max(1, Math.round(x1 - x0)); for (let q = 0; q <= n; q++) { const k = q / n, y = y0 + (y1 - y0) * k + Math.sin(k * Math.PI) * sag; if (q % step === 0) d.lamp(x0 + q, y, 1, 1, BULBS[(q / step) % 5 | 0]); else d.r(x0 + q, y, 1, 1, '#2c4438') } }
/** A roof with two slopes; snow lies on it and hangs over the edge. */
function roof(d: Draw, x: number, y: number, w: number, h: number, tiles: string, dark: string, seed: number) {
    const mid = x + w / 2
    for (let k = 0; k < h; k++) {
        const half = (w / 2 + 2) * (1 - k / h), from = Math.round(mid - half), to = Math.round(mid + half), thick = Math.min(to - from, 3 + Math.round(noise(k * 0.5, seed, 4) * 3))
        d.r(from, y - 1 - k, to - from, 1, k % 3 === 2 ? dark : tiles); d.r(mid, y - 1 - k, to - mid, 1, dark)
        d.r(from, y - 1 - k, thick, 1, SNOW); d.r(to - thick, y - 1 - k, thick, 1, COOL); d.r(to - 1, y - 1 - k, 1, 1, DEEP); if (thick > 4) d.r(from + thick - 1, y - 1 - k, 1, 1, COOL)
    }
    d.r(mid - 2, y - h - 1, 4, 2, SNOW); d.r(mid - (w / 2 + 3), y - 1, 5, 2, SNOW); d.r(mid + w / 2 - 2, y - 1, 5, 2, COOL); icicles(d, mid - w / 2 - 2, y + 1, 5, seed); icicles(d, mid + w / 2 - 2, y + 1, 5, seed + 1)
}
const chimney = (d: Draw, x: number, y: number, h = 8) => { d.r(x, y - h, 4, h, '#a85c4c'); d.r(x + 3, y - h, 1, h, '#74383c'); for (let q = 2; q < h; q += 2) d.r(x, y - q, 4, 1, '#8c4844'); d.r(x - 1, y - h - 2, 6, 2, SNOW); d.r(x + 3, y - h - 1, 2, 1, COOL) }
const wreath = (d: Draw, cx: number, cy: number, R = 2.4) => { for (let q = 0; q < 14; q++) { const a = (q / 14) * TAU; d.r(cx + Math.cos(a) * R, cy + Math.sin(a) * R, 1, 1, q % 3 ? '#2f8a4c' : '#58c070'); } d.lamp(cx, cy + R, 1, 1, '#ff4c44'); d.lamp(cx - 1, cy + R + 1, 1, 1, '#ff4c44'); d.lamp(cx + 1, cy + R + 1, 1, 1, '#ff4c44') }

export type House = { w: number; floors: number; wall: string; shade: string; beam: string; tiles: string; dark: string; roof: number }
export const HOUSES: House[] = [
    { w: 23, floors: 2, wall: '#f0dcb8', shade: '#c4a48c', beam: '#7c4a30', tiles: '#b8483c', dark: '#843038', roof: 17 }, { w: 19, floors: 3, wall: '#e88a6c', shade: '#b0585a', beam: '#6c3440', tiles: '#5c6cb0', dark: '#3c4884', roof: 14 },
    { w: 25, floors: 1, wall: '#d8e4d0', shade: '#9cb0ac', beam: '#4c6c5c', tiles: '#a85038', dark: '#743434', roof: 18 }, { w: 18, floors: 2, wall: '#8cb4dc', shade: '#5c7cb4', beam: '#34508c', tiles: '#c8584c', dark: '#8c3840', roof: 15 },
    { w: 21, floors: 2, wall: '#f4c878', shade: '#c08c58', beam: '#8c5434', tiles: '#4c8c7c', dark: '#30605c', roof: 16 },
]
/** A town house; `lit` says of every window whether somebody is at home. Gives the place of its chimney. */
export function house(d: Draw, x: number, g: number, kind: House, seed: number, lit: () => boolean = () => hash(seed, 3) > 0.2): [number, number] {
    const { w, floors, wall, shade, beam } = kind, h = 8 + floors * 9 - 2, side = Math.round(w * 0.66)
    chimney(d, x + w - 6, g - h - Math.round(kind.roof * 0.36), 8)
    d.r(x, g - h, w, h, wall); d.r(x + side, g - h, w - side, h, shade)
    for (const q of [0, side, w - 1]) d.r(x + q, g - h, 1, h, beam)
    for (let f = 0; f < floors; f++) {
        const y = g - 8 - f * 9, n = Math.floor((side - 2) / 7); d.r(x, y - 1, w, 1, beam)
        for (let i = 0; i < n; i++) { const px = x + 2 + Math.round((i + 0.5) * ((side - 2) / n) - 2); if (f === 0 && i === 0) { d.r(px, g - 7, 5, 7, beam); d.r(px + 1, g - 6, 3, 6, '#a86840'); d.lamp(px + 3, g - 3, 1, 1, '#ffd878'); wreath(d, px + 2, g - 5, 1.2); d.r(px - 1, g - 1, 7, 1, SNOW); continue } const on = lit(); d.r(px - 1, y + 1, 6, 6, beam); pane(d, px, y + 2, 4, 4, on); d.r(px + 2, y + 2, 1, 4, beam); d.r(px - 1, y + 6, 6, 1, SNOW) }
        const on = lit(); d.r(x + side + 2, y + 1, w - side - 4, 6, beam); pane(d, x + side + 3, y + 2, Math.max(1, w - side - 6), 4, on)
    }
    roof(d, x, g - h, w, kind.roof, kind.tiles, kind.dark, seed)
    // A round window under the roof, bulbs along the eaves.
    const cx = Math.round(x + w / 2); if (kind.roof > 13) { d.r(cx - 2, g - h - 7, 4, 5, beam); pane(d, cx - 1, g - h - 6, 2, 3) } string(d, x - 1, g - h + 1, x + w, g - h + 1, 1.6)
    d.r(x - 2, g - 1, w + 4, 1, SNOW)
    return [x + w - 4, g - h - Math.round(kind.roof * 0.36) - 10]
}

/** A fir under snow; with `lights` it is dressed. */
export function fir(d: Draw, x: number, g: number, h: number, lights = 0, dark = '#1c5a48', pale = '#2f8460') {
    d.r(x, g - 3, 2, 3, '#5c3828'); const tiers = Math.max(2, Math.round(h / (h > 30 ? 8.5 : 6)))
    for (let y = 0; y < h - 2; y++) {
        const tier = (y / (h - 2)) * tiers, in0 = tier % 1, half = 0.6 + (Math.floor(tier) * 0.72 + in0 * 1.9) * (h / tiers) * 0.33, from = Math.round(x + 1 - half), to = Math.round(x + 1 + half)
        d.r(from, g - h + y, to - from, 1, pale); d.r(x + 1, g - h + y, to - x - 1, 1, dark)
        // Snow lies on the ends of the branches.
        if (in0 > 0.55 || y < 2) { d.r(from, g - h + y, Math.max(1, Math.round(half * 0.5)), 1, SNOW); if (hash(y, x, 7) > 0.4) d.r(to - Math.max(1, Math.round(half * 0.34)), g - h + y, Math.max(1, Math.round(half * 0.34)), 1, COOL) }
        if (lights && y > 2) for (let q = from + 1; q < to - 1; q++) if (hash(q, y, x) < lights * 0.17) d.lamp(q, g - h + y, 1, 1, BULBS[Math.floor(hash(q, y, 3) * 5)])
    }
    if (lights) { d.lamp(x, g - h - 2, 2, 3, '#fff0a0'); d.lamp(x - 1, g - h - 1, 4, 1, '#ffd84c') }
}
export function lantern(d: Draw, x: number, g: number, ctx?: Ctx) {
    d.r(x, g - 15, 1, 15, '#34406c'); d.r(x - 1, g - 1, 3, 1, '#34406c'); d.r(x - 1, g - 19, 3, 1, SNOW); d.r(x - 1, g - 18, 3, 3, '#34406c'); d.lamp(x - 1, g - 17, 3, 2, '#fff0b0', '#ffe8b0'); d.r(x + 1, g - 12, 2, 1, '#34406c'); wreath(d, x, g - 11, 1.2)
    if (ctx && d.night) { halo(ctx, x, g - 16, 9, 'rgb(255 214 120 / 0.3)', 1.1); halo(ctx, x, g, 12, 'rgb(255 214 120 / 0.26)', 1, 0.25) }
}

// ---- The stops of the way. ----
/** Home: a log house with a porch. */
export function home(d: Draw, x: number, g: number): [number, number] {
    chimney(d, x + 28, g - 22, 9)
    d.r(x + 2, g - 15, 34, 15, '#b8774c'); for (let y = 2; y < 15; y += 3) { d.r(x + 2, g - y, 34, 1, '#8c5236'); for (const q of [2, 35]) d.r(x + q, g - y - 2, 1, 2, '#e0a878') } d.r(x + 27, g - 15, 9, 15, '#94583c'); for (let y = 2; y < 15; y += 3) d.r(x + 27, g - y, 9, 1, '#6c3c30')
    d.r(x + 6, g - 11, 8, 7, '#6c3c2c'); pane(d, x + 7, g - 10, 6, 5); d.r(x + 10, g - 10, 1, 5, '#6c3c2c'); d.r(x + 7, g - 8, 6, 1, '#6c3c2c'); d.r(x + 5, g - 4, 10, 1, SNOW)
    d.r(x + 17, g - 12, 8, 12, '#6c3c2c'); d.r(x + 18, g - 11, 6, 11, '#c84840'); d.r(x + 21, g - 11, 3, 11, '#983038'); wreath(d, x + 20.5, g - 8, 1.8); d.lamp(x + 23, g - 5, 1, 1, '#ffe08a'); d.r(x + 29, g - 10, 5, 5, '#5c342c'); pane(d, x + 30, g - 9, 3, 3)
    roof(d, x + 2, g - 15, 34, 17, '#8c4a3c', '#643438', 21); d.r(x + 14, g - 24, 7, 7, '#6c3c2c'); pane(d, x + 15, g - 23, 5, 5); d.r(x + 17, g - 23, 1, 5, '#6c3c2c')
    string(d, x, g - 13, x + 38, g - 13, 2.6); d.r(x - 1, g - 1, 42, 1, SNOW); for (const q of [0, 26]) { d.r(x + 16 + q * 0.36, g - 2, 1, 2, '#f04c44'); d.r(x + 16 + q * 0.36, g - 4, 1, 2, SNOW) }
    return [x + 30, g - 34]
}
const ICE = ['#ffffff', '#dcf0ff', '#acd4fa', '#7cacec', '#4c7cc8', '#2c4c94']
/** The VPN: a fortress of ice; there is light in its walls. */
export function fortress(d: Draw, x: number, g: number, works = true) {
    const tower = (tx: number, w: number, h: number) => {
        for (let q = 0; q < w; q++) { const k = clamp(Math.floor((q / w) * 4.4), 0, 4); d.r(tx + q, g - h, 1, h, ICE[k]) }
        for (let y = 3; y < h; y += 4) { d.r(tx, g - y, w, 1, ICE[3]); for (let q = (y >> 2) % 2 ? 1 : 4; q < w; q += 6) d.r(tx + q, g - y - 3, 1, 3, ICE[3]) }
        for (let q = 0; q < w; q += 4) { d.r(tx + q, g - h - 3, 3, 3, ICE[q < w / 2 ? 0 : 2]); d.r(tx + q, g - h - 4, 3, 1, SNOW) }
        d.lamp(tx + (w >> 1) - 1, g - h + 4, 2, 5, '#a8f4ff', '#c8f8ff'); d.lamp(tx + (w >> 1) - 1, g - h + 4, 1, 3, '#ffffff'); icicles(d, tx, g - h, w, tx)
    }
    for (let q = 0; q < 34; q++) d.r(x + 8 + q, g - 19, 1, 19, ICE[clamp(1 + Math.floor((q / 34) * 3), 1, 4)]); for (let y = 3; y < 19; y += 4) { d.r(x + 8, g - y, 34, 1, ICE[3]); for (let q = (y >> 2) % 2 ? 2 : 5; q < 34; q += 6) d.r(x + 8 + q, g - y - 3, 1, 3, ICE[3]) }
    for (let q = 0; q < 34; q += 4) { d.r(x + 8 + q, g - 22, 3, 3, ICE[q < 16 ? 1 : 2]); d.r(x + 8 + q, g - 23, 3, 1, SNOW) }
    tower(x, 11, 28); tower(x + 39, 11, 28); tower(x + 18, 14, 34)
    // The gate; above it a shield.
    for (let a = -5; a <= 5; a++) { const h = Math.round(6 + Math.sqrt(25 - a * a + 0.1)); d.r(x + 25 + a, g - h - 1, 1, h + 1, ICE[5]); if (Math.abs(a) < 4) { d.lamp(x + 25 + a, g - h + 2, 1, h - 2, '#ffd884', '#e8c088'); d.lamp(x + 25 + a, g - 3, 1, 3, '#fff0c0', '#ffe4b0') } }
    ;['.#####.', '#######', '#####.#', '####.##', '#.#.###', '##.####', '.#####.', '..###..', '...#...'].forEach((row, y) => [...row].forEach((mark, q) => { if (mark === '#' || (y > 1 && y < 6)) d.lamp(x + 21.5 + q, g - 27 + y, 1, 1, !works ? '#5c6c94' : mark === '#' ? '#4cd880' : '#ffffff') }))
    d.r(x - 2, g - 1, 54, 1, SNOW); d.r(x - 1, g - 2, 5, 1, SNOW); d.r(x + 44, g - 2, 6, 1, COOL)
}
/** The proxy: a post office, letters go on from here. */
export function post(d: Draw, x: number, g: number) {
    d.r(x, g - 19, 40, 19, '#c8544c'); d.r(x + 28, g - 19, 12, 19, '#94383f'); for (let y = 2; y < 19; y += 2) for (let q = (y >> 1) % 2 ? 0 : 3; q < 40; q += 6) d.r(x + q, g - y, 1, 1, q > 27 ? '#7c2c38' : '#a84244')
    for (const q of [0, 27, 39]) d.r(x + q, g - 19, 1, 19, '#f4e4cc'); d.r(x, g - 11, 40, 1, '#f4e4cc')
    for (const q of [3, 20]) { d.r(x + q, g - 9, 6, 7, '#f4e4cc'); pane(d, x + q + 1, g - 8, 4, 5); d.r(x + q - 1, g - 2, 8, 1, SNOW) } d.r(x + 11, g - 10, 8, 10, '#f4e4cc'); d.r(x + 12, g - 9, 6, 9, '#2c5c8c'); d.r(x + 15, g - 9, 1, 9, '#1c3c64'); pane(d, x + 13, g - 8, 2, 3); d.r(x + 31, g - 9, 5, 6, '#f4e4cc'); pane(d, x + 32, g - 8, 3, 4)
    roof(d, x, g - 19, 40, 15, '#4c5c94', '#343f70', 33)
    // The sign: an envelope with a red seal.
    d.r(x + 12, g - 31, 16, 11, '#8c5c38'); d.lamp(x + 13, g - 30, 14, 9, '#fff8e8', '#fff8e8'); for (let q = 0; q < 7; q++) { d.r(x + 13 + q, g - 30 + Math.round(q * 0.75), 1, 1, '#c89c74'); d.r(x + 26 - q, g - 30 + Math.round(q * 0.75), 1, 1, '#c89c74') } d.lamp(x + 19, g - 26, 2, 2, '#ff4c44')
    string(d, x - 1, g - 18, x + 40, g - 18, 2.2)
    // A letter box by the wall.
    d.r(x + 44, g - 8, 6, 8, '#d83c3c'); d.r(x + 48, g - 8, 2, 8, '#982838'); d.r(x + 43, g - 10, 8, 2, SNOW); d.r(x + 45, g - 6, 4, 1, '#3c1420'); d.lamp(x + 45, g - 4, 3, 2, '#fff4d8', '#fff4d8'); d.r(x - 2, g - 1, 54, 1, SNOW)
}
/** The internet: a glass ball with the world in it. The ball itself is drawn anew in every frame. */
export const BALL = { x: 24, y: 26, R: 17 }
export function stand(d: Draw, x: number, g: number) {
    for (let y = 0; y < 9; y++) { const w = y < 2 ? 36 : y < 6 ? 30 - (y > 3 ? 1 : 0) : 26; d.r(x + 24 - w / 2, g - 1 - y, w, 1, y === 2 || y === 6 ? '#ffd060' : '#a83440'); d.r(x + 24 + w / 6, g - 1 - y, w / 3, 1, y === 2 || y === 6 ? '#c89034' : '#74242f') }
    d.lamp(x + 18, g - 5, 12, 1, '#ffe08a', '#ffe08a'); for (let q = 0; q < 6; q++) d.lamp(x + 11 + q * 5, g - 2, 1, 1, BULBS[q % 5]); d.r(x + 4, g - 1, 40, 1, SNOW)
}

// ---- What a section has of its own beside the way. ----
/** The clock of the town; the hands show the hour of the day. */
export function clockTower(d: Draw, x: number, g: number, hour: number) {
    d.r(x, g - 42, 16, 42, '#d8c4a4'); d.r(x + 11, g - 42, 5, 42, '#a08870'); for (let y = 4; y < 42; y += 5) for (let q = (y % 2) * 3; q < 16; q += 6) d.r(x + q, g - y, 3, 1, q > 10 ? '#887058' : '#c0a888')
    for (const y of [14, 25]) { d.r(x + 5, g - y, 5, 7, '#6c5444'); pane(d, x + 6, g - y + 1, 3, 5) } d.r(x + 5, g - 7, 6, 7, '#6c4434'); d.r(x - 1, g - 43, 18, 2, SNOW); d.r(x - 1, g - 28, 18, 1, '#f0e4cc')
    for (let b = -6; b <= 6; b++) for (let a = -6; a <= 6; a++) { const q = Math.hypot(a, b); if (q > 6.4) continue; if (q > 5.3) d.r(x + 8 + a, g - 35 + b, 1, 1, '#8c5c34'); else d.lamp(x + 8 + a, g - 35 + b, 1, 1, '#fff4c8', '#fffaf0') }
    for (const [angle, long] of [[((hour % 12) / 12) * TAU, 2.8], [(hour % 1) * TAU, 4.6]]) for (let q = 0; q <= long; q += 0.5) d.lamp(x + 8.5 + Math.sin(angle) * q - 0.5, g - 34.5 - Math.cos(angle) * q - 0.5, 1, 1, '#3c2434')
    for (let k = 0; k < 17; k++) { const half = 9.5 * (1 - k / 17); d.r(x + 8 - half, g - 44 - k, half * 2, 1, '#4c6cac'); d.r(x + 8, g - 44 - k, half, 1, '#34487c'); d.r(x + 8 - half, g - 44 - k, Math.min(half * 2, 3), 1, SNOW) } d.lamp(x + 7, g - 63, 2, 2, '#ffe08a'); d.r(x - 2, g - 1, 20, 1, SNOW)
}
/** A stall of the fair. */
export function stall(d: Draw, x: number, g: number, colour: string, wares: string[]) {
    d.r(x, g - 13, 1, 13, '#7c4c34'); d.r(x + 19, g - 13, 1, 13, '#5c3428'); d.lamp(x + 1, g - 13, 18, 7, '#c88a48', '#a87c58'); d.lamp(x + 2, g - 12, 16, 2, '#ffdc8c', '#d8b07c'); d.r(x, g - 6, 20, 6, '#a86c44'); d.r(x + 14, g - 6, 6, 6, '#7c4a34'); d.r(x, g - 6, 20, 1, '#e0b080')
    wares.forEach((ware, q) => { d.lamp(x + 2 + q * 4, g - 9, 3, 3, ware); d.lamp(x + 2 + q * 4, g - 9, 1, 1, '#ffffff') })
    for (let q = 0; q < 24; q++) { const stripe = Math.floor(q / 3) % 2; d.r(x - 2 + q, g - 18, 1, 5, stripe ? '#fff4e4' : colour); d.r(x - 2 + q, g - 13, 1, q % 3 === 1 ? 2 : 1, stripe ? '#e4d4c4' : colour) } d.r(x - 2, g - 20, 24, 2, SNOW); d.r(x - 1, g - 21, 20, 1, SNOW); icicles(d, x - 2, g - 11, 24, x); d.lamp(x + 9, g - 12, 2, 2, GLOW)
}
/** A calendar as large as a house: windows are open up to the day of the month. */
export function calendar(d: Draw, x: number, g: number, day: number) {
    d.r(x, g - 34, 46, 34, '#2f7a5c'); d.r(x + 42, g - 34, 4, 34, '#1c5044'); d.r(x, g - 34, 46, 1, '#ffd060'); d.r(x, g - 1, 46, 1, '#ffd060'); d.r(x, g - 34, 1, 34, '#ffd060')
    for (let i = 0; i < 24; i++) { const px = x + 3 + (i % 6) * 7, py = g - 31 + Math.floor(i / 6) * 7.5, open = i < day; d.r(px - 1, py - 1, 6, 6, '#ffd060'); if (open) { d.lamp(px, py, 4, 4, '#fff0b4', '#fff0c8'); d.lamp(px + 1 + (i % 2), py + 1, 2, 2, BULBS[i % 5]) } else { d.r(px, py, 4, 4, i % 2 ? '#c8443c' : '#a83440'); d.r(px + 1, py + 1, 2, 1, '#ffe4c0') } }
    roof(d, x, g - 34, 46, 11, '#a83c3c', '#74283a', 44); d.r(x - 2, g - 1, 50, 1, SNOW)
}
/** Racks of ice with lights in them. */
export function pillars(d: Draw, x: number, g: number, seed: number) {
    for (const [dx, w, h] of [[0, 12, 25], [15, 14, 35], [32, 12, 29], [47, 11, 21]]) {
        for (let q = 0; q < w; q++) { const k = clamp(Math.floor((q / w) * 4.4), 0, 4), top = Math.round(Math.abs(q - w * 0.4) * 0.6); d.r(x + dx + q, g - h + top, 1, h - top, ICE[k]); d.r(x + dx + q, g - h + top - 1, 1, 2, SNOW) }
        d.r(x + dx + 2, g - h + 7, w - 5, h - 10, ICE[5]); for (let y = 0; y < h - 12; y += 3) for (let q = 0; q < w - 6; q++) { const v = hash(q + dx, y, seed); if (v > 0.3) d.lamp(x + dx + 2.6 + q, g - h + 8 + y, 1, 2, v > 0.8 ? '#ffd060' : v > 0.55 ? '#7cf0c0' : '#8ad4ff') } icicles(d, x + dx, g - 3, w, dx + 3)
    }
}
/** The workshop where toys are made. */
export function workshop(d: Draw, x: number, g: number): [number, number] {
    chimney(d, x + 38, g - 23, 10); d.r(x, g - 18, 48, 18, '#a86444'); d.r(x + 34, g - 18, 14, 18, '#7c4434'); for (let q = 0; q < 48; q += 4) d.r(x + q, g - 18, 1, 18, q > 33 ? '#683830' : '#8c5038')
    d.r(x + 4, g - 14, 16, 14, '#5c3028'); d.lamp(x + 5, g - 13, 14, 13, '#e88c3c', '#b8784c'); d.lamp(x + 6, g - 12, 12, 5, '#ffc85c', '#d89c5c'); d.lamp(x + 8, g - 7, 8, 2, '#8c4a2c', '#6c4434'); d.lamp(x + 9, g - 10, 2, 3, '#58c070'); d.lamp(x + 13, g - 10, 2, 3, '#ff5a4c')
    for (const q of [23, 37]) { d.r(x + q, g - 13, 8, 7, '#5c3028'); pane(d, x + q + 1, g - 12, 6, 5); d.r(x + q + 3, g - 12, 1, 5, '#5c3028'); d.r(x + q - 1, g - 6, 10, 1, SNOW) }
    roof(d, x, g - 18, 48, 17, '#4c8c6c', '#30605c', 52); string(d, x - 1, g - 16, x + 48, g - 16, 2.4)
    // Presents wait in front of the gate.
    for (const [dx, w, h, colour, ribbon] of [[50, 7, 6, '#d8443c', '#ffd860'], [56, 6, 8, '#3c8cd8', '#ffffff'], [51, 5, 4, '#58b85c', '#ff6a5a']] as const) { const y = dx === 51 ? 6 : 0; d.r(x + dx, g - y - h, w, h, colour); d.r(x + dx + (w >> 1), g - y - h, 1, h, ribbon); d.r(x + dx, g - y - (h >> 1) - 1, w, 1, ribbon); d.r(x + dx + (w >> 1) - 1, g - y - h - 1, 3, 1, ribbon) } d.r(x - 2, g - 1, 68, 1, SNOW)
    return [x + 40, g - 35]
}
/** A sign where ways part, ski tracks go round. */
export function crossing(d: Draw, x: number, g: number) {
    d.r(x + 13, g - 24, 2, 24, '#8c5a3c'); d.r(x + 12, g - 26, 4, 2, SNOW)
    for (let q = 0; q < 5; q++) { const tip = Math.min(q, 4 - q); d.lamp(x - tip, g - 22 + q, 13 + tip, 1, '#ff8a4c', '#e87848'); d.lamp(x + 15, g - 14 + q, 13 + tip, 1, '#58d8a8', '#48b890') } d.r(x - 1, g - 23, 14, 1, SNOW); d.r(x + 15, g - 15, 14, 1, SNOW)
    for (const [dx, h] of [[36, 17], [46, 23], [57, 15]]) fir(d, x + dx, g, h)
}

/** Mountains and woods far behind the town: a strip that repeats, lights of villages in it. */
export function hills(ctx: Ctx, L: number, H: number, page: number, tone: (hex: string, fog: number) => string, night: boolean, near: boolean) {
    const put = (x: number, y: number, w: number, h: number, colour: string, fog: number) => { ctx.fillStyle = tone(colour, fog); ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
    const u = (x: number) => (x / L) * TAU, high = (x: number) => (near ? Math.sin(u(x) * 3 + page) * 0.16 + Math.sin(u(x) * 7 + 2) * 0.09 : Math.abs(Math.sin(u(x) * 2 + page * 1.3)) * 0.42 + Math.abs(Math.sin(u(x) * 5 + page)) * 0.3) + (near ? 0.42 : 0.12) + (noise(x * 0.4, page, near ? 5 : 9) - 0.5) * 0.05
    const image = ctx.createImageData(L, H), out = new Uint32Array(image.data.buffer), [white, cool, dim, dark, half] = [SNOW, COOL, '#8898c8', '#7c8cc0', '#9cacd8'].map(hex => haze(tone, hex))
    for (let x = 0; x < L; x++) {
        const top = Math.round(H * (1 - high(x))), light = high(x + 2) <= high(x - 2)
        for (let y = Math.max(0, top); y < H; y++) { const deep = y - top; out[y * L + x] = (near ? (deep < 2 ? white : cool) : light ? (noise(x * 0.3, y * 0.25, 4) > 0.62 ? dim : cool) : noise(x * 0.3, y * 0.25, 6) > 0.5 ? dark : half)[Math.round(clamp((near ? 0.2 : 0.42) + (deep / H) * 0.6) * 40)] }
        if (!near && top > 0 && BAYER[(top & 3) * 4 + (x & 3)] > 8) out[(top - 1) * L + x] = white[16]
    }
    ctx.putImageData(image, 0, 0)
    // Woods; between them lights of far houses.
    const n = near ? 74 : 60
    for (let i = 0; i < n; i++) { const x = Math.floor(hash(i, 21, page) * L), g = Math.round(H * (1 - high(x))) + 2 + Math.floor(hash(i, 5) * (near ? 5 : 3)), h = (near ? 9 : 4) + Math.floor(hash(i, 22) * (near ? 9 : 4)); for (let y = 0; y < h; y++) { const half = (y / h) * h * 0.3 + (y % 3) * 0.4; put(x - half, g - h + y, half * 2 + 1, 1, y % 3 === 0 ? SNOW : '#2c5c64', near ? 0.16 : 0.45); put(x + 0.5, g - h + y, half, 1, '#1f4454', near ? 0.16 : 0.45) } }
    if (night) for (let i = 0; i < (near ? 7 : 12); i++) { const x = Math.floor(hash(i, 31, page) * L), g = Math.round(H * (1 - high(x))) + 5; put(x - 1, g - 4, 6, 2, SNOW, 0.2); put(x, g - 2, 4, 3, '#4c3848', 0.2); ctx.fillStyle = WARM; ctx.fillRect(x + 1, g - 1, 1, 1); ctx.fillRect(x + 3, g - 1, 1, 1) }
}
