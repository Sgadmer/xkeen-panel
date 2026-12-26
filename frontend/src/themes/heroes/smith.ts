import { clamp, css, drawStop, ease, glow, hash, lerp, linear, ramp, sign, type Ctx } from '../scenes/kit'
import { broken, cross, crowd, dot, flame, gauges, hand, hero, label, limb, line, rate, shape, slab, travel, wave } from '../scenes/hero'

const FONT = "'XKP Russo', sans-serif"
const heat = (k: number, alpha = 1) => css(ramp([[0, '#5b666e'], [0.35, '#a8321a'], [0.65, '#ff7a24'], [1, '#fff0b0']], k), alpha)
const steel = (ctx: Ctx, y0: number, y1: number) => linear(ctx, 0, y0, 0, y1, [[0, '#dfe6eb'], [0.45, '#8b979f'], [0.55, '#626d75'], [1, '#39424a']])

/** A smith at the anvil: the flag, the chain of the way out and the signs come from under his hammer. */
export const smith = () => { let work = 0; return hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, ax = 122, top = 126
    // A blow every 1.1 seconds while there is something to forge.
    const busy = on > 0.05 && (name === 'road' ? play.far < info.road.length - 1 || lost : name === 'flag' ? s < 2.2 : false)
    const beat = (s % 1.1) / 1.1, strike = busy ? (beat < 0.62 ? ease(beat / 0.62) : 1 - clamp((beat - 0.62) / 0.12)) : 0, hit = busy && beat > 0.74 ? (beat - 0.74) / 0.26 : -1

    // The hearth behind: its fire is as strong as the line.
    const fire = name === 'speed' ? on : 0
    if (fire > 0) {
        const tall = lerp(26, 112, force) * fire, x = 164
        slab(ctx, x - 40, 146, 80, 18, 3, linear(ctx, 0, 146, 0, 164, [[0, '#7a868e'], [1, '#23292e']])); slab(ctx, x - 34, 140, 68, 8, 2, '#1c2024')
        glow(ctx, x, 132, 86, [255, 110, 30], 0.5 * fire)
        flame(ctx, x, 142, 62, tall, t, fire)
        for (let i = 0; i < 6; i++) { ctx.fillStyle = i % 2 ? '#ff7a24' : '#3a1a10'; ctx.beginPath(); ctx.arc(x - 28 + i * 11, 142, 6, 0, 7); ctx.fill() }
        ctx.globalAlpha = fire; rate(play, x, 4, 21, FONT, '#ffd9a0', '#1a1412'); ctx.globalAlpha = 1
    }
    // The anvil.
    shape(ctx, `M${ax - 34} ${top}H${ax + 30}V${top + 8}C${ax + 22} ${top + 12} ${ax + 13} ${top + 14} ${ax + 12} ${top + 22}L${ax + 18} ${top + 38}H${ax - 18}L${ax - 12} ${top + 22}C${ax - 14} ${top + 14} ${ax - 32} ${top + 12} ${ax - 34} ${top}Z`, linear(ctx, 0, top, 0, 166, [[0, '#aab5bc'], [0.14, '#616c74'], [1, '#1d2226']]))
    line(ctx, `M${ax - 32} ${top + 1}H${ax + 29}`, '#e8eef2', 1.6)

    if (name === 'flag' && on > 0) {
        // First a hot bar under the hammer, then the plate goes up on its chains and cools.
        const rise = ease((s - 1.9) / 1), flat = clamp(s / 2)
        if (rise < 1 && s < 4) { glow(ctx, ax, top - 3, 30, [255, 120, 40], 0.7 * (1 - rise)); slab(ctx, ax - lerp(13, 24, flat), top - lerp(11, 5, flat), lerp(26, 48, flat), lerp(11, 5, flat), 2, heat(1, 1 - rise)) }
        if (rise > 0) {
            const x = 114, wide = 92, tall = 62, y = lerp(top - 30, 24, rise) - (1 - on) * (s > 4 ? 100 : 0), k = rise
            ctx.save(); ctx.globalAlpha = clamp(rise * 2)
            ctx.strokeStyle = '#98a4ac'; ctx.lineWidth = 2; ctx.setLineDash([4, 3]); for (const dx of [10, wide - 10]) { ctx.beginPath(); ctx.moveTo(x + dx, -20); ctx.lineTo(x + dx, y); ctx.stroke() } ctx.setLineDash([])
            const middle = x + wide / 2, swing = Math.sin(t * 1.8) * 0.02 * k
            ctx.translate(middle, y); ctx.rotate(swing); ctx.scale(lerp(0.5, 1, k), lerp(0.3, 1, k)); ctx.translate(-middle, -y)
            slab(ctx, x - 5, y - 5, wide + 10, tall + 10, 4, steel(ctx, y - 5, y + tall + 5))
            const cool = clamp((s - 2.6) / 2.6)
            wave(ctx, info.flag, x, y, wide, tall, 0, 0)
            if (cool < 1) { ctx.fillStyle = css(ramp([[0, '#a8321a'], [1, '#ffd070']], 1 - cool), 0.95 * (1 - cool)); ctx.fillRect(x - 5, y - 5, wide + 10, tall + 10) }
            for (const [dx, dy] of [[-1, -1], [wide + 1, -1], [-1, tall + 1], [wide + 1, tall + 1]]) dot(ctx, x + dx, y + dy, 2, '#eef3f6')
            ctx.restore()
            if (info.ping && rise >= 1) { ctx.globalAlpha = on * cool; label(ctx, info.ping + ' мс', middle, 107, `400 16px ${FONT}`, '#eaf0f3', '#1c2024'); ctx.globalAlpha = 1 }
        }
    } else if (name === 'load' && on > 0) {
        // Bars of iron: the greater the load, the higher they are heated.
        gauges(play, { ink: '#eaf0f3', font: `400 14px ${FONT}`, edge: '#1c2024', icon: '#ffbf84' }, (x, level, _i, top, foot) => {
            slab(ctx, x - 9, top - 2, 18, foot - top + 4, 3, steel(ctx, top, foot)); slab(ctx, x - 6.500, top, 13, foot - top, 2, '#15191c')
            const y = lerp(foot, top, level); glow(ctx, x, (y + foot) / 2, 24, [255, 120, 40], 0.4 * level); slab(ctx, x - 5, y, 10, foot - y, 1.500, linear(ctx, 0, top, 0, foot, [[0, '#fff0b0'], [0.4, '#ff9a2c'], [1, '#c23a16']]))
        })
    } else if (name === 'devices' && on > 0) {
        crowd(play, { ink: '#eaf0f3', font: `400 14px ${FONT}`, edge: '#1c2024' }, (x, y, size, path, k) => {
            const r = size * 0.44 * k
            slab(ctx, x - r, y - r, r * 2, r * 2, 3, steel(ctx, y - r, y + r)); slab(ctx, x - r + 2, y - r + 2, r * 2 - 4, r * 2 - 4, 2, '#1c2126')
            ctx.strokeStyle = heat(clamp(1.1 - (s - 1) / 2.5) * 0.6 + 0.4); sign(ctx, path, x, y, r * 1.35, 1.9)
        })
    } else if (name === 'road' && on > 0) {
        const y = play.air, first = play.stop(0), step = play.stop(1) - first, end = first + play.far * step
        ctx.globalAlpha = on
        // Links of the chain: the newest are still red.
        for (let x = first, i = 0; x < end; x += 7, i++) { const age = clamp((end - x) / 70), warm = play.far >= info.road.length - 1 ? 0 : 1 - age; ctx.strokeStyle = warm > 0.05 ? heat(0.35 + warm * 0.6) : '#a9b5bd'; ctx.lineWidth = 2.6; ctx.beginPath(); if (i % 2) { ctx.moveTo(x - 4, y); ctx.lineTo(x + 5, y) } else ctx.ellipse(x, y, 5.2, 3.6, 0, 0, 7); ctx.stroke() }
        travel(play, 3, at => { const x = first + at * step; glow(ctx, x, y, 12, [255, 150, 50], 0.9); dot(ctx, x, y, 3.4, '#fff0b0') })
        info.road.forEach((stop, i) => {
            const k = play.shown(i), x = play.stop(i), warm = clamp(1 - (s - 0.8 - i * 1.1) / 1.8)
            if (k <= 0) return
            ctx.globalAlpha = k
            slab(ctx, x - 18, y - 15, 36, 30, 4, steel(ctx, y - 15, y + 15)); slab(ctx, x - 15.500, y - 12.500, 31, 25, 2, i === info.gap ? '#3a1410' : '#1c2126')
            ctx.strokeStyle = '#ffbf84'; drawStop(ctx, stop, x, y, stop.flag ? 26 : 19, 2)
            if (i && warm > 0 && !lost) { ctx.fillStyle = `rgb(255 120 30 / ${warm * 0.7})`; ctx.fillRect(x - 18, y - 15, 36, 30) }
        })
        const gap = broken(play)
        if (gap >= 0) { ctx.globalAlpha = on; glow(ctx, first + gap * step, y, 18, [255, 60, 30], 0.8); cross(ctx, first + gap * step, y, 6, '#ff5a30', 3.4) }
        ctx.globalAlpha = 1
        if (busy) { glow(ctx, ax, top - 3, 24, [255, 120, 40], 0.7); slab(ctx, ax - 12, top - 6, 24, 6, 2, heat(lost ? 0.4 : 0.95)) }
    }

    // The smith.
    const lean = strike * -0.05 + (hit >= 0 ? (1 - hit) * 0.05 : 0), breath = Math.sin(t * 1.5) * 0.6
    ctx.save(); ctx.translate(46, 166); ctx.rotate(lean); ctx.translate(-46, -166 + breath)
    slab(ctx, 26, 146, 17, 24, 3, '#23282d'); slab(ctx, 48, 146, 17, 24, 3, '#1c2125')
    shape(ctx, 'M12 150C8 122 18 106 46 105C74 106 82 122 78 150Z', linear(ctx, 10, 0, 80, 0, [[0, '#3a4a56'], [1, '#5d7382']]))
    shape(ctx, 'M26 118H64L68 158H22Z', linear(ctx, 22, 0, 68, 0, [[0, '#5a321c'], [0.6, '#8a5230'], [1, '#a8683e']]))
    line(ctx, 'M26 118L33 105M64 118L58 105', '#6a3c22', 4); slab(ctx, 34, 136, 23, 12, 2, '#6a3c22'); dot(ctx, 28, 121, 1.8, '#ffd9a0'); dot(ctx, 62, 121, 1.8, '#ffd9a0')
    // Head: a bald crown with goggles pushed up, thick brows and a red beard.
    shape(ctx, 'M24 80C24 62 34 55 46 55C58 55 69 62 69 80C69 96 60 106 46 106C32 106 24 96 24 80Z', linear(ctx, 24, 0, 70, 0, [[0, '#b87a5a'], [0.6, '#e0a07a'], [1, '#f4bc94']]))
    dot(ctx, 23.500, 84, 4, '#b87a5a', 6); dot(ctx, 69, 84, 3.4, '#e0a07a', 5.4)
    shape(ctx, 'M23 86C26 92 36 92 40 91C44 88 50 88 54 91C58 92 66 92 70 86C74 108 62 126 47 128C32 126 19 108 23 86Z', linear(ctx, 0, 86, 0, 128, [[0, '#e0702c'], [1, '#8a3412']]))
    line(ctx, 'M34 100C36 108 39 114 43 119M47 101V122M60 100C58 108 55 114 51 119', 'rgb(90 26 6 / 0.55)', 1.6)
    shape(ctx, 'M47 90C41 86 33 88 29 95C36 98 43 97 47 93C51 97 58 98 65 95C61 88 53 86 47 90Z', '#f08a40')
    if (lost) dot(ctx, 47, 99, 4, '#5a1c10', 2.6); else line(ctx, 'M43 98.500C45.500 100.500 48.500 100.500 51 98.500', '#5a1c10', 1.8)
    dot(ctx, 49, 84, 4.4, '#e89a78', 4)
    for (const x of [38, 58]) { if (blink) line(ctx, `M${x - 3} 79H${x + 3}`, '#7a4a34', 1.8); else { dot(ctx, x, 79, 3.4, '#ffffff'); dot(ctx, x + 1 + on * 0.6, 79 - (name === 'road' ? on * 1.2 : 0), 1.9, '#20262a') } }
    line(ctx, lost ? 'M33 72L42 74.500M54 74.500L63 72' : 'M33 74C36 71 40 71 43 73.500M53 73.500C56 71 60 71 63 74', '#b04e1c', 3.4)
    slab(ctx, 23, 61, 47, 5, 2, '#2c2018'); for (const x of [38, 57]) { dot(ctx, x, 62.500, 8, '#6d7a83'); dot(ctx, x, 62.500, 5.700, lost ? '#7a1c12' : linear(ctx, x - 5, 57, x + 5, 68, [[0, '#ffd9a0'], [0.4, '#e0761c'], [1, '#5a200a']])); dot(ctx, x - 1.8, 60.500, 1.500, '#ffffff') }
    if (hot || busy) { const drop = (t * 0.8) % 1; dot(ctx, 30, 70 + drop * 13, 1.700, `rgb(150 215 245 / ${(1 - drop) * (hot ? 1 : 0.6)})`, 2.600) }
    ctx.restore()

    // The left hand holds the bar with tongs, the right one swings the hammer from the elbow.
    const SLEEVE = '#4c6172', DARK = '#35454f', skin = '#e0a07a'
    work += (Number(busy) - work) * (info.still ? 1 : 0.16)
    const lx = lerp(23, 62, work), ly = lerp(152, 141, work)
    if (work > 0.6) { line(ctx, `M${lx + 4} ${ly - 1}L${ax - 13} ${top - 4}`, '#8b979f', 2.6); line(ctx, `M${lx + 4} ${ly + 2}L${ax - 13} ${top - 1}`, '#5d6a72', 2.6) }
    const left = limb(ctx, 20, 120 + breath, lx, ly, { upper: 21, fore: 25, side: -1, wide: [8.6, 7, 5.6], colour: DARK, fold: 'rgb(0 0 0 / 0.3)', cuff: ['#6a3c22', 6] })
    hand(ctx, left.x, left.y, left.angle, 6, '#c88a66', work > 0.6 ? 'fist' : 'palm')
    // Up over the shoulder, down on the bar: the forearm and the hammer turn together.
    const swing = lerp(0, strike, work), gx = lerp(82, lerp(97, 85, swing), work), gy = lerp(150, lerp(117, 92, swing), work), tilt = lerp(1.45, lerp(0.04, -1.5, swing), work)
    const right = limb(ctx, 73, 119 + breath, gx, gy, { upper: 21, fore: 24, side: 1, wide: [9, 7.400, 6], colour: SLEEVE, fold: 'rgb(0 0 0 / 0.25)', cuff: ['#6a3c22', 6] })
    ctx.save(); ctx.translate(right.x, right.y); ctx.rotate(tilt)
    slab(ctx, -9, -2.300, 40, 4.600, 2, linear(ctx, 0, -2, 0, 3, [[0, '#c08a52'], [1, '#7a4e28']])); slab(ctx, 23, -9.500, 13, 20, 2.500, linear(ctx, 23, 0, 36, 0, [[0, '#dfe6eb'], [0.5, '#8b979f'], [1, '#4a545c']])); slab(ctx, 23, 8, 13, 2.500, 1, '#2c3338')
    ctx.restore()
    hand(ctx, right.x, right.y, work > 0.5 ? tilt + Math.PI / 2 - 1.2 : right.angle, 6.4, skin, 'fist')
    if (hit >= 0) {
        glow(ctx, ax, top - 5, 34, [255, 200, 110], 1 - hit)
        for (let i = 0; i < 16; i++) { const a = -Math.PI * hash(i, act.turn, 5), v = lerp(20, 62, hash(i, 6)), x = ax + Math.cos(a) * v * hit, y = top - 5 + Math.sin(a) * v * hit + 34 * hit * hit; line2(ctx, x, y, x - Math.cos(a) * 5, y - Math.sin(a) * 5, `rgb(255 ${190 - hit * 90} 80 / ${1 - hit})`) }
    }
    void w
}) }
const line2 = (ctx: Ctx, x0: number, y0: number, x1: number, y1: number, colour: string) => { ctx.strokeStyle = colour; ctx.lineWidth = 1.8; ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke() }
