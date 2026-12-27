import { open, tripTime, type Info } from './kit'

/** A traveller goes past the stops of the way out, again and again; the ground runs under the feet. */
export type Walk = {
    /** How far the ground has run, in points. */
    gone: number
    /** Whether the traveller moves; stands where the way ends; has only just set out. */
    walks: boolean
    halted: boolean
    fresh: boolean
    /** The place on the ground where the way breaks off, and the number of the stop that is lost; -1 while all is well. */
    broke: number
    lostAt: number
    /** Which stop of the way stands at the place with this number. */
    kind: (place: number) => number
}

/** `halt` is the distance between two stops, `edge` how far before a lost one the way ends. */
export function journey(halt: number, edge = 16) {
    let gone = -1, before = -1, shift = 0, lostAt = -1, stops = 0
    /** `front` is how far ahead of the left border the way is being made, `ahead` how far the second stop is from there at first. */
    return (info: Info, t: number, front: number, ahead: number): Walk => {
        const n = info.road.length, dead = info.gap >= 0, fresh = gone < 0 || info.still
        if (fresh) gone = halt * 5 - front - ahead
        if (stops !== n) { stops = n; shift = 1 - (Math.ceil((gone + front) / halt) % n); lostAt = -1 }
        // Something does not answer: the way breaks off before the next place of that kind. The traveller goes as far as it goes.
        if (dead && lostAt < 0) { lostAt = Math.ceil((gone + front + 14) / halt); shift = info.gap - (lostAt % n) } else if (!dead) lostAt = -1
        const broke = lostAt * halt - edge, halted = dead && (info.still || gone + front >= broke), walks = dead ? !halted : open(info)
        // The pace is the quickness of the server.
        if (before >= 0 && t > before && walks) { gone += Math.min(0.2, t - before) * (160 / tripTime(info, 34, 16)) * (dead ? 2.4 : 1); if (dead) gone = Math.min(gone, broke - front) }
        before = t
        const own = shift
        return { gone, walks, halted, fresh, broke, lostAt, kind: place => (((place + own) % n) + n) % n }
    }
}
