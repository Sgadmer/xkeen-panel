// A porcelain princess of the fairies: a dress like a peony, long waves of hair, a tiara, wings, a star on a wand.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, curve, cut, each, egg, face, flat, hoop, lathe, noise, oblong, plus, poly, puff, ring, rod, slab, smooth, strands, tube, turn, twin, blob } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y, below = h => (x, y) => y - h, front = d => (x, y, z) => d - z

export default () => {
    const L = arm('L', 1, [0.185, 0.505, 0.0], [0.5, -0.86, 0.1], 0.2, 0.2, 0.98, 0.82, 0.35), R = arm('R', -1, [-0.185, 0.505, 0.0], [-0.42, -0.9, 0.14], 0.2, 0.2, 0.98, 0.82, 0.35)
    const skull = at(0, 0.86, -0.005, egg(0.203, 0.21, 0.2))
    const head = blend(0.06, skull, at(0, 0.785, 0.035, egg(0.168, 0.135, 0.16)), at(0, 0.7, 0.095, egg(0.05, 0.04, 0.05)), twin(at(0.095, 0.765, 0.115, egg(0.055, 0.05, 0.05))))
    const visage = blend(0.012, head, at(0, 0.79, 0.198, egg(0.0135, 0.017, 0.016)))
    // Hair: a cap parted in the middle that leaves the face open, locks of strands on both sides and behind.
    const opening = (x, y) => { const v = (y - 0.77) / 0.238, w = Math.abs(x) / (0.156 - Math.max(0, v) * 0.03); return (Math.hypot(w, v) - 1) * 0.13 }
    const combed = f => (x, y, z) => { const p = z * 74 + y * 20 + Math.abs(x) * 26 + noise(x * 9, y * 9, z * 9) * 2.2; return (f(x, y, z) - (Math.abs(Math.sin(p)) - 0.6) * 0.0085 - (Math.abs(Math.sin(p * 2.7)) - 0.6) * 0.0028) * 0.7 }
    const capHair = cut(puff(0.034, skull), (x, y, z) => Math.max(opening(x, y), -z - 0.01)), part = (x, y, z) => Math.max(Math.abs(x) - 0.003, 0.99 - y, -z - 0.05)
    const lock = (points, r, o = {}) => { const c = curve(points, 7), m = c.length - 1; return strands(c, c.map((_, i) => { const t = i / m; return r * (0.62 + 0.6 * Math.sin(Math.min(1, t * 1.2) * 2.3)) * (t > 0.72 ? Math.max(0.12, 1 - Math.pow((t - 0.72) / 0.28, 1.4) * 0.9) : 1) }), o) }
    const sideL = blend(0.008, lock([[0.176, 0.93, 0.07], [0.226, 0.8, 0.1], [0.205, 0.66, 0.125], [0.245, 0.52, 0.15], [0.2, 0.38, 0.175], [0.225, 0.26, 0.17]], 0.041, { seed: 1, wind: 1.6, n: 6, deep: 0.17 }), lock([[0.2, 0.9, 0.0], [0.262, 0.74, 0.03], [0.24, 0.58, 0.06], [0.295, 0.42, 0.08], [0.25, 0.28, 0.1], [0.275, 0.16, 0.09]], 0.05, { seed: 5, wind: -1.4, n: 7, deep: 0.17 }), lock([[0.19, 0.86, -0.08], [0.262, 0.68, -0.07], [0.275, 0.5, -0.05], [0.33, 0.34, -0.03], [0.285, 0.18, -0.01]], 0.055, { seed: 9, wind: 1.2, n: 7, deep: 0.17 }))
    const back = blend(0.02, twin(any(lock([[0.05, 0.98, -0.16], [0.1, 0.74, -0.25], [0.07, 0.5, -0.24], [0.12, 0.3, -0.24], [0.08, 0.1, -0.2]], 0.085, { seed: 3, wind: 0.8, n: 9, deep: 0.14 }), lock([[0.14, 0.9, -0.14], [0.21, 0.68, -0.19], [0.19, 0.46, -0.18], [0.24, 0.26, -0.17], [0.2, 0.08, -0.14]], 0.075, { seed: 7, wind: -0.8, n: 9, deep: 0.14 }))), at(0, 0.7, -0.13, egg(0.2, 0.26, 0.09)))
    // The tiara stands along the hair line.
    const stand = (x, y, z) => Math.hypot(x, z * 0.98) - (0.226 + (y - 0.985) * 0.28), base = (x, y, z) => y - 0.972 + z * 0.16
    const lace = (x, y, z) => { const a = Math.atan2(x, z), h = 0.066 * Math.exp(-((a / 0.5) ** 2)) + 0.02; return base(x, y, z) - 0.012 - h * Math.pow(Math.abs(Math.cos(a * 4.6)), 0.7) }, peaks = [0, 0.683, -0.683, 1.366, -1.366]
    const onStand = (a, up, s) => { const y = 0.972 - Math.cos(a) * 0.226 * 0.16 + up, r = 0.226 + (y - 0.985) * 0.28; return at(Math.sin(a) * r, y, Math.cos(a) * r, turn(0, a, 0, s)) }
    // The dress: a corset, puffed sleeves, a skirt of petals in three rows.
    const bodice = blend(0.05, at(0, 0.45, 0.0, egg(0.158, 0.14, 0.118)), at(0, 0.32, 0, egg(0.118, 0.16, 0.096)), twin(at(0.066, 0.475, 0.062, egg(0.066, 0.062, 0.05))))
    const petals = (n, r0, r1, y0, y1, deep, phase) => (x, y, z) => { const a = Math.atan2(x, z) + phase, w = Math.abs(Math.cos((a * n) / 2)), t = (y0 - y) / (y0 - y1), q = Math.hypot(x, z * 1.12), r = r0 + (r1 - r0) * Math.pow(Math.max(0, t), 0.8) + w * 0.028 * Math.max(0, t), edge = y1 + (1 - Math.pow(w, 0.55)) * deep; return Math.max(q - r, edge - y, y - y0) * 0.62 }
    const wing = blob([[0.03, 0.0], [0.12, 0.2], [0.3, 0.4], [0.46, 0.44], [0.5, 0.33], [0.42, 0.16], [0.26, 0.03], [0.34, -0.06], [0.37, -0.19], [0.28, -0.27], [0.15, -0.2], [0.05, -0.06]], 7)
    const wingAt = (s, f) => at(0, 0.5, -0.13, turn(0, s * -0.42, 0, (x, y, z) => f(s * x, y, z)))
    const veins = (x, y, z) => { let d = 1; for (const p of [[[0.03, 0], [0.24, 0.24], [0.46, 0.4]], [[0.03, 0], [0.26, 0.16], [0.46, 0.27]], [[0.04, -0.01], [0.2, -0.08], [0.32, -0.2]]]) for (let i = 0; i < 2; i++) d = Math.min(d, bone([...p[i], 0], [...p[i + 1], 0], 0.0078 - i * 0.0014, 0.0064 - i * 0.0022)(x, y, z)); return d }
    const star = poly(Array.from({ length: 10 }, (_, i) => { const a = (i / 10) * Math.PI * 2 + Math.PI / 2, r = i % 2 ? 0.032 : 0.075; return [Math.cos(a) * r, Math.sin(a) * r] })), G = L.marks.palmL, tip = plus(G, [0, 0, 1], 0.27)
    return {
        bones: [['root', null, [0, 0, 0]], ['chest', 'root', [0, 0.26, 0]], ['skirt', 'root', [0, 0.27, 0]], ['head', 'chest', [0, 0.62, 0.01]], ['lockL', 'head', [0.2, 0.74, 0.04]], ['lockL2', 'lockL', [0.24, 0.48, 0.1]], ['lockR', 'head', [-0.2, 0.74, 0.04]], ['lockR2', 'lockR', [-0.24, 0.48, 0.1]], ['back', 'head', [0, 0.72, -0.12]], ['wingL', 'chest', [0.03, 0.5, -0.13]], ['wingR', 'chest', [-0.03, 0.5, -0.13]], ...L.bones, ...R.bones, ['wand', 'handL', G]],
        marks: { ...L.marks, ...R.marks, tip },
        parts: [
            { mat: 'face', bone: 'head', f: visage, cell: 0.0112, error: 0.0007 },
            { mat: 'skin', bone: 'chest', f: blend(0.05, at(0, 0.6, -0.005, rod(0.05, 0.07, 0.01)), at(0, 0.515, 0, egg(0.15, 0.052, 0.09))), cell: 0.0115 },
            { mat: 'hair', bone: 'head', f: cut(combed(capHair), part), cell: 0.0088, error: 0.0009 },
            ...[['L', 1], ['R', -1]].map(([q, s]) => ({ mat: 'hair', bone: 'lock' + q, f: (x, y, z) => sideL(s * x, y, z), skin: (x, y) => (y > 0.7 ? ['lock' + q, 'head', smooth(0.7, 0.84, y)] : ['lock' + q, 'lock' + q + '2', smooth(0.56, 0.38, y)]), cell: 0.0086, error: 0.001 })),
            { mat: 'hair', bone: 'head', f: back, skin: (x, y) => ['head', 'back', smooth(0.74, 0.45, y)], cell: 0.0112, error: 0.0015 },
            { mat: 'gold', bone: 'head', f: any(all(any(bead(stand, base, 0.0088), bead(stand, (x, y, z) => base(x, y, z) - 0.017, 0.0055), bead(stand, lace, 0.0066)), front(0.02)), ...peaks.map(a => onStand(a, 0.012 + 0.066 * Math.exp(-((a / 0.5) ** 2)) + 0.026, ball(0.0095 + (a ? 0 : 0.003))))), cell: 0.0054 },
            { mat: 'gem', bone: 'head', f: any(...peaks.map(a => onStand(a, 0.012 + 0.03 * Math.exp(-((a / 0.5) ** 2)) + 0.012, egg(0.0105 + (a ? 0 : 0.006), 0.0135 + (a ? 0 : 0.01), 0.008)))), cell: 0.0052 },
            { mat: 'pearl', bone: 'head', f: twin(at(0.186, 0.7, 0.045, any(ball(0.0155), at(0, 0.024, 0, ball(0.0075))))), cell: 0.0058 },
            // The dress.
            { mat: 'silk', bone: 'chest', f: all(puff(0.006, bodice), (x, y) => y - 0.505 + Math.abs(Math.abs(x) - 0.066) * 0.55), cell: 0.0105 },
            { mat: 'lace', bone: 'chest', f: any((x, y, z) => { const s = bodice(x, y, z) - 0.006, u = y - 0.505 + Math.abs(Math.abs(x) - 0.066) * 0.55; return Math.hypot(s, u) - 0.0125 - Math.sin(Math.atan2(x, z) * 44) * 0.0035 }), cell: 0.0072 },
            { mat: 'gold', bone: 'chest', f: any(at(0, 0.272, 0, flat(1, 1, 0.84, ring(0.118, 0.0125))), ...[0, 1, 2].map(i => at(0, 0.43 - i * 0.042, 0.112 - i * 0.004, ball(0.0098)))), cell: 0.0062 },
            { mat: 'gem', bone: 'chest', f: at(0, 0.485, 0.118, egg(0.02, 0.024, 0.013)), cell: 0.0062 },
            { mat: 'petal1', bone: 'skirt', f: petals(9, 0.11, 0.41, 0.28, -0.22, 0.1, 0.2), cell: 0.0135, error: 0.0012 },
            { mat: 'petal2', bone: 'skirt', f: petals(8, 0.112, 0.335, 0.284, 0.0, 0.1, 0.55), cell: 0.0125, error: 0.0011 },
            { mat: 'petal3', bone: 'skirt', f: petals(7, 0.114, 0.25, 0.288, 0.13, 0.085, 0.1), cell: 0.0112, error: 0.001 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i], s = i ? -1 : 1, d = plus(a.S, a.d, 0.02); return [
                { mat: 'silk', bone: 'up' + q, f: at(...d, (x, y, z) => egg(0.088, 0.082, 0.088)(x, y, z) + Math.cos(Math.atan2(z, s * x) * 11) * 0.005), cell: 0.0098 },
                { mat: 'lace', bone: 'up' + q, f: aim(plus(a.S, a.d, 0.09), a.E, any(ring(0.044, 0.0115))), cell: 0.0072 },
                { mat: 'skin', bone: 'up' + q, f: tube([plus(a.S, a.d, 0.06), a.E, plus(a.E, a.d, 0.09)], [0.0345, 0.0315, 0.029], 0.01), skin: a.skin(0.04), cell: 0.0088 },
                { mat: 'glove', bone: 'fore' + q, f: tube([plus(a.E, a.d, 0.05), plus(a.W, a.d, 0.005)], [0.0345, 0.0265], 0.01), cell: 0.0082 },
                { mat: 'gold', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.05), a.W, ring(0.0345, 0.0062)), cell: 0.0055 },
                { mat: 'glove', bone: 'hand' + q, f: any(a.palm, a.thumb), cell: 0.0072 },
                { mat: 'glove', bone: 'fing' + q, f: a.fingers, cell: 0.0064 },
            ] }),
            // Wings and the wand.
            ...[['L', 1], ['R', -1]].flatMap(([q, s]) => [
                { mat: 'wing', bone: 'wing' + q, f: wingAt(s, slab(wing, 0.0085, 0.004)), cell: 0.0105, open: true },
                { mat: 'gold', bone: 'wing' + q, f: wingAt(s, any((x, y, z) => Math.hypot(wing(x, y), z) - 0.0072, veins)), cell: 0.0056, open: true },
            ]),
            { mat: 'gold', bone: 'wand', f: any(bone(plus(G, [0, 0, 1], -0.075), plus(G, [0, 0, 1], 0.215), 0.0085, 0.0068), at(...plus(G, [0, 0, 1], -0.08), ball(0.0145)), at(...plus(G, [0, 0, 1], 0.205), ball(0.0125))), cell: 0.0062 },
            { mat: 'star', bone: 'wand', f: at(...tip, (x, y, z) => { const e = star(x, z); return Math.max(e, Math.abs(y) - 0.006 + e * 0.42) * 0.85 }), cell: 0.0066, open: true },
        ],
    }
}
