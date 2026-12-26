// Shapes as distance functions: (x, y, z) => how far the surface is, below zero inside.
// The figures of the themes are put together from these and turned into meshes by mesh.mjs.

const { abs, max, min, sqrt, sin, cos, atan2, PI, floor, round, hypot } = Math
export const TAU = PI * 2
export const clamp = (v, a = 0, b = 1) => (v < a ? a : v > b ? b : v)
export const lerp = (a, b, t) => a + (b - a) * t
export const smooth = (a, b, v) => { const t = clamp((v - a) / (b - a)); return t * t * (3 - 2 * t) }

// ---- Solids. Everything stands around the origin, the long axis is y. ----
export const ball = r => (x, y, z) => sqrt(x * x + y * y + z * z) - r
export const egg = (a, b, c) => (x, y, z) => {
    const px = x / a, py = y / b, pz = z / c, k0 = sqrt(px * px + py * py + pz * pz)
    if (k0 < 1e-6) return -min(a, b, c)
    const qx = px / a, qy = py / b, qz = pz / c
    return (k0 * (k0 - 1)) / sqrt(qx * qx + qy * qy + qz * qz)
}
export const box = (a, b, c, r = 0) => (x, y, z) => {
    const qx = abs(x) - a + r, qy = abs(y) - b + r, qz = abs(z) - c + r, ox = max(qx, 0), oy = max(qy, 0), oz = max(qz, 0)
    return sqrt(ox * ox + oy * oy + oz * oz) + min(max(qx, qy, qz), 0) - r
}
/** A cylinder of a radius and a half of its height, with rounded rims. */
export const rod = (r, h, e = 0) => (x, y, z) => { const a = sqrt(x * x + z * z) - r + e, b = abs(y) - h + e; return min(max(a, b), 0) + hypot(max(a, 0), max(b, 0)) - e }
/** A cone cut short: radius below and above, a half of the height. */
export const cone = (r0, r1, h, e = 0) => { const f = poly([[-r0, -h], [r0, -h], [r1, h], [-r1, h]]); return (x, y, z) => f(sqrt(x * x + z * z), y) - e }
export const ring = (R, r, squash = 1) => (x, y, z) => { const q = sqrt(x * x + z * z) - R; return squash === 1 ? sqrt(q * q + y * y) - r : (sqrt(q * q + (y / squash) * (y / squash)) - r) * min(1, squash) }
/** A bone between two points, thicker at one end if need be. */
export const bone = (a, b, r1, r2 = r1) => {
    const [ax, ay, az] = a, bx = b[0] - ax, by = b[1] - ay, bz = b[2] - az, l2 = bx * bx + by * by + bz * bz, rr = r1 - r2, a2 = l2 - rr * rr, il2 = 1 / l2
    return (x, y, z) => {
        const px = x - ax, py = y - ay, pz = z - az, yy = px * bx + py * by + pz * bz, zz = yy - l2
        const vx = px * l2 - bx * yy, vy = py * l2 - by * yy, vz = pz * l2 - bz * yy, x2 = vx * vx + vy * vy + vz * vz, y2 = yy * yy * l2, z2 = zz * zz * l2
        const k = Math.sign(rr) * rr * rr * x2
        if (Math.sign(zz) * a2 * z2 > k) return sqrt(x2 + z2) * il2 - r2
        if (Math.sign(yy) * a2 * y2 < k) return sqrt(x2 + y2) * il2 - r1
        return (sqrt(x2 * a2 * il2) + yy * rr) * il2 - r1
    }
}
/** A tube through points; `radii` belong to the points. */
export const tube = (points, radii, k = 0.02) => blend(k, ...points.slice(1).map((p, i) => bone(points[i], p, Array.isArray(radii) ? radii[i] : radii, Array.isArray(radii) ? radii[i + 1] : radii)))
/** Points of a smooth curve through the given ones. */
export function curve(points, n = 12) {
    const out = [], P = i => points[clamp(i, 0, points.length - 1)]
    for (let s = 0; s < points.length - 1; s++) for (let j = 0; j < n; j++) {
        const t = j / n, a = P(s - 1), b = P(s), c = P(s + 1), d = P(s + 2)
        out.push(b.map((_, k) => 0.5 * (2 * b[k] + (c[k] - a[k]) * t + (2 * a[k] - 5 * b[k] + 4 * c[k] - d[k]) * t * t + (3 * b[k] - a[k] - 3 * c[k] + d[k]) * t * t * t)))
    }
    out.push(points[points.length - 1])
    return out
}

