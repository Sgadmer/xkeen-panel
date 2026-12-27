import { clamp, noise, rgb, TAU, type RGB } from './kit'
import { BAYER } from './sprites'

// A black hole as it would be seen: the way of light round a heavy body is counted, not drawn.
// Lengths are measured in masses: the horizon is at 2, light turns back at 3, the disc glows from IN to OUT.

const IN = 5, OUT = 18
/** Seen from far away, light that passes nearer than this never comes back. */
export const EDGE = 3 * Math.sqrt(3)

const FAR = 24, STEPS = 480, ANGLES = 260, SPAN = Math.PI * 3
/** 1 / distance of a ray after it has gone round by an angle: a row for every distance at which it aims past the hole. */
const paths = (() => {
    const table = new Float32Array(STEPS * ANGLES), fine = 4, h = SPAN / (ANGLES - 1) / fine
    for (let i = 0; i < STEPS; i++) {
        let u = 0, v = 1 / (((i + 0.5) / STEPS) * FAR), over = 0
        for (let j = 1; j < ANGLES; j++) {
            for (let q = 0; q < fine && !over; q++) {
                // The orbit of light in the field of a mass: u'' = 3u² - u.
                const m = u + (v * h) / 2, a = v + ((3 * u * u - u) * h) / 2
                v += (3 * m * m - m) * h; u += a * h
                if (u >= 0.5) over = 1
                else if (u <= 0) over = -1
            }
            table[i * ANGLES + j] = over > 0 ? 1 : over < 0 ? 0 : u
        }
    }
    return table
})()
function reach(b: number, angle: number) {
    const i = Math.min(STEPS - 1, Math.floor((b / FAR) * STEPS)), at = (angle / SPAN) * (ANGLES - 1), j = Math.min(ANGLES - 2, Math.floor(at)), k = at - j, row = i * ANGLES
    const a = paths[row + j], c = paths[row + j + 1]
    return a >= 0.5 || c >= 0.5 ? 1 : a + (c - a) * k
}

/** What is seen in every point of a picture: up to three times a ray meets the disc before it is lost or free. */
export type View = { w: number; h: number; size: number; cx: number; cy: number; rays: { at: number; r: number; turn: number; gain: number }[]; dark: Uint8Array }

/** `size` points are in a mass. The disc leans by `tilt` towards the eye (0 is its edge) and by `roll` in the picture. */
export function look(w: number, h: number, cx: number, cy: number, size: number, tilt: number, roll: number): View {
    const nz = Math.sin(tilt), up = Math.cos(tilt), nx = -Math.sin(roll) * up, ny = Math.cos(roll) * up
    // Two directions in the disc: along the picture and away from the eye.
    const ax = Math.cos(roll), ay = Math.sin(roll), bx = Math.sin(roll) * nz, by = -Math.cos(roll) * nz, bz = up
    const view: View = { w, h, size, cx, cy, rays: [], dark: new Uint8Array(w * h) }
    for (let py = 0; py < h; py++) for (let px = 0; px < w; px++) {
        const x = (px + 0.5 - cx) / size, y = (cy - py - 0.5) / size, b = Math.hypot(x, y)
        if (b < EDGE) view.dark[py * w + px] = 1
        if (b > OUT * 1.1 || b < 1e-3) continue
        const ex = x / b, ey = y / b, first = Math.atan2(nz, -(ex * nx + ey * ny))
        for (let k = 0; k < 3; k++) {
            const angle = first + k * Math.PI, u = angle < SPAN ? reach(b, angle) : 0
            if (u >= 0.5) break
            if (u <= 0 || u < 1 / OUT || u > 1 / IN) continue
            const r = 1 / u, c = Math.cos(angle), s = Math.sin(angle), qx = s * ex, qy = s * ey
            // Matter that flies towards the eye is brighter; light that climbs out of the depth is dimmer.
            const gain = Math.sqrt(1 - 3 / r) / (1 - Math.pow(r, -1.5) * (y * nx - x * ny))
            view.rays.push({ at: py * w + px, r, turn: Math.atan2(qx * bx + qy * by + c * bz, qx * ax + qy * ay), gain })
        }
    }
    return view
}

