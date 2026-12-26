// A smith without a body: German armour of about 1485 with the fire of the forge inside.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, clamp, cone, curve, cut, each, egg, face, flat, hoop, lathe, noise, oblong, oval, plate, plus, poly, puff, ring, rod, shell, slab, smooth, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

/** A solid with a sharp fold down the middle of its front, like the bow of a ship. */
const keel = (k, s) => (x, y, z) => s(x, y, z + (z > -0.02 ? Math.abs(x) * k : 0)) * 0.88
const above = h => (x, y) => h - y
const below = h => (x, y) => y - h
const front = d => (x, y, z) => d - z

export default () => {
    const L = arm('L', 1, [0.31, 0.43, 0], [0.55, -0.83, 0.05], 0.225, 0.215, 1.25, 1.25, 0.6), R = arm('R', -1, [-0.31, 0.43, 0], [-0.48, -0.87, 0.06], 0.225, 0.215, 1.25, 1.25, 0.6)
    const O = [0, 0.86, 0], skull = at(...O, blend(0.05, egg(0.196, 0.222, 0.232), at(0, -0.07, -0.13, egg(0.15, 0.1, 0.17))))
    const comb = at(0, 0.86, -0.02, (x, y, z) => Math.max(Math.hypot(z * 0.92, y) - 0.254, Math.abs(x) - 0.004 - (0.254 - Math.hypot(z * 0.92, y)) * 0.55, -y - 0.02) * 0.8)
    const visor = any(keel(0.5, at(0, 0.86, 0.012, egg(0.218, 0.232, 0.262))), puff(0.02, skull))
    // Everything is solid: the slit and the breaths are pockets, and the fire is at the bottom of them.
    const slit = keel(0.5, (x, y, z) => Math.max(Math.abs(y - 0.885) - 0.0125, Math.abs(x) - 0.165, 0.1 - z)), breaths = twin(any(...[0, 1, 2, 3, 4].map(i => at(0.036 + i * 0.026, 0.79 - i * 0.004, 0.2, turn(0, 0, 0.32, box(0.0066, 0.034, 0.12, 0.003))))))
    const bib = keel(0.42, at(0, 0.6, 0.02, egg(0.205, 0.2, 0.225))), chestLine = (q, y) => poly([[0, 0.62], [0.13, 0.58], [0.235, 0.5], [0.29, 0.38], [0.288, 0.28], [0.25, 0.14], [0.215, 0.04], [0.225, -0.02], [0, -0.02]])(q, y)
    const torso = keel(0.2, flat(1, 1, 0.76, lathe(chestLine))), flute = (x, y, z) => { const a = Math.atan2(x, y + 0.16); return Math.sin(a * 30) * 0.0042 * smooth(0.0, 0.1, z) * smooth(0.5, 0.36, y) }
    const plackart = puff(0.013, torso), tip = (x, y) => y - (0.33 - Math.abs(x) * 0.95)
    // A round plate with ribs on the shoulder, narrow plates under it go down the arm.
    const cap = egg(0.163, 0.152, 0.172), ribs = (x, y, z) => Math.sin(Math.atan2(z, y + 0.06) * 17) * 0.0036 * smooth(0.02, 0.09, y)
    const shoulder = s => at(s * 0.315, 0.485, 0, bump(ribs, all(cut(cap, puff(-0.026, cap)), (x, y) => -y - 0.035 + s * x * 0.3)))
    const lames = a => aim(a.S, a.E, any(...[0, 1, 2].map(i => at(0, 0.092 + i * 0.036, 0, cone(0.104 - i * 0.012, 0.116 - i * 0.012, 0.028, 0.005)))))
    const elbowAt = a => plus(a.E, a.d, 0.0), wing = (a, s) => aim(a.E, plus(a.E, a.d, 1), at(s * 0.052, 0, 0, turn(0, 0, Math.PI / 2, any(flat(1, 1, 1, egg(0.066, 0.02, 0.082)), at(0, 0.018, 0, ball(0.017))))))
    const anvil = [0.62, 0.06, 0.08]
    const block = at(...anvil, any(slab(poly([[-0.17, 0.13], [0.13, 0.13], [0.255, 0.112], [0.265, 0.1], [0.14, 0.066], [0.06, 0.03], [0.055, -0.06], [0.11, -0.12], [0.11, -0.2], [-0.12, -0.2], [-0.12, -0.12], [-0.062, -0.06], [-0.066, 0.03], [-0.15, 0.06], [-0.17, 0.078]]), 0.075, 0.01)))
    const shaft = plus(L.W, L.d, 0.06)
    return {
        bones: [['root', null, [0, 0, 0]], ['chest', 'root', [0, 0.05, 0]], ['head', 'chest', [0, 0.66, 0]], ['visor', 'head', [0, 0.88, 0]], ['cape', 'chest', [0, 0.5, -0.16]], ['hem', 'cape', [0, 0.2, -0.24]], ...L.bones, ...R.bones, ['hammer', 'handL', shaft], ['anvil', null, anvil], ['bar', null, [0.6, 0.21, 0.08]]],
        marks: { ...L.marks, ...R.marks, slit: [0, 0.885, 0.23] },
        parts: [
            // The fire.
            { mat: 'fire', bone: 'visor', f: all(puff(-0.017, visor), front(0.02), above(0.74), below(0.93)), cell: 0.014, open: true },
            // The helmet: a skull with a comb, a visor like a bow, a tail over the neck.
            { mat: 'steel', bone: 'head', f: any(all(skull, above(0.71)), all(comb, above(0.9))), cell: 0.0125 },
            { mat: 'steel', bone: 'visor', f: cut(all(visor, front(-0.02), above(0.7), below(0.965)), slit, breaths), cell: 0.0088 },
            { mat: 'gold', bone: 'visor', f: any(all(any(bead(puff(0.001, visor), above(0.9135), 0.0068), bead(puff(0.001, visor), above(0.8565), 0.0068), bead(puff(-0.004, visor), above(0.965), 0.0075)), front(0.0)), twin(at(0.212, 0.885, -0.005, turn(0, 0, Math.PI / 2, any(rod(0.034, 0.012, 0.005), at(0, -0.014, 0, ball(0.017))))))), cell: 0.0062 },
            { mat: 'steel', bone: 'chest', f: all(any(...[0, 1, 2].map(i => all(puff(i * 0.012 + 0.004, bib), above(0.655 - i * 0.056), below(0.728 - i * 0.056)))), (x, y, z) => -z - 0.1), cell: 0.0115 },
            { mat: 'gold', bone: 'chest', f: all(any(...[0, 1, 2].map(i => bead(puff(i * 0.012 + 0.002, bib), above(0.728 - i * 0.056), 0.0058))), (x, y, z) => -z - 0.09), cell: 0.0062 },
            // The breastplate: thin ribs run from the waist, a second plate rises to a point.
            { mat: 'steel', bone: 'chest', f: bump(flute, torso), cell: 0.0105 },
            { mat: 'steel', bone: 'chest', f: all(plackart, tip, above(0.0)), cell: 0.0115 },
            { mat: 'gold', bone: 'chest', f: all(bead(puff(0.011, torso), (x, y) => tip(x, y) * 0.72, 0.0085), (x, y, z) => -z - 0.02), cell: 0.0068 },
            { mat: 'steel', bone: 'chest', f: any(...[0, 1, 2].map(i => at(0, -0.012 - i * 0.05, 0, flat(1, 1, 0.8, cone(0.268 + i * 0.024, 0.238 + i * 0.022, 0.033, 0.006))))), cell: 0.0125 },
            { mat: 'gold', bone: 'chest', f: any(...[0, 1, 2].map(i => at(0, -0.044 - i * 0.05, 0, flat(1, 1, 0.8, ring(0.27 + i * 0.024, 0.0062))))), cell: 0.0072 },
            { mat: 'leather', bone: 'chest', f: at(0, 0.035, 0, flat(1, 1, 0.8, ring(0.236, 0.02))), cell: 0.013 },
            // Shoulders.
            { mat: 'steel', bone: 'upL', f: shoulder(1), cell: 0.009 }, { mat: 'steel', bone: 'upR', f: shoulder(-1), cell: 0.009 },
            { mat: 'steel', bone: 'upL', f: lames(L), cell: 0.0085 }, { mat: 'steel', bone: 'upR', f: lames(R), cell: 0.0085 },
            { mat: 'gold', bone: 'upL', f: at(0.315, 0.485, 0, any(bead(puff(-0.004, cap), (x, y) => (-y - 0.035 + x * 0.3) * 0.96, 0.0098), at(0, 0.156, 0, ball(0.016)))), cell: 0.007 },
            { mat: 'gold', bone: 'upR', f: at(-0.315, 0.485, 0, any(bead(puff(-0.004, cap), (x, y) => (-y - 0.035 - x * 0.3) * 0.96, 0.0098), at(0, 0.156, 0, ball(0.016)))), cell: 0.007 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i], s = i ? -1 : 1, u = t => plus(a.S, a.d, t); return [
                { mat: 'mail', bone: 'up' + q, f: bump((x, y, z) => Math.sin(x * 260) * Math.sin(y * 260) * 0.0016, tube([u(0.02), a.E, plus(a.E, a.d, 0.1)], 0.052, 0.01)), skin: a.skin(0.035), cell: 0.012 },
                { mat: 'steel', bone: 'up' + q, f: aim(u(0.07), u(0.2), at(0, 0.055, 0, cut(cone(0.074, 0.066, 0.062, 0.008), rod(0.052, 0.2)))), cell: 0.0105 },
                { mat: 'steel', bone: 'fore' + q, f: any(at(...elbowAt(a), egg(0.071, 0.071, 0.071)), wing(a, s)), cell: 0.0095 },
                { mat: 'steel', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.06), a.W, any(at(0, 0.03, 0, cone(0.062, 0.056, 0.045, 0.006)), at(0, 0.108, 0, cone(0.05, 0.078, 0.05, 0.006)))), cell: 0.0095 },
                { mat: 'gold', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.06), a.W, any(at(0, 0.158, 0, ring(0.081, 0.0085)), at(0, 0.07, 0, ring(0.059, 0.007)))), cell: 0.0072 },
                { mat: 'steel', bone: 'hand' + q, f: any(blend(0.01, a.palm, at(...plus(a.W, a.d, 0.02), ball(0.044))), a.thumb), cell: 0.0088 },
                { mat: 'steel', bone: 'fing' + q, f: a.fingers, cell: 0.0076 },
            ] }),
            // A short cloak.
            { mat: 'cloth', bone: 'cape', f: (() => { const wave = (x, y) => Math.sin(x * 34 + y * 3) * 0.018 * smooth(0.55, 0.2, y); return (x, y, z) => { const w = 0.27 + (0.55 - y) * 0.13, c = -0.17 - (0.55 - y) * 0.16 + x * x * 0.7 + wave(x, y); return Math.max(Math.abs(z - c) - 0.009, Math.abs(x) - w, y - 0.56, 0.02 - y) * 0.62 } })(), skin: (x, y) => ['cape', 'hem', smooth(0.42, 0.1, y)], cell: 0.0125 },
            // His tools.
            { mat: 'wood', bone: 'hammer', f: at(...shaft, turn(0, 0, 0, bone([0, 0, -0.1], [0, 0, 0.27], 0.0135, 0.016))), cell: 0.0088 },
            { mat: 'iron', bone: 'hammer', f: at(shaft[0], shaft[1], shaft[2] + 0.25, any(cut(box(0.046, 0.086, 0.046, 0.012), twin(at(0.07, 0, 0, turn(0, 0, 0.78, box(0.03, 0.03, 0.1))))), at(0, 0.086, 0, rod(0.043, 0.012, 0.005)), at(0, -0.086, 0, rod(0.043, 0.012, 0.005)))), cell: 0.0082 },
            { mat: 'gold', bone: 'hammer', f: at(...shaft, any(at(0, 0, 0.196, hoop(0.021, 0.008)), at(0, 0, -0.1, ball(0.02)))), cell: 0.0072 },
            { mat: 'iron', bone: 'anvil', f: block, cell: 0.0115 },
            { mat: 'hot', bone: 'bar', f: at(0.6, 0.208, 0.08, box(0.095, 0.0175, 0.034, 0.006)), cell: 0.0095, open: true },
        ],
    }
}
