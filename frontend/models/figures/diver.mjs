// A postmaster in a copper diving suit: helmets of the 1880s, a gauge on the chest, a wheel to turn.
import { all, any, aim, around, at, ball, blend, bone, box, bump, carve, curve, cut, each, egg, face, flat, hoop, noise, oblong, oval, plus, ring, rod, shell, slab, poly, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const HEAD = [0, 0.8, 0]
/** A window of the helmet: looks along +z from the origin. */
const port = r => ({
    rim: any(cut(face(r * 1.36, 0.03, 0.01), face(r, 0.09)), at(0, 0, 0.028, hoop(r * 1.07, 0.013))),
    bolts: at(0, 0, 0.03, each(Array.from({ length: 8 }, (_, i) => [Math.cos(i * 0.785 + 0.39) * r * 1.25, Math.sin(i * 0.785 + 0.39) * r * 1.25, 0]), egg(0.0135, 0.0135, 0.012))),
})
const looking = (yaw, pitch, out, s) => at(...HEAD, turn(-pitch, yaw, 0, at(0, 0, out, s)))
const SIDES = [1.2, -1.2]

export default () => {
    const L = arm('L', 1, [0.3, 0.37, 0], [0.58, -0.81, 0.06], 0.225, 0.225, 1.3, 1.3, 0.5), R = arm('R', -1, [-0.3, 0.37, 0], [-0.5, -0.86, 0.06], 0.225, 0.225, 1.3, 1.3, 0.5)
    const front = port(0.096), side = port(0.058), top = port(0.045), wheel = [0.56, 0.33, 0.2]
    const bonnet = cut(at(...HEAD, blend(0.06, egg(0.262, 0.272, 0.262), at(0, -0.12, 0, rod(0.232, 0.1, 0.04)))), at(0, 0.45, 0, box(0.5, 0.15, 0.5)), looking(0, 0, 0.3, face(0.098, 0.12)), looking(0, 0.98, 0.3, face(0.046, 0.08)), ...SIDES.map(a => looking(a, 0.02, 0.3, face(0.06, 0.08))))
    const plateOf = all(at(0, 0.375, 0, egg(0.385, 0.215, 0.275)), at(0, 0.5, 0, box(0.36, 0.165, 0.28, 0.12)))
    const strap = twin(at(0.15, 0, 0, box(0.02, 0.4, 0.4, 0.006)))
    return {
        bones: [['root', null, [0, 0, 0]], ['chest', 'root', [0, 0.1, 0]], ['head', 'chest', [0, 0.58, 0]], ['vane', 'head', [0, 1.13, -0.02]], ...L.bones, ...R.bones, ['wheel', null, wheel], ['stand', null, [0.56, 0, 0]]],
        marks: { ...L.marks, ...R.marks },
        parts: [
            { mat: 'suit', bone: 'chest', f: bump((x, y, z) => (noise(x * 13, y * 8, z * 13) - 0.5) * 0.034 + Math.sin(y * 46 + noise(x * 9, y * 9, z * 9) * 6) * 0.004, blend(0.09, at(0, 0.08, 0, egg(0.292, 0.4, 0.215)), twin(at(0.24, 0.35, 0, ball(0.12))))), cell: 0.016 },
            { mat: 'copper', bone: 'chest', f: carve(0.02, plateOf, at(0, 0.375, 0, egg(0.35, 0.18, 0.24))), cell: 0.015 },
            { mat: 'brass', bone: 'chest', f: any(at(0, 0.372, 0, oval(0.352, 0.246, 0.017)), at(0, 0.565, 0, ring(0.226, 0.026)), at(0, 0.6, 0, ring(0.236, 0.017)), each(oblong(14, 0.232, 0.232, 0.565, 0.5), box(0.02, 0.022, 0.02, 0.006))), cell: 0.0095 },
            { mat: 'brass', bone: 'chest', f: each(oblong(12, 0.368, 0.262, 0.388, 0.5), any(egg(0.018, 0.017, 0.018), box(0.03, 0.007, 0.007, 0.003))), cell: 0.0065 },
            // The gauge on the chest.
            { mat: 'brass', bone: 'chest', f: at(0, 0.41, 0.262, turn(-0.22, 0, 0, any(cut(face(0.092, 0.028, 0.01), at(0, 0, 0.03, face(0.074, 0.03))), at(0, 0, 0.02, hoop(0.083, 0.01)), at(0, 0.1, 0, rod(0.016, 0.018, 0.004))))), cell: 0.0072 },
            { mat: 'dial', bone: 'chest', f: at(0, 0.41, 0.262, turn(-0.22, 0, 0, at(0, 0, 0.006, face(0.078, 0.008)))), cell: 0.011 },
            { mat: 'lens', bone: 'chest', f: at(0, 0.41, 0.262, turn(-0.22, 0, 0, at(0, 0, 0.012, egg(0.076, 0.076, 0.016)))), cell: 0.012, open: true },
            // Leather over the shoulders, a belt, a bag for the letters.
            { mat: 'leather', bone: 'chest', f: any(all(strap, shell(0.012, at(0, 0.08, 0, egg(0.302, 0.41, 0.225))), at(0, 0.18, 0, box(1, 0.17, 1))), at(0, 0.07, 0, all(oval(0.312, 0.23, 0.03), box(1, 0.026, 1)))), cell: 0.011 },
            { mat: 'brass', bone: 'chest', f: any(at(0, 0.07, 0.25, cut(box(0.055, 0.044, 0.014, 0.008), box(0.031, 0.022, 0.05))), twin(at(0.148, 0.245, 0.222, turn(-0.1, 0.4, 0, cut(box(0.03, 0.022, 0.009, 0.005), box(0.016, 0.01, 0.04)))))), cell: 0.0075 },
            // The helmet.
            { mat: 'copper', bone: 'head', f: bump((x, y, z) => (noise(x * 7, y * 7, z * 7) - 0.5) * 0.007, bonnet), cell: 0.0125 },
            { mat: 'brass', bone: 'head', f: any(at(0, 0.638, 0, ring(0.248, 0.022)), looking(0, 0, 0.247, front.rim), looking(0, 0, 0.247, front.bolts), looking(0, 0.98, 0.247, top.rim), looking(0, 0.98, 0.247, top.bolts)), cell: 0.0072 },
            { mat: 'brass', bone: 'head', f: any(...SIDES.flatMap(a => [looking(a, 0.02, 0.247, side.rim), looking(a, 0.02, 0.247, side.bolts), looking(a, 0.02, 0.27, any(...[-0.03, 0, 0.03].map(x => at(x, 0, 0, bone([0, -0.056, 0], [0, 0.056, 0], 0.0075))), ...[-0.022, 0.022].map(y => at(0, y, 0, bone([-0.054, 0, 0], [0.054, 0, 0], 0.0068)))))])), cell: 0.0072 },
            { mat: 'dark', bone: 'head', f: any(...SIDES.map(a => looking(a, 0.02, 0.2, face(0.072, 0.012))), looking(0, 0.98, 0.2, face(0.058, 0.012))), cell: 0.014 },
            { mat: 'eyes', bone: 'head', f: looking(0, 0, 0.196, face(0.112, 0.012)), cell: 0.018 },
            { mat: 'lens', bone: 'head', f: any(looking(0, 0, 0.25, egg(0.099, 0.099, 0.034)), looking(0, 0.98, 0.25, egg(0.047, 0.047, 0.02))), cell: 0.012, open: true },
            // A hose, a valve, a wind gauge on the crown.
            { mat: 'rubber', bone: 'head', f: bump((x, y, z) => Math.sin((y - x * 0.6) * 190) * 0.0034, tube(curve([[-0.13, 0.86, -0.22], [-0.27, 0.87, -0.3], [-0.36, 0.68, -0.3], [-0.33, 0.3, -0.26]], 6), 0.036, 0.01)), cell: 0.0105 },
            { mat: 'brass', bone: 'head', f: any(aim([-0.12, 0.86, -0.19], [-0.22, 0.87, -0.28], rod(0.048, 0.034, 0.008)), at(0.13, 1.0, -0.12, turn(0.3, 0, -0.5, any(rod(0.03, 0.05, 0.006), at(0, 0.06, 0, rod(0.044, 0.011, 0.005))))), at(0, 1.075, -0.02, any(rod(0.036, 0.016, 0.006), at(0, 0.03, 0, rod(0.012, 0.04))))), cell: 0.0075 },
            { mat: 'brass', bone: 'vane', f: at(0, 1.13, -0.02, any(egg(0.022, 0.018, 0.022), around(3, at(0, 0, 0.055, box(0.0065, 0.0065, 0.052, 0.003))))), cell: 0.007 },
            { mat: 'copper', bone: 'vane', f: at(0, 1.13, -0.02, around(3, at(0, 0, 0.122, cut(all(ball(0.04), (x, y, z) => x), at(0.002, 0, 0, ball(0.03)))))), cell: 0.0062 },
            // Arms.
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'suit', bone: 'up' + q, f: a.sleeve([0.09, 0.08, 0.064], 0.006, 0.022, i * 7), skin: a.skin(0.05), cell: 0.0135 },
                { mat: 'brass', bone: 'fore' + q, f: aim(plus(a.W, a.d, -0.03), a.W, any(cut(rod(0.078, 0.022, 0.008), rod(0.056, 0.05)), at(0, 0.028, 0, ring(0.069, 0.012)), at(0, -0.024, 0, ring(0.073, 0.009)))), cell: 0.0075 },
                { mat: 'leather', bone: 'hand' + q, f: any(blend(0.02, a.palm, aim(plus(a.W, a.d, -0.01), a.W, rod(0.05, 0.02, 0.012))), a.thumb), cell: 0.0095 },
                { mat: 'leather', bone: 'fing' + q, f: a.fingers, cell: 0.0082 },
            ] }),
            // A valve on a pipe.
            { mat: 'red', bone: 'wheel', f: at(...wheel, any(hoop(0.112, 0.0175), ...[0, 1, 2, 3, 4].map(i => turn(0, 0, i * 1.2566, bone([0, 0, 0], [0, 0.11, 0], 0.0115, 0.0095))), face(0.032, 0.02, 0.008))), cell: 0.0078 },
            { mat: 'brass', bone: 'stand', f: any(bone([0.56, 0.33, 0.17], [0.56, 0.33, 0.06], 0.018), at(0.56, 0.33, 0.06, ball(0.054)), at(0.56, 0.33, 0.216, face(0.018, 0.016, 0.005)), at(0.56, 0.255, 0.04, rod(0.052, 0.017, 0.006)), at(0.56, 0.04, 0.04, rod(0.052, 0.017, 0.006))), cell: 0.0085 },
            { mat: 'copper', bone: 'stand', f: at(0.56, 0.08, 0.04, rod(0.034, 0.22)), cell: 0.012 },
        ],
    }
}
