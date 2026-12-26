import { clamp, css, drawStop, glow, hash, lerp, linear, sign, type RGB } from '../scenes/kit'
import { figure, type Vec } from '../scenes/solid'
import { broken, cross, crowd, dot, flame, follower, gauges, hero, label, line, rate, shape, travel, wave } from '../scenes/hero'
import model from './models/nord.bin?url'

const FONT = "'XKP Fira', 'Roboto Condensed', 'Arial Narrow', sans-serif"

/** A northerner by the fire. He raises a banner, and with an open hand draws on the
    night sky; the fire burns as high as the line is fast. */
export const nord = () => {
    const body = figure({
        model,
        view: { scale: 99, x: 50, y: 150 },
        materials: {
            skin: { base: '#c98a68', rough: 0.5, soft: 0.5, grain: 0.18, scale: 40, dirt: '#5a2a1c', dirty: 0.35 },
            eye: { base: '#e8e4da', rough: 0.2, coat: 0.6 },
            iris: { base: '#1c4a68', rough: 0.15, coat: 1, glow: '#3a9ac8', power: 0.25 },
            lid: { base: '#b87a5c', rough: 0.6, soft: 0.4 },
            hair: { base: '#d8a04a', rough: 0.55, grain: 0.5, scale: 90, sheen: '#a87830', dirt: '#5a3410', dirty: 0.8 },
            iron: { base: '#8a949c', metal: 1, rough: 0.36, grain: 0.35, scale: 30, dirt: '#1c1610', dirty: 0.7 },
            steel: { base: '#c0c8ce', metal: 1, rough: 0.28, grain: 0.2, scale: 40, dirt: '#1a1410', dirty: 0.8 },
            gold: { base: '#e0b050', metal: 1, rough: 0.28, grain: 0.15, dirt: '#3a2408', dirty: 0.6 },
            horn: { base: '#d8c8a4', to: '#5a4430', y: [1.12, 0.92], rough: 0.42, coat: 0.3, grain: 0.35, scale: 50 },
            tunic: { base: '#2e4456', rough: 0.95, grain: 0.3, scale: 50, sheen: '#3a5a74', kind: 'weave', dirt: '#0c1218', dirty: 0.6 },
            fur: { base: '#7a5c42', rough: 1, grain: 0.7, scale: 60, sheen: '#8a6a4a', dirt: '#20140c', dirty: 1 },
            leather: { base: '#5a3820', rough: 0.55, grain: 0.35, scale: 50, coat: 0.12, dirt: '#1a0e06', dirty: 0.5 },
            wood: { base: '#6a4424', rough: 0.65, grain: 0.4, scale: 60 },
        },
        studio: { key: [[0.85, 0.35, 0.9], '#ffc890', 2.5], rims: [[[-0.9, 0.5, -0.7], '#8fd0f0', 3.0], [[0.95, 0.15, -0.6], '#ff8a3a', 2.4]], sky: '#5a7a90', ground: '#5a3018', fill: 0.6, exposure: 1.05 },
    })
    const lead = follower(6)
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force } = play
        const { name, on } = act, fx = 158, ICE: RGB = lost ? [255, 110, 80] : [150, 222, 248]
        const spell = name === 'road' || name === 'load' || name === 'devices' ? on : 0

        // The sky of the north over everything he draws.
        if (spell > 0) for (let i = 0; i < 22; i++) dot(ctx, hash(i, 1) * w, hash(i, 2) * (name === 'road' ? 60 : 122), 0.8, `rgb(200 230 245 / ${spell * (0.25 + 0.35 * Math.abs(Math.sin(t * 0.8 + i)))})`)
        if (name === 'flag' && on > 0) {
            const px = 112, y = 20 + (1 - on) * 40
            ctx.globalAlpha = clamp(on * 2)
            line(ctx, `M${px} ${12 + (1 - on) * 40}V163`, '#3a2a1c', 5); line(ctx, `M${px - 0.8} ${12 + (1 - on) * 40}V163`, '#8a6a44', 2)
            shape(ctx, `M${px} ${y - 22}L${px + 5} ${y - 8}L${px} ${y - 2}L${px - 5} ${y - 8}Z`, '#c8d4d8')
            ctx.save(); ctx.beginPath(); ctx.moveTo(px, 0); ctx.lineTo(w + 4, 0)
            // The far edge of the cloth is torn by the wind.
            const edge = px + 94; for (let i = 0; i <= 12; i++) ctx.lineTo(edge - (i % 2 ? 7 + hash(i, 4) * 7 : 0) + Math.sin(t * 3 + i) * 0.8, y - 6 + i * 6.4)
            ctx.lineTo(px, 110); ctx.closePath(); ctx.clip()
            wave(play, info.flag, px + 2, y, 94, 62, 1, 1); ctx.fillStyle = 'rgb(20 26 34 / 0.16)'; ctx.fillRect(px, 0, 110, 110)
            ctx.restore()
            if (info.ping) label(ctx, info.ping + ' мс', fx + 4, 106, `600 19px ${FONT}`, '#e8f4f8', '#0a0d11')
            ctx.globalAlpha = 1
        } else if (name === 'load' && on > 0) {
            // Standing stones: light rises in the rune cut into each.
            gauges(play, { ink: '#e8f4f8', font: `600 15px ${FONT}`, edge: '#0a0d11', icon: css(ICE) }, (x, level, i, top, foot) => {
                const stone = `M${x - 12} ${foot}L${x - 10} ${top + 8}L${x - 4 + i} ${top}L${x + 9} ${top + 5}L${x + 12} ${foot}Z`
                shape(ctx, stone, linear(ctx, x - 12, 0, x + 12, 0, [[0, '#59666c'], [0.5, '#39444a'], [1, '#1e262b']])); line(ctx, `M${x - 10} ${top + 8}L${x - 4 + i} ${top}L${x + 9} ${top + 5}`, 'rgb(220 236 240 / 0.5)', 1)
                const y = lerp(foot - 4, top + 12, level); line(ctx, `M${x} ${foot - 5}V${top + 12}`, '#10171b', 5); glow(ctx, x, (y + foot) / 2, 20, ICE, 0.4); line(ctx, `M${x} ${foot - 5}V${y}`, css(level > 0.75 ? [255, 130, 80] : ICE), 3)
                for (let j = 1; j < 5; j++) { const ry = lerp(foot - 5, top + 12, j / 5), on2 = ry > y; line(ctx, `M${x} ${ry}L${x + (j % 2 ? 6 : -6)} ${ry - 5}`, on2 ? css(ICE) : '#10171b', 1.6) }
            })
        } else if (name === 'devices' && on > 0) {
            crowd(play, { ink: '#e8f4f8', font: `600 15px ${FONT}`, edge: '#0a0d11' }, (x, y, size, path, k, i) => {
                const r = size * 0.45 * k; glow(ctx, x, y, r * 1.7, ICE, 0.35 + 0.1 * Math.sin(t * 2 + i))
                ctx.fillStyle = '#0c1218'; ctx.strokeStyle = css(ICE); ctx.lineWidth = 1.4; ctx.beginPath(); for (let j = 0; j < 6; j++) { const a = (j / 6) * 6.2832; ctx.lineTo(x + Math.cos(a) * r, y + Math.sin(a) * r * 0.92) } ctx.closePath(); ctx.fill(); ctx.stroke()
                ctx.strokeStyle = '#e0f4fb'; sign(ctx, path, x, y, r * 1.05, 1.6)
            })
        } else if (name === 'road' && on > 0) {
            const y = (i: number) => play.air + (i % 2 ? -3 : 3), first = play.stop(0), step = play.stop(1) - first
            const at = (u: number) => { const i = Math.min(info.road.length - 2, Math.floor(u)); return [first + u * step, lerp(y(i), y(i + 1), u - i)] as const }
            ctx.globalAlpha = on
            for (const [wide, alpha] of [[7, 0.16], [1.8, 0.95]]) { ctx.strokeStyle = css(ICE, alpha); ctx.lineWidth = wide; ctx.beginPath(); for (let u = 0; u <= play.far + 0.001; u += 0.1) { const [x, yy] = at(Math.min(u, play.far)); ctx[u ? 'lineTo' : 'moveTo'](x, yy) } const [ex, ey] = at(play.far); ctx.lineTo(ex, ey); ctx.stroke() }
            const [ex, ey] = at(play.far); if (play.far < info.road.length - 1) glow(ctx, ex, ey, 14, ICE, 0.9)
            travel(play, 3, u => { const [x, yy] = at(u); glow(ctx, x, yy, 10, [255, 255, 255], 0.9); dot(ctx, x, yy, 2.2, '#ffffff') })
            info.road.forEach((stop, i) => {
                const k = play.shown(i), x = play.stop(i), yy = y(i)
                if (k <= 0) return
                ctx.globalAlpha = k; glow(ctx, x, yy, 32, i === info.gap ? [255, 90, 60] : ICE, 0.45)
                ctx.fillStyle = '#0c1218'; ctx.strokeStyle = i === info.gap ? '#ff7a5a' : css(ICE); ctx.lineWidth = 1.6
                ctx.beginPath(); ctx.moveTo(x - 19, yy); ctx.lineTo(x - 12, yy - 14); ctx.lineTo(x + 12, yy - 14); ctx.lineTo(x + 19, yy); ctx.lineTo(x + 12, yy + 14); ctx.lineTo(x - 12, yy + 14); ctx.closePath(); ctx.fill(); ctx.stroke()
                ctx.strokeStyle = '#e0f4fb'; drawStop(ctx, stop, x, yy, stop.flag ? 24 : 18, 1.8)
            })
            const gap = broken(play)
            if (gap >= 0) { ctx.globalAlpha = on; const [x, yy] = at(gap); cross(ctx, x, yy, 6, '#ff7a5a', 3) }
            ctx.globalAlpha = 1
        }

        // The fire: always there, and as tall as the line is fast when he feeds it.
        const quiet = name === 'load' || name === 'devices' ? 1 - on : 1, feed = name === 'speed' ? on : 0, tall = lerp(26, lerp(34, 122, force), feed), hue = (lost ? 0.5 : 1) * quiet
        ctx.save(); ctx.globalAlpha = quiet
        glow(ctx, fx, 148, lerp(46, 96, feed), [255, 130, 40], (0.4 + 0.06 * Math.sin(t * 7)) * hue)
        for (const [x0, y0, x1, y1] of [[-22, 162, 14, 153], [22, 162, -14, 153], [-16, 164, 18, 160]]) { line(ctx, `M${fx + x0} ${y0}L${fx + x1} ${y1}`, '#1e130c', 8); line(ctx, `M${fx + x0} ${y0 - 1.5}L${fx + x1} ${y1 - 1.5}`, '#5a3a22', 3.4) }
        flame(play, fx, 157, lerp(28, 52, feed), tall, 0.95 * hue)
        for (let i = 0; i < 7; i++) { const k = (t * lerp(0.25, 0.7, feed) + hash(i, 5)) % 1; dot(ctx, fx + Math.sin(t * 2 + i * 2) * 12 * k + (hash(i, 6) - 0.5) * 20, 146 - k * (tall + 40), 1.1, `rgb(255 190 90 / ${(1 - k) * hue})`) }
        if (feed > 0) { ctx.globalAlpha = feed; rate(play, fx, 0, 22, FONT, '#ffe0a8', '#0a0d11'); ctx.globalAlpha = 1 }
        ctx.restore()

        if (!body.ready()) return
        const { rig } = body
        body.rest(); rig.turn('root', 0, 0.4, 0); rig.shift('root', 0, name === 'road' ? -0.08 * on : 0, 0)
        rig.turn('chest', 0.012 * Math.sin(t * 1.3), 0.02 * Math.sin(t * 0.6), 0)
        rig.turn('head', -0.08 * spell + 0.015 * Math.sin(t * 0.9) + (lost ? 0.1 : 0), 0.12 * on, 0.015 * Math.sin(t * 0.7))
        rig.turn('beard', 0.05 * Math.sin(t * 1.3 - 0.6), 0, 0.02 * Math.sin(t * 0.9)); rig.turn('braid', 0.08 * Math.sin(t * 1.3 - 1.2), 0, 0.09 * Math.sin(t * 0.9 - 0.7))
        rig.turn('axe', 0, 0, 0.01 * Math.sin(t * 1.3))
        const [x, y] = lead(name === 'flag' ? lerp(0.5, 0.62, on) : name === 'speed' ? 0.56 : lerp(0.5, 0.52, spell), name === 'flag' ? lerp(0.24, 0.42, on) : name === 'speed' ? 0.24 + 0.06 * on : lerp(0.24, 0.72, spell), t, info.still)
        rig.bend('fingL', body.mark('curlL'), name === 'flag' ? 1.0 * on : 0.15); rig.bend('fingR', body.mark('curlR'), 0.7)
        const target: Vec = [x, y + 0.008 * Math.sin(t * 1.5), 0.24]
        if (name === 'flag' && on > 0.05) rig.reach('upL', 'foreL', 'handL', target, [0.4, -1, 0], { hold: [0, 1, 0] })
        else rig.reach('upL', 'foreL', 'handL', target, [0.5, -1, 0], { palm: [lerp(0.2, 0.75, spell), lerp(-0.3, 0.2, spell), lerp(0.9, 0.6, spell)] })
        rig.reach('upR', 'foreR', 'handR', [-0.23, 0.04, 0.2], [-1, -0.2, -0.3])
        body.draw(ctx, w, 186, k, -18, { key: [[0.85, 0.35, 0.9], '#ffc890', 2.5 * (0.92 + 0.08 * Math.sin(t * 7)) * lerp(1, 1.25, feed * force)] })
        if (spell > 0.2) { const p = rig.spot('handL', body.mark('palmL')), [gx, gy] = body.project([p[0] + 0.05, p[1] + 0.05, p[2]]); glow(ctx, gx, gy, 24, ICE, 0.95 * spell); for (let i = 0; i < 3; i++) { ctx.strokeStyle = css(ICE, 0.8 * spell); ctx.lineWidth = 1.3; ctx.beginPath(); ctx.arc(gx, gy, 4 + i * 3.2, t * (2 + i) + i, t * (2 + i) + i + 2); ctx.stroke() } }
    })
}
