import { clamp, css, drawStop, ease, fbm, glow, hash, lerp, linear, sign, TAU, type Ctx, type RGB } from '../scenes/kit'
import { broken, cross, crowd, dot, gauges, hero, label, limb, line, shape, slab, travel, wave } from '../scenes/hero'

const FONT = "'XKP Playfair', Georgia, serif"
const metal = (ctx: Ctx, x0: number, y0: number, x1: number, y1: number, copper = false) => linear(ctx, x0, y0, x1, y1, copper
    ? [[0, '#ffc49a'], [0.3, '#d47a48'], [0.62, '#8a4020'], [0.85, '#c06a3a'], [1, '#5a2410']]
    : [[0, '#fff0c0'], [0.28, '#dcaa58'], [0.6, '#8c5f28'], [0.84, '#c89648'], [1, '#5e3c14']])
const rivets = (ctx: Ctx, points: [number, number][], r = 1.7) => { for (const [x, y] of points) { dot(ctx, x, y + 0.6, r, 'rgb(40 18 4 / 0.8)'); dot(ctx, x, y, r * 0.86, '#ffe4a4') } }

function cog(ctx: Ctx, x: number, y: number, r: number, teeth: number, turn: number, fill: string | CanvasGradient) {
    ctx.beginPath()
    for (let i = 0; i < teeth; i++) for (const [shift, far] of [[-0.3, 0.86], [-0.17, 1], [0.17, 1], [0.3, 0.86]]) { const a = turn + ((i + shift) / teeth) * TAU; ctx.lineTo(x + Math.cos(a) * r * far, y + Math.sin(a) * r * far) }
    ctx.closePath(); ctx.fillStyle = fill; ctx.fill(); ctx.strokeStyle = 'rgb(40 18 4 / 0.8)'; ctx.lineWidth = 1; ctx.stroke()
}

