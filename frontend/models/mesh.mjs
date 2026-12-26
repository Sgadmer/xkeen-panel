// Turns distance functions into meshes: a net over the surface, fewer triangles where it is
// flat, sharp edges kept, and the light that does not reach the corners baked into the points.
import { gzipSync } from 'node:zlib'
import { clamp } from './sdf.mjs'

const { abs, max, min, sqrt, floor, round, hypot, PI } = Math

function gradient(f, x, y, z, e) {
    const a = f(x + e, y, z) - f(x - e, y, z), b = f(x, y + e, z) - f(x, y - e, z), c = f(x, y, z + e) - f(x, y, z - e), l = sqrt(a * a + b * b + c * c) || 1
    return [a / l, b / l, c / l]
}

/** Where the solid is, found on a coarse grid. */
function bounds(f, span = 2.2, step = 0.05) {
    const lo = [9, 9, 9], hi = [-9, -9, -9]
    for (let x = -span; x <= span; x += step) for (let y = -span; y <= span; y += step) for (let z = -span; z <= span; z += step) {
        const d = f(x, y, z)
        if (d > step * 3) { z += floor((d - step * 2) / step) * step * 0.8; continue }
        if (d < step) { lo[0] = min(lo[0], x); lo[1] = min(lo[1], y); lo[2] = min(lo[2], z); hi[0] = max(hi[0], x); hi[1] = max(hi[1], y); hi[2] = max(hi[2], z) }
    }
    return [lo.map(v => v - step), hi.map(v => v + step)]
}

function net(f, lo, hi, c) {
    const n = lo.map((v, i) => Math.ceil((hi[i] - v) / c) + 1), [nx, ny, nz] = n, X = nx + 1, XY = X * (ny + 1), v = new Float32Array(XY * (nz + 1))
    for (let k = 0; k <= nz; k++) for (let j = 0; j <= ny; j++) for (let i = 0; i <= nx; i++) v[i + j * X + k * XY] = f(lo[0] + i * c, lo[1] + j * c, lo[2] + k * c)
    const index = new Int32Array(nx * ny * nz).fill(-1), P = [], F = []
    const corner = [[0, 0, 0], [1, 0, 0], [0, 1, 0], [1, 1, 0], [0, 0, 1], [1, 0, 1], [0, 1, 1], [1, 1, 1]], edge = [[0, 1], [2, 3], [4, 5], [6, 7], [0, 2], [1, 3], [4, 6], [5, 7], [0, 4], [1, 5], [2, 6], [3, 7]]
    for (let k = 0; k < nz; k++) for (let j = 0; j < ny; j++) for (let i = 0; i < nx; i++) {
        const o = i + j * X + k * XY, d = corner.map(([a, b, e]) => v[o + a + b * X + e * XY])
        let inside = 0; for (const s of d) if (s < 0) inside++
        if (!inside || inside === 8) continue
        let x = 0, y = 0, z = 0, m = 0
        for (const [a, b] of edge) if (d[a] < 0 !== d[b] < 0) { const t = d[a] / (d[a] - d[b]), A = corner[a], B = corner[b]; x += A[0] + (B[0] - A[0]) * t; y += A[1] + (B[1] - A[1]) * t; z += A[2] + (B[2] - A[2]) * t; m++ }
        index[i + j * nx + k * nx * ny] = P.length / 3
        P.push(lo[0] + (i + x / m) * c, lo[1] + (j + y / m) * c, lo[2] + (k + z / m) * c)
    }
    const at = (i, j, k) => index[i + j * nx + k * nx * ny]
    const quad = (a, b, e, g, flip) => { if (a < 0 || b < 0 || e < 0 || g < 0) return; if (flip) F.push(a, e, b, a, g, e); else F.push(a, b, e, a, e, g) }
    for (let k = 0; k < nz; k++) for (let j = 0; j < ny; j++) for (let i = 0; i < nx; i++) {
        const o = i + j * X + k * XY, s = v[o] < 0
        if (j && k && s !== v[o + 1] < 0) quad(at(i, j - 1, k - 1), at(i, j, k - 1), at(i, j, k), at(i, j - 1, k), !s)
        if (i && k && s !== v[o + X] < 0) quad(at(i - 1, j, k - 1), at(i - 1, j, k), at(i, j, k), at(i, j, k - 1), !s)
        if (i && j && s !== v[o + XY] < 0) quad(at(i - 1, j - 1, k), at(i, j - 1, k), at(i, j, k), at(i - 1, j, k), !s)
    }
    // The net only comes near to the surface: every point is led onto it.
    for (let i = 0; i < P.length; i += 3) for (let s = 0; s < 4; s++) { const d = f(P[i], P[i + 1], P[i + 2]); if (abs(d) < 1e-5) break; const g = gradient(f, P[i], P[i + 1], P[i + 2], c * 0.2), q = clamp(d, -c * 0.6, c * 0.6); P[i] -= g[0] * q; P[i + 1] -= g[1] * q; P[i + 2] -= g[2] * q }
    return { P, F }
}