// ---- Flat outlines, and solids made of them. ----
export const poly = points => (x, y) => {
    let d = (x - points[0][0]) ** 2 + (y - points[0][1]) ** 2, s = 1
    for (let i = 0, j = points.length - 1; i < points.length; j = i++) {
        const [xi, yi] = points[i], [xj, yj] = points[j], ex = xj - xi, ey = yj - yi, wx = x - xi, wy = y - yi, t = clamp((wx * ex + wy * ey) / (ex * ex + ey * ey || 1e-9)), bx = wx - ex * t, by = wy - ey * t
        d = min(d, bx * bx + by * by)
        const c1 = y >= yi, c2 = y < yj, c3 = ex * wy > ey * wx
        if ((c1 && c2 && c3) || (!c1 && !c2 && !c3)) s = -s
    }
    return s * sqrt(d)
}
export const disc = r => (x, y) => hypot(x, y) - r
export const plate = (a, b, r = 0) => (x, y) => { const qx = abs(x) - a + r, qy = abs(y) - b + r; return hypot(max(qx, 0), max(qy, 0)) + min(max(qx, qy), 0) - r }
/** A smooth outline through points. */
export const blob = (points, n = 6) => { const loop = [...points, points[0], points[1], points[2]], c = curve(loop, n).slice(n, n * (points.length + 1)); return poly(c) }
/** An outline given thickness along z, with rounded edges. */
export const slab = (f, h, e = 0) => (x, y, z) => { const a = f(x, y) + e, b = abs(z) - h + e; return min(max(a, b), 0) + hypot(max(a, 0), max(b, 0)) - e }
/** An outline (radius, height) turned on a lathe. */
export const lathe = f => (x, y, z) => f(sqrt(x * x + z * z), y)
/** A gear of n teeth lying in the plane of x and y. */
export const cog = (n, r, tooth, h, e = 0.004) => slab((x, y) => { const a = atan2(y, x), q = hypot(x, y), w = abs(((a * n) / TAU - floor((a * n) / TAU)) - 0.5) * 2; return (q - r - tooth * smooth(0.36, 0.62, w)) * 0.75 }, h, e)

// ---- Putting together. ----
export const any = (...s) => (x, y, z) => { let d = 1e9; for (const f of s) d = min(d, f(x, y, z)); return d }
export const all = (...s) => (x, y, z) => { let d = -1e9; for (const f of s) d = max(d, f(x, y, z)); return d }
export const cut = (a, ...b) => (x, y, z) => { let d = a(x, y, z); for (const f of b) d = max(d, -f(x, y, z)); return d }
const soft = (a, b, k) => { const h = max(k - abs(a - b), 0) / k; return min(a, b) - h * h * k * 0.25 }
export const blend = (k, ...s) => (x, y, z) => { let d = s[0](x, y, z); for (let i = 1; i < s.length; i++) d = soft(d, s[i](x, y, z), k); return d }
export const carve = (k, a, ...b) => (x, y, z) => { let d = a(x, y, z); for (const f of b) d = -soft(-d, f(x, y, z), k); return d }
export const meet = (k, a, b) => (x, y, z) => -soft(-a(x, y, z), -b(x, y, z), k)
export const puff = (r, s) => (x, y, z) => s(x, y, z) - r
export const shell = (t, s) => (x, y, z) => abs(s(x, y, z)) - t

/** A round bead along the line where two surfaces cross: rims and piping. */
export const bead = (a, b, r) => (x, y, z) => hypot(a(x, y, z), b(x, y, z)) - r
/** A flat band that lies on surface `a` along the line where it crosses `b`: half of the width, height over the surface. */
export const band = (a, b, w, t, e = 0.003) => (x, y, z) => { const p = abs(a(x, y, z)) - t + e, q = abs(b(x, y, z)) - w + e; return min(max(p, q), 0) + hypot(max(p, 0), max(q, 0)) - e }

