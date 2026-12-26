import { clamp, css, drawStop, ease, glow, hash, lerp, linear, mix, sign, SIGNS, TAU, type Ctx, type Info, type RGB } from '../scenes/kit'
import { broken, cross, dot, grow, hero, label, line, pale as faint, travel, wave } from '../scenes/hero'

const FONT = "system-ui, 'Segoe UI', sans-serif"
const WHITE: RGB = [255, 255, 255], BLACK: RGB = [0, 0, 0]

function bubble(ctx: Ctx, x: number, y: number, r: number, colour: RGB, draw?: () => void) {
    const inside = ctx.createRadialGradient(x, y + r * 0.4, r * 0.1, x, y, r)
    inside.addColorStop(0, css(mix(colour, WHITE, 0.2), 0.36)); inside.addColorStop(0.72, css(colour, 0.22)); inside.addColorStop(0.94, css(mix(colour, WHITE, 0.4), 0.55)); inside.addColorStop(1, css(WHITE, 0.75))
    dot(ctx, x, y, r, '#05070c'); dot(ctx, x, y, r, inside)
    if (draw) { ctx.save(); ctx.beginPath(); ctx.arc(x, y, r - 1, 0, TAU); ctx.clip(); draw(); ctx.restore() }
    dot(ctx, x, y - r * 0.46, r * 0.68, linear(ctx, 0, y - r * 0.95, 0, y, [[0, 'rgb(255 255 255 / 0.8)'], [1, 'rgb(255 255 255 / 0.03)']]), r * 0.42)
    dot(ctx, x + r * 0.34, y + r * 0.66, r * 0.2, 'rgb(255 255 255 / 0.35)', r * 0.08, -0.5)
}

