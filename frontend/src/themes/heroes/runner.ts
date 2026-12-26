import { css, drawStop, glow, hash, lerp, linear, sign, type RGB } from '../scenes/kit'
import { broken, cross, crowd, dot, follower, gauges, hand, hero, label, limb, line, rate, shape, slab, travel, wave } from '../scenes/hero'

const CYAN: RGB = [41, 230, 245], RED: RGB = [255, 72, 84], YELLOW: RGB = [252, 238, 10], PINK: RGB = [255, 42, 120], CORAL: RGB = [255, 112, 78]
const FONT = "'XKP Tektur', sans-serif"

/** A hired hand of the night city: a coat with lit seams, a chrome arm. What the arm
    reaches for appears in the beam of a projector. */
export const runner = () => { const lead = follower(8), keys = follower(16); return hero(play => {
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
        slab(ctx, px - 46, 58, 92, 46, 0, 'rgb(6 6 14 / 0.82)'); ctx.fillStyle = css(YELLOW); ctx.fillRect(px - 46, 58, 3, 46)
        rate(play, px + 1, 74, 25, FONT, css(YELLOW))
    } else if (name === 'load') {
        gauges(play, { ink: css(CYAN), font: `600 14px ${FONT}`, icon: css(YELLOW) }, (x, level, _i, top, foot) => {
            const rows = 14, step = (foot - top) / rows
            for (let i = 0; i < rows; i++) { const lit = i < Math.max(1, Math.round(level * rows)); ctx.fillStyle = css(i > rows * 0.72 ? RED : CYAN, lit ? 0.95 * flicker : 0.14); ctx.beginPath(); const y = foot - (i + 1) * step; ctx.moveTo(x - 9, y + step - 1.6); ctx.lineTo(x - 7, y); ctx.lineTo(x + 11, y); ctx.lineTo(x + 9, y + step - 1.6); ctx.fill() }
        })
    } else if (name === 'devices') {
        crowd(play, { ink: css(CYAN), font: `600 14px ${FONT}` }, (x, y, size, path, k) => {
            const r = size * 0.42 * k; ctx.strokeStyle = css(YELLOW, 0.75); ctx.lineWidth = 1.2; ctx.fillStyle = 'rgb(10 16 24 / 0.8)'; ctx.beginPath(); ctx.moveTo(x - r, y - r); ctx.lineTo(x + r - 5, y - r); ctx.lineTo(x + r, y - r + 5); ctx.lineTo(x + r, y + r); ctx.lineTo(x - r + 5, y + r); ctx.lineTo(x - r, y + r - 5); ctx.closePath(); ctx.fill(); ctx.stroke()
            ctx.strokeStyle = css(PINK, 0.8); sign(ctx, path, x - 1, y, r * 1.36, 1.6); ctx.strokeStyle = css(CYAN); sign(ctx, path, x + 0.6, y, r * 1.36, 1.6)
        })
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

    // The coat: graphite, with seams of light along the lapels and on the collar.
    const breath = Math.sin(t * 1.4) * 0.7, seam = lost ? RED : CORAL
    const lit = (path: string, width = 1.7) => { line(ctx, path, css(seam, 0.24), width + 4); line(ctx, path, css(seam), width) }
    ctx.save(); ctx.translate(0, breath * 0.6)
    shape(ctx, 'M29 134L26 110C32 104 66 104 71 110L69 134Z', '#0c0e14')
    shape(ctx, 'M0 172C1 149 11 137 30 131L41 126H58L69 130C86 136 93 149 94 172Z', linear(ctx, 0, 0, 94, 0, [[0, '#12141b'], [0.35, '#2b303c'], [0.62, '#20242e'], [1, '#3a4150']]))
    shape(ctx, 'M41 124H58L55 172H44Z', '#0a0b10'); line(ctx, 'M44 136C48 139 52 139 55 136', '#8f98a8', 1.1); slab(ctx, 48, 138, 4, 6, 1, '#aab4c4')
    shape(ctx, 'M30 131L41 126L46 172H33Z', '#343a48'); shape(ctx, 'M69 130L58 126L53 172H67Z', '#3d4454'); lit('M41 127L46 172'); lit('M58 127L53 172')
    // A plate on the shoulder.
    shape(ctx, 'M3 156C4 145 12 137 26 133L31 144C20 146 11 151 7 162Z', linear(ctx, 4, 134, 28, 160, [[0, '#6d7688'], [1, '#2a2f3a']])); line(ctx, 'M8 152C12 145 18 141 27 139', 'rgb(255 255 255 / 0.4)', 1.1); lit('M10 157C14 151 20 148 29 146', 1.3)
    ctx.restore()
    ctx.save(); ctx.translate(0, breath)
    // Neck and head: a hard jaw, a short beard, a plate at the temple.
    shape(ctx, 'M40 100H59L58 131C53 134 46 134 41 131Z', linear(ctx, 40, 0, 59, 0, [[0, '#7a4a42'], [1, '#b87c68']])); line(ctx, 'M43 116V126M46 118V128', css(main, 0.9), 1.3)
    dot(ctx, 30.500, 87, 3.600, '#a8705e', 5.600)
    shape(ctx, 'M32 68C34 55 64 54 67 69L68.500 84C69 93 67 100 62 106L56 112H47L37 106C32 99 30 90 30.500 82Z', linear(ctx, 30, 0, 69, 0, [[0, '#9a6454'], [0.5, '#cf9580'], [1, '#eebfa6']]))
    shape(ctx, 'M30.500 80C31 95 35 103 38 106.500L47 112H53C44 106 39 96 39 80Z', 'rgb(60 20 40 / 0.26)')
    shape(ctx, 'M35 97C42 102 45 98 53 98.500C59 98 61 101 66 95C66 101 64 104 62 106L56 112H47L38 106.500C36 104 35 100 35 97Z', 'rgb(62 58 70 / 0.42)')
    line(ctx, 'M55.500 83L59 94C57 96.500 54 96.500 52 95.500', 'rgb(90 40 34 / 0.65)', 1.500)
    line(ctx, lost ? 'M48 104.500C51 102 56 102 59 104' : 'M48 103C51 104 55 104 59 102', '#6a2e30', 1.700)
    // A seam of an implant runs down the cheek.
    line(ctx, 'M38 88L42 93V101', css(main, 0.9), 1); dot(ctx, 42, 102, 1.3, css(main)); shape(ctx, 'M30 71L39 68.500L40 76L31.500 80Z', '#7c8698'); dot(ctx, 35, 74, 1.6, css(seam))
    for (const x of [46, 62]) {
        if (blink) line(ctx, `M${x - 3.500} 85H${x + 3}`, '#5a3028', 1.500)
        else { dot(ctx, x, 85, 3.600, '#f2f4f6', 2.100); dot(ctx, x + 0.7 + on * 0.6, 85, 1.900, css(main)); dot(ctx, x + 0.7 + on * 0.6, 85, 0.800, '#08121a'); if (on > 0.1) glow(ctx, x + 1, 85, 7, main, 0.6 * on) }
    }
    line(ctx, lost ? 'M40 78L51 82M58 82L67 78' : 'M40 79.500C44 77.500 48 78 51 80M58 80C61 78 64 77.500 67 79', '#4a4e5c', 2.500)
    // Silver hair, shaved at the side and thrown back on top.
    shape(ctx, 'M30 82L31 69L38 65L38 73L32.500 82Z', 'rgb(120 128 146 / 0.6)')
    shape(ctx, 'M31 71C22 54 32 42 50 43C66 42 77 52 72 69C70 62 65 61 58 62C48 63 38 63 31 71Z', linear(ctx, 26, 44, 74, 66, [[0, '#6d7690'], [0.45, '#e8ecf4'], [1, '#a4aec2']]))
    line(ctx, 'M31 64C36 53 46 48 58 49M35 66C42 58 52 55 66 57M29 58C33 50 40 46 48 46', 'rgb(70 78 100 / 0.55)', 1.300)
    if (hot) { const drop = (t * 0.7) % 1; dot(ctx, 65, 76 + drop * 13, 1.700, `rgb(120 210 255 / ${1 - drop})`, 2.500) }
    ctx.restore()
    shape(ctx, 'M30 134L25 112C33 117 39 124 43 133Z', '#2a2f3b'); shape(ctx, 'M69 134L73 111C66 117 60 124 56 133Z', '#454d5e'); lit('M25 112C33 117 39 124 43 133', 1.500); lit('M73 111C66 117 60 124 56 133', 1.500)

    const [ax, ay] = lead(name === 'road' ? lerp(112, 116, on) : name === 'flag' || name === 'speed' ? lerp(112, 124, on) : 112 - on * 6, name === 'road' ? lerp(146, 108, on) : name === 'flag' || name === 'speed' ? lerp(146, 122, on) : 146 - on * 2 + Math.sin(t * 1.7) * 1.500 * on, t, info.still)
    // The chrome arm reaches into the beam.
    const chrome = linear(ctx, 80, 110, 96, 160, [[0, '#f2f6fa'], [0.35, '#9aa6b8'], [0.6, '#5a6474'], [1, '#b8c2d0']])
    const right = limb(ctx, 82, 143, ax, ay, { upper: 23, fore: 27, side: 1, wide: [8.500, 5.600, 4.200], colour: chrome })
    // Its elbow joint and the light inside the forearm.
    dot(ctx, right.ex, right.ey, 5, '#2a303c'); dot(ctx, right.ex, right.ey, 2.200, css(main)); const fx = (k: number) => lerp(right.ex, right.x, k), fy = (k: number) => lerp(right.ey, right.y, k)
    line(ctx, `M${fx(0.32)} ${fy(0.32)}L${fx(0.78)} ${fy(0.78)}`, '#1c2029', 3); line(ctx, `M${fx(0.36)} ${fy(0.36)}L${fx(0.74)} ${fy(0.74)}`, css(main), 1.300)
    shape(ctx, 'M72 137C80 132 92 138 94 150C90 156 80 158 74 154Z', '#333a48'); lit('M94 149C90 156 81 158 74 154', 1.300)
    hand(ctx, right.x, right.y, right.angle, 5.600, '#b4bfce', 'palm', 'rgb(20 26 36 / 0.7)')
    if (on > 0.2) glow(ctx, right.x + Math.cos(right.angle) * 9, right.y + Math.sin(right.angle) * 9, 15, main, 0.55 * on)
    // The deck of light, and the other hand typing on it.
    ctx.globalAlpha = 0.55 + 0.45 * on
    ctx.fillStyle = css(main, 0.14); ctx.strokeStyle = css(main, 0.8); ctx.lineWidth = 1.2; ctx.beginPath(); ctx.moveTo(52, 151); ctx.lineTo(102, 151); ctx.lineTo(107, 165); ctx.lineTo(48, 165); ctx.closePath(); ctx.fill(); ctx.stroke()
    const busy = on > 0 && s < 5 ? 1 : 0.2
    for (let row = 0; row < 3; row++) for (let i = 0; i < 7; i++) { const press = hash(i, row, Math.floor(t * 8 * busy)) > 0.87; ctx.fillStyle = css(press ? YELLOW : main, press ? 1 : 0.38); ctx.fillRect(54 - row + i * (6.700 + row * 0.300), 153 + row * 4, 4.800, 2.500) }
    ctx.globalAlpha = 1
    const beat = Math.floor(t * 5 * busy), [kx, ky] = keys(74 + (hash(beat, 1) - 0.5) * 9, 156 - (beat % 2) * 1.500 * busy, t, info.still)
    const left = limb(ctx, 17, 148, kx, ky, { upper: 27, fore: 36, side: -1, wide: [10, 7.500, 4.600], colour: '#262b36', fold: 'rgb(0 0 0 / 0.4)', cuff: ['#14171f', 3] })
    lit(`M${left.x - Math.cos(left.angle) * 4 - Math.sin(left.angle) * 5} ${left.y - Math.sin(left.angle) * 4 + Math.cos(left.angle) * 5}L${left.x - Math.cos(left.angle) * 4 + Math.sin(left.angle) * 5} ${left.y - Math.sin(left.angle) * 4 - Math.cos(left.angle) * 5}`, 1.200)
    hand(ctx, left.x, left.y, left.angle + 0.15, 5.400, '#c98f7a', 'keys')
    void w
}) }
