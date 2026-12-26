// Arms of the figures: points of the bones, a sleeve, a hand whose fingers close.
import { at, ball, blend, frame, hand, joint, noise, plus, tube, unit } from './sdf.mjs'

const cross = (a, b) => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]

/**
 * An arm that hangs from the shoulder S along `dir`. `side` is 1 for the arm on the side of +x.
 * The palm looks at the body, the thumb looks forward.
 */
export function arm(tag, side, S, dir, upper, fore, size = 1, fat = 1, curl = 0.35, parent = 'chest') {
    const d = unit(dir), E = plus(S, d, upper), W = plus(E, d, fore), palm = [-side, 0, 0], axis = unit(cross(d, palm)), h = hand(-side, fat, curl)
    const set = k => frame(W, d, palm, (x, y, z) => h[k](x / size, y / size, z / size) * size), knuckles = plus(W, d, 0.064 * size)
    return {
        S, E, W, d,
        bones: [['up' + tag, parent, S], ['fore' + tag, 'up' + tag, E], ['hand' + tag, 'fore' + tag, W], ['fing' + tag, 'hand' + tag, knuckles]],
        marks: { ['curl' + tag]: axis.map(v => +v.toFixed(4)), ['palm' + tag]: plus(plus(W, d, 0.05 * size), palm, 0.03 * size).map(v => +v.toFixed(4)) },
        palm: blend(0.012, set('palm'), at(...W, ball(0.034 * size * Math.sqrt(fat)))), fingers: set('fingers'), thumb: set('thumb'),
        skin: (soft = 0.05) => joint(S, E, W, soft, 'up' + tag, 'fore' + tag),
        /** A sleeve with folds across it. */
        sleeve: (r, folds = 0.006, dents = 0.02, seed = 0, pitch = 58) => { const f = tube([plus(S, d, -0.01), E, W], r, 0.03), l = upper + fore; return (x, y, z) => { const t = (x - S[0]) * d[0] + (y - S[1]) * d[1] + (z - S[2]) * d[2], near = Math.exp(-(((t - upper) / 0.07) ** 2)); return Math.max(f(x, y, z), (t - l + 0.004) * 0.9) + Math.sin(t * pitch + noise(x * 15, y * 15, z * 15 + seed) * 5) * folds * (0.6 + near) + (noise(x * 11, y * 11, z * 11 + seed) - 0.5) * dents * (t > l + 0.1 ? 0 : 1) } },
        /** A place on the arm: 0 at the shoulder, 1 at the wrist. */
        at: t => plus(S, d, t * (upper + fore)),
    }
}
