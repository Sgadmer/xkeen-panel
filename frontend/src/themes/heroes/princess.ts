import { clamp, drawStop, ease, glow, hash, lerp, linear, sign, type Ctx } from '../scenes/kit'
import { figure, type Vec } from '../scenes/solid'
import { broken, crowd, dot, follower, gauges, grow, hero, label, pale, rate, slab, travel, wave } from '../scenes/hero'
import model from './models/princess.bin?url'

const BOW = ['#ff7eb0', '#ffae7e', '#ffe07e', '#98e2a4', '#86c8ff', '#bf9bff']
const FONT = "'XKP Comfortaa', system-ui, sans-serif"
export type Toys = {
    cloud: (ctx: Ctx, x: number, y: number, s: number, colour?: string, shade?: string) => void
    star: (ctx: Ctx, x: number, y: number, r: number, turn?: number) => void
    heart: (ctx: Ctx, x: number, y: number, s: number) => void
    unicorn: (ctx: Ctx, x: number, y: number, s: number, beat: number, tilt: number, asleep?: boolean) => void
}

/** A porcelain princess of the fairies: she waves her wand, and things come out of the stardust. */
export const princess = ({ cloud, star, heart, unicorn }: Toys) => {
    const body = figure({
        model,
        view: { scale: 106, x: 50, y: 150 },
        picture: { x: 0, y: 0.8, w: 0.36, h: 0.3, width: 360, height: 300 },
        materials: {
            face: { base: '#f2b698', rough: 0.45, soft: 0.8, coat: 0.12, grain: 0.02, kind: 'paint' },
            skin: { base: '#f2b698', rough: 0.45, soft: 0.8, coat: 0.12, grain: 0.02 },
            hair: { base: '#ff7ab8', to: '#7a4ad0', y: [0.12, 0.86], rough: 0.32, grain: 0.12, scale: 80, sheen: '#e0a8ff', dirt: '#3a1470', dirty: 0.65, coat: 0.3 },
            gold: { base: '#f4c25a', metal: 1, rough: 0.2, dirt: '#8a4a10', dirty: 0.4 },
            gem: { base: '#c01468', rough: 0.05, coat: 1, glow: '#ff2a8c', power: 0.7 },
            pearl: { base: '#fff2f4', rough: 0.15, coat: 1, soft: 0.6 },
            silk: { base: '#d83a8a', rough: 0.4, grain: 0.05, sheen: '#ff9ad0', soft: 0.3, dirt: '#7a1248', dirty: 0.5 },
            lace: { base: '#fff0f8', rough: 0.8, soft: 0.5, sheen: '#ffffff' },
            petal1: { base: '#ff9ccc', to: '#e0559c', y: [-0.1, 0.2], rough: 0.5, soft: 0.6, grain: 0.05, sheen: '#ffd0ea' },
            petal2: { base: '#ff86c0', to: '#d63f8c', y: [0.02, 0.26], rough: 0.5, soft: 0.6, grain: 0.05, sheen: '#ffd0ea' },
            petal3: { base: '#ff6cb0', to: '#c42c7a', y: [0.14, 0.28], rough: 0.5, soft: 0.6, grain: 0.05, sheen: '#ffd0ea' },
            glove: { base: '#fff4fb', rough: 0.45, soft: 0.6, sheen: '#ffffff' },
            wing: { base: '#8a6cff', to: '#ff9ad8', rough: 0.08, kind: 'glass', dense: 0.42 },
            star: { base: '#ffd23c', rough: 0.2, coat: 1, glow: '#ffa81c', power: 0.35 },
        },
        studio: { key: [[0.6, 0.75, 1], '#fff2ea', 2.35], rims: [[[-0.9, 0.5, -0.6], '#b8a0ff', 1.8], [[0.95, 0.3, -0.6], '#ff9ccc', 1.8]], sky: '#e8d4f4', ground: '#b87a9c', fill: 0.62, exposure: 0.8 },
    })
    const lead = follower(9)
    const eye = (pen: CanvasRenderingContext2D, side: number, shut: number, sad: boolean, look: number) => {
        // An almond with a dark lash line, a deep iris and two sparks of light.
        pen.save(); pen.translate(180 + side * 70, 170); pen.scale(side * 1.32, 1.32)
        if (shut) { pen.strokeStyle = '#6a2a4c'; pen.lineWidth = 7; pen.lineCap = 'round'; pen.beginPath(); pen.moveTo(-26, 0); pen.quadraticCurveTo(0, 18, 30, -4); pen.stroke(); pen.lineWidth = 4; pen.beginPath(); pen.moveTo(28, -2); pen.lineTo(38, -8); pen.moveTo(20, 7); pen.lineTo(29, 9); pen.stroke(); pen.restore(); return }
        const almond = new Path2D('M-28 8C-22 -20 14 -30 32 -10C34 14 14 28 -4 27C-18 26 -26 18 -28 8Z')
        pen.fillStyle = '#ffffff'; pen.fill(almond); pen.save(); pen.clip(almond)
        const x = 2 + (look / 1.32) * side, iris = pen.createRadialGradient(x, 8, 2, x, 2, 25); iris.addColorStop(0, '#c98aff'); iris.addColorStop(0.6, '#7a3ad0'); iris.addColorStop(1, '#3a1470')
        pen.fillStyle = iris; pen.beginPath(); pen.ellipse(x, 2, 20, 25, 0, 0, 7); pen.fill(); pen.fillStyle = '#1a0838'; pen.beginPath(); pen.ellipse(x, 1, 9, 12, 0, 0, 7); pen.fill()
        pen.fillStyle = 'rgb(60 20 70 / 0.35)'; pen.fillRect(-32, -30, 70, 17); pen.restore()
        pen.fillStyle = '#ffffff'; pen.beginPath(); pen.ellipse(x + 8 * side, -8, 6.5, 8, 0, 0, 7); pen.fill(); pen.beginPath(); pen.arc(x - 7 * side, 13, 3.6, 0, 7); pen.fill()
        pen.strokeStyle = '#4a1836'; pen.lineCap = 'round'; pen.lineWidth = 8; pen.beginPath(); pen.moveTo(-29, 6); pen.bezierCurveTo(-20, -24, 14, -34, 34, -12); pen.stroke(); pen.lineWidth = 4.5; pen.beginPath(); pen.moveTo(33, -12); pen.lineTo(45, -22); pen.moveTo(27, -19); pen.lineTo(37, -31); pen.stroke()
        pen.lineWidth = 2; pen.strokeStyle = 'rgb(120 50 80 / 0.6)'; pen.beginPath(); pen.moveTo(-14, 27); pen.quadraticCurveTo(10, 33, 28, 14); pen.stroke()
        pen.strokeStyle = '#7a4a9c'; pen.lineWidth = 6; pen.beginPath(); if (sad) { pen.moveTo(-26, -46); pen.quadraticCurveTo(0, -46, 30, -34) } else { pen.moveTo(-24, -40); pen.quadraticCurveTo(4, -54, 34, -40) } pen.stroke()
        pen.restore()
    }
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force, blink } = play, { name, on, s } = act, px = 158
        if (name === 'flag' && on > 0) grow(ctx, px, 70, on, () => {
            // The flag rides on a cloud, on a pole of candy.
            ctx.save(); ctx.translate(0, Math.sin(t * 1.3) * 2)
            for (let i = 0; i < 17; i++) { ctx.fillStyle = i % 2 ? '#ff6fae' : '#ffc4e0'; ctx.fillRect(113, 16 + i * 6, 4.6, 6) }
            ctx.fillStyle = '#ffc83c'; star(ctx, 115, 13, 9, t * 0.5)
            wave(play, info.flag, 118, 22, 88, 59)
            cloud(ctx, 134, 119, 21); cloud(ctx, 176, 122, 17)
            if (info.ping) label(ctx, info.ping + ' мс', px - 4, 117, `700 15px ${FONT}`, '#98106c')
            ctx.restore()
        })
        if (name === 'speed' && on > 0) {
            // The unicorn runs as fast as the line.
            ctx.save(); ctx.globalAlpha = on
            const x = 158 + (1 - on) * (s < 4 ? -50 : 60), y = 88
            ctx.beginPath(); ctx.rect(0, -20, w, 188); ctx.clip()
            BOW.forEach((colour, i) => { ctx.strokeStyle = colour; ctx.globalAlpha = on * 0.75; ctx.lineWidth = 4; ctx.beginPath(); for (let j = 0; j <= 14; j++) { const lx = x - 14 - j * 5, ly = y - 9 + i * 4 + Math.sin(j * 0.55 + t * lerp(3, 12, force)) * 4 * (j / 14); ctx[j ? 'lineTo' : 'moveTo'](lx, ly) } ctx.stroke() })
            ctx.globalAlpha = on
            for (let i = 0; i < 9; i++) { const k = (t * lerp(0.25, 1.4, force) * lerp(0.7, 1.2, hash(i, 1)) + hash(i, 2)) % 1; ctx.fillStyle = BOW[i % 6]; star(ctx, lerp(w + 6, 92, k), 34 + hash(i, 3) * 92, 3 + hash(i, 4) * 4, t + i) }
            for (let i = 0; i < 3; i++) { const k = (t * lerp(0.1, 0.6, force) + i / 3) % 1; cloud(ctx, lerp(w + 30, 60, k), 128, 11) }
            unicorn(ctx, x - 5, y, 52, t * lerp(3, 15, force), 0)
            rate(play, px, 142, 19, FONT, '#98106c', '#fffafd')
            ctx.restore()
        }
        if (name === 'load' && on > 0) gauges(play, { ink: '#98106c', font: `700 14px ${FONT}` }, (x, level, i, top, foot) => {
            // Jars of rainbow juice with hearts for lids.
            slab(ctx, x - 9, top, 18, foot - top, 9, '#ffffff'); const y = lerp(foot - 8, top + 4, level)
            slab(ctx, x - 7, y, 14, foot - 2 - y, 7, linear(ctx, 0, top, 0, foot, [[0, ['#ff4f96', '#8a4dff', '#ff7a4a'][i]], [1, ['#ffb3d6', '#d6c2ff', '#ffe07e'][i]]]))
            ctx.strokeStyle = '#f7a8cf'; ctx.lineWidth = 2; ctx.beginPath(); ctx.roundRect(x - 9, top, 18, foot - top, 9); ctx.stroke(); slab(ctx, x - 5, top + 8, 2.6, foot - top - 26, 1.3, 'rgb(255 255 255 / 0.8)')
            ctx.fillStyle = '#ff4f96'; heart(ctx, x, foot - 1, 5)
        })
        if (name === 'devices' && on > 0) crowd(play, { ink: '#98106c', font: `700 14px ${FONT}` }, (x, y, size, path, k, i) => {
            const lift = Math.sin(t * 1.6 + i) * 1.6
            ctx.fillStyle = '#ffffff'; heart(ctx, x, y + lift, size * 0.5 * k); ctx.fillStyle = ['#ff8ebc', '#b48cff', '#7cc4ff', '#ffb46a'][i % 4]; heart(ctx, x, y + lift, size * 0.44 * k)
            ctx.strokeStyle = '#ffffff'; sign(ctx, path, x, y + lift - size * 0.03, size * 0.4 * k, 1.8)
        })
        if (name === 'road' && on > 0) {
            // A rainbow from cloud to cloud.
            const base = 26, first = play.stop(0), step = play.stop(1) - first
            ctx.save(); ctx.globalAlpha = on
            for (let i = 0; i < info.road.length - 1; i++) {
                const k = clamp(play.far - i); if (k <= 0) continue
                const mid = first + (i + 0.5) * step, r = step / 2
                BOW.forEach((colour, j) => { ctx.strokeStyle = lost && i + 1 === info.gap ? ['#c9b9c9', '#d6c9d6'][j % 2] : colour; ctx.lineWidth = 2.6; ctx.beginPath(); ctx.ellipse(mid, base, r - 5 + (5 - j) * 2.2 - 3, 24 + (5 - j) * 2.2, 0, Math.PI, Math.PI * (1 + k)); ctx.stroke() })
            }
            travel(play, 2, at => { const i = Math.floor(at), k = at - i; heartAt(first + (at) * step, base - Math.sin(k * Math.PI) * 32) })
            info.road.forEach((stop, i) => grow(ctx, play.stop(i), base, pale(play, i) ? Math.min(1, play.shown(i) * 2.5) : play.shown(i), () => {
                if (pale(play, i)) ctx.globalAlpha *= 0.45
                const x = play.stop(i), sad = i === info.gap
                cloud(ctx, x, base + 9, 11, sad ? '#d8d2de' : '#ffffff', sad ? '#b9b0c4' : '#ffc4e0')
                ctx.strokeStyle = '#c2408c'; drawStop(ctx, stop, x, base - 1, stop.flag ? 25 : 20, 2.2)
            }))
            const gap = broken(play)
            if (gap >= 0) { const x = first + gap * step, y = base - 30; ctx.fillStyle = '#8f7aa6'; for (let i = 0; i < 3; i++) { const k = (t * 0.7 + i / 3) % 1; ctx.globalAlpha = on * (1 - k); dot(ctx, x + (i - 1) * 8, y + 12 + k * 26, 2, '#6cb8ff', 3) } ctx.globalAlpha = on; cloud(ctx, x, y, 9, '#b9b0c4', '#8f87a6') }
            ctx.restore()
        }
        function heartAt(x: number, y: number) { ctx.fillStyle = '#ffffff'; heart(ctx, x, y, 7.6); ctx.fillStyle = '#ff4f96'; heart(ctx, x, y, 5.6) }

        if (!body.ready()) return
        const { rig, pen } = body
        if (pen) {
            pen.clearRect(0, 0, 360, 300)
            for (const x of [88, 272]) { const g = pen.createRadialGradient(x, 218, 2, x, 218, 34); g.addColorStop(0, 'rgb(255 96 140 / 0.55)'); g.addColorStop(1, 'rgb(255 96 140 / 0)'); pen.fillStyle = g; pen.fillRect(x - 40, 180, 80, 76) }
            for (const side of [-1, 1]) eye(pen, side, blink ? 1 : 0, lost, 5 * on)
            pen.fillStyle = '#d8386c'; pen.beginPath()
            if (lost) { pen.moveTo(162, 258); pen.quadraticCurveTo(180, 244, 198, 258); pen.quadraticCurveTo(180, 254, 162, 258) } else { pen.moveTo(158, 246); pen.quadraticCurveTo(170, 243, 180, 248); pen.quadraticCurveTo(190, 243, 202, 246); pen.quadraticCurveTo(180, 268, 158, 246) }
            pen.fill(); pen.fillStyle = 'rgb(255 200 220 / 0.7)'; pen.beginPath(); pen.ellipse(184, 252, 6, 2.2, 0, 0, 7); if (!lost) pen.fill()
        }
        // The wand draws a circle while the spell begins, then points at the thing.
        const swing = s < 2 && on > 0 ? Math.sin(s * 6) * (1 - s / 2) : 0
        body.rest(); rig.turn('root', 0, 0.36, 0); rig.shift('root', 0, name === 'road' ? -0.2 * on : 0, 0)
        rig.turn('chest', 0.01 * Math.sin(t * 1.5), 0.03 * Math.sin(t * 0.6), -0.02 * on); rig.turn('skirt', 0, 0.05 * Math.sin(t * 0.6 - 0.5), 0.012 * Math.sin(t * 1.1))
        rig.turn('head', -0.05 * on + (lost ? 0.12 : 0), 0.12 * on, 0.05 * Math.sin(t * 0.8) + (lost ? 0.08 : 0.03))
        for (const [q, k2] of [['L', 1], ['R', -1]] as const) { rig.turn('lock' + q, 0.03 * Math.sin(t * 1.2 + k2), 0, 0.04 * Math.sin(t * 0.9 + k2)); rig.turn('lock' + q + '2', 0.06 * Math.sin(t * 1.2 - 0.8 + k2), 0, 0.07 * Math.sin(t * 0.9 - 0.7 + k2)); rig.turn('wing' + q, 0, k2 * (0.12 + 0.3 * Math.sin(t * lerp(2.2, 5, on))), 0) }
        rig.turn('back', 0.03 * Math.sin(t * 1.1), 0, 0.03 * Math.sin(t * 0.8))
        const [x, y] = lead(lerp(0.36, 0.46, on) + swing * 0.07, lerp(0.22, 0.56, on) + Math.cos(s * 6) * Math.abs(swing) * 0.06, t, info.still), lean = lerp(0.5, 0.62, on) + swing * 0.3
        const hold: Vec = [Math.sin(lean), Math.cos(lean), 0.12]
        rig.bend('fingL', body.mark('curlL'), 1.05); rig.bend('fingR', body.mark('curlR'), 0.2)
        rig.reach('upL', 'foreL', 'handL', [x, y, 0.2], [0.5, -1, -0.1], { hold: hold })
        rig.reach('upR', 'foreR', 'handR', [-0.27, 0.16, 0.17], [-1, -0.2, -0.4], { palm: [0.5, -0.7, 0.2] })
        body.draw(ctx, w, 186, k, -18)
        // Stardust flies from the wand to where the thing appears.
        const [tipX, tipY] = body.project(rig.spot('wand', body.mark('tip')))
        glow(ctx, tipX, tipY, 20, [255, 214, 90], 0.25 + 0.4 * on)
        if (on > 0 && s < 4.5) for (let i = 0; i < 14; i++) {
            const k = (s * 0.55 + i / 14) % 1, x = lerp(tipX, name === 'road' ? lerp(20, 190, hash(i, 5)) : px + (hash(i, 6) - 0.5) * 70, ease(k)), y = lerp(tipY, name === 'road' ? 30 : 70 + (hash(i, 7) - 0.5) * 70, k) - Math.sin(k * Math.PI) * 16
            ctx.globalAlpha = 1 - k; ctx.fillStyle = BOW[i % 6]; star(ctx, x, y, 6 * (1 - k) + 1.5, t * 3 + i)
        }
        ctx.globalAlpha = 1
    })
}