// ---- Moving about. ----
export const at = (ax, ay, az, s) => (x, y, z) => s(x - ax, y - ay, z - az)
export const size = (k, s) => (x, y, z) => s(x / k, y / k, z / k) * k
export function matrix(rx, ry, rz) {
    const [a, b, c] = [cos(rx), cos(ry), cos(rz)], [d, e, f] = [sin(rx), sin(ry), sin(rz)]
    return [b * c, d * e * c - a * f, a * e * c + d * f, b * f, d * e * f + a * c, a * e * f - d * c, -e, d * b, a * b]
}
/** Turns a solid round x, then y, then z, in radians. */
export const turn = (rx, ry, rz, s) => { const m = matrix(rx, ry, rz); return (x, y, z) => s(m[0] * x + m[3] * y + m[6] * z, m[1] * x + m[4] * y + m[7] * z, m[2] * x + m[5] * y + m[8] * z) }
/** Puts a solid at a point with its axis y looking at another one. */
export function aim(from, to, s) {
    let u = to.map((v, i) => v - from[i]); const l = hypot(...u); u = u.map(v => v / l)
    let w = abs(u[1]) < 0.95 ? [0, 1, 0] : [1, 0, 0]
    let r = [u[1] * w[2] - u[2] * w[1], u[2] * w[0] - u[0] * w[2], u[0] * w[1] - u[1] * w[0]]; const n = hypot(...r); r = r.map(v => v / n)
    const f = [r[1] * u[2] - r[2] * u[1], r[2] * u[0] - r[0] * u[2], r[0] * u[1] - r[1] * u[0]]
    return (x, y, z) => { const px = x - from[0], py = y - from[1], pz = z - from[2]; return s(px * r[0] + py * r[1] + pz * r[2], px * u[0] + py * u[1] + pz * u[2], px * f[0] + py * f[1] + pz * f[2]) }
}
/** The same thing on the left and on the right. */
export const twin = s => (x, y, z) => s(abs(x), y, z)
/** n copies round the axis y; the first one is on the side of +z. */
export const around = (n, s, phase = 0) => (x, y, z) => { const a = atan2(x, z) - phase, w = TAU / n, b = a - round(a / w) * w, q = hypot(x, z); return s(q * sin(b), y, q * cos(b)) }
/** Copies along x. */
export const row = (n, step, s) => (x, y, z) => { const i = clamp(round(x / step + (n - 1) / 2), 0, n - 1) - (n - 1) / 2; return s(x - i * step, y, z) }
export const twist = (k, s) => (x, y, z) => { const c = cos(k * y), d = sin(k * y); return s(c * x + d * z, y, -d * x + c * z) * 0.8 }
/** Moves a solid sideways along its height: for tails, hats, cloaks. */
export const lean = (dx, dz, s) => (x, y, z) => s(x - dx(y), y, z - dz(y)) * 0.86
export const bump = (f, s) => (x, y, z) => s(x, y, z) + f(x, y, z)

// ---- Noise for folds and dents. ----
const hash = (x, y, z) => { let h = Math.imul(x, 374761393) ^ Math.imul(y, 668265263) ^ Math.imul(z, 1274126177); h = Math.imul(h ^ (h >>> 13), 1103515245); return ((h ^ (h >>> 16)) >>> 0) / 4294967296 }
export function noise(x, y, z) {
    const i = floor(x), j = floor(y), k = floor(z), u = smooth(0, 1, x - i), v = smooth(0, 1, y - j), w = smooth(0, 1, z - k)
    const l = (a, b, t) => a + (b - a) * t, n = (a, b, c) => hash(i + a, j + b, k + c)
    return l(l(l(n(0, 0, 0), n(1, 0, 0), u), l(n(0, 1, 0), n(1, 1, 0), u), v), l(l(n(0, 0, 1), n(1, 0, 1), u), l(n(0, 1, 1), n(1, 1, 1), u), v), w)
}

