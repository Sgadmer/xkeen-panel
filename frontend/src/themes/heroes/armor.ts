import { clamp, css, drawStop, ease, glow, hash, lerp, linear, ramp, sign, type Ctx } from '../scenes/kit'
import { figure } from '../scenes/solid'
import { broken, cross, crowd, dot, flame, gauges, hero, label, rate, slab, travel, wave } from '../scenes/hero'
import model from './models/armor.bin?url'

const FONT = "'XKP Russo', sans-serif"
const heat = (k: number, alpha = 1) => css(ramp([[0, '#5b666e'], [0.35, '#a8321a'], [0.65, '#ff7a24'], [1, '#fff0b0']], k), alpha)
const steel = (ctx: Ctx, y0: number, y1: number) => linear(ctx, 0, y0, 0, y1, [[0, '#dfe6eb'], [0.45, '#8b979f'], [0.55, '#626d75'], [1, '#39424a']])

const spark = (ctx: Ctx, x0: number, y0: number, x1: number, y1: number, colour: string) => { ctx.strokeStyle = colour; ctx.lineWidth = 1.8; ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(x1, y1); ctx.stroke() }

/** Empty armour with the fire of the forge inside: the flag, the chain of the way out and the signs come from under its hammer. */
export const armor = () => {
    const body = figure({
        model,
        view: { scale: 98, x: 50, y: 150 },
        materials: {
            steel: { base: '#c4ccd4', metal: 1, rough: 0.24, grain: 0.18, scale: 30, dirt: '#14100e', dirty: 0.75, kind: 'brushed' },
            gold: { base: '#f0b850', metal: 1, rough: 0.24, grain: 0.12, scale: 40, dirt: '#3a2008', dirty: 0.6 },
            iron: { base: '#5a626a', metal: 1, rough: 0.42, grain: 0.35, scale: 34, dirt: '#1a0f0a', dirty: 0.8 },
            mail: { base: '#6a7078', metal: 1, rough: 0.4, grain: 0.2 },
            leather: { base: '#4a2a18', rough: 0.6, grain: 0.3, scale: 50 },
            wood: { base: '#7a4a28', rough: 0.6, grain: 0.4, scale: 60 },
            cloth: { base: '#7a1c14', to: '#a83420', y: [0.1, 0.6], rough: 0.95, grain: 0.25, scale: 50, sheen: '#8a3020', kind: 'weave' },
            fire: { base: '#1a0602', glow: '#ff4a0c', power: 2.6, rough: 1, scale: 11, kind: 'flame' },
            hot: { base: '#3a1406', glow: '#ff6a18', power: 3.6, rough: 0.8 },
        },
        studio: { key: [[0.7, 0.8, 0.95], '#fff0e0', 2.5], rims: [[[-0.9, 0.4, -0.7], '#9cc8ff', 2.4], [[0.95, 0.1, -0.6], '#ff7a2a', 2.6]], sky: '#8a98a8', ground: '#5a4840', fill: 0.6, exposure: 1.0 },
    })
    let work = 0
    return hero(play => {
        const { ctx, w, k, t, act, lost, info, force } = play
        const { name, on, s } = act, ax = 109, top = 126
        // A blow every 1.1 seconds while there is something to forge.
        const busy = on > 0.05 && (name === 'road' ? play.far < info.road.length - 1 || lost : name === 'flag' ? s < 2.2 : false)
        const beat = (s % 1.1) / 1.1, strike = busy ? (beat < 0.62 ? ease(beat / 0.62) : 1 - clamp((beat - 0.62) / 0.12)) : 0, hit = busy && beat > 0.74 ? (beat - 0.74) / 0.26 : -1

        // The hearth behind: its fire is as strong as the line.
        const fire = name === 'speed' ? on : 0
        if (fire > 0) {
            const tall = lerp(26, 112, force) * fire, x = 164
            slab(ctx, x - 40, 146, 80, 18, 3, linear(ctx, 0, 146, 0, 164, [[0, '#7a868e'], [1, '#23292e']])); slab(ctx, x - 34, 140, 68, 8, 2, '#1c2024')
            glow(ctx, x, 132, 86, [255, 110, 30], 0.5 * fire)
            flame(play, x, 145, 62, tall, fire)
            for (let i = 0; i < 6; i++) { ctx.fillStyle = i % 2 ? '#ff7a24' : '#3a1a10'; ctx.beginPath(); ctx.arc(x - 28 + i * 11, 142, 6, 0, 7); ctx.fill() }
            ctx.globalAlpha = fire; rate(play, x, 4, 21, FONT, '#ffd9a0', '#1a1412'); ctx.globalAlpha = 1
        }
        if (name === 'flag' && on > 0) {
            // First a hot bar under the hammer, then the plate goes up on its chains and cools.
            const rise = ease((s - 1.9) / 1)
            if (rise < 1 && s < 4) { glow(ctx, ax, top - 3, 30, [255, 120, 40], 0.7 * (1 - rise)) }
            if (rise > 0) {
                const x = 114, wide = 92, tall = 62, y = lerp(top - 30, 24, rise) - (1 - on) * (s > 4 ? 100 : 0), k = rise
                ctx.save(); ctx.globalAlpha = clamp(rise * 2)
                ctx.strokeStyle = '#98a4ac'; ctx.lineWidth = 2; ctx.setLineDash([4, 3]); for (const dx of [10, wide - 10]) { ctx.beginPath(); ctx.moveTo(x + dx, -20); ctx.lineTo(x + dx, y); ctx.stroke() } ctx.setLineDash([])
                const middle = x + wide / 2, swing = Math.sin(t * 1.8) * 0.02 * k
                ctx.translate(middle, y); ctx.rotate(swing); ctx.scale(lerp(0.5, 1, k), lerp(0.3, 1, k)); ctx.translate(-middle, -y)
                slab(ctx, x - 5, y - 5, wide + 10, tall + 10, 4, steel(ctx, y - 5, y + tall + 5))
                const cool = clamp((s - 2.6) / 2.6)
                wave(play, info.flag, x, y, wide, tall, 0)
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
            if (busy) glow(ctx, ax, top - 3, 26, [255, 120, 40], 0.7)
        }

        if (!body.ready()) return
        const { rig } = body, up = strike * work
        work += (Number(busy) - work) * (info.still ? 1 : 0.16)
        body.rest(); rig.turn('root', 0, 0.42, 0)
        rig.turn('chest', 0.02 * Math.sin(t * 1.2) + (1 - up) * 0.05 * work, -0.12 * up, -0.03 * up)
        rig.turn('head', 0.06 * work - 0.05 * on * (1 - work), 0.1 * on - 0.05 * work, 0.02 * Math.sin(t * 0.8))
        rig.turn('visor', lost ? 0.05 : -0.02 * Math.sin(t * 0.7), 0, 0)
        rig.turn('cape', 0.04 * Math.sin(t * 1.1), 0, 0); rig.turn('hem', 0.1 * Math.sin(t * 1.1 - 0.8), 0.05 * Math.sin(t * 0.7), 0)
        for (const q of ['L', 'R']) rig.bend('fing' + q, body.mark('curl' + q), 0.9)
        const x = lerp(0.4, lerp(0.35, 0.42, up), work), y = lerp(0.12, lerp(0.29, 0.74, up), work), z = lerp(0.22, lerp(0.14, 0.02, up), work)
        rig.reach('upL', 'foreL', 'handL', [x, y, z], [0.8, -0.8, -0.3], { hold: [lerp(0.35, lerp(0.95, -0.55, up), work), lerp(-0.94, lerp(-0.12, 0.84, up), work), lerp(0.1, 0.05, work)] })
        rig.reach('upR', 'foreR', 'handR', [-0.24, 0.05, 0.2], [-1, -0.3, -0.3], { roll: -0.4 })
        // The anvil goes down when figures need its place; at the road the smith bends under the chain.
        const away = name === 'flag' || name === 'road' ? 0 : on; rig.shift('anvil', 0, -0.5 * away, 0); rig.shift('root', 0, name === 'road' ? -0.09 * on : 0, 0)
        // The bar lies on the anvil while there is something to forge.
        rig.grow('bar', busy || work > 0.5 ? 1 : 0.001)
        body.draw(ctx, w, 186, k, -18, { time: t, tint: { fire: { power: lost ? 0.9 : lerp(2.2, 3.6, force), glow: lost ? '#c02408' : '#ff4a0c' } } })
        // The light of the fire comes out through the slit.
        const [ex, ey] = body.project(rig.spot('visor', body.mark('slit'))); ctx.save(); ctx.globalCompositeOperation = 'lighter'; glow(ctx, ex, ey, 30, lost ? [190, 30, 10] : [255, 96, 24], (0.3 + 0.3 * force) * (0.85 + 0.15 * Math.sin(t * 11) * Math.sin(t * 6.3))); ctx.restore()
        if (hit >= 0) {
            glow(ctx, ax, top - 5, 34, [255, 200, 110], 1 - hit)
            for (let i = 0; i < 16; i++) { const a = -Math.PI * hash(i, act.turn, 5), v = lerp(20, 62, hash(i, 6)), x = ax + Math.cos(a) * v * hit, y = top - 5 + Math.sin(a) * v * hit + 34 * hit * hit; spark(ctx, x, y, x - Math.cos(a) * 5, y - Math.sin(a) * 5, `rgb(255 ${190 - hit * 90} 80 / ${1 - hit})`) }
        }
    })
}
