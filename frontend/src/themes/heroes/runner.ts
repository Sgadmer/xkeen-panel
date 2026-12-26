import { css, drawStop, glow, hash, lerp, linear, sign, type RGB } from '../scenes/kit'
import { figure } from '../scenes/solid'
import { broken, cross, crowd, dot, follower, gauges, hero, label, rate, slab, travel, wave } from '../scenes/hero'
import model from './models/runner.bin?url'

const CYAN: RGB = [41, 230, 245], RED: RGB = [255, 72, 84], YELLOW: RGB = [252, 238, 10], PINK: RGB = [255, 42, 120]
const FONT = "'XKP Tektur', sans-serif"

/** A messenger of the night city: a lacquered mask with a crest, light instead of a face.
    Everything appears in the beam of a projector. */
export const runner = () => {
    const body = figure({
        model,
        view: { scale: 98, x: 50, y: 150 },
        picture: { x: 0, y: 0.862, w: 0.36, h: 0.22, width: 180, height: 110 },
        materials: {
            lacquer: { base: '#16171f', rough: 0.22, coat: 1, grain: 0.1 },
            face: { base: '#05060a', rough: 0.4, kind: 'screen', power: 6 },
            metal: { base: '#aeb8c8', metal: 1, rough: 0.24, grain: 0.12, dirt: '#0c0e14', dirty: 0.6 },
            red: { base: '#b8142c', rough: 0.2, coat: 1, grain: 0.15, dirt: '#22040a', dirty: 0.5 },
            gold: { base: '#ffc83a', metal: 1, rough: 0.3 },
            plate: { base: '#20222e', rough: 0.24, coat: 1, grain: 0.1 },
            cyan: { base: '#041a1e', glow: '#29e6f5', power: 4 },
            pink: { base: '#1e0410', glow: '#ff2a78', power: 2.6 },
            coat: { base: '#23263a', rough: 0.6, grain: 0.2, scale: 60, sheen: '#4a5a9a', dirt: '#07080e', dirty: 0.6 },
            strap: { base: '#0e0f16', rough: 0.5, grain: 0.2 },
            yellow: { base: '#f0d410', glow: '#f0c800', power: 0.35, rough: 0.5, grain: 0.1 },
            glove: { base: '#1a1c26', rough: 0.5, grain: 0.2, sheen: '#4a5a8a' },
        },
        studio: { key: [[0.55, 0.7, 1], '#dfe8ff', 2.0], rims: [[[-0.9, 0.35, -0.65], '#ff2a78', 4.2], [[0.95, 0.3, -0.6], '#29d8f5', 4.2]], sky: '#4a5a8a', ground: '#3a1436', fill: 0.6, exposure: 1.05 },
    })
    const lead = follower(8)
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force, blink } = play
        const { name, on } = act, main = lost ? RED : CYAN, px = 160, py = 158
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
            wave(play, info.flag, x, y, 92, 61, 0.7)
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

        if (!body.ready()) return
        const { rig, pen } = body
        if (pen) {
            pen.clearRect(0, 0, 180, 110)
            pen.fillStyle = pen.strokeStyle = lost ? '#ff4854' : '#29e6f5'; pen.lineCap = 'round'; pen.lineJoin = 'round'
            for (const x of [50, 108]) {
                pen.save(); pen.translate(x + 8 * on, 52)
                if (lost) { pen.lineWidth = 9; pen.beginPath(); pen.moveTo(-12, -13); pen.lineTo(12, 13); pen.moveTo(12, -13); pen.lineTo(-12, 13); pen.stroke() }
                else if (blink) pen.fillRect(-13, -2, 26, 5)
                else { pen.beginPath(); pen.roundRect(-10, -22, 20, 44, 8); pen.fill() }
                pen.restore()
            }
            pen.globalAlpha = 0.35; pen.fillStyle = '#000'; for (let y = 0; y < 110; y += 4) pen.fillRect(0, y, 180, 1.4); pen.globalAlpha = 1
        }
        body.rest(); rig.turn('root', 0, 0.42, 0); rig.shift('root', 0, name === 'road' ? -0.16 * on : 0, 0)
        rig.turn('chest', 0.014 * Math.sin(t * 1.4), 0.03 * Math.sin(t * 0.6), 0)
        rig.turn('head', -0.04 * on + 0.015 * Math.sin(t * 1.1) + (lost ? 0.12 : 0), 0.14 * on, 0.02 * Math.sin(t * 0.7))
        rig.turn('ears', t * 1.2, 0, 0)
        const [x, y] = lead(name === 'road' ? lerp(0.4, 0.5, on) : lerp(0.4, 0.58, on), name === 'road' ? lerp(0.12, 0.62, on) : lerp(0.12, 0.42, on), t, info.still)
        rig.bend('fingL', body.mark('curlL'), lerp(0.5, -0.1, on)); rig.bend('fingR', body.mark('curlR'), 0.6)
        rig.reach('upL', 'foreL', 'handL', [x, y + Math.sin(t * 1.7) * 0.01, 0.2], [0.5, -1, -0.1], { palm: [0.25, lerp(-0.6, 0.9, on), lerp(0.4, 0.5, on)] })
        rig.reach('upR', 'foreR', 'handR', [-0.28, 0.0, 0.16], [-1, -0.2, -0.3])
        body.draw(ctx, w, 186, k, -18, lost ? { tint: { cyan: { glow: '#ff3040' }, pink: { glow: '#ff3040' } } } : undefined)
        if (on > 0.2) { const [hx, hy] = body.project(rig.spot('handL', body.mark('palmL'))); ctx.save(); ctx.globalCompositeOperation = 'lighter'; glow(ctx, hx, hy, 17, main, 0.5 * on); ctx.restore() }
    })
}
