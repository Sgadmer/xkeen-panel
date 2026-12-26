// An octopus of blown glass, after the glass sea creatures of the nineteenth century.
import { all, any, at, ball, bead, blend, bump, carve, chain, clamp, curve, egg, flat, noise, plus, puff, ring, smooth, tube, turn, twin, unit } from '../sdf.mjs'

const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]
export default () => {
    const mantle = blend(0.13, at(0, 0.66, -0.07, turn(-0.26, 0, 0, egg(0.215, 0.29, 0.225))), at(0, 0.39, 0.02, egg(0.176, 0.15, 0.16)), twin(at(0.122, 0.44, 0.112, ball(0.078))))
    const arms = Array.from({ length: 8 }, (_, i) => {
        const a = ((i + 0.5) / 8) * Math.PI * 2, u = [Math.sin(a), Math.cos(a)], far = i === 0 ? 1 : 1, twistOf = (i % 2 ? 1 : -1) * 0.35
        // At rest an arm goes out, down to the floor and curls up at the end.
        const at0 = (q, y, w = 0) => [u[0] * q + u[1] * w * twistOf, y, (u[1] * q - u[0] * w * twistOf) * 0.92 + 0.02]
        const points = curve([at0(0.1, 0.3), at0(0.2, 0.17), at0(0.32, 0.065, 0.05), at0(0.45, 0.045, 0.16), at0(0.55, 0.075, 0.3), at0(0.56, 0.13, 0.4)], 3), n = points.length - 1
        const joints = [0, 3, 6, 9, 12], names = joints.map((_, j) => 'arm' + i + j), radius = t => 0.076 * Math.pow(1 - t, 0.72) + 0.0085
        const cups = []
        for (let k = 1; k < 17; k++) { const t = 0.12 + (k / 17) * 0.84, f = t * n, b = Math.min(n - 1, Math.floor(f)), p = points[b].map((v, q) => v + (points[b + 1][q] - v) * (f - b)), d = unit(plus(points[b + 1], points[b], -1)), out = unit(cross(cross(d, [0, -1, 0]), d)), side = unit(cross(d, out)), r = radius(t); for (const s of [-1, 1]) cups.push([plus(plus(p, out, r * 0.78), side, s * r * 0.46), unit(plus(out, side, s * 0.4)), r * 0.3]) }
        return { i, points, names, bones: joints.map((j, k) => [names[k], k ? names[k - 1] : 'body', points[j]]), end: points[n], joints, f: tube(points, points.map((_, k) => radius(k / n)), 0.02), cups, skin: chain([...joints.map(j => points[j]), points[n]], names, 0.45) }
    })
    const cup = ([p, d, r]) => { const f = d, w = Math.abs(f[1]) < 0.9 ? [0, 1, 0] : [1, 0, 0], a = unit(cross(f, w)), b = cross(f, a); return (x, y, z) => { const q = [x - p[0], y - p[1], z - p[2]], h = q[0] * f[0] + q[1] * f[1] + q[2] * f[2], l = Math.hypot(q[0] * a[0] + q[1] * a[1] + q[2] * a[2], q[0] * b[0] + q[1] * b[1] + q[2] * b[2]); return Math.hypot(l - r, h) - r * 0.42 } }
    return {
        floor: 0, reach: 0.4,
        bones: [['root', null, [0, 0, 0]], ['body', 'root', [0, 0.3, 0]], ['mantle', 'body', [0, 0.42, 0]], ['eyes', 'body', [0, 0.448, 0.157]], ['lids', 'body', [0, 0.448, 0.157]], ['siphon', 'body', [0, 0.34, 0.16]], ...arms.flatMap(a => a.bones)],
        marks: Object.fromEntries(arms.map(a => [a.names[4], a.end.map(v => +v.toFixed(4))])),
        parts: [
            { mat: 'glass', bone: 'body', f: carve(0.02, mantle, twin(at(0.134, 0.448, 0.166, ball(0.06)))), skin: (x, y) => ['body', 'mantle', smooth(0.4, 0.58, y)], cell: 0.0125, error: 0.00045 },
            { mat: 'spot', bone: 'mantle', f: any(...[[0.09, 0.8, 0.05, 0.03], [-0.02, 0.86, 0.02, 0.022], [0.17, 0.66, 0.06, 0.024], [-0.12, 0.74, 0.1, 0.027], [-0.18, 0.62, 0.05, 0.019], [0.03, 0.7, 0.175, 0.018], [0.14, 0.56, 0.13, 0.014], [-0.08, 0.62, 0.175, 0.013]].map(([x, y, z, r]) => at(x, y, z, all(ball(r * 1.25), (a, b, c) => mantle(a + x, b + y, c + z) - 0.0035)))), cell: 0.0072 },
            { mat: 'eye', bone: 'eyes', f: twin(at(0.134, 0.448, 0.157, ball(0.064))), cell: 0.0105, error: 0.0005 },
            { mat: 'gold', bone: 'eyes', f: twin(at(0.139, 0.449, 0.175, turn(0, 0.26, 0, egg(0.046, 0.046, 0.0485)))), cell: 0.0082, error: 0.0004 },
            { mat: 'pupil', bone: 'eyes', f: twin(at(0.142, 0.45, 0.192, turn(0, 0.26, 0, blend(0.012, egg(0.034, 0.014, 0.0345), egg(0.017, 0.027, 0.0342))))), cell: 0.0056 },
            { mat: 'glass', bone: 'lids', f: twin(at(0.134, 0.448, 0.157, all(ball(0.0715), (x, y, z) => 0.016 - y + z * 0.1))), cell: 0.0085 },
            { mat: 'glass', bone: 'siphon', f: at(0.05, 0.315, 0.165, turn(1.1, 0.3, 0, carve(0.01, egg(0.032, 0.055, 0.032), at(0, 0.045, 0, egg(0.018, 0.03, 0.018))))), cell: 0.0082 },
            ...arms.flatMap(a => [
                { mat: 'glass', bone: a.names[0], f: a.f, skin: a.skin, cell: 0.0105, error: 0.0006 },
                { mat: 'cup', bone: a.names[0], f: any(...a.cups.map(cup)), skin: a.skin, cell: 0.0052, error: 0.0011, open: true },
            ]),
        ],
    }
}
