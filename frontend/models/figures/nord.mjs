// A northerner by the fire: an iron helmet with horns, a braided beard, furs, an axe on his back.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, curve, cut, each, egg, face, flat, hoop, noise, oblong, plus, poly, puff, ring, rod, slab, smooth, tube, turn, twin, unit } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y, below = h => (x, y) => y - h, front = d => (x, y, z) => d - z
/** Tufts of fur: locks that run down a surface. */
const locks = (f, k, long, seed = 0) => (x, y, z) => { const a = Math.atan2(x, z), n = noise(a * 9 + seed, y * 7, seed), l = noise(a * 26 + seed + n * 2, y * long, seed + 4), s = noise(a * 60, y * long * 2.2, seed + 9); return (f(x, y, z) - (l - 0.4) * k - (s - 0.5) * k * 0.45) * 0.55 }

export default () => {
    const L = arm('L', 1, [0.3, 0.36, 0.02], [0.52, -0.85, 0.08], 0.225, 0.215, 1.3, 1.25, 0.45), R = arm('R', -1, [-0.3, 0.36, 0.02], [-0.42, -0.9, 0.08], 0.225, 0.215, 1.3, 1.25, 0.5)
    const O = [0, 0.8, 0.01]
    // The face: brow, cheeks, a nose; most of it is under the helmet and the beard.
    const skin = blend(0.035, at(...O, egg(0.165, 0.2, 0.18)), twin(at(0.075, 0.775, 0.135, egg(0.05, 0.042, 0.04))), at(0, 0.79, 0.182, egg(0.026, 0.045, 0.034)), at(0, 0.765, 0.2, egg(0.033, 0.025, 0.026)), twin(at(0.062, 0.838, 0.148, egg(0.056, 0.02, 0.03))))
    const visage = carve(0.02, skin, twin(at(0.066, 0.81, 0.19, egg(0.034, 0.02, 0.026))))
    // The beard: two waves from the cheeks, locks down to a braid with rings.
    const beardForm = blend(0.05, at(0, 0.68, 0.085, egg(0.15, 0.13, 0.12)), at(0, 0.57, 0.16, egg(0.1, 0.13, 0.082)), twin(at(0.12, 0.75, 0.06, egg(0.045, 0.09, 0.08))))
    const strand = (f, k = 0.016) => (x, y, z) => { const a = x / (0.05 + Math.max(0, y - 0.35) * 0.3); return (f(x, y, z) + Math.sin(a * 11 + noise(x * 9, y * 7, z * 9) * 3.4) * k * 0.55 + (noise(x * 60, y * 9, z * 60) - 0.5) * k * 0.9) * 0.6 }
    const beard = strand(carve(0.03, beardForm, at(0, 0.735, 0.235, egg(0.05, 0.016, 0.05)), at(0, 0.83, 0.12, egg(0.14, 0.06, 0.12))))
    const moustache = strand(twin(tube(curve([[0.008, 0.742, 0.225], [0.06, 0.735, 0.218], [0.115, 0.69, 0.18], [0.135, 0.625, 0.16]], 5), [...Array(5).fill(0.03), ...Array(5).fill(0.027), ...Array(5).fill(0.016), 0.007], 0.03)), 0.012)
    const braid = (x, y, z) => { let d = 1; for (let i = 0; i < 7; i++) { const yy = 0.46 - i * 0.04, side = i % 2 ? 1 : -1; d = Math.min(d, turn(0.25, 0, side * 0.62, egg(0.041 - i * 0.0024, 0.03, 0.036 - i * 0.002))(x - side * 0.013, y - yy, z - 0.235 + i * 0.006)) } return d }
    // The helmet: a pointed cap, a band, four ribs, a guard for the nose, horns.
    const cap = at(0, 0.835, 0.0, (x, y, z) => egg(0.2, 0.235 + (Math.hypot(x, z) < 0.12 ? (0.12 - Math.hypot(x, z)) * 0.25 : 0), 0.215)(x, y, z)), horn = curve([[0.185, 0.905, 0.0], [0.27, 0.93, 0.0], [0.335, 1.0, 0.012], [0.35, 1.1, 0.03], [0.315, 1.19, 0.05]], 6)
    const cloak = blend(0.08, at(0, 0.44, -0.01, egg(0.36, 0.15, 0.23)), twin(at(0.27, 0.4, 0, egg(0.13, 0.12, 0.15))))
    const tunic = blend(0.08, at(0, 0.08, 0, egg(0.265, 0.46, 0.19)), at(0, 0.36, 0, egg(0.29, 0.16, 0.18)))
    return {
        bones: [['root', null, [0, 0, 0]], ['chest', 'root', [0, 0.02, 0]], ['head', 'chest', [0, 0.62, 0]], ['beard', 'head', [0, 0.62, 0.12]], ['braid', 'beard', [0, 0.48, 0.18]], ...L.bones, ...R.bones, ['axe', 'chest', [-0.14, 0.4, -0.2]]],
        marks: { ...L.marks, ...R.marks },
        parts: [
            { mat: 'skin', bone: 'head', f: visage, cell: 0.0098 },
            { mat: 'eye', bone: 'head', f: twin(at(0.064, 0.81, 0.148, ball(0.0265))), cell: 0.009 },
            { mat: 'iris', bone: 'head', f: twin(at(0.066, 0.81, 0.1665, egg(0.0125, 0.0125, 0.0095))), cell: 0.0052 },
            { mat: 'lid', bone: 'head', f: twin(at(0.064, 0.8125, 0.148, all(ball(0.0295), (x, y, z) => -(y * 0.9 + z * 0.16 - 0.0095)))), cell: 0.0068 },
            { mat: 'hair', bone: 'head', f: strand(twin(tube([[0.018, 0.842, 0.192], [0.062, 0.854, 0.186], [0.118, 0.838, 0.145]], [0.013, 0.0165, 0.009], 0.02)), 0.007), cell: 0.0068 },
            { mat: 'hair', bone: 'head', f: strand(blend(0.04, twin(tube(curve([[0.165, 0.83, -0.02], [0.2, 0.7, -0.03], [0.205, 0.56, 0.0], [0.17, 0.44, 0.06]], 5), [...Array(5).fill(0.05), ...Array(5).fill(0.055), ...Array(5).fill(0.045), 0.02], 0.03)), at(0, 0.68, -0.1, egg(0.17, 0.2, 0.1))), 0.02), cell: 0.0108, error: 0.0014 },
            { mat: 'hair', bone: 'head', f: beard, skin: (x, y) => ['head', 'beard', smooth(0.7, 0.55, y)], cell: 0.0095, error: 0.0011 },
            { mat: 'hair', bone: 'head', f: moustache, skin: (x, y) => ['head', 'beard', smooth(0.72, 0.6, y)], cell: 0.0078 },
            { mat: 'hair', bone: 'braid', f: strand(braid, 0.007), cell: 0.0072 },
            { mat: 'gold', bone: 'braid', f: any(at(0, 0.478, 0.226, turn(0.12, 0, 0, ring(0.042, 0.0105))), at(0, 0.192, 0.198, turn(0.1, 0, 0, any(rod(0.025, 0.0165, 0.006), at(0, -0.022, 0, ball(0.0145)))))), cell: 0.0064 },
            { mat: 'gold', bone: 'beard', f: twin(at(0.136, 0.622, 0.16, turn(0.1, 0, -0.2, ring(0.0135, 0.0062)))), cell: 0.0052 },
            // The helmet.
            { mat: 'iron', bone: 'head', f: bump((x, y, z) => (noise(x * 22, y * 22, z * 22) - 0.5) * 0.006, all(cap, above(0.865))), cell: 0.0115 },
            { mat: 'steel', bone: 'head', f: any(band(cap, (x, y) => y - 0.887, 0.026, 0.0125, 0.004), all(band(cap, x => x, 0.02, 0.0115, 0.004), above(0.88)), all(band(cap, (x, y, z) => z, 0.018, 0.0115, 0.004), above(0.88)), at(0, 1.088, 0, any(egg(0.034, 0.022, 0.034), at(0, 0.024, 0, egg(0.014, 0.022, 0.014)))), all(at(0, 0.838, 0.214, turn(-0.05, 0, 0, slab(poly([[-0.026, 0.05], [0.026, 0.05], [0.019, -0.03], [0.024, -0.062], [0, -0.076], [-0.024, -0.062], [-0.019, -0.03]]), 0.0095, 0.004))), front(0))), cell: 0.0078 },
            { mat: 'gold', bone: 'head', f: any(each([...oblong(16, 0.205, 0.22, 0.887, 0.5)], ball(0.0095)), twin(at(0.196, 0.903, 0, turn(0, 0, -1.35, any(rod(0.057, 0.012, 0.005), at(0, 0.014, 0, ring(0.05, 0.008))))))), cell: 0.0062 },
            { mat: 'horn', bone: 'head', f: bump((x, y, z) => Math.sin(Math.hypot(Math.abs(x) - 0.12, y - 0.86) * 150) * 0.0022, twin(tube(horn, horn.map((_, i) => 0.05 * Math.pow(1 - i / (horn.length - 1), 0.75) + 0.005), 0.012))), cell: 0.0088 },
            // Furs, a tunic, a belt.
            { mat: 'tunic', bone: 'chest', f: bump((x, y, z) => Math.sin(x * 40 + noise(x * 8, y * 5, z * 8) * 6) * 0.005 * smooth(0.3, 0.05, y) + (noise(x * 14, y * 8, z * 14) - 0.5) * 0.016, tunic), cell: 0.0135 },
            { mat: 'fur', bone: 'chest', f: locks(cloak, 0.055, 13), cell: 0.0112, error: 0.0019, sharp: 55 },
            { mat: 'leather', bone: 'chest', f: any(band(puff(0.004, tunic), (x, y) => y - 0.1, 0.03, 0.013, 0.005), all(band(puff(0.004, tunic), (x, y) => x * 0.72 - y * 0.69 + 0.16, 0.024, 0.012, 0.004), front(-0.02), below(0.4))), cell: 0.0095 },
            { mat: 'gold', bone: 'chest', f: any(at(0, 0.1, 0.193, any(face(0.044, 0.012, 0.005), at(0, 0, 0.012, hoop(0.035, 0.008)), at(0, 0, 0.012, ball(0.014)))), twin(at(0.13, 0.4, 0.2, turn(-0.2, 0.4, 0, any(face(0.032, 0.012, 0.005), at(0, 0, 0.012, ball(0.013)))))), all(bead(at(0, 0.42, 0.17, turn(1.2, 0, 0, ring(0.13, 0.001))), () => 0, 0.0075), front(0.18))), cell: 0.0064 },
            // The axe on his back.
            { mat: 'wood', bone: 'axe', f: aim([-0.02, 0.1, -0.22], [-0.33, 1.02, -0.2], at(0, 0.48, 0, rod(0.017, 0.5, 0.006))), cell: 0.0095 },
            { mat: 'steel', bone: 'axe', f: aim([-0.02, 0.1, -0.22], [-0.33, 1.02, -0.2], at(0, 0.88, 0, turn(0, 0.35, 0, any(slab(poly([[-0.02, -0.035], [0.05, -0.028], [0.12, -0.095], [0.15, -0.03], [0.155, 0.03], [0.13, 0.088], [0.05, 0.03], [-0.02, 0.035], [-0.05, 0.02], [-0.05, -0.02]]), 0.013, 0.006), rod(0.026, 0.04, 0.006))))), cell: 0.0085 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'tunic', bone: 'up' + q, f: a.sleeve([0.086, 0.075, 0.056], 0.006, 0.02, i * 6), skin: a.skin(0.05), cell: 0.0128 },
                { mat: 'leather', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.05), a.W, at(0, 0.075, 0, cone(0.067, 0.06, 0.07, 0.008))), cell: 0.0105 },
                { mat: 'gold', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.05), a.W, any(at(0, 0.014, 0, ring(0.067, 0.0075)), at(0, 0.134, 0, ring(0.061, 0.0075)), ...[0.045, 0.075, 0.105].map(y => at(0, y, 0, around(8, at(0, 0, 0.0655, ball(0.0062))))))), cell: 0.0058 },
                { mat: 'fur', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.02), a.W, (x, y, z) => { const n = noise(Math.atan2(x, z) * 7, y * 30, i * 3); return (at(0, 0.02, 0, cone(0.072, 0.078, 0.03, 0.012))(x, y, z) - (n - 0.4) * 0.03) * 0.6 }), cell: 0.0092, error: 0.0014, sharp: 55 },
                { mat: 'skin', bone: 'hand' + q, f: any(a.palm, a.thumb), cell: 0.0088 },
                { mat: 'skin', bone: 'fing' + q, f: a.fingers, cell: 0.0076 },
            ] }),
        ],
    }
}
