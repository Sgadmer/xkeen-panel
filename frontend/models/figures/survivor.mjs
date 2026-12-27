// A man who has walked for a long time: a beard with frost in it, a coat with a collar of sheepskin, a knitted cap, a pack with a blanket.
import { aim, all, any, around, at, ball, band, blend, bone, box, bump, carve, cone, curve, cut, egg, flat, noise, plus, puff, ring, rod, smooth, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y, below = h => (x, y) => y - h
/** Curls of a fleece. */
const curls = (f, k, size, seed = 0) => (x, y, z) => (f(x, y, z) - (noise(x * size + seed, y * size, z * size) - 0.4) * k - (noise(x * size * 2.3, y * size * 2.3, z * size * 2.3 + seed) - 0.5) * k * 0.5) * 0.7
export default () => {
    const L = arm('L', 1, [0.175, 0.72, 0.0], [0.42, -0.88, 0.2], 0.165, 0.15, 1.2, 1.3, 0.5), R = arm('R', -1, [-0.175, 0.72, 0.0], [-0.34, -0.92, 0.16], 0.165, 0.15, 1.2, 1.3, 0.5)
    const O = [0, 0.94, 0.02]
    // The head: a broad nose, brows; the beard is short and thick.
    const face = blend(0.03, at(...O, egg(0.118, 0.132, 0.122)), at(0, 0.928, 0.138, egg(0.024, 0.032, 0.03)), twin(at(0.05, 0.965, 0.112, egg(0.036, 0.012, 0.018))), twin(at(0.062, 0.915, 0.095, egg(0.032, 0.026, 0.026))))
    const beard = bump((x, y, z) => Math.sin(x * 120 + noise(x * 14, y * 9, z * 14) * 5) * 0.004 + (noise(x * 40, y * 16, z * 40) - 0.5) * 0.012, carve(0.02, blend(0.035, at(0, 0.862, 0.062, egg(0.104, 0.082, 0.092)), at(0, 0.812, 0.1, egg(0.062, 0.052, 0.05)), twin(at(0.1, 0.92, 0.02, egg(0.028, 0.07, 0.05)))), at(0, 0.885, 0.168, egg(0.034, 0.011, 0.04)))), lip = twin(tube([[0.004, 0.905, 0.152], [0.04, 0.897, 0.142], [0.075, 0.872, 0.112]], [0.017, 0.0185, 0.011], 0.02))
    const cap = bump((x, y, z) => Math.sin(Math.atan2(x, z) * 17) * 0.0045, all(at(0, 0.985, -0.005, egg(0.134, 0.142, 0.138)), above(0.99))), cuff = bump((x, y, z) => Math.sin(Math.atan2(x, z) * 21) * 0.0045, at(0, 1.01, 0, turn(-0.08, 0, 0, flat(1, 1.5, 1.02, ring(0.127, 0.0225)))))
    // The coat: broad above, a belt, skirts to the knee.
    const coat = blend(0.05, at(0, 0.64, 0, egg(0.2, 0.17, 0.142)), at(0, 0.5, 0, egg(0.182, 0.18, 0.142)), twin(at(0.15, 0.71, 0, ball(0.082))), at(0, 0.385, 0, flat(1, 1, 0.8, cone(0.218, 0.178, 0.085, 0.02))))
    const leg = s => tube([[s * 0.08, 0.36, 0], [s * 0.092, 0.22, 0.018], [s * 0.094, 0.08, 0]], [0.078, 0.068, 0.062], 0.02), boot = s => blend(0.02, at(s * 0.095, 0.085, 0, rod(0.066, 0.07, 0.02)), at(s * 0.1, 0.042, 0.052, egg(0.064, 0.05, 0.098)))
    const side = s => turn(0, 0, Math.PI / 2, s)
    return {
        floor: 0,
        bones: [['root', null, [0, 0, 0]], ['legL', 'root', [0.08, 0.36, 0]], ['legR', 'root', [-0.08, 0.36, 0]], ['chest', 'root', [0, 0.42, 0]], ['head', 'chest', [0, 0.82, 0]], ['pack', 'chest', [0, 0.62, -0.14]], ...L.bones, ...R.bones],
        marks: { ...L.marks, ...R.marks, eyeL: [0.046, 0.945, 0.136], eyeR: [-0.046, 0.945, 0.136], mouth: [0, 0.885, 0.16], neck: [-0.09, 0.8, 0.05] },
        parts: [
            { mat: 'skin', bone: 'head', f: face, cell: 0.0098, error: 0.0014 },
            { mat: 'beard', bone: 'head', f: beard, cell: 0.0095, error: 0.0016 }, { mat: 'beard', bone: 'head', f: lip, cell: 0.0085, error: 0.0014 },
            { mat: 'beard', bone: 'head', f: twin(at(0.05, 0.974, 0.118, turn(0, 0.35, -0.12, egg(0.031, 0.0105, 0.014)))), cell: 0.0078, error: 0.0014 },
            { mat: 'frost', bone: 'head', f: any(at(0, 0.775, 0.112, egg(0.034, 0.017, 0.03)), twin(at(0.052, 0.8, 0.098, egg(0.018, 0.017, 0.022)))), cell: 0.0082, error: 0.0014 },
            { mat: 'cap', bone: 'head', f: cap, cell: 0.0105, error: 0.0016 }, { mat: 'cuff', bone: 'head', f: cuff, cell: 0.0105, error: 0.0016 },
            { mat: 'coat', bone: 'chest', f: bump((x, y, z) => Math.sin(y * 42 + noise(x * 9, y * 6, z * 9) * 5) * 0.004 + (noise(x * 12, y * 9, z * 12) - 0.5) * 0.012, coat), cell: 0.0128, error: 0.0018 },
            { mat: 'fleece', bone: 'chest', f: curls(at(0, 0.795, 0.005, turn(0.16, 0, 0, flat(1, 1, 0.94, ring(0.128, 0.058)))), 0.05, 26, 3), cell: 0.0108, error: 0.0018, sharp: 50 },
            { mat: 'fleece', bone: 'chest', f: curls(all(band(puff(0.004, coat), x => x, 0.02, 0.016, 0.006), (x, y, z) => -z, below(0.76)), 0.02, 34, 8), cell: 0.0098, error: 0.0018 },
            { mat: 'fleece', bone: 'chest', f: curls(at(0, 0.305, 0, flat(1, 1, 0.8, ring(0.212, 0.022))), 0.024, 30, 5), cell: 0.0108, error: 0.0018, sharp: 50 },
            { mat: 'leather', bone: 'chest', f: any(band(puff(0.004, coat), (x, y) => y - 0.475, 0.021, 0.014, 0.004), all(any(...[-1, 1].map(s => band(puff(0.004, coat), (x, y) => x - s * 0.105 - (y - 0.6) * s * -0.1, 0.0165, 0.013, 0.004))), (x, y, z) => -z - 0.02, above(0.475))), cell: 0.0095, error: 0.0016 },
            { mat: 'brass', bone: 'chest', f: at(0, 0.475, 0.146, box(0.026, 0.022, 0.012, 0.005)), cell: 0.0082, error: 0.0014 },
            { mat: 'pocket', bone: 'chest', f: twin(at(0.115, 0.565, 0.112, turn(-0.1, 0.55, 0, any(box(0.04, 0.036, 0.018, 0.008), at(0, 0.028, 0.008, box(0.043, 0.014, 0.014, 0.005)))))), cell: 0.0098, error: 0.0016 },
            // The pack, a blanket rolled on top of it.
            { mat: 'canvas', bone: 'pack', f: blend(0.02, at(0, 0.6, -0.215, box(0.15, 0.17, 0.082, 0.045)), at(0, 0.51, -0.3, box(0.09, 0.062, 0.03, 0.02)), twin(at(0.16, 0.55, -0.21, box(0.035, 0.085, 0.055, 0.02)))), cell: 0.0125, error: 0.0018 },
            { mat: 'leather', bone: 'pack', f: any(...[-0.07, 0.07].map(x => at(x, 0.6, -0.215, box(0.0125, 0.178, 0.09, 0.04)))), cell: 0.0105, error: 0.0016 },
            { mat: 'roll', bone: 'pack', f: at(0, 0.815, -0.205, side(bump((x, y, z) => Math.sin(Math.atan2(x, z) * 2 + Math.hypot(x, z) * 90) * 0.002, rod(0.066, 0.2, 0.02)))), cell: 0.0118, error: 0.0018 },
            { mat: 'leather', bone: 'pack', f: at(0, 0.815, -0.205, any(...[-0.11, 0.11].map(x => at(x, 0, 0, side(rod(0.0705, 0.0125, 0.004)))))), cell: 0.0098, error: 0.0016 },
            ...[1, -1].flatMap(s => { const q = s > 0 ? 'L' : 'R'; return [
                { mat: 'trousers', bone: 'leg' + q, f: bump((x, y, z) => Math.sin(y * 60 + noise(x * 12, y * 8, z * 12) * 4) * 0.004, leg(s)), cell: 0.0115, error: 0.0018 },
                { mat: 'boot', bone: 'leg' + q, f: boot(s), cell: 0.0105, error: 0.0016 }, { mat: 'fleece', bone: 'leg' + q, f: curls(at(s * 0.095, 0.158, 0, ring(0.062, 0.021)), 0.022, 32, s), cell: 0.0098, error: 0.0018, sharp: 50 },
            ] }),
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'coat', bone: 'up' + q, f: a.sleeve([0.074, 0.066, 0.058], 0.005, 0.016, i * 6), skin: a.skin(0.045), cell: 0.0115, error: 0.0018 },
                { mat: 'fleece', bone: 'fore' + q, f: aim(plus(a.W, a.d, -0.02), plus(a.W, a.d, 1), curls(ring(0.052, 0.022), 0.022, 34, i)), cell: 0.0098, error: 0.0018, sharp: 50 },
                { mat: 'glove', bone: 'hand' + q, f: any(a.palm, a.thumb), cell: 0.0098, error: 0.0016 }, { mat: 'glove', bone: 'fing' + q, f: a.fingers, cell: 0.0092, error: 0.0016 },
            ] }),
        ],
    }
}
