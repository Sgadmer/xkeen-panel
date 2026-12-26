// A messenger of the night city: a lacquered mask after Japanese face armour, a crest, light instead of a face.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, curve, cut, each, egg, face, flat, hoop, lathe, noise, oblong, oval, plate, plus, poly, puff, ring, rod, shell, slab, smooth, tube, turn, twin } from '../sdf.mjs'
import { arm } from '../limbs.mjs'

const above = h => (x, y) => h - y, below = h => (x, y) => y - h, front = d => (x, y, z) => d - z

export default () => {
    const L = arm('L', 1, [0.29, 0.4, 0], [0.56, -0.82, 0.06], 0.23, 0.22, 1.2, 1.1, 0.3), R = arm('R', -1, [-0.29, 0.4, 0], [-0.46, -0.88, 0.06], 0.23, 0.22, 1.2, 1.1, 0.5)
    const skull = blend(0.07, at(0, 0.865, -0.01, egg(0.205, 0.215, 0.232)), at(0, 0.75, 0.035, egg(0.158, 0.15, 0.188)))
    const window = (x, y) => { const v = y - 0.862; return Math.hypot(Math.max(Math.abs(x) - 0.105 + v * 0.05, 0), Math.max(Math.abs(v) - 0.045, 0)) - 0.06 }
    const jaw = (x, y) => y - (0.775 - Math.abs(x) * 0.16 + (Math.abs(x) < 0.05 ? (0.05 - Math.abs(x)) * 0.55 : 0))
    // Two blades of the crest rise from a boss on the brow.
    const blade = poly([[0.018, 0.0], [0.05, 0.012], [0.11, 0.09], [0.165, 0.215], [0.19, 0.345], [0.142, 0.235], [0.084, 0.135], [0.018, 0.07]]), horn = twin(at(0, 1.015, 0.165, turn(-0.3, 0, 0, slab(blade, 0.0075, 0.003))))
    const cape = (i, open) => { const y = 0.7 - i * 0.052, r = 0.215 + i * 0.024; return at(0, y, -0.02, all(cut(cone(r + 0.036, r, 0.03, 0.004), cone(r + 0.024, r - 0.012, 0.05)), (x, yy, z) => z * 0.86 - open + Math.abs(x) * 0.12)) }
    // Broad in the shoulders, narrow in the waist, the skirts of the coat go wide again.
    const torso = blend(0.09, at(0, 0.34, 0, egg(0.262, 0.2, 0.172)), at(0, 0.12, 0, egg(0.192, 0.22, 0.146)), twin(at(0.225, 0.41, 0, ball(0.105)))), skirt = at(0, -0.06, 0, flat(1, 1, 0.8, cone(0.33, 0.2, 0.11, 0.012)))
    const collar = at(0, 0.565, 0.0, flat(1, 1, 0.86, (x, y, z) => { const r = 0.2 + (y + 0.09) * 0.42; return Math.max(Math.abs(Math.hypot(x, z) - r) - 0.0135, Math.abs(y) - 0.1 + (z > 0 ? smooth(0.1, 0.0, Math.abs(x)) * 0.12 : 0)) * 0.85 }))
    // Shoulder guards of four plates, laced with bright cord.
    const plateAt = (s, i, f) => at(s * (0.33 + i * 0.021), 0.462 - i * 0.058, 0, turn(0, 0, s * 0.34, f)), curved = (t, r = 0.17) => cut(flat(0.62, 1, 1, rod(r + t, 0.2)), flat(0.62, 1, 1, rod(r - 0.02, 0.3)))
    const outer = flat(0.62, 1, 1, rod(0.1745, 0.2))
    const sode = s => any(...[0, 1, 2, 3].map(i => plateAt(s, i, all(curved(0.004), (x, y) => Math.abs(y) - 0.0265, x => 0.045 - s * x, (x, y, z) => Math.abs(z) - 0.135))))
    const laces = s => any(...[0, 1, 2, 3].map(i => plateAt(s, i, any(all(bead(outer, (x, y) => y + 0.025, 0.0052), x => 0.045 - s * x, (x, y, z) => Math.abs(z) - 0.135), ...[-0.09, -0.03, 0.03, 0.09].map(q => all(bead(outer, (x, y, z) => z - q, 0.0062), (x, y) => Math.abs(y - 0.008) - 0.022, x => 0.045 - s * x))))))
    const palm = L.marks.palmL
    return {
        bones: [['root', null, [0, 0, 0]], ['chest', 'root', [0, 0.05, 0]], ['head', 'chest', [0, 0.6, -0.02]], ['ears', 'head', [0, 0.84, 0]], ...L.bones, ...R.bones],
        marks: { ...L.marks, ...R.marks, face: [0, 0.86, 0.22] },
        parts: [
            // The mask: black lacquer, a window of light, a red jaw with slits, a crest of two blades.
            { mat: 'lacquer', bone: 'head', f: cut(skull, all(puff(-0.012, any(all(window, (x, y, z) => -z))), (x, y, z) => -puff(-0.012, skull)(x, y, z))), cell: 0.0115 },
            { mat: 'face', bone: 'head', f: all(puff(-0.004, skull), window, front(0.02)), cell: 0.0115 },
            { mat: 'metal', bone: 'head', f: all(bead(puff(-0.001, skull), window, 0.0105), front(0.02)), cell: 0.0068 },
            { mat: 'red', bone: 'head', f: cut(all(cut(puff(0.02, skull), puff(0.004, skull)), jaw, above(0.6), front(-0.06)), twin(any(...[0, 1, 2, 3].map(i => at(0.03 + i * 0.03, 0.69 + i * 0.006, 0.2, turn(0, 0, -0.5, box(0.0055, 0.03, 0.2, 0.003))))))), cell: 0.0082 },
            { mat: 'gold', bone: 'head', f: any(all(bead(puff(0.0175, skull), (x, y) => jaw(x, y) * 0.9, 0.0072), front(-0.06))), cell: 0.0072 },
            { mat: 'lacquer', bone: 'head', f: horn, cell: 0.0068 },
            { mat: 'cyan', bone: 'head', f: twin(at(0, 1.015, 0.165, turn(-0.3, 0, 0, all((x, y, z) => Math.hypot(blade(x, y) + 0.001, z) - 0.0058, (x, y) => 0.02 - y)))), cell: 0.0056, open: true },
            { mat: 'metal', bone: 'head', f: at(0, 1.03, 0.166, turn(-0.72, 0, 0, face(0.036, 0.013, 0.005))), cell: 0.0072 },
            { mat: 'cyan', bone: 'head', f: at(0, 1.03, 0.166, turn(-0.72, 0, 0, any(at(0, 0, 0.012, hoop(0.024, 0.0052)), at(0, 0, 0.01, egg(0.009, 0.009, 0.006))))), cell: 0.005, open: true },
            { mat: 'metal', bone: 'ears', f: twin(at(0.208, 0.84, -0.01, turn(0, 0, Math.PI / 2, any(cut(rod(0.066, 0.022, 0.008), at(0, -0.02, 0, rod(0.044, 0.012))), at(0, -0.022, 0, rod(0.02, 0.012, 0.004)))))), cell: 0.0078 },
            { mat: 'cyan', bone: 'ears', f: any(twin(at(0.222, 0.84, -0.01, turn(0, 0, Math.PI / 2, ring(0.034, 0.0075)))), at(0.25, 1.09, -0.03, ball(0.012))), cell: 0.0068, open: true },
            { mat: 'metal', bone: 'head', f: bone([0.222, 0.88, -0.02], [0.25, 1.08, -0.03], 0.0075, 0.0045), cell: 0.0068 },
            // Plates that guard the neck.
            { mat: 'lacquer', bone: 'head', f: any(cape(0, 0.03), cape(1, 0.05), cape(2, 0.07)), cell: 0.0098 },
            { mat: 'cyan', bone: 'head', f: any(...[0, 1, 2].map(i => at(0, 0.7 - i * 0.052 - 0.031, -0.02, all(ring(0.215 + i * 0.024 + 0.035, 0.0052), (x, y, z) => z * 0.86 - 0.03 - i * 0.02 + Math.abs(x) * 0.12)))), cell: 0.0062, open: true },
            // The coat.
            { mat: 'coat', bone: 'chest', f: bump((x, y, z) => Math.abs(Math.sin(y * 24 + Math.abs(x) * 3)) * -0.014 + 0.006 + (noise(x * 14, y * 14, z * 14) - 0.5) * 0.014, torso), cell: 0.0128 },
            { mat: 'coat', bone: 'chest', f: bump((x, y, z) => Math.sin(Math.atan2(x, z) * 9) * 0.008 * smooth(0.02, -0.12, y), skirt), cell: 0.0115 },
            { mat: 'metal', bone: 'chest', f: all(bead(puff(0.004, torso), x => x, 0.0075), front(0), (x, y) => Math.abs(y - 0.26) - 0.2), cell: 0.0068 },
            { mat: 'strap', bone: 'chest', f: any(at(-0.125, 0.09, 0.115, turn(-0.05, -0.5, 0.03, box(0.05, 0.05, 0.022, 0.008))), at(0.12, 0.09, 0.118, turn(-0.05, 0.5, -0.03, box(0.05, 0.05, 0.022, 0.008)))), cell: 0.0095 },
            { mat: 'coat', bone: 'chest', f: collar, cell: 0.0095 },
            { mat: 'pink', bone: 'chest', f: at(0, 0.565, 0, flat(1, 1, 0.86, cone(0.15, 0.212, 0.052, 0.012))), cell: 0.0145, open: true },
            { mat: 'strap', bone: 'chest', f: any(all(band(puff(0.006, torso), (x, y) => x * 0.74 + y * 0.67 - 0.19, 0.022, 0.014, 0.004), front(-0.02)), band(puff(0.004, torso), (x, y) => y - 0.03, 0.024, 0.02, 0.005)), cell: 0.0095 },
            { mat: 'metal', bone: 'chest', f: any(at(0.075, 0.2, 0.158, turn(-0.1, 0.35, -0.73, box(0.026, 0.034, 0.013, 0.005))), at(0, 0.03, 0.146, box(0.042, 0.032, 0.014, 0.006))), cell: 0.0078 },
            { mat: 'cyan', bone: 'chest', f: any(at(-0.115, 0.39, 0.155, turn(-0.35, -0.55, 0, row3())), at(0, 0.03, 0.16, box(0.022, 0.006, 0.005, 0.002))), cell: 0.0055, open: true },
            { mat: 'plate', bone: 'upL', f: sode(1), cell: 0.0085 }, { mat: 'plate', bone: 'upR', f: sode(-1), cell: 0.0085 },
            { mat: 'yellow', bone: 'upL', f: laces(1), cell: 0.0068 }, { mat: 'yellow', bone: 'upR', f: laces(-1), cell: 0.0068 },
            ...[L, R].flatMap((a, i) => { const q = 'LR'[i]; return [
                { mat: 'coat', bone: 'up' + q, f: a.sleeve([0.084, 0.074, 0.058], 0.006, 0.016, i * 5, 50), skin: a.skin(0.05), cell: 0.0128 },
                { mat: 'metal', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.05), a.W, any(cut(at(0, 0.075, 0, cone(0.07, 0.066, 0.07, 0.008)), at(0, 0.075, 0, rod(0.05, 0.2))), at(0, 0.03, 0, ring(0.072, 0.007)), at(0, 0.13, 0, ring(0.069, 0.007)))), cell: 0.0078 },
                { mat: 'cyan', bone: 'fore' + q, f: aim(plus(a.E, a.d, 0.05), a.W, at(0, 0.08, 0, around(3, at(0, 0, 0.069, box(0.007, 0.036, 0.005, 0.002))))), cell: 0.0058, open: true },
                { mat: 'glove', bone: 'hand' + q, f: any(a.palm, a.thumb), cell: 0.0085 },
                { mat: 'glove', bone: 'fing' + q, f: a.fingers, cell: 0.0074 },
            ] }),
            { mat: 'cyan', bone: 'handL', f: at(...palm, turn(0, 0, Math.PI / 2, ring(0.024, 0.0055))), cell: 0.0055, open: true },
        ],
    }
    function row3() { return any(...[-1, 0, 1].map(i => at(i * 0.026, 0, 0, box(0.008, 0.014, 0.006, 0.002)))) }
}