// ---- Frames and common parts. ----
const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]
export const unit = a => { const l = hypot(...a) || 1; return a.map(v => v / l) }
export const plus = (a, b, k = 1) => a.map((v, i) => v + b[i] * k)
export const between = (a, b, t) => a.map((v, i) => v + (b[i] - v) * t)
/** Puts a solid at `o`, its axis y along `up`, its face z towards `front`. */
export function frame(o, up, front, s) {
    const u = unit(up), r = unit(cross(u, front)), f = cross(r, u)
    return (x, y, z) => { const px = x - o[0], py = y - o[1], pz = z - o[2]; return s(px * r[0] + py * r[1] + pz * r[2], px * u[0] + py * u[1] + pz * u[2], px * f[0] + py * f[1] + pz * f[2]) }
}
/** A flat round thing looking along +z: a rod laid down. */
export const face = (r, h, e = 0) => { const s = rod(r, h, e); return (x, y, z) => s(x, z, y) }
/** A ring looking along +z. */
export const hoop = (R, r) => { const s = ring(R, r); return (x, y, z) => s(x, z, y) }
/** An oval ring in the plane of x and z. */
export const oval = (a, c, r) => (x, y, z) => { const q = hypot(x / a, z / c), d = (q - 1) * (q > 1e-4 ? hypot(x, z) / q : min(a, c)); return hypot(d, y) - r }
/** Copies of a solid at places. */
export const each = (points, s) => (x, y, z) => { let d = 1e9; for (const p of points) d = min(d, s(x - p[0], y - p[1], z - p[2])); return d }
/** Points of an oval, seen from above; angle 0 is in front. */
export const oblong = (n, a, c, y, phase = 0) => Array.from({ length: n }, (_, i) => { const w = ((i + phase) / n) * TAU; return [sin(w) * a, y, cos(w) * c] })
/** Squeezes a solid along an axis (the distance stays safe). */
export const flat = (kx, ky, kz, s) => { const m = min(kx, ky, kz); return (x, y, z) => s(x / kx, y / ky, z / kz) * m }

/**
 * A hand at the origin: fingers go along +y, the palm looks along +z, the thumb is on the side of `side`.
 * Gives its parts apart, so that the fingers can close.
 */
export function hand(side = 1, fat = 1, curl = 0.25) {
    const f = 0.0125 * fat, palm = blend(0.012, at(0, 0.036, 0, box(0.036, 0.036, 0.016 * fat, 0.015)), at(0, 0.0, 0, egg(0.027, 0.03, 0.019 * fat)), at(side * 0.026, 0.026, 0.004, egg(0.017, 0.028, 0.015)))
    const finger = (x, long, k) => { const a = [x, 0.066, 0], b = [x * 1.08, 0.066 + long * 0.55 * cos(curl * k), long * 0.55 * sin(curl * k)], c = [x * 1.1, b[1] + long * 0.45 * cos(curl * k * 2.4), b[2] + long * 0.45 * sin(curl * k * 2.4)]; return tube([a, b, c], [f, f * 0.96, f * 0.8], 0.004) }
    const fingers = any(finger(side * 0.026, 0.056, 1), finger(side * 0.0085, 0.064, 1.05), finger(side * -0.0095, 0.06, 1.12), finger(side * -0.027, 0.048, 1.2))
    const thumb = tube([[side * 0.032, 0.014, 0.006], [side * 0.052, 0.036, 0.016], [side * 0.056, 0.062, 0.024]], [f * 1.15, f * 1.08, f * 0.86], 0.006)
    return { palm, fingers, thumb }
}
/** Weights of a sleeve: from one bone to the next round the joint. */
export const joint = (from, at0, to, soft0, a, b) => { const u = unit(plus(to, from, -1)), m = u[0] * at0[0] + u[1] * at0[1] + u[2] * at0[2]; return (x, y, z) => [a, b, smooth(-soft0, soft0, u[0] * x + u[1] * y + u[2] * z - m)] }