const RINGS = 40, ROUND = 256
/** Streaks of the disc: long along it, thin across; the ends of the strip meet. */
const streaks = (() => {
    const strip = new Float32Array(RINGS * ROUND)
    for (let i = 0; i < RINGS; i++) for (let j = 0; j < ROUND; j++) {
        const a = (j / ROUND) * TAU, x = Math.cos(a) * 2.2 + 9, y = Math.sin(a) * 2.2 + 9
        strip[i * ROUND + j] = clamp(noise(x + i * 0.9, y, 3) * 0.62 + noise(x * 3 + i * 1.7, y * 3, 7) * 0.38 + (noise(i * 0.8, 5, 11) - 0.5) * 0.7)
    }
    return strip
})()

/** Fills `light` with the glow of the disc; 1 is nearly white. The inner rings run faster than the outer ones. */
export function glow(view: View, light: Float32Array, t: number, speed = 1, heat = 1, doppler = 2) {
    light.fill(0)
    // Rings that turn at different speeds would wind the picture up for ever: two of them replace each other.
    const LONG = 9, a = (((t * speed) / LONG) % 1 + 1) % 1, b = (a + 0.5) % 1, wa = 1 - Math.abs(a * 2 - 1), wb = 1 - wa
    for (const ray of view.rays) {
        const ring = Math.min(RINGS - 1, Math.floor(((ray.r - IN) / (OUT - IN)) * RINGS)), spin = 7.5 * Math.pow(ray.r / IN, -1.5), row = ring * ROUND, turn = (ray.turn / TAU) * ROUND
        const one = streaks[row + (Math.floor(turn - spin * a * 41 + 4096 * 4) & 255)], two = streaks[row + (Math.floor(turn - spin * b * 41 + 4096 * 4 + 97) & 255)]
        const hot = Math.pow(IN / ray.r, 1.35) * Math.min(1, (ray.r - IN) * 1.6 + 0.25) * Math.min(1, (OUT - ray.r) * 0.28)
        const value = hot * (0.35 + (one * wa + two * wb) * 1.25) * Math.pow(ray.gain, doppler) * heat, was = light[ray.at]
        // What is in front hides a part of what is behind it.
        light[ray.at] = was ? was + value * Math.max(0, 1 - was * 1.4) * 0.8 : value
    }
}

export const FIRE = ['#2a0e12', '#5c1e16', '#a2461c', '#e08030', '#ffb858', '#ffe09a', '#fff8e4'].map(rgb)

/** Puts light into a picture as points of a few colours; what falls into the hole is black. */
export function set(view: View, light: Float32Array, data: Uint8ClampedArray, ramp: RGB[] = FIRE, black: RGB = [2, 2, 6]) {
    const { w, h, dark } = view, n = ramp.length
    for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
        const i = y * w + x, v = light[i] * n + BAYER[(y & 3) * 4 + (x & 3)] / 16 - 0.55
        const c = v >= 0 && light[i] > 0.03 ? ramp[Math.min(n - 1, Math.floor(v))] : dark[i] ? black : undefined
        if (!c) continue
        const q = i * 4; data[q] = c[0]; data[q + 1] = c[1]; data[q + 2] = c[2]; data[q + 3] = 255
    }
}

/** Where a far star is seen past the hole: light bends round it, so near stars move aside and show twice. `ring` is the radius at which a star right behind becomes a circle. */
export function bend(x: number, y: number, cx: number, cy: number, ring: number): [number, number, number, number, number] {
    const dx = x - cx, dy = y - cy, d = Math.hypot(dx, dy) || 1e-3, s = Math.sqrt(d * d + 4 * ring * ring), one = (d + s) / 2, two = (d - s) / 2
    return [cx + (dx / d) * one, cy + (dy / d) * one, cx + (dx / d) * two, cy + (dy / d) * two, clamp(Math.abs(two) / ring)]
}
/** The other way round: the part of the sky that is seen in a point of the picture. */
export function behind(x: number, y: number, cx: number, cy: number, ring: number): [number, number] {
    const dx = x - cx, dy = y - cy, d2 = Math.max(1, dx * dx + dy * dy), k = 1 - (ring * ring) / d2
    return [cx + dx * k, cy + dy * k]
}
