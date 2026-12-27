// A snowman of three balls: a top hat with holly, coals for eyes and buttons, a carrot, a pipe, a striped scarf, mittens on twigs.
import { aim, all, any, around, at, ball, band, blend, bone, box, bump, carve, cone, curve, cut, egg, flat, noise, plus, poly, puff, ring, rod, slab, smooth, tube, turn } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y
export default () => {
    const L = arm('L', 1, [0.17, 0.655, 0.03], [0.8, 0.16, 0.34], 0.15, 0.14, 1, 1, 0.3, 'body'), R = arm('R', -1, [-0.17, 0.655, 0.03], [-0.86, 0.02, 0.28], 0.15, 0.14, 1, 1, 0.3, 'body')
    const packed = (s, seed) => bump((x, y, z) => (noise(x * 13, y * 13, z * 13 + seed) - 0.5) * 0.02 + (noise(x * 31, y * 31, z * 31 + seed) - 0.5) * 0.007, s)
    const base = at(0, 0.235, 0, egg(0.29, 0.25, 0.275)), middle = at(0, 0.585, 0.005, egg(0.212, 0.188, 0.205)), head = at(0, 0.885, 0.015, egg(0.186, 0.17, 0.18))
    // The scarf goes twice round the neck, one end hangs in front.
    const wrap = blend(0.02, at(0, 0.728, 0.01, turn(0.06, 0, 0.03, flat(1, 1.1, 0.97, ring(0.148, 0.04)))), at(0, 0.752, 0.012, turn(-0.05, 0, -0.06, flat(1, 1, 0.97, ring(0.14, 0.034))))), knot = at(-0.085, 0.722, 0.16, egg(0.044, 0.04, 0.036))
    const tail = (a, b, w) => aim(a, b, at(0, Math.hypot(...b.map((v, i) => v - a[i])) / 2, 0, box(w, Math.hypot(...b.map((v, i) => v - a[i])) / 2, 0.02, 0.012))), T0 = [-0.09, 0.715, 0.172], T1 = [-0.125, 0.585, 0.222], T2 = [-0.148, 0.452, 0.222]
    const striped = (s, n, odd) => (x, y, z) => { const k = Math.sin(Math.atan2(x, z) * n); return Math.max(s(x, y, z) - (odd ? 0.0025 : 0), odd ? 0.28 - k : -9) }
    // The hat sits a little aside.
    const H = [0.012, 1.02, 0.0], tilt = s => at(...H, turn(-0.08, 0, -0.13, s)), crown = at(0, 0.128, 0, cone(0.136, 0.152, 0.118, 0.012)), brim = (x, y, z) => { const q = Math.hypot(x, z); return Math.max(Math.abs(y - 0.012 - q * q * 0.55 * (0.5 + 0.5 * Math.cos(Math.atan2(x, z) * 2 + Math.PI))) - 0.013, q - 0.236) * 0.85 }
    const leaf = poly(Array.from({ length: 16 }, (_, i) => { const a = (i / 16) * Math.PI * 2, r = (i % 2 ? 0.026 : 0.041) * (1 + 0.45 * Math.abs(Math.cos(a))); return [Math.cos(a) * r * 1.35, Math.sin(a) * r * 0.8] })), holly = (dx, a) => at(dx, 0.064, 0.149, turn(0.1, dx * 4, a, slab(leaf, 0.008, 0.003)))
    const twig = a => any(tube([plus(a.S, a.d, -0.05), a.E, a.W], [0.022, 0.018, 0.016], 0.01), bone(plus(a.S, a.d, 0.1), plus(plus(a.S, a.d, 0.15), [0, 0.9, 0.3], 0.055), 0.0105, 0.007))
    const side = s => turn(0, 0, Math.PI / 2, s), P0 = [0.076, 0.826, 0.176], P1 = [0.17, 0.79, 0.28]
    return {
        floor: 0,
        bones: [['root', null, [0, 0, 0]], ['body', 'root', [0, 0.42, 0]], ['head', 'body', [0, 0.745, 0]], ['hat', 'head', H], ['tail', 'body', T0], ['pipe', 'head', P0], ...L.bones, ...R.bones],
        marks: { ...L.marks, ...R.marks, eyeL: [0.066, 0.935, 0.178], eyeR: [-0.066, 0.935, 0.178], cheekL: [0.12, 0.866, 0.14], cheekR: [-0.12, 0.866, 0.14], mouth: [-0.01, 0.828, 0.178], bowl: plus(P1, [0, 0.055, 0]), top: H, drip: [-0.13, 0.96, 0.08] },
        parts: [
            { mat: 'snow', bone: 'root', f: packed(all(base, above(0)), 1), cell: 0.0165, error: 0.0022 },
            { mat: 'snow', bone: 'body', f: packed(middle, 5), cell: 0.0145, error: 0.002 },
            { mat: 'snow', bone: 'head', f: packed(head, 9), cell: 0.0125, error: 0.0018 },
            { mat: 'coal', bone: 'body', f: any(at(0.004, 0.652, 0.196, ball(0.026)), at(-0.004, 0.578, 0.211, ball(0.027)), at(0.003, 0.502, 0.19, ball(0.026))), cell: 0.0088, error: 0.0014 },
            { mat: 'carrot', bone: 'head', f: bump((x, y, z) => Math.sin(z * 150) * 0.0016, aim([0, 0.888, 0.17], [0.03, 0.872, 0.42], at(0, 0.122, 0, cone(0.04, 0.007, 0.124, 0.004)))), cell: 0.0088, error: 0.0014 },
            { mat: 'scarf', bone: 'body', f: any(wrap, knot), cell: 0.0105, error: 0.0016 }, { mat: 'stripe', bone: 'body', f: striped(wrap, 9, true), cell: 0.0105, error: 0.0016 },
            { mat: 'scarf', bone: 'tail', f: any(tail(T0, T1, 0.042), tail(T1, T2, 0.046)), cell: 0.0105, error: 0.0016 },
            { mat: 'stripe', bone: 'tail', f: any(...[0.25, 0.75].map(k => aim(T0, T1, at(0, k * 0.142, 0, box(0.045, 0.015, 0.0235, 0.008)))), ...[0.3, 0.78].map(k => aim(T1, T2, at(0, k * 0.134, 0, box(0.049, 0.015, 0.0235, 0.008))))), cell: 0.0095, error: 0.0016 },
            { mat: 'hat', bone: 'hat', f: any(tilt(crown), tilt(brim)), cell: 0.0115, error: 0.0016 },
            { mat: 'ribbon', bone: 'hat', f: tilt(at(0, 0.058, 0, cone(0.145, 0.149, 0.028, 0.004))), cell: 0.0105, error: 0.0016 },
            { mat: 'leaf', bone: 'hat', f: any(tilt(holly(0.052, 0.5)), tilt(holly(-0.042, -0.5))), cell: 0.0082, error: 0.0014 },
            { mat: 'berry', bone: 'hat', f: any(...[[0.004, 0.066], [0.03, 0.05], [-0.016, 0.044]].map(([x, y]) => tilt(at(x, y, 0.167, ball(0.019))))), cell: 0.0078, error: 0.0012 },
            { mat: 'pipe', bone: 'pipe', f: any(tube([P0, plus(P0, [0.05, -0.02, 0.055]), P1], [0.0105, 0.0115, 0.0145], 0.01), at(...plus(P1, [0, 0.02, 0]), cut(cone(0.027, 0.034, 0.036, 0.008), at(0, 0.028, 0, rod(0.021, 0.022))))), cell: 0.0082, error: 0.0014 },
            { mat: 'ember', bone: 'pipe', f: at(...plus(P1, [0, 0.036, 0]), rod(0.0215, 0.008, 0.003)), cell: 0.0082, error: 0.0014, open: true },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'twig', bone: 'up' + q, f: twig(a), skin: a.skin(0.03), cell: 0.0085, error: 0.0014 },
                { mat: 'cuff', bone: 'hand' + q, f: aim(plus(a.W, a.d, -0.008), plus(a.W, a.d, 1), ring(0.036, 0.0165)), cell: 0.0095, error: 0.0016 },
                { mat: 'mitten', bone: 'hand' + q, f: blend(0.014, at(...plus(a.W, a.d, 0.052), egg(0.05, 0.054, 0.045)), at(...plus(plus(a.W, a.d, 0.036), [0, 0.8, 0.35], 0.052), egg(0.02, 0.029, 0.02))), cell: 0.0098, error: 0.0014 },
            ] }),
        ],
    }
}