/** Joins points while the surface moves less than `error` (edge collapse with quadrics). */
function simplify({ P, F }, error) {
    const n = P.length / 3, Q = new Float64Array(n * 11), faces = Array.from({ length: n }, () => new Set()), alive = new Uint8Array(F.length / 3).fill(1), stamp = new Int32Array(n)
    const plane = f => { const [a, b, c] = [F[f * 3] * 3, F[f * 3 + 1] * 3, F[f * 3 + 2] * 3], ux = P[b] - P[a], uy = P[b + 1] - P[a + 1], uz = P[b + 2] - P[a + 2], vx = P[c] - P[a], vy = P[c + 1] - P[a + 1], vz = P[c + 2] - P[a + 2]; const x = uy * vz - uz * vy, y = uz * vx - ux * vz, z = ux * vy - uy * vx, l = sqrt(x * x + y * y + z * z); return [x / (l || 1), y / (l || 1), z / (l || 1), l * 0.5] }
    for (let f = 0; f < alive.length; f++) {
        const [x, y, z, w] = plane(f), a = F[f * 3] * 3, d = -(x * P[a] + y * P[a + 1] + z * P[a + 2])
        for (let k = 0; k < 3; k++) { const v = F[f * 3 + k], q = v * 11; faces[v].add(f); const t = [x * x, x * y, x * z, x * d, y * y, y * z, y * d, z * z, z * d, d * d, 1]; for (let i = 0; i < 11; i++) Q[q + i] += t[i] * w }
    }
    const cost = (q, x, y, z) => q[0] * x * x + 2 * q[1] * x * y + 2 * q[2] * x * z + 2 * q[3] * x + q[4] * y * y + 2 * q[5] * y * z + 2 * q[6] * y + q[7] * z * z + 2 * q[8] * z + q[9]
    const best = (a, b) => {
        const q = []; for (let i = 0; i < 11; i++) q.push(Q[a * 11 + i] + Q[b * 11 + i])
        const mx = (P[a * 3] + P[b * 3]) / 2, my = (P[a * 3 + 1] + P[b * 3 + 1]) / 2, mz = (P[a * 3 + 2] + P[b * 3 + 2]) / 2, reg = q[10] * 1e-3
        // A weak pull to the middle keeps the point in place where the surface is flat.
        const A = q[0] + reg, B = q[1], C = q[2], E = q[4] + reg, G = q[5], H = q[7] + reg, r = [-q[3] + reg * mx, -q[6] + reg * my, -q[8] + reg * mz]
        const det = A * (E * H - G * G) - B * (B * H - G * C) + C * (B * G - E * C)
        let x = mx, y = my, z = mz
        if (abs(det) > 1e-18) { x = (r[0] * (E * H - G * G) - B * (r[1] * H - G * r[2]) + C * (r[1] * G - E * r[2])) / det; y = (A * (r[1] * H - r[2] * G) - r[0] * (B * H - G * C) + C * (B * r[2] - r[1] * C)) / det; z = (A * (E * r[2] - G * r[1]) - B * (B * r[2] - r[1] * C) + r[0] * (B * G - E * C)) / det }
        const l = hypot(P[a * 3] - P[b * 3], P[a * 3 + 1] - P[b * 3 + 1], P[a * 3 + 2] - P[b * 3 + 2])
        if (hypot(x - mx, y - my, z - mz) > l * 1.5) { x = mx; y = my; z = mz }
        return { a, b, x, y, z, e: sqrt(max(0, cost(q, x, y, z)) / (q[10] || 1e-12)) + l * error * 0.02, s: stamp[a] + stamp[b] }
    }
    const heap = [], push = o => { let i = heap.length; heap.push(o); while (i) { const p = (i - 1) >> 1; if (heap[p].e <= o.e) break; heap[i] = heap[p]; i = p } heap[i] = o }
    const pop = () => { const top = heap[0], o = heap.pop(); if (heap.length) { let i = 0; for (;;) { let c = i * 2 + 1; if (c >= heap.length) break; if (c + 1 < heap.length && heap[c + 1].e < heap[c].e) c++; if (heap[c].e >= o.e) break; heap[i] = heap[c]; i = c } heap[i] = o } return top }
    const around = v => { const s = new Set(); for (const f of faces[v]) for (let k = 0; k < 3; k++) if (F[f * 3 + k] !== v) s.add(F[f * 3 + k]); return s }
    for (let v = 0; v < n; v++) for (const w of around(v)) if (w > v) push(best(v, w))
    while (heap.length) {
        const o = pop(), { a, b } = o
        if (o.e > error) break
        if (o.s !== stamp[a] + stamp[b] || !faces[a].size || !faces[b].size) continue
        const na = around(a), nb = around(b); let common = 0; for (const v of na) if (nb.has(v)) common++
        if (common !== 2) continue
        // No triangle may turn over or become a splinter.
        let bad = false
        for (const [v, w] of [[a, b], [b, a]]) for (const f of faces[v]) {
            const t = [F[f * 3], F[f * 3 + 1], F[f * 3 + 2]]; if (t.includes(w)) continue
            const [x, y, z] = plane(f), p = t.map(i => (i === v ? [o.x, o.y, o.z] : [P[i * 3], P[i * 3 + 1], P[i * 3 + 2]])), u = p[1].map((q, i) => q - p[0][i]), g = p[2].map((q, i) => q - p[0][i]), h = p[2].map((q, i) => q - p[1][i])
            const cx = u[1] * g[2] - u[2] * g[1], cy = u[2] * g[0] - u[0] * g[2], cz = u[0] * g[1] - u[1] * g[0], l = hypot(cx, cy, cz), long = max(hypot(...u), hypot(...g), hypot(...h))
            if (l < 1e-10 || (cx * x + cy * y + cz * z) / l < 0.5 || l / (long * long) < 0.06) { bad = true; break }
        }
        if (bad) continue
        P[a * 3] = o.x; P[a * 3 + 1] = o.y; P[a * 3 + 2] = o.z
        for (let i = 0; i < 11; i++) Q[a * 11 + i] += Q[b * 11 + i]
        for (const f of faces[b]) { const k = [0, 1, 2].find(i => F[f * 3 + i] === b); if ([0, 1, 2].some(i => F[f * 3 + i] === a)) { alive[f] = 0; for (let i = 0; i < 3; i++) if (F[f * 3 + i] !== b) faces[F[f * 3 + i]].delete(f) } else { F[f * 3 + k] = a; faces[a].add(f) } }
        faces[b].clear(); stamp[a]++; stamp[b] += 1e6
        for (const v of around(a)) push(best(a, v))
    }
    const out = []; for (let f = 0; f < alive.length; f++) if (alive[f]) out.push(F[f * 3], F[f * 3 + 1], F[f * 3 + 2])
    return { P, F: out }
}

