import { clamp, css, drawStop, ease, glow, hash, lerp, linear, TAU, type RGB } from '../scenes/kit'
import { arm, broken, cross, dot, hero, label, line, shape, slab, travel, wave } from '../scenes/hero'

const CYAN: RGB = [41, 230, 245], RED: RGB = [255, 72, 84], YELLOW: RGB = [252, 238, 10], PINK: RGB = [255, 42, 120]
const FONT = "'XKP Tektur', sans-serif"
type Wire = [number, number, number][][]

/** A netrunner: works on a keyboard of light, everything appears in the beam of a projector. */
export const runner = (wires: Wire[]) => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, main = lost ? RED : CYAN, px = 160, py = 158
    const flicker = 0.86 + 0.14 * Math.sin(t * 27) * Math.sin(t * 6.1)

    // The projector and its beam.
    if (on > 0 && name !== 'road') {
        ctx.fillStyle = linear(ctx, 0, 20, 0, py, [[0, css(main, 0)], [1, css(main, 0.3 * on * flicker)]])
        ctx.beginPath(); ctx.moveTo(px - 9, py); ctx.lineTo(px - 54, 22); ctx.lineTo(px + 54, 22); ctx.lineTo(px + 9, py); ctx.fill()
    }
    glow(ctx, px, py, 26, main, 0.25 + 0.5 * on)
    dot(ctx, px, py + 2, 25, '#1a1a26', 6); dot(ctx, px, py, 21, '#2c2c3c', 4.6); dot(ctx, px, py - 0.5, 10, css(main, 0.9), 2.2)

    ctx.save()
    if (name === 'flag') {
        const y = 30 + (1 - on) * 26, x = px - 46
        ctx.globalAlpha = on * flicker
        wave(ctx, info.flag, x, y, 92, 61, t, 0.7)
        // Scan lines, and now and then a slice that slips.
        ctx.fillStyle = 'rgb(6 6 14 / 0.36)'; for (let i = (t * 8) % 4; i < 66; i += 4) ctx.fillRect(x - 2, y - 2 + i, 96, 1.4)
        if (hash(Math.floor(t * 7), 3) > 0.72 || on < 0.8) { const at = hash(Math.floor(t * 9), 4) * 50; ctx.fillStyle = css(CYAN, 0.5); ctx.fillRect(x - 7, y + at, 92, 3); ctx.fillStyle = css(PINK, 0.5); ctx.fillRect(x + 7, y + at + 5, 92, 2) }
        ctx.strokeStyle = css(YELLOW); ctx.lineWidth = 2
        for (const [cx, cy, dx, dy] of [[x - 6, y - 6, 1, 1], [x + 98, y - 6, -1, 1], [x - 6, y + 67, 1, -1], [x + 98, y + 67, -1, -1]]) { ctx.beginPath(); ctx.moveTo(cx + dx * 11, cy); ctx.lineTo(cx, cy); ctx.lineTo(cx, cy + dy * 11); ctx.stroke() }
        if (info.ping) label(ctx, info.ping + ' мс', px, y + 82, `600 17px ${FONT}`, css(CYAN))
    } else if (name === 'speed') {
        // Data falls upwards through the beam.
        ctx.beginPath(); ctx.moveTo(px - 9, py); ctx.lineTo(px - 54, 22); ctx.lineTo(px + 54, 22); ctx.lineTo(px + 9, py); ctx.clip()
        for (let i = 0; i < 46; i++) {
            const k = (t * lerp(0.12, 0.95, force) * lerp(0.7, 1.3, hash(i, 1)) + hash(i, 2)) % 1, y = lerp(py, 10, k), x = px + (hash(i, 3) - 0.5) * lerp(18, 112, k), long = lerp(4, 26, force) * (0.5 + k)
            ctx.fillStyle = css(i % 7 === 0 ? YELLOW : i % 5 === 0 ? PINK : CYAN, on * (1 - k * 0.5)); ctx.fillRect(x, y, 2, long)
        }
        ctx.globalAlpha = on
        slab(ctx, px - 46, 62, 92, 32, 0, 'rgb(6 6 14 / 0.82)'); ctx.fillStyle = css(YELLOW); ctx.fillRect(px - 46, 62, 3, 32)
        label(ctx, '↓ ' + Math.round(info.down), px + 1, 79, `700 25px ${FONT}`, css(YELLOW))
    } else if (name === 'trick') {
        const wire = wires[info.page]?.length ? wires[info.page] : undefined, size = 40 * ease(on), y = 82, turn = wire ? Math.sin(t * 0.8) * 0.95 : t * 0.9
        ctx.globalCompositeOperation = 'lighter'
        for (const [slip, colour] of [[-1.6, PINK], [1.6, main]] as const) {
            ctx.strokeStyle = css(colour, 0.9 * flicker * on); ctx.lineWidth = 1.7
            if (wire) for (const path of wire) { ctx.beginPath(); path.forEach(([x, py2, z], i) => { const d = 1 + (z * Math.cos(turn) - x * Math.sin(turn)) * 0.16; ctx[i ? 'lineTo' : 'moveTo'](px + slip + (x * Math.cos(turn) + z * Math.sin(turn)) * size * d, y + py2 * size * d) }); ctx.stroke() }
            else { for (let i = 0; i < 6; i++) { ctx.beginPath(); ctx.ellipse(px + slip, y, Math.abs(Math.cos(turn + (i / 6) * Math.PI)) * size, size, 0, 0, TAU); ctx.stroke() } for (const lat of [-0.6, 0, 0.6]) { ctx.beginPath(); ctx.ellipse(px + slip, y + lat * size, Math.sqrt(1 - lat * lat) * size, 5, 0, 0, TAU); ctx.stroke() } }
        }
        ctx.globalCompositeOperation = 'source-over'
        ctx.strokeStyle = css(YELLOW, 0.7 * on); ctx.lineWidth = 1.4; for (let i = 0; i < 3; i++) { ctx.beginPath(); ctx.ellipse(px, y + 48, 44, 9, 0, t * 1.5 + i * 2.1, t * 1.5 + i * 2.1 + 1.2); ctx.stroke() }
    } else if (on > 0) {
        const y = play.air, first = play.stop(0), step = play.stop(1) - first, end = first + play.far * step
        ctx.globalAlpha = on
        for (const [wide, alpha] of [[7, 0.18], [2.4, 1]]) { ctx.strokeStyle = css(main, alpha); ctx.lineWidth = wide; ctx.beginPath(); ctx.moveTo(first, y); ctx.lineTo(end, y); ctx.stroke() }
        if (play.far < info.road.length - 1 && !lost) glow(ctx, end, y, 14, YELLOW, 0.9)
        travel(play, 3, at => { const x = first + at * step; ctx.fillStyle = css(YELLOW); ctx.fillRect(x - 6, y + 21, 12, 3); ctx.fillStyle = css(YELLOW, 0.35); ctx.fillRect(x - 20, y + 21, 13, 3) })
        info.road.forEach((stop, i) => {
            const k = play.shown(i)
            if (k <= 0) return
            const x = play.stop(i)
            ctx.globalAlpha = k * flicker
            ctx.fillStyle = '#0b0b14'; ctx.strokeStyle = css(i === info.gap ? RED : YELLOW); ctx.lineWidth = 1.6
            ctx.beginPath(); ctx.moveTo(x - 17, y - 14); ctx.lineTo(x + 11, y - 14); ctx.lineTo(x + 17, y - 8); ctx.lineTo(x + 17, y + 14); ctx.lineTo(x - 11, y + 14); ctx.lineTo(x - 17, y + 8); ctx.closePath(); ctx.fill(); ctx.stroke()
            ctx.strokeStyle = css(CYAN); drawStop(ctx, stop, x, y, stop.flag ? 25 : 20, 1.8)
        })
        const gap = broken(play)
        if (gap >= 0) { ctx.globalAlpha = on; glow(ctx, first + gap * step, y, 20, RED, 0.6 + 0.4 * Math.sin(t * 9)); cross(ctx, first + gap * step, y, 6, css(RED), 3) }
    }
    ctx.restore()

    // The runner: a jacket with a high collar, a bright forelock, a visor instead of eyes.
    const bob = Math.sin(t * 1.6) * 0.8, type = on > 0 && s < 5 ? 1 : 0.25
    const skin = linear(ctx, 24, 0, 70, 0, [[0, '#8a4a6a'], [0.45, '#d99a86'], [1, '#e8b8a4']])
    shape(ctx, 'M4 168C4 146 14 134 34 129H60C80 134 90 146 90 168Z', linear(ctx, 0, 0, 92, 0, [[0, '#8f7a00'], [0.4, '#e8d400'], [1, '#fff35a']]))
    shape(ctx, 'M34 129H60L55 168H39Z', '#15131f')
    line(ctx, 'M34 130L39 168M60 130L55 168', '#4a4000', 1.6)
    line(ctx, 'M12 152L24 146M12 159L24 153', css(main, 0.9), 2)
    ctx.save(); ctx.translate(0, bob)
    shape(ctx, 'M38 108H56V132H38Z', '#a86a62')
    shape(ctx, 'M28 78C28 66 66 66 67 80C69 94 68 104 62 111C57 117 51 120 47 120C42 120 32 112 29 103Z', skin)
    shape(ctx, 'M28 92C22 72 32 60 48 60C64 58 74 66 73 78C66 72 58 72 50 76C42 80 34 80 32 92Z', linear(ctx, 24, 60, 74, 84, [[0, '#7a1a9a'], [0.5, '#ff2a78'], [1, '#ff8ab4']]))
    line(ctx, 'M36 66C46 60 60 60 70 72M32 76C40 66 54 64 64 70', 'rgb(255 255 255 / 0.4)', 1.4)
    // Visor.
    slab(ctx, 33, 85, 40, 12, 3, '#0a0a12')
    if (!blink) { slab(ctx, 35, 87, 36, 8, 2, css(main, 0.95)); const scan = 35 + ((t * 0.5) % 1) * 30; slab(ctx, scan, 87, 6, 8, 1, 'rgb(255 255 255 / 0.85)'); glow(ctx, 56, 91, 24, main, 0.4) }
    line(ctx, lost ? 'M48 109C51 106 55 106 58 109' : 'M48 107C51 109.500 55 109.500 58 107', '#6a2a3a', 1.8)
    dot(ctx, 31, 92, 4, '#2c2c3c'); dot(ctx, 31, 92, 1.8, css(YELLOW))
    if (hot) { const drop = (t * 0.7) % 1; dot(ctx, 66, 98 + drop * 12, 1.8, `rgb(120 210 255 / ${1 - drop})`, 2.6) }
    ctx.restore()
    shape(ctx, 'M30 134C27 126 27 118 29 112L42 126V138ZM64 134C68 126 68 118 65 112L53 126V138Z', '#f2de00')
    line(ctx, 'M29 112L42 126M65 112L53 126', '#fff9a0', 1.2)

    // The keyboard of light and both hands on it.
    ctx.globalAlpha = 0.5 + 0.5 * on
    ctx.fillStyle = css(main, 0.16); ctx.strokeStyle = css(main, 0.8); ctx.lineWidth = 1.2
    ctx.beginPath(); ctx.moveTo(64, 146); ctx.lineTo(124, 146); ctx.lineTo(130, 162); ctx.lineTo(60, 162); ctx.closePath(); ctx.fill(); ctx.stroke()
    for (let row = 0; row < 3; row++) for (let i = 0; i < 8; i++) { const lit = hash(i, row, Math.floor(t * 9 * type)) > 0.86; ctx.fillStyle = css(lit ? YELLOW : main, lit ? 1 : 0.4); ctx.fillRect(66 - row + i * (7.2 + row * 0.3), 148.5 + row * 4.6, 5, 2.8) }
    ctx.globalAlpha = 1
    const tap = (seed: number) => (hash(Math.floor(t * 9 * type), seed) - 0.5) * 7 * clamp(type)
    const reach = name === 'road' ? 0 : on * 4
    for (const [x0, y0, x1, y1] of [[18, 146, 74 + tap(1), 150], [78, 144, 108 + reach + tap(2), 149]]) {
        const [ex, ey] = arm(ctx, x0, y0, x1 - 6, y1 - 1, x0 < 50 ? 34 : 18, -1, 13, '#d8c400')
        dot(ctx, ex, ey, 2, '#8f7a00')
        dot(ctx, x1, y1, 5.4, '#e8b8a4', 4); line(ctx, `M${x1} ${y1}L${x1 + 6} ${y1 + 2}M${x1 + 1} ${y1 - 2}L${x1 + 7} ${y1 - 1}`, '#e8b8a4', 2.4)
    }
    void w
})
