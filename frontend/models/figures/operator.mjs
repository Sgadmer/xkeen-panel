// A switchboard robot: a lens for an eye, a headset, a body of soft plastic, long jointed arms with grippers.
import { all, any, aim, around, at, ball, band, bead, blend, bone, box, bump, carve, cone, cut, each, egg, face, flat, hoop, plate, plus, poly, puff, ring, rod, row, slab, smooth, tube, turn, twin, unit } from '../sdf.mjs'

const side = (r, h, e) => turn(0, 0, Math.PI / 2, rod(r, h, e))
const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]

export default () => {
    const limb = (q, s, S, dir) => {
        const d = unit(dir), E = plus(S, d, 0.29), W = plus(E, d, 0.28), palm = [-s, 0, 0], x = cross(d, palm)
        const claw = k => aim(W, plus(W, d, 1), at(0, 0.03, 0, turn(0, 0, 0, tube([[0, 0, k * 0.018], [0, 0.03, k * 0.042], [0, 0.07, k * 0.04], [0, 0.098, k * 0.014]], [0.0125, 0.0135, 0.0125, 0.009], 0.008))))
        return { q, S, E, W, d, bones: [['up' + q, 'body', S], ['fore' + q, 'up' + q, E], ['hand' + q, 'fore' + q, W], ['fing' + q, 'hand' + q, plus(W, d, 0.03)]], marks: { ['curl' + q]: unit(x).map(v => +v.toFixed(4)), ['palm' + q]: plus(W, d, 0.105).map(v => +v.toFixed(4)) }, parts: [
            { mat: 'dark', bone: 'up' + q, f: any(aim(S, E, at(0, 0.145, 0, rod(0.021, 0.12, 0.004))), at(...S, ball(0.047))), cell: 0.0098 },
            { mat: 'shell', bone: 'up' + q, f: aim(S, E, at(0, 0.15, 0, cut(rod(0.034, 0.075, 0.01), box(0.1, 0.09, 0.012)))), cell: 0.0098 },
            { mat: 'orange', bone: 'fore' + q, f: at(...E, turn(0, 0.0, 0, any(face(0.041, 0.031, 0.008)))), cell: 0.0088 },
            { mat: 'dark', bone: 'fore' + q, f: any(at(...E, face(0.024, 0.037, 0.005)), aim(E, W, at(0, 0.14, 0, rod(0.018, 0.13, 0.004)))), cell: 0.0088 },
            { mat: 'shell', bone: 'fore' + q, f: aim(E, W, at(0, 0.155, 0, cone(0.034, 0.027, 0.08, 0.01))), cell: 0.0098 },
            { mat: 'orange', bone: 'hand' + q, f: aim(W, plus(W, d, 1), any(rod(0.029, 0.016, 0.006), at(0, 0.026, 0, box(0.02, 0.014, 0.027, 0.006)))), cell: 0.0078 },
            { mat: 'dark', bone: 'hand' + q, f: claw(-1), cell: 0.0076 },
            { mat: 'dark', bone: 'fing' + q, f: claw(1), cell: 0.0076 },
        ] }
    }
    const L = limb('L', 1, [0.235, 0.42, 0.01], [0.42, -0.9, 0.1]), R = limb('R', -1, [-0.235, 0.42, 0.01], [-0.36, -0.93, 0.1])
    const body = at(0, 0.27, 0, box(0.2, 0.235, 0.135, 0.07)), head = at(0, 0.81, 0, turn(Math.PI / 2, 0, 0, any(rod(0.182, 0.115, 0.05)))), O = [0, 0.81, 0]
    return {
        bones: [['root', null, [0, 0, 0]], ['body', 'root', [0, 0.05, 0]], ['neck', 'body', [0, 0.52, 0]], ['head', 'neck', [0, 0.62, 0]], ['iris', 'head', [0, 0.81, 0.15]], ['lidT', 'head', [0, 0.81, 0.09]], ['lidB', 'head', [0, 0.81, 0.09]], ['knob', 'body', [0.1, 0.23, 0.13]], ...L.bones, ...R.bones],
        marks: { ...L.marks, ...R.marks, lens: [0, 0.81, 0.19], lamp: [0.0, 1.085, 0] },
        parts: [
            // The head: a round case, a big lens, shutters over and under it.
            { mat: 'shell', bone: 'head', f: carve(0.012, head, at(...O, at(0, 0, 0.13, face(0.137, 0.05)))), cell: 0.0128 },
            { mat: 'dark', bone: 'head', f: any(at(0, 0.81, 0.098, face(0.134, 0.02, 0.004)), at(0, 0.81, 0.112, cut(face(0.128, 0.028, 0.008), face(0.098, 0.1)))), cell: 0.0098 },
            { mat: 'orange', bone: 'head', f: at(0, 0.81, 0.142, hoop(0.108, 0.0082)), cell: 0.0066 },
            { mat: 'black', bone: 'head', f: at(0, 0.81, 0.112, face(0.1, 0.012)), cell: 0.012 },
            { mat: 'iris', bone: 'iris', f: at(0, 0.81, 0.128, cut(face(0.066, 0.008, 0.003), face(0.03, 0.05))), cell: 0.0062 },
            { mat: 'pupil', bone: 'iris', f: at(0, 0.81, 0.128, egg(0.032, 0.032, 0.011)), cell: 0.0072 },
            { mat: 'glass', bone: 'head', f: at(0, 0.81, 0.13, egg(0.1, 0.1, 0.045)), cell: 0.0125, open: true },
            ...[['lidT', 1], ['lidB', -1]].map(([b, k]) => ({ mat: 'shell', bone: b, f: at(0, 0.81, 0.075, all(cut(ball(0.152), ball(0.134)), (x, y) => 0.066 - k * y, (x, y, z) => 0.02 - z, (x, y) => Math.hypot(x, y) - 0.124)), cell: 0.0082 })),
            // The headset with a microphone, a lamp on a stalk.
            { mat: 'dark', bone: 'head', f: any(all(at(...O, turn(0, 0, 0, hoop(0.206, 0.0165))), (x, y) => 0.81 - y), twin(at(0.196, 0.81, 0, side(0.082, 0.03, 0.014)))), cell: 0.0105 },
            { mat: 'orange', bone: 'head', f: twin(at(0.226, 0.81, 0, side(0.054, 0.012, 0.005))), cell: 0.0078 },
            { mat: 'dark', bone: 'head', f: any(tube([[-0.2, 0.765, 0.02], [-0.205, 0.68, 0.09], [-0.13, 0.625, 0.17]], 0.0085, 0.01), at(-0.115, 0.622, 0.178, egg(0.03, 0.019, 0.019))), cell: 0.0074 },
            { mat: 'dark', bone: 'head', f: any(at(0, 1.02, 0, rod(0.022, 0.026, 0.005)), at(0, 1.055, 0, rod(0.01, 0.03))), cell: 0.0074 },
            { mat: 'lamp', bone: 'head', f: at(0, 1.085, 0, ball(0.0235)), cell: 0.0074, open: true },
            { mat: 'dark', bone: 'neck', f: at(0, 0.58, 0, bump((x, y) => Math.cos(y * 190) * 0.0065, rod(0.066, 0.075, 0.01))), cell: 0.0082 },
            // The body: a speaker, a meter, a knob, a slot; a round foot.
            { mat: 'shell', bone: 'body', f: cut(body, at(-0.062, 0.355, 0.135, box(0.088, 0.044, 0.012, 0.008)), ...[0, 1, 2, 3, 4].map(i => at(-0.1 + i * 0.024, 0.215, 0.135, box(0.0058, 0.045, 0.014, 0.004)))), cell: 0.0098 },
            { mat: 'meter', bone: 'body', f: at(-0.062, 0.355, 0.122, box(0.09, 0.046, 0.006)), cell: 0.0105 },
            { mat: 'black', bone: 'body', f: at(-0.052, 0.215, 0.114, box(0.07, 0.05, 0.008)), cell: 0.0125 },
            { mat: 'orange', bone: 'knob', f: at(0.1, 0.23, 0.147, any(face(0.042, 0.018, 0.006))), cell: 0.0076 },
            { mat: 'cream', bone: 'knob', f: at(0.1, 0.252, 0.166, box(0.0058, 0.0185, 0.004, 0.002)), cell: 0.005 },
            { mat: 'dark', bone: 'body', f: any(at(0.1, 0.355, 0.134, any(each([[-0.032, 0, 0], [0, 0, 0], [0.032, 0, 0]], face(0.0125, 0.008, 0.003)))), at(0, 0.115, 0.13, box(0.105, 0.0085, 0.012, 0.004))), cell: 0.0062 },
            { mat: 'dark', bone: 'root', f: any(at(0, 0.03, 0, rod(0.075, 0.05, 0.01)), at(0, -0.025, 0, flat(1, 1, 0.8, rod(0.2, 0.03, 0.02)))), cell: 0.0125 },
            { mat: 'orange', bone: 'root', f: at(0, 0.0, 0, flat(1, 1, 0.8, ring(0.182, 0.0068))), cell: 0.0068 },
            ...L.parts, ...R.parts,
        ],
    }
}