/** Directions over a half of a sphere, more of them near the middle. */
const RAYS = Array.from({ length: 40 }, (_, i) => { const u = (i + 0.5) / 40, a = i * 2.39996, r = sqrt(u); return [r * Math.cos(a), r * Math.sin(a), sqrt(1 - u)] })

/**
 * parts: [{ name, mat, bone, f, cell, error, sharp, skin }]
 * skin(x, y, z) gives [bone, other bone, weight of the other]; without it the whole part hangs on `bone`.
 */
export function build({ bones, parts, marks = {}, floor: ground = -9, reach = 0.5 }) {
    const names = bones.map(b => b[0]), mats = [], V = [], I = []
    const solids = parts.map(part => { const box = part.box ?? bounds(part.f); return { ...part, lo: box[0], hi: box[1] } })
    const scene = (x, y, z) => { let d = y - ground; for (const s of solids) { if (s.open) continue; const q = hypot(max(s.lo[0] - x, 0, x - s.hi[0]), max(s.lo[1] - y, 0, y - s.hi[1]), max(s.lo[2] - z, 0, z - s.hi[2])); if (q < d) d = min(d, q > 0.04 ? q : s.f(x, y, z)) } return d }
    for (const part of solids) {
        const { f, cell = 0.018, error = cell < 0.0085 ? 0.0006 : 0.001, sharp = 32 } = part, { P, F } = part.mesh ?? simplify(net(f, part.lo, part.hi, cell), error), mat = mats.includes(part.mat) ? mats.indexOf(part.mat) : mats.push(part.mat) - 1
        // Normals belong to corners: they are taken a little inside the triangle and joined where they agree.
        const corners = new Map()
        for (let i = 0; i < F.length; i++) {
            const t = i - (i % 3), v = F[i] * 3, c = [0, 1, 2].map(k => (P[F[t] * 3 + k] + P[F[t + 1] * 3 + k] + P[F[t + 2] * 3 + k]) / 3), q = [0, 1, 2].map(k => P[v + k] + (c[k] - P[v + k]) * 0.16)
            if (part.mesh) { const u = [0, 1, 2].map(k => P[F[t + 1] * 3 + k] - P[F[t] * 3 + k]), w = [0, 1, 2].map(k => P[F[t + 2] * 3 + k] - P[F[t] * 3 + k]), m = [u[1] * w[2] - u[2] * w[1], u[2] * w[0] - u[0] * w[2], u[0] * w[1] - u[1] * w[0]], l = hypot(...m) || 1; if (!corners.has(F[i])) corners.set(F[i], []); corners.get(F[i]).push({ i, g: m.map(e => e / l) }); continue }
            const d = f(...q), g0 = gradient(f, ...q, cell * 0.25), g = gradient(f, q[0] - g0[0] * d, q[1] - g0[1] * d, q[2] - g0[2] * d, cell * 0.25)
            if (!corners.has(F[i])) corners.set(F[i], []); corners.get(F[i]).push({ i, g })
        }
        const index = new Int32Array(F.length), cos = Math.cos((sharp * PI) / 180)
        for (const [v, list] of corners) {
            const groups = []
            for (const c of list) { const g = groups.find(s => s.items.some(o => o.g[0] * c.g[0] + o.g[1] * c.g[1] + o.g[2] * c.g[2] > cos)); if (g) g.items.push(c); else groups.push({ items: [c] }) }
            for (const { items } of groups) {
                let nx = 0, ny = 0, nz = 0; for (const { g } of items) { nx += g[0]; ny += g[1]; nz += g[2] } const l = hypot(nx, ny, nz) || 1; nx /= l; ny /= l; nz /= l
                const x = P[v * 3], y = P[v * 3 + 1], z = P[v * 3 + 2]
                // How much of the sky a point sees.
                const t = abs(ny) < 0.9 ? [nz, 0, -nx] : [0, -nz, ny], tl = hypot(...t), tx = t[0] / tl, ty = t[1] / tl, tz = t[2] / tl, bx = ny * tz - nz * ty, by = nz * tx - nx * tz, bz = nx * ty - ny * tx
                let shade = 0
                for (const [a, b, c] of RAYS) {
                    const dx = tx * a + bx * b + nx * c, dy = ty * a + by * b + ny * c, dz = tz * a + bz * b + nz * c; let s = 0.012, hit = 0
                    for (let k = 0; k < 18 && s < reach; k++) { const d = scene(x + nx * 0.006 + dx * s, y + ny * 0.006 + dy * s, z + nz * 0.006 + dz * s); if (d < 0.002) { hit = 1 - s / reach; break } s += max(d, 0.008) }
                    shade += hit
                }
                const h = part.edge ?? 0.022, bend = (f(x + h, y, z) + f(x - h, y, z) + f(x, y + h, z) + f(x, y - h, z) + f(x, y, z + h) + f(x, y, z - h)) / (6 * h)
                const skin = part.skin ? part.skin(x, y, z) : [part.bone, part.bone, 0]
                const id = V.length; V.push({ x, y, z, nx, ny, nz, mat, ao: clamp(1 - (shade / RAYS.length) * 1.15), wear: clamp(0.5 + (bend - 0.06) * 1.6), a: names.indexOf(skin[0]), b: names.indexOf(skin[1]), w: skin[2] })
                if (V[id].a < 0 || V[id].b < 0) throw new Error('нет кости: ' + skin)
                for (const { i } of items) index[i] = id
            }
        }
        const start = I.length; for (const v of index) I.push(v)
        part.count = (I.length - start) / 3
    }
    return { bones, mats, marks, V, I, parts: solids.map(s => [s.name ?? s.mat, s.count]) }
}

