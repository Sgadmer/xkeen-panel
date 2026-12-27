import { clamp, hash, mix, noise, rgb, sheet, TAU, type Ctx, type RGB } from './kit'
import { BAYER, ink, type Pen } from './sprites'

// Small worlds of the space theme: a ball with a strip of land wound round it, so that houses
// and trees stand on every side of it. A world turns as a whole; the light stays where it is.

/** Draws on the strip: `x` goes round the ball, `y` is the height over the ground. `lamp` shines by itself. */
export type Land = { L: number; r: Pen; lamp: Pen }
export type World = {
    R: number
    /** Puts the world at a place; `turn` is counted in radians. */
    draw: (ctx: Ctx, cx: number, cy: number, turn: number) => void
    /** Where a point of the strip is now. */
    spot: (cx: number, cy: number, turn: number, x: number, y: number) => [number, number]
}

const NIGHT: RGB = [10, 11, 34]
type Skin = { top: string; turf: string; soil: [string, string, string]; air?: string }

/** `sun` is the direction the light comes from: right, up, towards the eye. */
export function world(R: number, high: number, skin: Skin, sun: [number, number, number], seed: number, build: (land: Land) => void, face?: (x: number, y: number) => string | undefined): World {
    const L = Math.round(TAU * R), span = R + high, size = span * 2 + 1, glare = Math.hypot(...sun), lit = sun.map(v => v / glare)
    const shines = new Uint8Array(L * high), strip = sheet(L, high, ctx => {
        const put = (lamp: number): Pen => (x0, y0, w0, h0, colour) => {
            const x = Math.round(x0), y = Math.round(y0), w = Math.round(w0), h = Math.round(h0); ctx.fillStyle = colour
            // The strip has no ends: what goes over the edge comes back on the other side.
            for (const shift of [-L, 0, L]) ctx.fillRect(x + shift, high - y - h, w, h)
            for (let a = 0; a < w; a++) for (let b = y; b < Math.min(high, y + h); b++) shines[(high - 1 - b) * L + ((x + a + L) % L)] = lamp
        }
        build({ L, r: put(0), lamp: put(1) })
    })
    const pixels = strip.getContext('2d')?.getImageData(0, 0, L, high).data
    // Colours in five steps of light, ready for use.
    const LIGHT = [0.2, 0.42, 0.68, 0.9, 1], STEPS = LIGHT.length, dim = (c: RGB, k: number) => ink(mix(NIGHT, c, LIGHT[k]))
    const land = new Uint32Array(L * high * STEPS), ball = new Uint32Array((R * 2 + 1) ** 2 * STEPS), soil = skin.soil.map(rgb), turf = rgb(skin.turf), top = rgb(skin.top), air = skin.air ? ink(rgb(skin.air), 150) : 0
    if (pixels) for (let i = 0; i < L * high; i++) if (pixels[i * 4 + 3] > 100) for (let k = 0; k < STEPS; k++) land[i * STEPS + k] = dim([pixels[i * 4], pixels[i * 4 + 1], pixels[i * 4 + 2]], shines[i] ? 4 : k)
    for (let y = -R; y <= R; y++) for (let x = -R; x <= R; x++) {
        const d = Math.hypot(x, y), own = face?.(x, y), rough = noise(x * 0.23 + 30, y * 0.23 + 30, seed), edge = R - d + (noise(x * 0.6 + 9, y * 0.6 + 9, seed + 3) - 0.5) * 2
        const c = edge < 1.3 ? top : edge < 3.2 ? turf : own ? rgb(own) : soil[rough > 0.62 ? 2 : rough > 0.42 ? 1 : 0]
        for (let k = 0; k < STEPS; k++) ball[((y + R) * (R * 2 + 1) + x + R) * STEPS + k] = dim(c, k)
    }
    /** For every point of the picture: how far it is from the middle, where on the strip, how light. */
    const points: { at: number; x: number; y: number; d: number; a: number; k: number }[] = []
    for (let y = -span; y <= span; y++) for (let x = -span; x <= span; x++) {
        const d = Math.hypot(x, y); if (d > span + 0.2) continue
        const inside = d <= R + 0.3, q = Math.min(1, d / R), z = inside ? Math.sqrt(1 - q * q) : 0.25, n = d || 1
        const shade = clamp(((x / n) * q * lit[0] - (y / n) * q * lit[1] + z * lit[2]) * 0.62 + 0.42), k = clamp(Math.floor(shade * STEPS + BAYER[(y & 3) * 4 + (x & 3)] / 16 - 0.5), 0, STEPS - 1)
        points.push({ at: (y + span) * size + x + span, x, y, d, a: Math.atan2(x, -y) / TAU, k })
    }
    const image = new ImageData(size, size), out = new Uint32Array(image.data.buffer), canvas = sheet(size, size, () => {}), own = canvas.getContext('2d')
    let shown = NaN
    return {
        R,
        draw(ctx, cx, cy, turn) {
            // It turns by whole columns of the strip: in between nothing has to be drawn anew.
            const step = Math.round((turn / TAU) * L * 2) / 2
            if (step !== shown && own) {
                shown = step; const angle = (step / L) * TAU, c = Math.cos(angle), s = Math.sin(angle)
                for (const p of points) {
                    let colour = 0
                    if (p.d > R + 0.3) {
                        const row = high - 1 - Math.floor(p.d - R - 0.3), col = ((Math.floor(p.a * L - step + L * 8) % L) + L) % L
                        colour = row >= 0 ? land[(row * L + col) * STEPS + p.k] : 0
                        // A little air: a thin haze on the side of the light.
                        if (!colour && p.k > 1) { const far = p.d - R; if (BAYER[(p.y & 3) * 4 + (p.x & 3)] < (far < 1.6 ? 9 : far < 2.8 ? 5 : far < 4 ? 2 : 0)) colour = air }
                    } else {
                        const x = Math.round(p.x * c + p.y * s), y = Math.round(p.y * c - p.x * s)
                        colour = Math.abs(x) <= R && Math.abs(y) <= R ? ball[((y + R) * (R * 2 + 1) + x + R) * STEPS + p.k] : 0
                    }
                    out[p.at] = colour
                }
                own.putImageData(image, 0, 0)
            }
            ctx.drawImage(canvas, Math.round(cx) - span, Math.round(cy) - span)
        },
        spot(cx, cy, turn, x, y) { const a = turn + ((x + 0.5) / L) * TAU, d = R + 0.8 + y; return [cx + Math.sin(a) * d, cy - Math.cos(a) * d] },
    }
}