/** An octopus of glass: blows bubbles, and in each there is something to see. */
export const octopus = (hue: (info: Info) => RGB) => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, px = 160, colour = hue(info)
    const skin: RGB = lost ? [214, 40, 52] : hot ? [255, 110, 60] : colour, pale = mix(skin, WHITE, 0.55), deep = mix(skin, BLACK, 0.55)
    let tx = 92, ty = 118

    if ((name === 'flag' || name === 'trick') && on > 0) {
        const y = 72 + Math.sin(t * 1.2) * 3, r = 48
        grow(ctx, lerp(84, px, ease(s / 1.2)), lerp(112, y, ease(s / 1.2)), on, () => {
            const x = lerp(84, px, ease(s / 1.2)), yy = lerp(112, y, ease(s / 1.2))
            glow(ctx, x, yy, r * 1.5, colour, 0.35)
            bubble(ctx, x, yy, r, colour, () => {
                if (name === 'flag') wave(ctx, info.flag, x - 36, yy - 22, 72, 48, t, 0.6)
                else { ctx.shadowColor = css(mix(colour, WHITE, 0.4)); ctx.shadowBlur = 12 * play.k; ctx.strokeStyle = '#ffffff'; sign(ctx, SIGNS[info.page] ?? SIGNS[0], x, yy + 3, 48, 3.4) }
            })
        })
        if (name === 'flag' && info.ping) { ctx.globalAlpha = on * ease(s - 1); label(ctx, info.ping + ' мс', px, 143, `600 17px ${FONT}`, '#ffffff', '#0b0d12'); ctx.globalAlpha = 1 }
        tx = lerp(92, 112, on); ty = lerp(118, 98, on)
    } else if (name === 'speed' && on > 0) {
        // A flask that fills up; bubbles rush through it as fast as the line.
        const x = px - 25, wide = 50, top = 40, foot = 158, level = lerp(foot, top + 8, force * ease((s - 0.4) / 1.4))
        ctx.save(); ctx.globalAlpha = on
        glow(ctx, px, foot, 70, colour, 0.5)
        const glass = new Path2D(); glass.roundRect(x, top, wide, foot - top, 25)
        ctx.fillStyle = '#05070c'; ctx.fill(glass); ctx.save(); ctx.clip(glass)
        ctx.fillStyle = linear(ctx, 0, level, 0, foot, [[0, css(mix(colour, WHITE, 0.45))], [1, css(mix(colour, BLACK, 0.25))]])
        ctx.beginPath(); ctx.moveTo(x, foot); for (let i = 0; i <= wide; i += 2) ctx.lineTo(x + i, level + Math.sin(i * 0.16 + t * 4) * 2.6); ctx.lineTo(x + wide, foot); ctx.fill()
        for (let i = 0; i < 16; i++) { const k = (t * lerp(0.2, 1.1, force) * lerp(0.7, 1.3, hash(i, 1)) + hash(i, 2)) % 1; ctx.strokeStyle = 'rgb(255 255 255 / 0.8)'; ctx.lineWidth = 1.2; ctx.beginPath(); ctx.arc(x + 7 + hash(i, 3) * (wide - 14) + Math.sin(t * 3 + i) * 2, lerp(foot, level, k), 1.6 + hash(i, 4) * 3.4, 0, TAU); ctx.stroke() }
        ctx.restore()
        ctx.strokeStyle = 'rgb(255 255 255 / 0.55)'; ctx.lineWidth = 1.6; ctx.stroke(glass)
        ctx.fillStyle = linear(ctx, x, 0, x + wide, 0, [[0, 'rgb(255 255 255 / 0)'], [0.14, 'rgb(255 255 255 / 0.55)'], [0.3, 'rgb(255 255 255 / 0.06)'], [1, 'rgb(255 255 255 / 0.12)']]); ctx.fill(glass)
        label(ctx, '↓ ' + Math.round(info.down), px, 22, `600 21px ${FONT}`, '#ffffff')
        ctx.restore()
        tx = 122; ty = 120 + Math.sin(t * 3) * 3
    } else if (name === 'road' && on > 0) {
        const y = (at: number) => play.air + 1 + Math.sin(at * 2 + t * 0.9) * 2.4, first = play.stop(0), step = play.stop(1) - first
        ctx.globalAlpha = on
        const path = () => { ctx.beginPath(); for (let i = 0; i <= 40; i++) { const at = (i / 40) * play.far; ctx[i ? 'lineTo' : 'moveTo'](first + at * step, y(at)) } }
        for (const [wide, alpha] of [[9, 0.2], [4, 0.6], [1.4, 1]]) { path(); ctx.strokeStyle = css(alpha === 1 ? WHITE : skin, alpha); ctx.lineWidth = wide; ctx.stroke() }
        travel(play, 3, at => { glow(ctx, first + at * step, y(at), 13, WHITE, 0.95); dot(ctx, first + at * step, y(at), 3, '#ffffff') })
        info.road.forEach((stop, i) => grow(ctx, play.stop(i), y(i), faint(play, i) ? Math.min(1, play.shown(i) * 2.5) : play.shown(i), () => { if (faint(play, i)) ctx.globalAlpha *= 0.45; bubble(ctx, play.stop(i), y(i), 19, i === info.gap ? [255, 60, 50] : colour, () => { ctx.strokeStyle = '#ffffff'; drawStop(ctx, stop, play.stop(i), y(i), stop.flag ? 25 : 19, 2) }) }))
        const gap = broken(play)
        if (gap >= 0) { const x = first + gap * step; glow(ctx, x, y(gap), 20, [255, 60, 50], 0.9); cross(ctx, x, y(gap), 6, '#ffffff', 3) }
        else if (play.far < info.road.length - 1) { tx = clamp(first + play.far * step, 70, 170); ty = 48 }
        ctx.globalAlpha = 1
    }

    // Tentacles, the back ones first; one of them reaches for what he shows.
    tipX = info.still ? tx : lerp(tipX, tx, 0.14); tipY = info.still ? ty : lerp(tipY, ty, 0.14)
    dot(ctx, 48, 162, 46, css(skin, 0.2), 6)
    const tentacle = (x0: number, y0: number, x1: number, y1: number, bend: number, phase: number, back: boolean) => {
        const sway = Math.sin(t * 1.5 + phase) * 4, mx = (x0 + x1) / 2 + bend + sway, my = (y0 + y1) / 2 + 13, n = 16
        for (let i = 0; i <= n; i++) {
            const k = i / n, x = (1 - k) * (1 - k) * x0 + 2 * k * (1 - k) * mx + k * k * x1, y = (1 - k) * (1 - k) * y0 + 2 * k * (1 - k) * my + k * k * y1, r = lerp(8.4, 2.8, k)
            dot(ctx, x, y, r, css(mix(back ? mix(skin, BLACK, 0.42) : skin, BLACK, 0.12)))
        }
        for (let i = 1; i <= n; i++) { const k = i / n, x = (1 - k) * (1 - k) * x0 + 2 * k * (1 - k) * mx + k * k * x1, y = (1 - k) * (1 - k) * y0 + 2 * k * (1 - k) * my + k * k * y1, r = lerp(8.4, 2.8, k); if (!back) dot(ctx, x - r * 0.25, y - r * 0.42, r * 0.42, css(pale, 0.75), r * 0.26) }
    }
    tentacle(34, 124, 8, 156, -9, 0.4, true); tentacle(60, 126, 84, 158, 8, 1.7, true)
    tentacle(40, 128, 27, 161, -7, 2.6, false); tentacle(54, 129, 63, 161, 6, 3.8, false)
    tentacle(28, 116, 6 + Math.sin(t * 1.1) * 3, 122 + Math.sin(t * 1.4) * 5, -6, 5, false)
    tentacle(66, 118, tipX, tipY, 6, 4.4, false)
    const squash = 1 + Math.sin(t * 1.5) * 0.018, puff = name !== 'speed' && s < 1.1 && on > 0 ? Math.sin(s / 1.1 * Math.PI) : 0
    ctx.save(); ctx.translate(48, 128); ctx.scale(1 / squash + puff * 0.05, squash); ctx.translate(-48, -128)
    const body = ctx.createRadialGradient(38, 74, 4, 48, 92, 46); body.addColorStop(0, css(pale)); body.addColorStop(0.35, css(skin)); body.addColorStop(1, css(deep))
    ctx.fillStyle = body; ctx.beginPath(); ctx.moveTo(48, 50); ctx.bezierCurveTo(80, 50, 86, 82, 76, 104); ctx.bezierCurveTo(74, 122, 66, 132, 48, 132); ctx.bezierCurveTo(30, 132, 22, 122, 20, 104); ctx.bezierCurveTo(10, 82, 16, 50, 48, 50); ctx.fill()
    ctx.strokeStyle = css(mix(skin, WHITE, 0.7), 0.6); ctx.lineWidth = 1; ctx.stroke()
    dot(ctx, 46, 67, 23, linear(ctx, 0, 52, 0, 84, [[0, 'rgb(255 255 255 / 0.85)'], [1, 'rgb(255 255 255 / 0.02)']]), 14)
    for (const [x, y, r] of [[70, 74, 3], [74, 84, 2], [66, 64, 1.8]]) dot(ctx, x, y, r, css(deep, 0.4))
    for (const x of [36, 60]) {
        dot(ctx, x, 101, 9.4, '#ffffff', 10.4)
        if (blink) { dot(ctx, x, 101, 9.4, css(skin), 10.4); line(ctx, `M${x - 7} 102C${x - 3} 105 ${x + 3} 105 ${x + 7} 102`, css(deep), 2) }
        else { const ex = x + clamp((tipX - 48) / 26, -3, 3), ey = 101 + clamp((tipY - 100) / 22, -3.4, 3); dot(ctx, ex, ey, 5.4, '#10131c', 6.4); dot(ctx, ex + 1.8, ey - 2.4, 2, '#ffffff') }
        if (lost) line(ctx, x < 48 ? 'M27 88L43 93' : 'M69 88L53 93', css(deep), 3)
    }
    if (puff > 0.05) dot(ctx, 50, 118, 3 + puff * 2.4, '#3a0a18'); else line(ctx, lost ? 'M43 120C46 117 51 117 54 120' : 'M42 117C45 121 52 121 55 117', css(mix(deep, BLACK, 0.4)), 2.2)
    dot(ctx, 25, 111, 4.4, 'rgb(255 255 255 / 0.2)', 2.8); dot(ctx, 71, 111, 4.4, 'rgb(255 255 255 / 0.2)', 2.8)
    ctx.restore()
    // Small bubbles go up from him: one for every device in the network.
    for (let i = 0; i < Math.min(Math.max(info.online, 0), 14); i++) { const k = (t * lerp(0.08, 0.16, hash(i, 1)) + hash(i, 2)) % 1; ctx.strokeStyle = `rgb(255 255 255 / ${0.6 * (1 - k)})`; ctx.lineWidth = 1; ctx.beginPath(); ctx.arc(10 + hash(i, 3) * 84 + Math.sin(t + i) * 3, lerp(118, 4, k), 1.6 + hash(i, 4) * 2.6, 0, TAU); ctx.stroke() }
    void w
})
let tipX = 92, tipY = 118