/** Packs a figure: a header in JSON, then the points and the triangles as small differences. */
export function pack({ bones, mats, marks, V, I }) {
    // Points go in the order in which the triangles ask for them.
    const order = new Int32Array(V.length).fill(-1), points = [], index = []
    for (const i of I) { if (order[i] < 0) { order[i] = points.length; points.push(V[i]) } index.push(order[i]) }
    if (points.length > 65535) throw new Error('слишком много точек: ' + points.length)
    const lo = ['x', 'y', 'z'].map(k => min(...points.map(p => p[k]))), hi = ['x', 'y', 'z'].map(k => max(...points.map(p => p[k]))), span = max(...hi.map((v, i) => v - lo[i])), n = points.length
    const oct = p => { const s = abs(p.nx) + abs(p.ny) + abs(p.nz); let a = p.nx / s, b = p.ny / s; if (p.nz < 0) [a, b] = [(1 - abs(b)) * (a >= 0 ? 1 : -1), (1 - abs(a)) * (b >= 0 ? 1 : -1)]; return [round(a * 511), round(b * 511)] }
    const cols = [p => round(((p.x - lo[0]) / span) * 8191), p => round(((p.y - lo[1]) / span) * 8191), p => round(((p.z - lo[2]) / span) * 8191), p => oct(p)[0], p => oct(p)[1], p => p.mat, p => round(p.ao * 63), p => round(p.wear * 31), p => p.a, p => p.b, p => round(p.w * 63)]
    const out = new Int16Array(n * cols.length + index.length)
    cols.forEach((f, c) => { let last = 0; points.forEach((p, i) => { const v = f(p); out[c * n + i] = v - last; last = v }) })
    let top = 0; index.forEach((v, i) => { out[n * cols.length + i] = top - v; if (v === top) top++ })
    // Low bytes and high bytes apart: they pack better.
    const bytes = new Uint8Array(out.length * 2); out.forEach((v, i) => { const z = (v << 1) ^ (v >> 15); bytes[i] = z & 255; bytes[out.length + i] = (z >> 8) & 255 })
    const head = Buffer.from(JSON.stringify({ n, t: index.length, lo: lo.map(v => +v.toFixed(5)), span: +span.toFixed(5), bones: bones.map(([n, p, v]) => [n, p, v.map(x => +x.toFixed(4))]), mats, marks })), size = Buffer.alloc(4); size.writeUInt32LE(head.length)
    return gzipSync(Buffer.concat([size, head, bytes]), { level: 9 })
}
