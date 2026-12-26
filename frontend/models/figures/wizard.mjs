// An old wizard: a robe to the ground, a beard to the belt, a crooked hat with stars, a staff with a crystal.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, curve, cut, each, egg, face, flat, hoop, lathe, noise, oblong, plus, poly, puff, ring, rod, slab, smooth, strands, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y, front = d => (x, y, z) => d - z
export default () => {
    const L = arm('L', 1, [0.17, 0.56, 0.0], [0.5, -0.85, 0.12], 0.175, 0.165, 1.35, 1.35, 0.5), R = arm('R', -1, [-0.17, 0.56, 0.0], [-0.35, -0.9, 0.24], 0.175, 0.165, 1.35, 1.35, 0.5)
    const profile = poly([[-0.33, 0], [0.33, 0], [0.31, 0.03], [0.235, 0.2], [0.185, 0.38], [0.185, 0.5], [0.15, 0.6], [0.06, 0.66], [-0.06, 0.66]]), robe = bump((x, y, z) => Math.sin(Math.atan2(x, z) * 9 + Math.sin(y * 9) * 0.5) * 0.02 * smooth(0.42, 0.05, y), flat(1, 1, 0.86, lathe(profile)))
    const shawl = bump((x, y, z) => Math.sin(Math.atan2(x, z) * 12) * 0.006, flat(1, 1, 0.9, at(0, 0.565, 0, cone(0.25, 0.1, 0.075, 0.015))))
    const sway = y => { const t = Math.max(0, (y - 0.93) / 0.42); return -0.03 * t + 0.2 * Math.pow(t, 2.3) }, back = y => { const t = Math.max(0, (y - 0.93) / 0.42); return -0.07 * t }
    const cap = (x, y, z) => { const t = (y - 0.9) / 0.44, r = 0.168 * Math.pow(Math.max(0, 1 - t), 0.86) + 0.012 + Math.sin(y * 62) * 0.0055 * smooth(0.05, 0.3, t); return Math.max(Math.hypot(x - sway(y), z - back(y) - 0.0) - r, 0.9 - y, y - 1.35) * 0.72 }
    const tip = at(sway(1.33) + 0.045, 1.315, back(1.33), turn(0, 0, -1.9, cone(0.034, 0.012, 0.055, 0.01)))
    const brim = (x, y, z) => { const q = Math.hypot(x, z), h = 0.912 + Math.sin(Math.atan2(x, z) * 2 + 0.6) * 0.018 * (q / 0.3) - q * 0.09 + Math.max(0, z) * 0.17; return Math.max(Math.abs(y - h) - 0.016, q - 0.315) * 0.85 }
    const star = poly(Array.from({ length: 10 }, (_, i) => { const a = (i / 10) * Math.PI * 2 + Math.PI / 2, r = i % 2 ? 0.0165 : 0.04; return [Math.cos(a) * r, Math.sin(a) * r] }))
    const starOn = (a, y, k = 1) => { const t = (y - 0.9) / 0.44, r = 0.168 * Math.pow(1 - t, 0.86) + 0.012; return at(sway(y) + Math.sin(a) * r, y, back(y) + Math.cos(a) * r, turn(-0.36, a, 0, slab((x, q) => star(x / k, q / k) * k, 0.014, 0.003))) }
    const beard = strands(curve([[0, 0.72, 0.09], [0.0, 0.6, 0.16], [0.012, 0.46, 0.185], [-0.01, 0.33, 0.19], [0.015, 0.22, 0.195]], 5), [0.1, 0.108, 0.112, 0.112, 0.11, 0.108, 0.105, 0.1, 0.095, 0.09, 0.084, 0.077, 0.069, 0.06, 0.05, 0.041, 0.033, 0.026, 0.019, 0.012, 0.006], { n: 9, deep: 0.16, wind: 0.5, k: 0.03 })
    const G = L.marks.palmL, wood = strands(curve([plus(G, [0, 0, 1], -0.36), plus(G, [0.008, 0, 1], -0.12), plus(G, [-0.006, 0, 1], 0.16), plus(G, [0.01, 0, 1], 0.4)], 5), Array(16).fill(0).map((_, i) => 0.017 + 0.0035 * Math.sin(i * 1.9) + (i > 12 ? 0.004 * (i - 12) : 0)), { n: 3, deep: 0.2, wind: 5 })
    const claw = k => { const a = (k / 4) * Math.PI * 2 + 0.4, r = d => plus(G, [Math.cos(a) * d, Math.sin(a) * d, 0], 1); return tube([plus(r(0.012), [0, 0, 0.4]), plus(r(0.056), [0, 0, 0.445]), plus(r(0.058), [0, 0, 0.5]), plus(r(0.03), [0, 0, 0.555])], [0.016, 0.0145, 0.011, 0.006], 0.01) }
    return {
        floor: 0,
        bones: [['root', null, [0, 0, 0]], ['body', 'root', [0, 0.05, 0]], ['head', 'body', [0, 0.66, 0.02]], ['hat', 'head', [0, 0.9, 0]], ['tip', 'hat', [0, 1.14, 0]], ['beard', 'head', [0, 0.64, 0.12]], ['beard2', 'beard', [0, 0.42, 0.18]], ...L.bones.map(b => (b[1] === 'chest' ? [b[0], 'body', b[2]] : b)), ...R.bones.map(b => (b[1] === 'chest' ? [b[0], 'body', b[2]] : b)), ['staff', 'handL', G]],
        marks: { ...L.marks, ...R.marks, orb: plus(G, [0, 0, 1], 0.495), eyeL: [0.052, 0.79, 0.142], eyeR: [-0.052, 0.79, 0.142] },
        parts: [
            { mat: 'robe', bone: 'body', f: robe, cell: 0.0175, error: 0.002 },
            { mat: 'gold', bone: 'body', f: bump((x, y, z) => 0, flat(1, 1, 0.86, (x, y, z) => Math.hypot(Math.hypot(x, z) - 0.322 - Math.sin(Math.atan2(x, z) * 9) * -0.02, y - 0.022) - 0.02)), cell: 0.012, error: 0.0018 },
            { mat: 'shawl', bone: 'body', f: shawl, cell: 0.014, error: 0.0018 },
            { mat: 'gold', bone: 'body', f: flat(1, 1, 0.9, at(0, 0.494, 0, ring(0.248, 0.0125))), cell: 0.011, error: 0.0018 },
            { mat: 'gold', bone: 'body', f: any(at(0, 0.37, 0, flat(1, 1, 0.86, ring(0.195, 0.019))), bone([0.09, 0.36, 0.165], [0.1, 0.16, 0.215], 0.0135), at(0.1, 0.145, 0.218, egg(0.02, 0.03, 0.02))), cell: 0.0115, error: 0.0018 },
            { mat: 'leather', bone: 'body', f: at(-0.14, 0.32, 0.125, turn(0, -0.8, 0, any(box(0.055, 0.056, 0.034, 0.02), at(0, 0.035, 0.018, box(0.057, 0.024, 0.024, 0.01))))), cell: 0.0115, error: 0.0018 },
            { mat: 'skin', bone: 'head', f: blend(0.03, at(0, 0.775, 0.03, egg(0.125, 0.13, 0.122)), at(0, 0.745, 0.165, egg(0.034, 0.036, 0.04)), twin(at(0.125, 0.77, 0.02, egg(0.022, 0.034, 0.024)))), cell: 0.0115, error: 0.0016 },
            { mat: 'hair', bone: 'head', f: blend(0.02, twin(strands(curve([[0.008, 0.704, 0.165], [0.06, 0.692, 0.16], [0.115, 0.66, 0.13], [0.135, 0.59, 0.12]], 4), [0.032, 0.034, 0.036, 0.036, 0.035, 0.034, 0.032, 0.03, 0.026, 0.022, 0.017, 0.012, 0.007], { n: 5, deep: 0.2 })), twin(at(0.112, 0.74, 0.02, egg(0.042, 0.1, 0.09)))), cell: 0.0105, error: 0.0018 },
            { mat: 'hair', bone: 'head', f: twin(at(0.057, 0.83, 0.138, turn(0, 0.3, 0.3, egg(0.052, 0.018, 0.026)))), cell: 0.0095, error: 0.0016 },
            { mat: 'hair', bone: 'beard', f: beard, skin: (x, y) => (y > 0.5 ? ['beard', 'head', smooth(0.52, 0.7, y)] : ['beard', 'beard2', smooth(0.48, 0.3, y)]), cell: 0.0115, error: 0.0018 },
            { mat: 'hat', bone: 'hat', f: any(cap, tip), skin: (x, y) => ['hat', 'tip', smooth(1.02, 1.24, y)], cell: 0.0125, error: 0.0016 },
            { mat: 'hat', bone: 'hat', f: brim, cell: 0.0125, error: 0.0016 },
            { mat: 'gold', bone: 'hat', f: any(at(0, 0.932, 0, bump((x, y, z) => 0, ring(0.165, 0.021))), at(0, 0.932, 0.18, cut(box(0.034, 0.034, 0.016, 0.008), box(0.017, 0.017, 0.05)))), cell: 0.0105, error: 0.0016 },
            { mat: 'star', bone: 'hat', f: any(starOn(0.12, 1.02, 1.05), starOn(0.95, 0.995, 0.8), starOn(-0.75, 1.0, 0.85), starOn(-0.35, 1.115, 0.72)), cell: 0.0082, error: 0.0014 },
            { mat: 'star', bone: 'tip', f: any(starOn(0.45, 1.145, 0.66), starOn(-0.1, 1.215, 0.5)), cell: 0.0076, error: 0.0014 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'robe', bone: 'up' + q, f: any(tube([plus(a.S, a.d, -0.01), a.E, plus(a.E, a.d, 0.05)], [0.082, 0.07, 0.07], 0.02), aim(a.E, a.W, at(0, 0.078, 0, cone(0.066, 0.106, 0.08, 0.012)))), skin: a.skin(0.05), cell: 0.0128, error: 0.0018 },
                { mat: 'gold', bone: 'fore' + q, f: aim(a.E, a.W, at(0, 0.156, 0, ring(0.1, 0.0125))), cell: 0.0105, error: 0.0016 },
                { mat: 'skin', bone: 'hand' + q, f: any(a.palm, a.thumb), cell: 0.0105, error: 0.0016 },
                { mat: 'skin', bone: 'fing' + q, f: a.fingers, cell: 0.0098, error: 0.0016 },
            ] }),
            { mat: 'wood', bone: 'staff', f: any(wood, ...[0, 1, 2, 3].map(claw)), cell: 0.0095, error: 0.0016 },
            { mat: 'orb', bone: 'staff', f: at(...plus(G, [0, 0, 1], 0.495), (x, y, z) => { const s = 0.7; return (Math.abs(x) + Math.abs(y) + Math.abs(z) * 0.62 - 0.062) * s }), cell: 0.0095, error: 0.0012, open: true },
        ],
    }
}