/** Folded paper: the smallest solid with flat sides round the points. Gives the distance and the triangles. */
export function hull(points) {
    const n = points.length, P = points.flat(), F = [], planes = []
    for (let i = 0; i < n; i++) for (let j = 0; j < n; j++) for (let k = 0; k < n; k++) {
        if (i === j || j === k || i === k || i > j || i > k) continue
        const u = points[j].map((v, a) => v - points[i][a]), w = points[k].map((v, a) => v - points[i][a]), m = [u[1] * w[2] - u[2] * w[1], u[2] * w[0] - u[0] * w[2], u[0] * w[1] - u[1] * w[0]], l = hypot(...m)
        if (l < 1e-9) continue
        const q = m.map(v => v / l), d = q[0] * points[i][0] + q[1] * points[i][1] + q[2] * points[i][2]
        if (points.some((p, a) => a !== i && a !== j && a !== k && q[0] * p[0] + q[1] * p[1] + q[2] * p[2] > d + 1e-6)) continue
        F.push(i, j, k); planes.push([...q, d])
    }
    return { f: (x, y, z) => { let e = -1e9; for (const p of planes) e = max(e, p[0] * x + p[1] * y + p[2] * z - p[3]); return e }, mesh: { P, F } }
}
/** Mirrored points. */
export const both = points => points.flatMap(([x, y, z]) => (x ? [[x, y, z], [-x, y, z]] : [[x, y, z]]))
/** Weights along a chain of bones laid through points. */
export const chain = (points, names, soft = 0.4) => (x, y, z) => {
    let best = 1e9, at0 = 0
    for (let i = 0; i < points.length - 1; i++) { const a = points[i], b = points[i + 1], d = b.map((v, k) => v - a[k]), l = d[0] * d[0] + d[1] * d[1] + d[2] * d[2], t = clamp(((x - a[0]) * d[0] + (y - a[1]) * d[1] + (z - a[2]) * d[2]) / l), q = hypot(x - a[0] - d[0] * t, y - a[1] - d[1] * t, z - a[2] - d[2] * t); if (q < best) { best = q; at0 = i + t } }
    const i = clamp(floor(at0), 0, names.length - 1), t = at0 - i
    if (t > 1 - soft && i < names.length - 1) return [names[i], names[i + 1], 0.5 * smooth(1 - soft, 1, t)]
    if (t < soft && i > 0) return [names[i], names[i - 1], 0.5 * smooth(soft, 0, t)]
    return [names[i], names[i], 0]
}

/** A lock of hair or a rope: a tube along points whose strands run along it and wind slowly. */
export function strands(points, radii, { n = 7, deep = 0.12, wind = 0.5, k = 0.012, seed = 0 } = {}) {
    const legs = points.slice(1).map((b, i) => { const a = points[i], d = b.map((v, j) => v - a[j]), l = hypot(...d), u = d.map(v => v / l), e1 = unit(cross(u, abs(u[2]) > 0.9 ? [1, 0, 0] : [0, 0, 1])), e2 = cross(u, e1); return { a, d, l2: l * l, e1, e2, r0: radii[i], r1: radii[i + 1] } })
    return (x, y, z) => {
        let d = 1e9, near = 1e9, turnAt = 0, along = 0, thick = 0
        for (let i = 0; i < legs.length; i++) {
            const s = legs[i], px = x - s.a[0], py = y - s.a[1], pz = z - s.a[2], t = clamp((px * s.d[0] + py * s.d[1] + pz * s.d[2]) / s.l2), qx = px - s.d[0] * t, qy = py - s.d[1] * t, qz = pz - s.d[2] * t, r = s.r0 + (s.r1 - s.r0) * t, e = sqrt(qx * qx + qy * qy + qz * qz) - r, h = max(k - abs(d - e), 0) / k
            d = min(d, e) - h * h * k * 0.25
            if (e < near) { near = e; thick = r; along = (i + t) / legs.length; turnAt = atan2(qx * s.e1[0] + qy * s.e1[1] + qz * s.e1[2], qx * s.e2[0] + qy * s.e2[1] + qz * s.e2[2]) }
        }
        const p = turnAt + along * wind + (noise(along * 3 + seed, turnAt * 0.5 + 3, seed) - 0.5) * 0.7
        return (d - (abs(sin((p * n) / 2)) - 0.62) * thick * deep - (abs(sin(p * n * 1.5 + 1)) - 0.6) * thick * deep * 0.3) * 0.72
    }
}
