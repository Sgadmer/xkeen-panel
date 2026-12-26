// A little one in a knapsack with a glass dome: a travelling incubator, after the metal and glass ones of the 1890s.
// An arm folds out of it with a star for a hand: the winder of thread from Kafka's story about Odradek.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, curve, cut, each, egg, face, flat, hoop, noise, plus, poly, puff, ring, rod, slab, smooth, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const side = s => turn(0, 0, Math.PI / 2, s), above = h => (x, y) => h - y, below = h => (x, y) => y - h
export default () => {
    const L = arm('L', 1, [0.1, 0.62, 0.07], [0.72, -0.62, 0.32], 0.085, 0.075, 0.1, 1, 0.2), R = arm('R', -1, [-0.1, 0.62, 0.07], [-0.72, -0.62, 0.32], 0.085, 0.075, 0.1, 1, 0.2)
    const sack = blend(0.05, at(0, 0.27, 0, box(0.265, 0.24, 0.19, 0.09)), at(0, 0.1, 0.0, box(0.28, 0.09, 0.2, 0.07))), O = [0, 0.33, 0.7]
    // Odradek is a winder: a flat wooden star, the thread lies across it from notch to notch.
    const ray = poly(Array.from({ length: 16 }, (_, i) => { const a = (i / 16) * Math.PI * 2 + Math.PI / 2, r = i % 2 ? 0.112 : 0.208; return [Math.cos(a) * r, Math.sin(a) * r] })), rounded = (x, y) => ray(x, y) - 0.009
    const wound = k => turn(0, 0, k * Math.PI / 4 + Math.PI / 8, (x, y, z) => box(0.034 - k * 0.003, 0.118, 0.032 + k * 0.004, 0.012)(x, y, z) + Math.sin(x * 330) * 0.0016)
    return {
        floor: 0,
        bones: [['root', null, [0, 0, 0]], ['pack', 'root', [0, 0, 0]], ['kid', 'pack', [0, 0.5, 0]], ['head', 'kid', [0, 0.665, 0.02]], ['pom', 'head', [0.0, 0.93, 0.0]], ...[L, R].flatMap(a => a.bones).map(b => (b[1] === 'chest' ? [b[0], 'kid', b[2]] : b)), ['roll', 'pack', [0, 0.02, -0.16]], ['cup', 'pack', [0.29, 0.27, 0.05]], ['spool', null, O]],
        marks: { dome: [0, 0.725, 0.01], eyeL: [0.052, 0.752, 0.158], eyeR: [-0.052, 0.752, 0.158], mouth: [0, 0.713, 0.168], cheekL: [0.095, 0.722, 0.14], cheekR: [-0.095, 0.722, 0.14], gauge: [0.0, 0.27, 0.205], vent: [-0.2, 0.71, -0.12], socket: [0.2, 0.51, 0.13], palmL: L.W.map(v => +v.toFixed(4)), palmR: R.W.map(v => +v.toFixed(4)), hub: [O[0], O[1], O[2] + 0.056] },
        parts: [
            // The knapsack: canvas, a leather bottom, pockets, straps, a rim of brass for the dome.
            { mat: 'canvas', bone: 'pack', f: bump((x, y, z) => Math.sin(y * 34 + noise(x * 9, y * 9, z * 9) * 4) * 0.004, sack), cell: 0.0165, error: 0.002 },
            { mat: 'leather', bone: 'pack', f: all(puff(0.011, sack), below(0.1)), cell: 0.0155, error: 0.002 },
            { mat: 'pocket', bone: 'pack', f: any(at(0, 0.255, 0.185, box(0.135, 0.095, 0.045, 0.03)), twin(at(0.265, 0.22, 0.02, box(0.05, 0.1, 0.105, 0.035)))), cell: 0.0135, error: 0.002 },
            { mat: 'leather', bone: 'pack', f: any(all(band(sack, x => Math.abs(x) - 0.175, 0.022, 0.018, 0.006), (x, y, z) => -z - 0.02, below(0.47)), at(0, 0.34, 0.2, box(0.14, 0.026, 0.045, 0.012)), twin(at(0.267, 0.31, 0.02, box(0.055, 0.02, 0.11, 0.01)))), cell: 0.0115, error: 0.0018 },
            { mat: 'brass', bone: 'pack', f: any(at(0, 0.515, 0, flat(1, 1, 0.9, ring(0.248, 0.027))), twin(at(0.175, 0.4, 0.198, box(0.03, 0.022, 0.012, 0.005))), at(0, 0.318, 0.248, box(0.02, 0.022, 0.008, 0.004)), at(0, 0.245, 0.232, hoop(0.0, 0.0001))), cell: 0.0105, error: 0.0016 },
            // A vent like a little chimney, a lamp that keeps the place warm.
            { mat: 'brass', bone: 'pack', f: any(tube([[-0.2, 0.5, -0.12], [-0.2, 0.63, -0.12]], 0.026, 0.01), at(-0.2, 0.665, -0.12, cone(0.047, 0.012, 0.022, 0.005))), cell: 0.0105, error: 0.0016 },
            { mat: 'brass', bone: 'pack', f: at(0, 1.045, 0.0, any(rod(0.05, 0.016, 0.007), at(0, 0.03, 0, side(ring(0.0, 0.0001))), at(0, 0.02, 0, ball(0.024)))), cell: 0.0105, error: 0.0016 },
            // A rolled blanket under it, a cup on a hook.
            { mat: 'blanket', bone: 'roll', f: at(0, 0.055, -0.165, side(bump((x, y, z) => 0, rod(0.085, 0.3, 0.03)))), cell: 0.0145, error: 0.002 },
            { mat: 'stripe', bone: 'roll', f: at(0, 0.055, -0.165, any(...[-0.22, -0.15, 0.15, 0.22].map(x => at(x, 0, 0, side(rod(0.089, 0.018, 0.005)))))), cell: 0.0115, error: 0.0018 },
            { mat: 'tin', bone: 'cup', f: at(0.335, 0.16, 0.075, any(cut(rod(0.047, 0.048, 0.008), at(0, 0.03, 0, rod(0.037, 0.05))), at(0.0, 0, 0.055, turn(0, Math.PI / 2, 0, hoop(0.026, 0.008))))), cell: 0.0105, error: 0.0016 },
            // The little one: a warm suit, a knitted cap with a tuft, mittens.
            { mat: 'suit', bone: 'kid', f: blend(0.03, at(0, 0.56, 0.02, egg(0.125, 0.12, 0.105)), at(0, 0.63, 0.03, rod(0.075, 0.03, 0.02))), cell: 0.0125, error: 0.0018 },
            { mat: 'skin', bone: 'head', f: blend(0.03, at(0, 0.765, 0.015, egg(0.158, 0.138, 0.146)), twin(at(0.095, 0.722, 0.085, egg(0.056, 0.05, 0.056))), at(0, 0.736, 0.158, egg(0.017, 0.014, 0.014))), cell: 0.0115, error: 0.0014 },
            { mat: 'cap', bone: 'head', f: bump((x, y, z) => Math.sin(Math.atan2(x, z) * 16) * 0.005, all(at(0, 0.79, 0.0, egg(0.172, 0.155, 0.166)), (x, y, z) => 0.815 + z * 0.12 - y)), cell: 0.0115, error: 0.0016 },
            { mat: 'cuff', bone: 'head', f: bump((x, y, z) => Math.sin(Math.atan2(x, z) * 22) * 0.004, at(0, 0.828, 0, turn(-0.11, 0, 0, flat(1, 1.35, 0.965, ring(0.156, 0.027))))), cell: 0.0115, error: 0.0016 },
            { mat: 'cuff', bone: 'pom', f: at(0, 0.958, 0.0, (x, y, z) => ball(0.047)(x, y, z) - (noise(x * 60, y * 60, z * 60) - 0.5) * 0.02), cell: 0.0105, error: 0.002 },
            { mat: 'cap', bone: 'head', f: twin(at(0.156, 0.735, 0.01, egg(0.03, 0.062, 0.05))), cell: 0.0115, error: 0.0016 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'suit', bone: 'up' + q, f: tube([a.S, a.E, a.W], [0.045, 0.041, 0.036], 0.02), skin: a.skin(0.03), cell: 0.0105, error: 0.0016 },
                { mat: 'cuff', bone: 'hand' + q, f: aim(plus(a.W, a.d, -0.01), plus(a.W, a.d, 1), ring(0.032, 0.0125)), cell: 0.0095, error: 0.0016 },
                { mat: 'mitten', bone: 'hand' + q, f: blend(0.012, at(...plus(a.W, a.d, 0.036), egg(0.038, 0.042, 0.034)), at(...plus(plus(a.W, a.d, 0.026), [0, 0.75, 0.35], 0.04), egg(0.0145, 0.022, 0.0145))), cell: 0.0095, error: 0.0014 },
            ] }),
            // Odradek.
            { mat: 'wood', bone: 'spool', f: at(...O, slab(rounded, 0.0165, 0.006)), cell: 0.0098, error: 0.0012 },
            { mat: 'thread', bone: 'spool', f: at(...O, any(wound(0), wound(2))), cell: 0.0088, error: 0.0016 },
            { mat: 'thread2', bone: 'spool', f: at(...O, any(wound(1), wound(3))), cell: 0.0088, error: 0.0016 },
            { mat: 'rodw', bone: 'spool', f: at(...O, any(face(0.047, 0.056, 0.01), at(0, 0, -0.1, face(0.02, 0.06, 0.006)))), cell: 0.0095, error: 0.0012 },
            // The socket of the arm on the side of the knapsack.
            { mat: 'brass', bone: 'pack', f: any(at(0.2, 0.47, 0.13, rod(0.05, 0.022, 0.008)), at(0.2, 0.5, 0.13, ball(0.037))), cell: 0.0105, error: 0.0016 },
        ],
    }
}