/** A brass servant in a top hat. Whatever he shows, he does it by turning his crank. */
export const automaton = () => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act
    const eye: RGB = lost ? [255, 70, 40] : info.tone === 'warn' ? [255, 170, 40] : [255, 214, 120]
    // The crank turns while something is coming out or going back.
    const work = on > 0 && on < 1 ? 1 : name === 'speed' && on > 0 ? lerp(0.3, 1.3, force) : name === 'road' && play.far < info.road.length - 1 && !lost && on > 0 ? 1 : 0.06
    turned += clamp(t - before, 0, 0.1) * work * 7; before = t
    const cx = 100, cy = 124, hx = cx + Math.cos(turned) * 11, hy = cy + Math.sin(turned) * 11

    if (name === 'flag') {
        const lift = (1 - on) * 86, mast = 116
        slab(ctx, mast - 2, 14, 4, 148, 2, metal(ctx, mast - 2, 0, mast + 2, 0)); dot(ctx, mast, 13, 4.4, metal(ctx, mast - 4, 9, mast + 4, 17)); slab(ctx, mast - 12, 158, 24, 6, 2, metal(ctx, 0, 158, 0, 164))
        ctx.save(); ctx.beginPath(); ctx.rect(0, 0, w, 158); ctx.clip()
        ctx.globalAlpha = clamp(on * 3)
        wave(ctx, info.flag, mast + 3, 22 + lift, 90, 60, t)
        ctx.restore()
        if (info.ping && on > 0) { ctx.globalAlpha = on; slab(ctx, 130, 112, 68, 24, 4, metal(ctx, 0, 112, 0, 136)); ctx.strokeStyle = '#4a2a0c'; ctx.lineWidth = 1; ctx.stroke(); rivets(ctx, [[135, 124], [193, 124]]); label(ctx, info.ping + ' мс', 164, 125, `700 15px ${FONT}`, '#2a1606'); ctx.globalAlpha = 1 }
    } else if (name === 'speed' && on > 0) {
        // A pressure gauge comes up on a pipe.
        const x = 160, y = 92 + (1 - on) * 96, r = 47, shake = info.still ? 0 : (fbm(t * 3, 4, 2, 3) - 0.5) * 0.16
        slab(ctx, x - 7, y + 30, 14, 80, 0, metal(ctx, x - 7, 0, x + 7, 0, true))
        dot(ctx, x, y + 2, r + 1, 'rgb(0 0 0 / 0.4)'); dot(ctx, x, y, r, metal(ctx, x - r, y - r, x + r, y + r)); dot(ctx, x, y, r * 0.84, '#fbeecb')
        const angle = (v: number) => -Math.PI / 2 + lerp(-2.1, 2.1, v)
        ctx.strokeStyle = '#b8401c'; ctx.lineWidth = 4; ctx.beginPath(); ctx.arc(x, y, r * 0.72, angle(0.82), angle(1)); ctx.stroke()
        for (let i = 0; i <= 12; i++) { const a = angle(i / 12), long = i % 4 ? 4 : 8; ctx.strokeStyle = '#3c1f0c'; ctx.lineWidth = i % 4 ? 1 : 2; ctx.beginPath(); ctx.moveTo(x + Math.cos(a) * r * 0.78, y + Math.sin(a) * r * 0.78); ctx.lineTo(x + Math.cos(a) * (r * 0.78 - long), y + Math.sin(a) * (r * 0.78 - long)); ctx.stroke() }
        label(ctx, String(Math.round(info.down)), x, y + 17, `700 17px ${FONT}`, '#3c1f0c'); label(ctx, 'Мбит/с', x, y + 30, `700 10.5px ${FONT}`, '#3c1f0c')
        const a = angle(force * ease((s - 0.8) / 1.4)) + shake
        ctx.strokeStyle = '#8a1c10'; ctx.lineWidth = 3; ctx.beginPath(); ctx.moveTo(x - Math.cos(a) * 8, y - Math.sin(a) * 8); ctx.lineTo(x + Math.cos(a) * r * 0.66, y + Math.sin(a) * r * 0.66); ctx.stroke(); dot(ctx, x, y, 5, metal(ctx, x - 5, y - 5, x + 5, y + 5))
        rivets(ctx, Array.from({ length: 8 }, (_, i): [number, number] => [x + Math.cos((i / 8) * TAU + 0.4) * r * 0.92, y + Math.sin((i / 8) * TAU + 0.4) * r * 0.92]))
        dot(ctx, x - 14, y - 22, 17, 'rgb(255 255 255 / 0.35)', 8, -0.5)
    } else if (name === 'load' && on > 0) {
        // Glass tubes in brass caps: the hotter the redder.
        gauges(play, { ink: '#ffdc94', font: `700 14px ${FONT}` }, (x, level, _i, top, foot) => {
            slab(ctx, x - 8, top, 16, foot - top, 8, '#1a0c05')
            const y = lerp(foot - 6, top + 6, level); slab(ctx, x - 6, y, 12, foot - 2 - y, 6, linear(ctx, 0, top, 0, foot, [[0, '#ff4a1c'], [0.4, '#ff9a3c'], [1, '#ffd27a']])); slab(ctx, x - 5, top + 5, 2.6, foot - top - 12, 1.3, 'rgb(255 255 255 / 0.4)')
            for (let i = 1; i < 6; i++) { ctx.fillStyle = 'rgb(255 220 148 / 0.6)'; ctx.fillRect(x + 9, lerp(foot, top, i / 6), i % 3 ? 3 : 5, 1.2) }
            for (const y0 of [top - 3, foot - 5]) slab(ctx, x - 10, y0, 20, 8, 2.5, metal(ctx, x - 10, y0, x + 10, y0 + 8))
        })
    } else if (name === 'devices' && on > 0) {
        crowd(play, { ink: '#ffdc94', font: `700 14px ${FONT}` }, (x, y, size, path, k, i) => {
            const r = size * 0.45 * k
            cog(ctx, x, y, r, 12, (i % 2 ? -1 : 1) * t * 0.3, metal(ctx, x - r, y - r, x + r, y + r)); dot(ctx, x, y, r * 0.72, '#2a1206')
            ctx.strokeStyle = '#ffdc94'; sign(ctx, path, x, y, r * 1.02, 1.7)
        })
    } else if (name === 'road' && on > 0) {
        // Pneumatic mail: a glass pipe grows from one porthole to another.
        const y = play.air, first = play.stop(0), step = play.stop(1) - first, end = first + play.far * step
        ctx.globalAlpha = on
        if (end > first) { ctx.fillStyle = metal(ctx, 0, y - 7, 0, y + 7); ctx.fillRect(first, y - 7, end - first, 14); ctx.fillStyle = 'rgb(30 14 4 / 0.82)'; ctx.fillRect(first, y - 4, end - first, 8); ctx.fillStyle = 'rgb(255 255 255 / 0.3)'; ctx.fillRect(first, y - 3.4, end - first, 1.6) }
        travel(play, 3, at => { const x = first + at * step; slab(ctx, x - 7, y - 3, 14, 6, 3, '#fff0c0'); slab(ctx, x - 7, y - 3, 4, 6, 2, '#c8481c') })
        info.road.forEach((stop, i) => {
            const k = play.shown(i), x = play.stop(i)
            if (k <= 0) return
            ctx.globalAlpha = k
            dot(ctx, x, y + 1.6, 20, 'rgb(0 0 0 / 0.45)'); dot(ctx, x, y, 19.4, metal(ctx, x - 19, y - 19, x + 19, y + 19)); dot(ctx, x, y, 15.4, i === info.gap ? '#4a1408' : '#1c0f06')
            ctx.strokeStyle = '#ffdc94'; ctx.save(); ctx.beginPath(); ctx.arc(x, y, 15.4, 0, TAU); ctx.clip(); drawStop(ctx, stop, x, y, stop.flag ? 26 : 18, 2); ctx.restore()
            rivets(ctx, [[x - 17.4, y], [x + 17.4, y], [x, y - 17.4], [x, y + 17.4]], 1.3)
        })
        const gap = broken(play)
        if (gap >= 0) {
            ctx.globalAlpha = on; const x = first + gap * step
            for (let i = 0; i < 7; i++) { const k = (t * 0.8 + i / 7) % 1; dot(ctx, x + (hash(i, 2) - 0.2) * 22 * k, y + (hash(i, 3) - 0.5) * 34 * k, 2 + k * 6, `rgb(240 232 220 / ${0.6 * (1 - k)})`) }
            cross(ctx, x, y, 6, '#ff5a30', 3.4)
        }
    }
    ctx.globalAlpha = 1

    // The gearbox with the crank.
    slab(ctx, 76, 116, 30, 16, 5, metal(ctx, 0, 116, 0, 132, true)); slab(ctx, 92, 128, 16, 36, 2, metal(ctx, 92, 0, 108, 0)); slab(ctx, 86, 160, 28, 5, 2, metal(ctx, 0, 160, 0, 165))
    cog(ctx, cx, cy, 13, 9, turned, metal(ctx, cx - 13, cy - 13, cx + 13, cy + 13))
    dot(ctx, cx, cy, 3.4, '#3a1c08')
    line(ctx, `M${cx} ${cy}L${hx} ${hy}`, '#5a2410', 4.4)

    // Steam from the pipe on his shoulder: thicker when the router works hard.
    for (let i = 0; i < 5; i++) { const k = (t * 0.32 + i / 5) % 1, thick = lerp(0.2, 0.6, clamp(info.cpu / 60)); dot(ctx, 14 - k * 8 + Math.sin(k * 5 + i) * 3, 74 - k * 46, 3 + k * 8, `rgb(236 226 210 / ${thick * (1 - k)})`) }
    slab(ctx, 10, 78, 8, 30, 2, metal(ctx, 10, 0, 18, 0, true)); slab(ctx, 8, 75, 12, 5, 2, metal(ctx, 8, 0, 20, 0))
    // Legs, the body of a boiler, a door with fire behind it.
    for (const x of [30, 52]) { slab(ctx, x, 146, 9, 16, 2, metal(ctx, x, 0, x + 9, 0, true)); slab(ctx, x - 4, 159, 17, 7, 3, metal(ctx, 0, 159, 0, 166)) }
    shape(ctx, 'M18 104C18 96 28 94 46 94C64 94 74 96 74 104L71 140C70 149 60 152 46 152C32 152 22 149 21 140Z', metal(ctx, 18, 100, 76, 146))
    line(ctx, 'M20 110C30 113 62 113 73 110M22 140C32 144 60 144 70 140', 'rgb(50 24 6 / 0.65)', 1.4)
    rivets(ctx, [[25, 105], [36, 107], [56, 107], [67, 105], [26, 146], [46, 149], [66, 146]])
    dot(ctx, 46, 126, 11, metal(ctx, 36, 116, 56, 136, true)); dot(ctx, 46, 126, 8, '#200c04')
    glow(ctx, 46, 128, 13, lost ? [120, 60, 40] : [255, 140, 40], 0.7 + 0.25 * Math.sin(t * 9) * Math.sin(t * 5.3))
    line(ctx, 'M41 119.500V132.500M46 118.500V133.500M51 119.500V132.500', '#7a4a1c', 1.7)
    // Head: a jaw that clacks, round eyes, a moustache of a gentleman and a top hat.
    const nod = Math.sin(t * 1.3) * 0.7
    ctx.save(); ctx.translate(46, 92 + nod); ctx.rotate((name === 'road' && on > 0 ? -0.09 : 0) * on + Math.sin(t * 0.8) * 0.015); ctx.translate(-46, -92)
    slab(ctx, 38, 88, 16, 9, 2, '#6a3a14')
    slab(ctx, 23, 54, 46, 37, 13, metal(ctx, 23, 54, 69, 91))
    for (const x of [35.5, 57.5]) {
        dot(ctx, x, 69, 9.6, metal(ctx, x + 9, 78, x - 9, 60, true)); dot(ctx, x, 69, 7, '#241006')
        if (blink) line(ctx, `M${x - 5} 69H${x + 5}`, '#c89648', 2.6)
        else { dot(ctx, x, 69, 6, css(eye)); dot(ctx, x + 1.4 + on * 1.2, 69 - on, 2.4, '#4a1c04'); dot(ctx, x - 2, 66.5, 1.7, '#ffffff'); glow(ctx, x, 69, 14, eye, 0.4) }
    }
    shape(ctx, 'M46 80C40 76 32 78 26 84C34 85 41 86 46 82.500C51 86 58 85 66 84C60 78 52 76 46 80Z', '#4a2410')
    line(ctx, lost ? 'M41 88.500C44 86.500 48 86.500 51 88.500' : 'M40 87C44 89.500 48 89.500 52 87', '#3a1c08', 1.7)
    shape(ctx, 'M14 55C24 50 68 50 78 55C68 60 24 60 14 55Z', '#1c1210'); shape(ctx, 'M28 54L25 20C36 15 56 15 67 20L64 54C52 57 40 57 28 54Z', linear(ctx, 25, 0, 67, 0, [[0, '#4a3630'], [0.3, '#2c1e1a'], [1, '#120a08']]))
    shape(ctx, 'M27.400 46L28 54C40 57 52 57 64 54L64.700 46C52 49.500 40 49.500 27.400 46Z', '#8a2a1c'); dot(ctx, 46, 19, 20, '#3a2a26', 2.8)
    cog(ctx, 58, 45, 7, 8, turned * 0.6, metal(ctx, 51, 38, 65, 52)); dot(ctx, 58, 45, 2, '#2a1206')
    if (hot) for (let i = 0; i < 3; i++) { const k = (t * 0.9 + i / 3) % 1; dot(ctx, 70 + k * 14, 62 - k * 12, 2 + k * 4, `rgb(255 255 255 / ${0.7 * (1 - k)})`) }
    ctx.restore()
    // Arms of brass: one rests at his side, the other turns the crank.
    const steelArm = (x: number, y: number, tx: number, ty: number, side: 1 | -1) => {
        const joint = limb(ctx, x, y, tx, ty, { upper: 20, fore: 22, side, wide: [4.6, 3.6, 3], colour: '#5a3010' })
        limb(ctx, x, y, tx, ty, { upper: 20, fore: 22, side, wide: [3.4, 2.5, 2], colour: '#e8b868' })
        for (const [cx2, cy2, r] of [[x, y, 6.4], [joint.ex, joint.ey, 4.8]]) { dot(ctx, cx2, cy2, r, metal(ctx, cx2 - r, cy2 - r, cx2 + r, cy2 + r, true)); dot(ctx, cx2, cy2, r * 0.34, '#4a2010') }
        // A mitten of two plates holds the handle.
        ctx.save(); ctx.translate(joint.x, joint.y); ctx.rotate(joint.angle)
        slab(ctx, -5, -4, 5, 8, 1.6, metal(ctx, 0, -4, 0, 4)); shape(ctx, 'M0 -4.500C7 -6 10 -3 9 -0.500L2 0Z', '#c06a3a'); shape(ctx, 'M0 4.500C7 6 10 3 9 0.500L2 0Z', '#9a4e26')
        ctx.restore()
    }
    steelArm(20, 109, 15 + Math.sin(t * 1.3), 147, -1)
    steelArm(71, 108, hx - 4, hy, 1)
    dot(ctx, hx, hy, 3, '#4a2010'); dot(ctx, hx - 0.8, hy - 0.8, 1.2, '#ffe4a4')
})
let turned = 0, before = 0
