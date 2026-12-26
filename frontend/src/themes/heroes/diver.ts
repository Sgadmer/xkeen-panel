import { clamp, drawStop, ease, fbm, hash, lerp, linear, sign, TAU, type Ctx } from '../scenes/kit'
import { figure, type Vec } from '../scenes/solid'
import { broken, cross, crowd, dot, follower, gauges, hero, label, slab, travel, wave } from '../scenes/hero'
import model from './models/diver.bin?url'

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

/** The postmaster in a copper diving suit. Whatever he shows, he does it by turning his wheel. */
export const diver = () => {
    const body = figure({
        model,
        view: { scale: 101, x: 51, y: 150 },
        picture: { x: 0, y: 0.6, w: 0.32, h: 0.64, width: 160, height: 320 },
        materials: {
            copper: { base: '#e88a58', metal: 1, rough: 0.27, grain: 0.22, scale: 26, dirt: '#4aa08c', dirty: 1, kind: 'brushed' },
            brass: { base: '#f0c064', metal: 1, rough: 0.2, grain: 0.14, scale: 40, dirt: '#5a3a14', dirty: 0.6 },
            suit: { base: '#6a5438', rough: 0.95, grain: 0.35, scale: 60, sheen: '#6a5a40', kind: 'weave', dirt: '#2a1c10', dirty: 0.7 },
            leather: { base: '#5a3018', rough: 0.5, grain: 0.35, scale: 50, coat: 0.2, dirt: '#1c0e06', dirty: 0.5 },
            rubber: { base: '#2e2622', rough: 0.5, grain: 0.1 },
            dark: { base: '#0c0a09', rough: 0.4 },
            eyes: { base: '#0a0706', rough: 0.5, kind: 'screen', power: 4 },
            dial: { base: '#f0e2bd', rough: 0.5, kind: 'paint' },
            lens: { base: '#fff4dc', rough: 0.05, kind: 'glass' },
            red: { base: '#a82c1c', rough: 0.35, coat: 0.5, grain: 0.2, scale: 40, dirt: '#2a0f0a', dirty: 0.5 },
        },
        studio: { key: [[0.75, 0.75, 0.95], '#ffe2b4', 2.7], rims: [[[-0.9, 0.45, -0.7], '#7fb4ff', 2.0], [[0.95, 0.3, -0.75], '#ff9a4a', 2.2]], sky: '#8a7a66', ground: '#3a2412', fill: 0.62, exposure: 1.0 },
    })
    const lead = follower(9)
    let turned = 0, before = 0
    return hero(play => {
        const { ctx, w, k, t, act, info, lost, blink, force } = play, { name, on, s } = act
        if (name === 'flag') {
            const lift = (1 - on) * 86, mast = 124
            slab(ctx, mast - 2, 14, 4, 148, 2, metal(ctx, mast - 2, 0, mast + 2, 0)); dot(ctx, mast, 13, 4.4, metal(ctx, mast - 4, 9, mast + 4, 17)); slab(ctx, mast - 12, 158, 24, 6, 2, metal(ctx, 0, 158, 0, 164))
            ctx.save(); ctx.beginPath(); ctx.rect(0, 0, w, 158); ctx.clip()
            ctx.globalAlpha = clamp(on * 3)
            wave(play, info.flag, mast + 3, 24 + lift, 84, 57)
            ctx.restore()
            if (info.ping && on > 0) { ctx.globalAlpha = on; slab(ctx, 136, 112, 64, 24, 4, metal(ctx, 0, 112, 0, 136)); ctx.strokeStyle = '#4a2a0c'; ctx.lineWidth = 1; ctx.stroke(); rivets(ctx, [[141, 124], [195, 124]]); label(ctx, info.ping + ' мс', 168, 125, `700 15px ${FONT}`, '#2a1606'); ctx.globalAlpha = 1 }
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

        if (!body.ready()) return
        const { rig, pen } = body
        if (pen) {
            pen.clearRect(0, 0, 160, 320)
            // Eyes behind the glass: lamps with lids.
            for (const [x, side] of [[54, -1], [104, 1]]) {
                pen.save(); pen.translate(x + 5 * on, 60 - 3 * on); pen.fillStyle = lost ? '#ff4a24' : '#ffb648'
                pen.beginPath(); pen.ellipse(0, 0, 15, blink ? 2.5 : 19, 0, 0, 7); pen.fill()
                if (!blink) { pen.fillStyle = '#ffe9b8'; pen.beginPath(); pen.ellipse(2, -3, 7, 9, 0, 0, 7); pen.fill() }
                if (lost) { pen.globalCompositeOperation = 'destination-out'; pen.translate(0, -16); pen.rotate(side * 0.45); pen.fillRect(-26, -16, 52, 20) }
                pen.restore()
            }
            // The dial: the load of the processor.
            const cx = 80, cy = 255, a = (v: number) => -Math.PI / 2 + lerp(-2.2, 2.2, v)
            pen.strokeStyle = '#3a2210'; pen.lineCap = 'round'
            for (let i = 0; i <= 8; i++) { pen.lineWidth = i % 2 ? 2 : 4; pen.beginPath(); pen.moveTo(cx + Math.cos(a(i / 8)) * 31, cy + Math.sin(a(i / 8)) * 31); pen.lineTo(cx + Math.cos(a(i / 8)) * 24, cy + Math.sin(a(i / 8)) * 24); pen.stroke() }
            const v = a(clamp(info.cpu / 100)); pen.strokeStyle = '#a8301c'; pen.lineWidth = 5; pen.beginPath(); pen.moveTo(cx - Math.cos(v) * 8, cy - Math.sin(v) * 8); pen.lineTo(cx + Math.cos(v) * 25, cy + Math.sin(v) * 25); pen.stroke()
        }
        // The wheel goes round in strokes: the hand leads it, lets go and comes back.
        const work = on > 0 && !lost ? 1 : lost ? 0.35 : 0, beat = (t * 0.75) % 1, stroke = beat < 0.6 ? beat / 0.6 : 1 - (beat - 0.6) / 0.4, soft = stroke * stroke * (3 - 2 * stroke), hold = beat < 0.6 ? 1 : 0
        turned += clamp(t - before, 0, 0.1) * hold * work * -2.1; before = t
        body.rest(); rig.turn('root', 0, 0.44, 0); rig.shift('root', 0, name === 'road' ? -0.07 * on : 0, 0)
        rig.turn('chest', 0.012 * Math.sin(t * 1.3), 0.03 * Math.sin(t * 0.7), 0.012 * Math.sin(t * 0.9) - 0.02 * soft * work)
        rig.turn('head', -0.05 * on + 0.02 * Math.sin(t * 0.9) + (lost ? 0.12 : 0), 0.14 * on * (name === 'road' ? 0.4 : 1), lost ? 0.05 * Math.sin(t * 9) * (Math.sin(t * 1.4) > 0.7 ? 1 : 0) : 0)
        rig.turn('vane', 0, t * lerp(0.6, 9, force), 0); rig.turn('wheel', 0, 0, turned)
        const a = lerp(2.6, 1.25, work ? soft : 0.4), out = hold ? 0.112 : 0.135, grip: Vec = [0.56 + Math.cos(a) * out, 0.33 + Math.sin(a) * out, 0.2 + (hold ? 0 : 0.035)]
        const [gx, gy] = lead(grip[0], grip[1], t, info.still)
        rig.bend('fingL', body.mark('curlL'), hold ? 1.05 : 0.3); rig.bend('fingR', body.mark('curlR'), 0.5 + 0.06 * Math.sin(t))
        rig.reach('upL', 'foreL', 'handL', [gx, gy, grip[2]], [0.15, -1, 0.1], { hold: [-Math.sin(a), Math.cos(a), 0.15] })
        rig.reach('upR', 'foreR', 'handR', [-0.27, 0.0, 0.19 + 0.006 * Math.sin(t * 1.3)], [-1, -0.2, -0.3], { roll: -0.5 })
        body.draw(ctx, w, 186, k, -18)
    })
}