// ---- What stands on the worlds: bases of people, and what nature has made there. ----
const WARM = '#ffd878'
/** How many things stand round a ball: `n` on one of 107 points, fewer on a smaller one. */
const many = (L: number, n: number) => Math.max(3, Math.round((n * L) / 107))
const mast = ({ r, lamp }: Land, x: number, h: number, light = '#ff6a5a') => { r(x, 0, 1, h, '#d0d8ec'); r(x + 2, 0, 1, h, '#7c88a8'); for (let y = 1; y < h; y += 3) r(x, y, 3, 1, '#a8b4d0'); lamp(x + 1, h, 1, 2, light) }
/** Panels that catch the light of a star. */
const panels = ({ r }: Land, x: number, n: number) => { for (let i = 0; i < n; i++) { r(x + i * 5 + 1, 0, 1, 3, '#8a98c4'); for (let q = 0; q < 4; q++) { r(x + i * 5 + q, 2 + (q >> 1), 1, 3, q % 2 ? '#2c56a8' : '#4c86e0'); r(x + i * 5 + q, 5 + (q >> 1), 1, 1, '#a8d0ff') } } }

/** Home: a dome of glass with a garden in it, a pad for the rocket, woods and hills beyond. */
export const home = (land: Land) => {
    const { L, r, lamp } = land, x0 = 7, w = 17
    for (let q = 0; q < w; q++) {
        // The garden has a light of its own: trees, a frame of thin ribs, a bright edge.
        const h = Math.round(Math.sqrt(1 - ((q - (w - 1) / 2) / (w / 2)) ** 2) * 10), tree = Math.min(h - 2, [0, 0, 2, 4, 5, 4, 2, 3, 5, 6, 5, 3, 2, 4, 3, 0, 0][q]); lamp(x0 + q, 0, 1, h, q % 5 === 1 ? '#4c94a8' : q > 10 ? '#1f5a6c' : '#2c7484')
        if (tree > 0) { lamp(x0 + q, 1, 1, tree, q % 2 ? '#48b868' : '#70dc84'); lamp(x0 + q, tree, 1, 1, '#b4f4a8') } lamp(x0 + q, 0, 1, 1, '#ffd878'); lamp(x0 + q, h - 1, 1, 1, q < 9 ? '#f4ffff' : '#9adcec')
    }
    r(-5, 0, 10, 1, '#c8d4f0'); lamp(-5, 1, 1, 1, '#ff6a5a'); lamp(4, 1, 1, 1, '#6af0a0'); mast(land, L - 12, 10); panels(land, L - (L > 70 ? 28 : 18), L > 70 ? 3 : 1)
    for (let x = Math.round(L * 0.36); x < L * 0.62; x++) { const h = Math.round(2 + Math.sin(x * 0.7) * 1.4 + hash(x, 5) * 3); r(x, 0, 1, h, x % 2 ? '#2f8a54' : '#4cae68'); r(x, h - 1, 1, 1, '#8ae08a') }
}
/** What the face of the home world shows: seas, land, clouds. */
export const earth = (x: number, y: number) => { const cloud = noise(x * 0.15 + 3, y * 0.42 + 8, 31), sea = noise(x * 0.16 + 14, y * 0.16 + 5, 9); return cloud > 0.68 ? '#ffffff' : cloud > 0.62 ? '#c4dcf4' : sea > 0.55 ? (sea > 0.68 ? '#8ac070' : '#4ca864') : sea > 0.5 ? '#58b8d8' : '#2f78c8' }
/** Servers: towers of lights. */
export const racks = (land: Land) => {
    const { L, r, lamp } = land, n = many(L, 9)
    for (let i = 0; i < n; i++) { const x = Math.round((i / n) * L + 1), h = 8 + Math.floor(hash(i, 5) * 8), w = 8; r(x, 0, w, h, '#5a6c94'); r(x + w - 2, 0, 2, h, '#3c4a70'); r(x, h, w, 1, '#a8bce0'); r(x + 1, 1, w - 4, h - 2, '#151a34'); for (let y = 2; y < h - 1; y += 2) for (let q = 0; q < w - 4; q++) if (hash(i * 7 + q, y) > 0.35) lamp(x + 1 + q, y, 1, 1, hash(i + q, y, 3) > 0.75 ? '#ffb84a' : hash(i + q, y, 4) > 0.4 ? '#6af0c0' : '#5aa8ff'); if (i % 3 === 0) { r(x + 3, h + 1, 1, 5, '#8a9cc4'); lamp(x + 3, h + 6, 1, 1, '#ff6a5a') } }
}
/** The journal: a world of ice; everything that was is kept in its crystals. */
export const crystals = (land: Land) => {
    const { L, r, lamp } = land, tones = [['#e8fbff', '#8ad4f4', '#3c86c4'], ['#f4ecff', '#b8a4f4', '#6c58c0'], ['#e4fff4', '#8ae8d0', '#3c9c98']]
    for (let i = 0; i < many(L, 17); i++) {
        const x = Math.round(((i + hash(i, 3) * 0.6) / many(L, 17)) * L), h = i % 3 ? 5 + Math.floor(hash(i, 4) * 5) : 11 + Math.floor(hash(i, 5) * 6), w = h > 10 ? 6 : 4, lean = (hash(i, 6) - 0.5) * 0.7, [pale, mid, dark] = tones[i % 3]
        for (let y = 0; y < h; y++) { const wide = Math.max(1, Math.round(w * (y < h * 0.55 ? 1 : (1 - (y - h * 0.55) / (h * 0.45))))), px = x + Math.round(lean * y) + ((w - wide) >> 1); r(px, y, wide, 1, mid); r(px + Math.ceil(wide * 0.6), y, Math.floor(wide * 0.4), 1, dark); if (y > 1) lamp(px, y, 1, 1, pale) }
    }
}
/** Cracks that shine through the ice. */
export const ice = (x: number, y: number) => { const a = Math.abs(noise(x * 0.17 + 9, y * 0.17 + 4, 7) - 0.5), b = Math.abs(noise(x * 0.24 + 30, y * 0.2 + 11, 13) - 0.5); return a < 0.022 || b < 0.018 ? '#d8f8ff' : a < 0.05 ? '#8ac4ec' : undefined }
/** Devices: a moon with a base; their satellites are drawn by the scene. */
export const moonbase = (land: Land) => {
    const { L, r, lamp } = land, at = (k: number) => Math.round(L * k)
    /** A module on legs in golden foil. */
    const lander = (x: number) => { r(x + 1, 0, 1, 3, '#c8d0e4'); r(x + 9, 0, 1, 3, '#c8d0e4'); r(x, 0, 3, 1, '#8a94b4'); r(x + 8, 0, 3, 1, '#8a94b4'); r(x + 2, 3, 7, 4, '#e8b448'); r(x + 6, 3, 3, 4, '#a8742c'); r(x + 2, 5, 7, 1, '#ffe08a'); r(x + 3, 7, 5, 4, '#d8dff0'); r(x + 6, 7, 2, 4, '#8a94b4'); lamp(x + 4, 8, 2, 2, '#8ae4ff'); r(x + 5, 11, 1, 3, '#c8d0e4'); lamp(x + 5, 14, 1, 1, '#ff6a5a') }
    /** Living quarters under rounded shells, joined by a passage. */
    const quarters = (x: number, n: number) => { for (let i = 0; i < n; i++) { for (let q = 0; q < 9; q++) { const h = Math.round(Math.sqrt(1 - ((q - 4) / 4.6) ** 2) * 6); r(x + i * 11 + q, 0, 1, h, q < 6 ? '#e4eaf8' : '#8a94b4'); r(x + i * 11 + q, h - 1, 1, 1, q < 6 ? '#ffffff' : '#b0b8d4') } lamp(x + i * 11 + 2, 2, 2, 1, WARM); lamp(x + i * 11 + 5, 2, 2, 1, WARM); if (i) r(x + i * 11 - 3, 0, 4, 2, '#a8b0cc') } }
    lander(at(0.03)); quarters(at(0.2), L > 90 ? 2 : 1); panels(land, at(0.44), L > 90 ? 3 : 2); mast(land, at(0.63), 12); lander(at(0.72)); quarters(at(0.86), 1)
}
/** Craters: lit on the side that looks to the light. */
export const craters = (x: number, y: number) => { for (const [cx, cy, R] of [[-6, -4, 5], [6, 3, 6], [-2, 9, 3.4], [7, -9, 3], [-11, 5, 3]]) { const d = Math.hypot(x - cx, y - cy); if (d < R) return d > R - 1.2 ? (x - cx - (y - cy) < 0 ? '#eef2ff' : '#5c6484') : '#6c7494' } return undefined }
/** Exclusions: a dry world, wind has cut arches and needles in it. */
export const desert = (land: Land) => {
    const { L, r } = land, at = (k: number) => Math.round(L * k)
    const arch = (x: number, w: number, h: number) => { for (let q = 0; q < w; q++) { const u = Math.abs(q - (w - 1) / 2) / (w / 2), hole = Math.round(Math.sqrt(Math.max(0, 1 - (u / 0.62) ** 2)) * h * 0.62), topped = h - Math.round(u * u * 3); r(x + q, hole, 1, topped - hole, q < w * 0.6 ? '#e8945c' : '#a85c44'); r(x + q, topped, 1, 1, '#ffc890'); if (q % 3 === 0) r(x + q, hole + 1, 1, 1, '#c8744c') } }
    const needle = (x: number, h: number) => { for (let y = 0; y < h; y++) { const wide = Math.max(1, Math.round((1 - y / h) * 5 + (y % 4 === 0 ? 1 : 0))); r(x - (wide >> 1), y, wide, 1, y % 4 === 0 ? '#ffb884' : '#d47c50'); r(x + (wide >> 2), y, wide >> 1, 1, '#94503c') } }
    arch(at(0.03), 15, 12); arch(at(0.36), 11, 8); arch(at(0.62), 17, 13); for (const [k, h] of [[0.23, 13], [0.28, 7], [0.52, 10], [0.86, 14], [0.91, 8]]) needle(at(k), h)
}
/** Diagnostics: an observatory and masts; the dish is drawn by the scene. */
export const observatory = (land: Land) => {
    const { L, r, lamp } = land, at = (k: number) => Math.round(L * k)
    const dome = (x: number, w: number) => { r(x, 0, w, 5, '#b8c4dc'); r(x + w - 4, 0, 4, 5, '#7c88a8'); for (let q = 0; q < w; q++) { const h = Math.round(Math.sqrt(1 - ((q - (w - 1) / 2) / (w / 2)) ** 2) * w * 0.46); r(x + q, 5, 1, h, q < w * 0.62 ? '#e8eefa' : '#98a4c4') } r(x + Math.floor(w * 0.4), 6, 2, Math.round(w * 0.42), '#1c2444'); lamp(x + 2, 1, 2, 2, '#8af0d0'); lamp(x + 6, 1, 2, 2, '#8af0d0') }
    dome(at(0.01), 15); dome(at(0.55), 11); for (const [k, h] of [[0.2, 15], [0.37, 11], [0.72, 14], [0.9, 10]]) mast(land, at(k), h); panels(land, at(0.79), L > 90 ? 2 : 1)
}
/** Settings: a world that is one machine: tanks, pipes, vents; the cogs are drawn by the scene. */
export const machine = (land: Land) => {
    const { L, r, lamp } = land, at = (k: number) => Math.round(L * k)
    for (const [k, w, h] of [[0.02, 9, 9], [0.12, 7, 6], [0.3, 11, 7], [0.62, 9, 10], [0.72, 7, 7]]) { const x = at(k); r(x, 0, w, h, '#8a94b4'); r(x + w - 3, 0, 3, h, '#4c5478'); r(x + 1, h, w - 2, 1, '#d0d8ec'); for (let y = 2; y < h; y += 3) r(x, y, w, 1, '#5c6488'); lamp(x + 2, 1, 2, 1, '#ff9a3c'); lamp(x + 2, h - 2, 1, 1, '#8ae4ff') }
    r(at(0.02), 4, at(0.36), 1, '#c08a5c'); r(at(0.62), 5, at(0.15), 1, '#c08a5c'); for (const k of [0.2, 0.25, 0.8]) { r(at(k), 0, 3, 12, '#6c7498'); r(at(k) + 2, 0, 1, 12, '#3c4468'); r(at(k) - 1, 12, 5, 1, '#d0d8ec'); lamp(at(k), 11, 2, 1, '#ff9a3c') } mast(land, at(0.5), 11)
}
/** Its shell: plates with light in the seams, some of them are not in their place yet. */
export const plates = (x: number, y: number) => { const far = Math.hypot(x, y), ring = Math.floor(far / 5), a = ((Math.atan2(y, x) / TAU + 1) * (ring * 5 + 4)) % 1, seam = far % 5 < 0.8 || a * (far + 2) < 1.3, gone = hash(Math.floor((Math.atan2(y, x) / TAU + 1) * (ring * 5 + 4)), ring, 5) > 0.76; return gone ? (noise(x * 0.5, y * 0.5, 3) > 0.5 ? '#ffc458' : '#f07c30') : seam ? '#3a2c40' : hash(ring, Math.floor(a * 3), 7) > 0.5 ? '#7c6878' : '#6c5a6c' }
