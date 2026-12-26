import { clamp, drawStop, ease, hash, lerp, linear, sign, type Ctx } from '../scenes/kit'
import { figure } from '../scenes/solid'
import { broken, crowd, dot, flagImage, follower, gauges, hero, label, line, rate, slab, travel } from '../scenes/hero'
import model from './models/operator.bin?url'

const ORANGE = '#ff6226', CREAM = '#e8e4da', RED = '#ff3a24'
const FONT = 'ui-monospace, Consolas, monospace'
const lamp = (ctx: Ctx, x: number, y: number, r: number, colour?: string) => { if (colour) dot(ctx, x, y, r * 2.4, colour + '30'); dot(ctx, x, y, r, colour ?? '#3a3936') }

/** A small robot at a switchboard: plugs the cords of the way out, prints the flag, lights the lamps. */
export const operator = () => {
    const body = figure({
        model,
        view: { scale: 114, x: 48, y: 155 },
        floor: -0.055,
        picture: { x: -0.062, y: 0.355, w: 0.18, h: 0.092, width: 180, height: 92 },
        materials: {
            shell: { base: '#e6dfd0', rough: 0.62, soft: 0.25, grain: 0.05, scale: 160, sheen: '#6a655a' },
            dark: { base: '#262523', rough: 0.58, grain: 0.08, scale: 120, sheen: '#4a4844' },
            black: { base: '#0a0a0a', rough: 0.3 },
            orange: { base: '#ff5a1c', rough: 0.45, soft: 0.2, grain: 0.05 },
            cream: { base: '#fff4dc', rough: 0.5 },
            iris: { base: '#401404', glow: '#ff6a24', power: 1.6, rough: 0.4 },
            pupil: { base: '#050505', rough: 0.08, coat: 1 },
            glass: { base: '#ffffff', rough: 0.04, kind: 'glass' },
            meter: { base: '#0c0b0a', rough: 0.4, kind: 'screen', power: 2.6 },
            lamp: { base: '#0a2010', glow: '#5cff8a', power: 2.2 },
        },
        studio: { key: [[0.55, 1, 0.95], '#fff4e4', 2.5], rims: [[[-0.9, 0.5, -0.6], '#dfe8ff', 1.5], [[0.95, 0.4, -0.6], '#ff9a5a', 1.4]], sky: '#a8a49c', ground: '#4a4038', fill: 0.75, exposure: 0.95 },
    })
    const lead = follower(8)
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force, blink } = play
        const { name, on, s } = act, x0 = 100, wide = w - x0 - 2
        let hx = 92, hy = 142, lookX = 0, lookY = 0

        // The board itself.
        if (name !== 'road' && on > 0) {
            ctx.globalAlpha = on
            slab(ctx, x0, 14, wide, 148, 9, linear(ctx, 0, 14, 0, 162, [[0, '#161615'], [1, '#1d1d1b']])); ctx.strokeStyle = 'rgb(255 255 255 / 0.07)'; ctx.lineWidth = 1; ctx.stroke()
            for (const [x, y] of [[x0 + 8, 22], [x0 + wide - 8, 22], [x0 + 8, 154], [x0 + wide - 8, 154]]) { dot(ctx, x, y, 2.6, '#33322f'); line(ctx, `M${x - 1.6} ${y - 1.6}L${x + 1.6} ${y + 1.6}`, '#0d0d0c', 1) }
            ctx.globalAlpha = 1
        }
        const mid = x0 + wide / 2
        if (name === 'flag' && on > 0) {
            // Paper comes out of a slot, line by line, with the flag on it.
            const steps = 26, out = Math.floor(clamp((s - 0.6) / 2.6) * steps) / steps, long = 104 * out * (s > 4 ? on : 1), px = mid - 42
            ctx.save(); ctx.beginPath(); ctx.rect(x0, 34, wide, 134); ctx.clip()
            if (long > 1) {
                const y = 34 + long - 104
                ctx.fillStyle = 'rgb(0 0 0 / 0.4)'; ctx.fillRect(px + 4, y + 4, 84, 104)
                ctx.fillStyle = '#f2eee4'; ctx.beginPath(); ctx.moveTo(px, y); ctx.lineTo(px + 84, y); ctx.lineTo(px + 84, y + 101); for (let i = 0; i <= 14; i++) ctx.lineTo(px + 84 - i * 6, y + (i % 2 ? 104 : 100)); ctx.closePath(); ctx.fill()
                ctx.drawImage(flagImage(info.flag), px + 8, y + 40, 68, 45)
                if (info.ping) label(ctx, info.ping + ' мс', mid, y + 24, `700 16px ${FONT}`, '#1c1b19')
                for (let i = 0; i < 3; i++) { ctx.fillStyle = '#d8d3c6'; ctx.fillRect(px + 8, y + 6 + i * 3, 68 - i * 12, 1.2) }
            }
            ctx.restore()
            ctx.globalAlpha = on; slab(ctx, px - 6, 28, 96, 8, 4, '#0a0a09'); slab(ctx, px - 6, 27, 96, 3, 1.5, '#3a3936'); lamp(ctx, px + 86, 21, 2.2, long > 0 && out < 1 ? ORANGE : undefined); ctx.globalAlpha = 1
            hx = 97; hy = 104 - on * 8 + (out < 1 && out > 0 ? Math.sin(t * 20) * 1.2 : 0); lookX = 3; lookY = -1
        } else if (name === 'speed' && on > 0) {
            // Two columns of lamps, as in a mixing desk.
            ctx.globalAlpha = on
            const rows = 15, level = force * ease((s - 0.5) / 1.2)
            for (let i = 0; i < rows; i++) for (let col = 0; col < 5; col++) { const jump = level * rows - Math.abs(col - 2) * 0.9 + Math.sin(t * lerp(3, 9, force) + col * 1.7) * 0.9, lit = rows - i <= jump; slab(ctx, mid - 38 + col * 16, 64 + i * 5.9, 12, 3.8, 1.4, lit ? (lost ? RED : i < 3 ? ORANGE : CREAM) : '#33322f') }
            rate(play, mid, 33, 20, FONT, CREAM)
            ctx.globalAlpha = 1
            hx = 97; hy = lerp(140, 70, level); lookX = 3; lookY = lerp(2, -2, level)
        } else if (name === 'load' && on > 0) {
            gauges(play, { ink: CREAM, font: `700 13px ${FONT}` }, (x, level, _i, top, foot) => { const rows = 14; for (let i = 0; i < rows; i++) { const lit = i < Math.max(1, Math.round(level * rows)); slab(ctx, x - 8, foot - 4 - i * ((foot - top) / rows), 16, 3.8, 1.4, lit ? (i > rows * 0.72 ? ORANGE : CREAM) : '#33322f') } })
            hx = 97; hy = 112; lookX = 3
        } else if (name === 'devices' && on > 0) {
            crowd(play, { ink: CREAM, font: `700 13px ${FONT}` }, (x, y, size, path, k) => { const r = size * 0.43 * k; slab(ctx, x - r, y - r, r * 2, r * 2, 4, '#f2eee4'); ctx.strokeStyle = '#1c1b19'; sign(ctx, path, x, y, r * 1.4, 2); lamp(ctx, x + r - 3.4, y - r + 3.4, 1.8, '#7fe08a') })
            hx = 97; hy = 104; lookX = 3
        } else if (name === 'road' && on > 0) {
            // Every stop is a socket under its card; the cord goes from one to the next.
            const y = 4, jack = 35, first = play.stop(0), step = play.stop(1) - first
            ctx.globalAlpha = on
            slab(ctx, 0, -16, w, 66, 8, linear(ctx, 0, -16, 0, 50, [[0, '#161615'], [1, '#1d1d1b']]))
            info.road.forEach((stop, i) => {
                const x = play.stop(i), k = play.shown(i)
                slab(ctx, x - 17, y - 14, 34, 28, 4, k > 0.5 ? '#f2eee4' : '#33322f')
                ctx.globalAlpha = on * (k > 0.5 ? 1 : 0.35)
                ctx.strokeStyle = k > 0.5 ? '#1c1b19' : '#8f8c85'; drawStop(ctx, stop, x, y, stop.flag ? 26 : 20, 2.2)
                ctx.globalAlpha = on
                dot(ctx, x, jack, 8.4, '#4a4844'); dot(ctx, x, jack, 6.6, '#0a0a09')
                lamp(ctx, x + 13, jack - 6, 2.4, i === info.gap ? RED : k > 0.5 ? '#7fe08a' : undefined)
            })
            const cord = (a: number, b: number, sag: number, colour: string) => { for (const [wide2, c, dy] of [[5.4, 'rgb(0 0 0 / 0.45)', 2], [4.4, colour, 0], [1.2, 'rgb(255 255 255 / 0.35)', -1]] as const) { ctx.strokeStyle = c; ctx.lineWidth = wide2; ctx.beginPath(); ctx.moveTo(a, jack + dy); ctx.quadraticCurveTo((a + b) / 2, jack + sag + dy, b, jack + dy); ctx.stroke() } }
            const colours = [ORANGE, CREAM, ORANGE]
            for (let i = 0; i < info.road.length - 1; i++) { const k = clamp(play.far - i); if (k > 0) cord(first + i * step, first + (i + k) * step, lerp(8, 44, k), lost && i + 1 === info.gap ? '#6a3a30' : colours[i % 3]) }
            travel(play, 3, at => { const i = Math.min(info.road.length - 2, Math.floor(at)), k = at - i; dot(ctx, first + at * step, jack + 2 * k * (1 - k) * 44, 3, '#ffffff') })
            for (let i = 0; i <= Math.floor(play.far); i++) { dot(ctx, first + i * step, jack, 5, CREAM); dot(ctx, first + i * step, jack, 2.4, '#8f8c85') }
            const gap = broken(play), end = first + play.far * step
            if (gap >= 0) { const x = first + gap * step; dot(ctx, x, jack + 6, 5, CREAM); for (let i = 0; i < 7; i++) { const a = hash(i, Math.floor(t * 9)) * 6.3; line(ctx, `M${(x + Math.cos(a) * 7).toFixed(1)} ${(jack + 6 + Math.sin(a) * 7).toFixed(1)}L${(x + Math.cos(a) * 13).toFixed(1)} ${(jack + 6 + Math.sin(a) * 13).toFixed(1)}`, '#ffcf6a', 1.4) } }
            const done = play.far >= info.road.length - 1
            hx = done ? 92 : clamp(end, 84, 178); hy = done ? 128 : jack + 9; lookX = clamp((hx - 47) / 18, -3, 4); lookY = -2.4
            ctx.globalAlpha = 1
        }

        if (!body.ready()) return
        const { rig, pen } = body
        if (pen) {
            pen.clearRect(0, 0, 180, 92)
            for (let i = 0; i < 12; i++) { const v = clamp((info.cpu / 100) * (0.8 + 0.5 * Math.sin(t * 3 + i * 1.3) * Math.sin(t * 1.7 + i))), n = Math.max(1, Math.round(v * 6)); for (let j = 0; j < 6; j++) { pen.fillStyle = j < n ? (j > 4 ? '#ff6226' : '#ffe9c0') : '#2a2824'; pen.fillRect(12 + i * 13.2, 74 - j * 12, 9, 8) } }
        }
        body.rest(); rig.turn('root', 0, 0.42, 0)
        rig.shift('body', 0, 0.006 * Math.sin(t * 1.7), 0); rig.turn('neck', -0.08 * on + 0.02 * Math.sin(t * 1.1), 0.05 * on, 0.03 * Math.sin(t * 0.8))
        rig.turn('head', 0.045 * lookY * on + (lost ? 0.16 : 0), 0.06 * lookX * on + 0.05 * Math.sin(t * 0.5) * (1 - on), 0.05 * Math.sin(t * 0.6))
        rig.grow('iris', lost ? 0.62 : 1 + 0.08 * Math.sin(t * 0.9) + 0.12 * on); rig.shift('iris', 0.005 * lookX * on, -0.005 * lookY * on, 0)
        const shut = blink ? 1 : lost ? 0.55 : 0.0; rig.turn('lidT', -0.62 + shut * 0.62, 0, lost ? 0.22 : 0); rig.turn('lidB', 0.62 - shut * 0.5, 0, 0)
        rig.turn('knob', 0, 0, -1.2 + 2.4 * force)
        const [x, y] = lead((lerp(90, hx, on) - 48) / 114, (155 - lerp(143, hy, on)) / 114, t, info.still)
        rig.bend('fingL', body.mark('curlL'), 0.35 * (0.5 + 0.5 * Math.sin(t * 2)) * on)
        rig.reach('upL', 'foreL', 'handL', [x, y, 0.2], [0.6, -1, -0.2]); rig.reach('upR', 'foreR', 'handR', [-0.27, -0.0 + 0.01 * Math.sin(t * 1.2), 0.18], [-1, -0.1, -0.4])
        body.draw(ctx, w, 186, k, -18)
    })
}
