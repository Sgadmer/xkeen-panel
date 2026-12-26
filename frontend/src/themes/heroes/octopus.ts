import { clamp, css, drawStop, ease, glow, hash, lerp, linear, mix, sign, TAU, type Ctx, type Info, type RGB } from '../scenes/kit'
import { figure, type Vec } from '../scenes/solid'
import { broken, cross, crowd, dot, follower, gauges, grow, hero, label, pale as faint, rate, travel, wave } from '../scenes/hero'
import model from './models/octopus.bin?url'

const FONT = "system-ui, 'Segoe UI', sans-serif"
const WHITE: RGB = [255, 255, 255], BLACK: RGB = [0, 0, 0]

function bubble(ctx: Ctx, x: number, y: number, r: number, colour: RGB, draw?: () => void) {
    // Too small to be seen, and a circle cannot have a radius below zero.
    if (r < 2) return
    const inside = ctx.createRadialGradient(x, y + r * 0.4, r * 0.1, x, y, r)
    inside.addColorStop(0, css(mix(colour, WHITE, 0.2), 0.36)); inside.addColorStop(0.72, css(colour, 0.22)); inside.addColorStop(0.94, css(mix(colour, WHITE, 0.4), 0.55)); inside.addColorStop(1, css(WHITE, 0.75))
    dot(ctx, x, y, r, '#05070c'); dot(ctx, x, y, r, inside)
    if (draw) { ctx.save(); ctx.beginPath(); ctx.arc(x, y, r - 1, 0, TAU); ctx.clip(); draw(); ctx.restore() }
    dot(ctx, x, y - r * 0.46, r * 0.68, linear(ctx, 0, y - r * 0.95, 0, y, [[0, 'rgb(255 255 255 / 0.8)'], [1, 'rgb(255 255 255 / 0.03)']]), r * 0.42)
    dot(ctx, x + r * 0.34, y + r * 0.66, r * 0.2, 'rgb(255 255 255 / 0.35)', r * 0.08, -0.5)
}

