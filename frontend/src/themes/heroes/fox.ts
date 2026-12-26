import { clamp, css, drawStop, ease, lerp, mix, rgb, sign, type Ctx } from '../scenes/kit'
import { figure } from '../scenes/solid'
import { broken, cross, crowd, dot, flagImage, follower, gauges, hero, label, line, rate, slab, travel } from '../scenes/hero'
import model from './models/fox.bin?url'

const FONT = "'Helvetica Neue', Helvetica, 'Segoe UI', sans-serif"
function plane(ctx: Ctx, x: number, y: number, s: number, angle: number) {
    ctx.save(); ctx.translate(x, y); ctx.rotate(angle); ctx.scale(s, s)
    for (const [path, colour] of [['M1 0L-0.9-0.62L-0.5 0Z', '#5fa3dc'], ['M1 0L-0.5 0L-0.62 0.34Z', '#2b6aa6'], ['M1 0L-0.62 0.34L-0.95 0.52Z', '#3a7fc0']]) { ctx.fillStyle = colour; ctx.fill(new Path2D(path)) }
    ctx.restore()
}

/** A paper fox. It folds and unfolds paper: the flag, the garland of the way out, a windmill. */
export const fox = () => {
    const paper = { rough: 0.9, grain: 0.09, scale: 120, soft: 0.45, kind: 'paper' as const }
    const body = figure({
        model,
        view: { scale: 116, x: 62, y: 160 },
        floor: 0,
        materials: { fur: { base: '#e8581c', ...paper }, white: { base: '#fbf4e8', ...paper }, dark: { base: '#4a3434', ...paper }, eye: { base: '#1a1216', rough: 0.12, coat: 1, kind: 'paper' }, spark: { base: '#ffffff', glow: '#ffffff', power: 0.8 } },
        studio: { key: [[-0.55, 0.95, 0.75], '#fff4e0', 2.3], rims: [[[-0.9, 0.4, -0.6], '#ffffff', 0.9], [[0.95, 0.3, -0.5], '#ffd8b0', 1.0]], sky: '#dfe6ee', ground: '#c8b4a0', fill: 0.75, exposure: 0.86 },
    })
    const lead = follower(7), nod = follower(5)
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force, blink } = play
        const { name, on, s } = act, px = 160
        let lookX = 0, lookY = 0
        const peg = (x: number, y: number) => { slab(ctx, x - 2, y - 5, 4, 11, 1.4, '#d9a86a'); ctx.fillStyle = '#a87838'; ctx.fillRect(x - 2, y - 1, 4, 1.4) }
        const shadow = (x: number, y: number, wide: number) => dot(ctx, x, y, wide, 'rgb(80 66 54 / 0.13)', wide * 0.12)

        if (name === 'flag' && on > 0) {
            // The sheet opens in four folds and hangs on a string.
            const y = 24, wide = 92, tall = 61, x = 113, image = flagImage(info.flag)
            ctx.save(); ctx.globalAlpha = clamp(on * 2)
            line(ctx, `M92 6C130 ${y - 2} 180 ${y - 2} ${w + 4} 8`, '#b9a88e', 1.4)
            const n = 4, open = clamp(on), part = wide / n, lean = Math.sin(t * 1.2) * 0.9
            ctx.fillStyle = 'rgb(80 66 54 / 0.14)'; ctx.fillRect(x + 4, y + 5, wide * lerp(0.2, 1, open), tall)
            for (let i = 0; i < n; i++) {
                const k = lerp(0.18, 1, open), x0 = x + i * part * k, up = (1 - open) * 9 * (i % 2 ? 1 : -1)
                ctx.save(); ctx.transform(k, (i % 2 ? -1 : 1) * (1 - open) * 0.36, 0, 1, x0, y + up * 0.5 + lean * (i % 2 ? 0.3 : -0.3))
                ctx.drawImage(image, (i * 204) / n, 0, 204 / n, 136, 0, 0, part + 0.5, tall)
                ctx.fillStyle = i % 2 ? `rgb(40 30 50 / ${0.08 + (1 - open) * 0.3})` : `rgb(255 255 255 / ${0.14 + (1 - open) * 0.2})`; ctx.fillRect(0, 0, part + 0.5, tall)
                ctx.restore()
            }
            if (open > 0.8) { peg(x + 6, y); peg(x + wide - 6, y) }
            if (info.ping) { ctx.globalAlpha = on * ease(s - 1.2); label(ctx, info.ping + ' мс', px, 106, `600 17px ${FONT}`, '#1d6643') }
            ctx.restore(); lookX = 3; lookY = -3
        } else if (name === 'speed' && on > 0) {
            // A windmill on a stick: the line blows on it.
            const y = 78, r = 38 * on, turn = (spin += clamp(t - before, 0, 0.1) * lerp(0.6, 13, force))
            shadow(px, 163, 22); line(ctx, `M${px} ${y}L${px + 3} 162`, '#c9a06a', 4.4)
            for (let i = 0; i < 4; i++) {
                ctx.save(); ctx.translate(px, y); ctx.rotate(turn + (i * Math.PI) / 2)
                const hue = rgb(['#e2702a', '#3f8f63', '#3a7fc0', '#d8b03c'][i])
                ctx.fillStyle = css(mix(hue, [255, 255, 255], 0.34)); ctx.beginPath(); ctx.moveTo(0, 0); ctx.lineTo(r, -r * 0.1); ctx.lineTo(r * 0.72, -r * 0.72); ctx.closePath(); ctx.fill()
                ctx.fillStyle = css(hue); ctx.beginPath(); ctx.moveTo(0, 0); ctx.lineTo(r * 0.72, -r * 0.72); ctx.quadraticCurveTo(r * 0.2, -r * 0.74, 0, 0); ctx.fill()
                ctx.restore()
            }
            dot(ctx, px, y, 4, '#ffffff'); dot(ctx, px, y, 2.2, '#8a7a66')
            for (let i = 0; i < 5; i++) { const k = (t * lerp(0.2, 1.1, force) + i / 5) % 1, yy = 34 + i * 19; ctx.strokeStyle = `rgb(120 150 140 / ${0.5 * Math.sin(k * Math.PI) * on})`; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(lerp(92, w, k), yy); ctx.lineTo(lerp(92, w, k) - lerp(6, 26, force), yy); ctx.stroke() }
            ctx.globalAlpha = on; rate(play, px, 0, 20, FONT, '#1d6643'); ctx.globalAlpha = 1
            lookX = 3; lookY = -1
        } else if (name === 'load' && on > 0) {
            // Paper folded into a concertina: it stretches with the load.
            gauges(play, { ink: '#1d6643', font: `600 14px ${FONT}` }, (x, level, i, top, foot) => {
                const hue = rgb(['#3a7fc0', '#3f8f63', '#e2702a'][i]), n = 8, step = ((foot - top) * Math.max(0.1, level)) / n
                slab(ctx, x - 12, top, 24, foot - top, 2, 'rgb(80 66 54 / 0.08)'); shadow(x, foot + 1, 14)
                for (let j = 0; j < n; j++) { const y0 = foot - j * step, slant = j % 2 ? 3 : -3; ctx.fillStyle = css(mix(hue, j % 2 ? [255, 255, 255] : [40, 30, 50], j % 2 ? 0.34 : 0.06)); ctx.beginPath(); ctx.moveTo(x - 10 + slant, y0); ctx.lineTo(x + 10 + slant, y0); ctx.lineTo(x + 10 - slant, y0 - step - 0.3); ctx.lineTo(x - 10 - slant, y0 - step - 0.3); ctx.closePath(); ctx.fill() }
            })
            lookX = 3
        } else if (name === 'devices' && on > 0) {
            crowd(play, { ink: '#1d6643', font: `600 14px ${FONT}` }, (x, y, size, path, k, i) => {
                const r = size * 0.42; ctx.save(); ctx.translate(x, y); ctx.rotate((1 - k) * 0.8 + Math.sin(t + i * 2) * 0.03); ctx.scale(k, 1)
                ctx.fillStyle = 'rgb(80 66 54 / 0.14)'; ctx.fillRect(-r + 3, -r + 4, r * 2, r * 2); ctx.fillStyle = '#ffffff'; ctx.fillRect(-r, -r, r * 2, r * 2); ctx.strokeStyle = '#e0d8ca'; ctx.lineWidth = 1; ctx.strokeRect(-r, -r, r * 2, r * 2)
                ctx.fillStyle = '#eee6d6'; ctx.beginPath(); ctx.moveTo(r, -r); ctx.lineTo(r, -r + 8); ctx.lineTo(r - 8, -r); ctx.fill(); ctx.strokeStyle = ['#3a7fc0', '#3f8f63', '#e2702a'][i % 3]; sign(ctx, path, 0, 1, r * 1.3, 1.9); ctx.restore()
            })
            lookX = 3
        } else if (name === 'road' && on > 0) {
            // Cards on a string from one wall to the other; a paper plane carries the end of it.
            const sag = (x: number) => -11 + Math.sin((x / w) * Math.PI) * 5, first = play.stop(0), step = play.stop(1) - first, end = first + play.far * step
            ctx.globalAlpha = on
            ctx.strokeStyle = '#b9a88e'; ctx.lineWidth = 1.4; ctx.beginPath(); for (let x = 0; x <= Math.min(end, w); x += 6) ctx[x ? 'lineTo' : 'moveTo'](x, sag(x)); ctx.stroke()
            if (play.far >= info.road.length - 1) { ctx.beginPath(); ctx.moveTo(end - 4, sag(end)); ctx.lineTo(w, sag(w)); ctx.stroke() }
            info.road.forEach((stop, i) => {
                const k = play.shown(i), x = play.stop(i), y = sag(x)
                if (k <= 0) return
                ctx.save(); ctx.globalAlpha = k; ctx.translate(x, y); ctx.rotate(Math.sin(t * 1.3 + i * 1.7) * 0.05 + (1 - k) * 0.6)
                ctx.fillStyle = 'rgb(80 66 54 / 0.15)'; ctx.fillRect(-15, 3, 36, 34); ctx.fillStyle = '#ffffff'; ctx.fillRect(-18, 0, 36, 34); ctx.strokeStyle = i === info.gap ? '#c8483a' : '#e0d8ca'; ctx.lineWidth = i === info.gap ? 2 : 1; ctx.strokeRect(-18, 0, 36, 34)
                ctx.strokeStyle = '#2f7d4c'; drawStop(ctx, stop, 0, 17, stop.flag ? 27 : 22, 2); peg(0, 0); ctx.restore()
            })
            const gap = broken(play)
            if (gap >= 0) { const x = first + gap * step; cross(ctx, x, sag(x) + 12, 6, '#c8483a', 3.2) }
            else if (play.far < info.road.length - 1) { plane(ctx, end + 9, sag(end) + 2, 13, -0.1); lookX = clamp((end - 50) / 26, -3, 4) }
            travel(play, 1, at => { const x = first + at * step; plane(ctx, x, 38 + Math.sin(at * 3) * 4, 13, Math.cos(at * 3) * 0.16); lookX = clamp((x - 50) / 30, -3, 4) })
            ctx.globalAlpha = 1; lookY = -3.6
        }
        before = t

        if (!body.ready()) return
        const { rig } = body, up = lost ? 0 : on
        const [lx, ly] = nod(lookX * 0.1 * on, lookY * 0.085 * on, t, info.still)
        body.rest(); rig.turn('root', 0, 0.42, 0)
        rig.turn('body', 0.01 * Math.sin(t * 1.4), 0, 0); rig.turn('neck', ly * 0.35 + (lost ? 0.16 : 0), lx * 0.35, 0)
        rig.turn('head', ly * 0.65 + 0.02 * Math.sin(t * 1.1) + (lost ? 0.25 : 0), lx * 0.65, 0.07 * Math.sin(t * 0.55) + (lost ? 0.14 : 0))
        const flick = Math.sin(t * 0.9) > 0.93 ? Math.sin(t * 26) * 0.16 : 0
        rig.turn('earL', lost ? 0.5 : 0, 0, (lost ? -0.55 : 0) - flick); rig.turn('earR', lost ? 0.5 : 0, 0, lost ? 0.55 : 0.03 * Math.sin(t * 1.3))
        rig.grow('eyes', 1, blink || lost ? 0.16 : 1); rig.turn('jaw', 0.05 + 0.03 * Math.sin(t * 1.7) * on, 0, 0)
        const wag = t * (on > 0 && !lost ? 3.4 : 1.4)
        for (let i = 0; i < 4; i++) rig.turn('tail' + i, 0, (0.1 + i * 0.05) * Math.sin(wag - i * 0.7) * (lost ? 0.2 : 1), (lost ? 0.18 : -0.02) + 0.02 * Math.sin(wag - i * 0.6))
        const [x, y] = lead(lerp(0.17, name === 'road' ? 0.38 : 0.43, up), lerp(0.055, name === 'road' ? 0.6 : 0.5, up) + 0.012 * Math.sin(t * 2.2) * up, t, info.still)
        if (up > 0.02) rig.reach('upL', 'foreL', 'handL', [x, y, lerp(0.09, 0.24, up)], [0.35, -1, -0.15], { flex: -0.35 * up })
        body.draw(ctx, w, 186, k, -18)
    })
}
let spin = 0, before = 0