const hex = (c: RGB) => '#' + c.map(v => Math.round(Math.max(0, Math.min(255, v))).toString(16).padStart(2, '0')).join('')
/** An octopus of blown glass: blows bubbles, and in each there is something to see. */
export const octopus = (hue: (info: Info) => RGB) => {
    const body = figure({
        model,
        view: { scale: 108, x: 54, y: 157 },
        floor: 0,
        materials: {
            glass: { base: '#2f8bff', rough: 0.07, kind: 'jelly', grain: 0 },
            cup: { base: '#bfe0ff', rough: 0.2, coat: 0.8, soft: 0.8 },
            spot: { base: '#0c3a80', rough: 0.1, coat: 1 },
            eye: { base: '#fff8ec', rough: 0.08, coat: 1, soft: 0.5 },
            gold: { base: '#ffb43c', rough: 0.12, coat: 1, glow: '#ff9a1c', power: 0.35 },
            pupil: { base: '#050608', rough: 0.05, coat: 1 },
        },
        studio: { key: [[0.5, 0.95, 0.8], '#ffffff', 2.6], rims: [[[-0.9, 0.3, -0.6], '#8fb8ff', 3.4], [[0.95, 0.25, -0.6], '#ffffff', 2.6]], sky: '#5a78a8', ground: '#101a30', fill: 0.7, exposure: 1.0 },
    })
    const lead = follower(6)
    return hero(play => {
        const { ctx, w, k, t, act, lost, hot, info, force, blink } = play
        const { name, on, s } = act, px = 160, colour = hue(info)
        const skin: RGB = lost ? [214, 40, 52] : hot ? [255, 110, 60] : colour, pale = mix(skin, WHITE, 0.55), deep = mix(skin, [0, 0, 20], 0.62)
        let tx = 92, ty = 118

        if (name === 'flag' && on > 0) {
            const y = 72 + Math.sin(t * 1.2) * 3, r = 48
            grow(ctx, lerp(84, px, ease(s / 1.2)), lerp(112, y, ease(s / 1.2)), on, () => {
                const x = lerp(84, px, ease(s / 1.2)), yy = lerp(112, y, ease(s / 1.2))
                glow(ctx, x, yy, r * 1.5, colour, 0.35)
                bubble(ctx, x, yy, r, colour, () => wave(play, info.flag, x - 36, yy - 22, 72, 48, 0.6))
            })
            if (info.ping) { ctx.globalAlpha = on * ease(s - 1); label(ctx, info.ping + ' мс', px, 143, `600 17px ${FONT}`, '#ffffff', '#0b0d12'); ctx.globalAlpha = 1 }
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
            rate(play, px, 8, 21, FONT, '#ffffff')
            ctx.restore()
            tx = 122; ty = 120 + Math.sin(t * 3) * 3
        } else if (name === 'load' && on > 0) {
            gauges(play, { ink: '#ffffff', font: `600 14px ${FONT}` }, (x, level, _i, top, foot) => {
                const glass = new Path2D(); glass.roundRect(x - 10, top, 20, foot - top, 10); ctx.fillStyle = '#05070c'; ctx.fill(glass)
                const y = lerp(foot - 6, top + 6, level), heat = mix(colour, [255, 70, 50], clamp((level - 0.6) / 0.3))
                ctx.save(); ctx.clip(glass); ctx.fillStyle = linear(ctx, 0, y, 0, foot, [[0, css(mix(heat, WHITE, 0.45))], [1, css(heat)]]); ctx.beginPath(); ctx.moveTo(x - 10, foot); for (let i = -10; i <= 10; i += 2) ctx.lineTo(x + i, y + Math.sin(i * 0.4 + t * 3) * 1.6); ctx.lineTo(x + 10, foot); ctx.fill(); ctx.restore()
                ctx.strokeStyle = 'rgb(255 255 255 / 0.55)'; ctx.lineWidth = 1.3; ctx.stroke(glass); ctx.fillStyle = 'rgb(255 255 255 / 0.4)'; ctx.beginPath(); ctx.roundRect(x - 7, top + 7, 3, foot - top - 16, 1.5); ctx.fill()
            })
            tx = 106; ty = 122
        } else if (name === 'devices' && on > 0) {
            crowd(play, { ink: '#ffffff', font: `600 14px ${FONT}` }, (x, y, size, path, k, i) => { const yy = y + Math.sin(t * 1.5 + i * 1.3) * 1.8; bubble(ctx, x, yy, size * 0.46 * k, colour, () => { ctx.strokeStyle = '#ffffff'; sign(ctx, path, x, yy + 0.6, size * 0.48 * k, 1.9) }) })
            tx = 106; ty = 108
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

        if (!body.ready()) return
        const { rig } = body
        body.rest(); rig.turn('root', 0, 0.42, 0)
        const beat = Math.sin(t * 1.5), swim = 0.012 * beat
        rig.shift('body', 0, 0.02 + swim, 0); rig.grow('mantle', 1 + 0.02 * beat, 1 - 0.025 * beat); rig.turn('mantle', 0.03 * Math.sin(t * 0.9), 0, 0.035 * Math.sin(t * 0.7))
        rig.shift('eyes', 0.01 * on, 0.004 * on, 0); rig.turn('lids', blink ? 0.95 : lost ? 0.35 : -0.75, 0, 0)
        const [wx, wy] = lead((tx - 54) / 108, (157 - ty) / 108, t, info.still)
        const cos = Math.cos(0.42), sin = Math.sin(0.42)
        for (let i = 0; i < 8; i++) {
            const a = ((i + 0.5) / 8) * Math.PI * 2, ux = Math.sin(a), uz = Math.cos(a), dx = ux * cos + uz * sin, dz = -ux * sin + uz * cos, curl = i % 2 ? 1 : -1, sway = Math.sin(t * 1.1 + i * 1.7), names = Array.from({ length: 5 }, (_, j) => 'arm' + i + j)
            const reach: Vec = [dx * 0.1, 0.3 + swim, dz * 0.1 + 0.02]
            // One arm shows things, the others lie on the floor and play.
            if (i === 1) {
                const far = Math.hypot(wx - reach[0], wy - reach[1]), k2 = Math.min(1, 0.66 / far), tip: Vec = [reach[0] + (wx - reach[0]) * k2, reach[1] + (wy - reach[1]) * k2 + 0.012 * Math.sin(t * 1.8), 0.24], mid: Vec = [lerp(reach[0], tip[0], 0.55) + 0.05, Math.min(reach[1], tip[1]) * 0.55 + 0.03, 0.2]
                rig.lay(names, u => { const v = 1 - u, end = Math.max(0, u - 0.8) / 0.2; return [v * v * reach[0] + 2 * u * v * mid[0] + u * u * tip[0] + end * end * 0.03, v * v * reach[1] + 2 * u * v * mid[1] + u * u * tip[1] + end * end * 0.05, v * v * reach[2] + 2 * u * v * mid[2] + u * u * tip[2]] })
            } else rig.lay(names, u => { const q = 0.1 + u * lerp(0.44, 0.5, (i * 0.37) % 1), side = (u * u * 0.42 + 0.05 * Math.sin(u * 5 - t * 1.6 + i)) * curl * (0.8 + 0.2 * sway), y = u < 0.45 ? lerp(0.3 + swim, 0.055, Math.sin((u / 0.45) * Math.PI * 0.5)) : 0.055 + Math.pow((u - 0.45) / 0.55, 2) * (0.12 + 0.05 * sway); return [dx * q + dz * side, y, dz * q * 0.94 - dx * side + 0.02] })
        }
        ctx.save(); ctx.translate(0, 158); ctx.scale(1, 0.2); glow(ctx, 52, 0, 74, skin, 0.34); ctx.restore()
        body.draw(ctx, w, 186, k, -18, { tint: { glass: { base: hex(mix(skin, [255, 255, 255], 0.06)), to: hex(mix(skin, [0, 0, 30], 0.55)) }, cup: { base: hex(pale) }, spot: { base: hex(deep) } } })
    })
}
