import { clamp, director, ease, lerp, pace, type Layer } from '../scenes/kit'
import { blow, guests, letters, places, plate, print, sprite, way } from '../scenes/points'
import { figure } from '../scenes/solid'
import { mushroom, twinkle, type Draw } from '../scenes/sprites'
import { follower } from '../scenes/hero'
import model from './models/wizard.bin?url'

const plain = { base: '#8c8c8c', rough: 0.9 }

/** The wizard of the pixel world: a figure with volume drawn as points. He has one stage for
    everything, the ground to the right of him and the air above. */
export const wizard = (): Layer & { height: number } => {
    const play = director(), lead = follower(8)
    const body = figure({
        model,
        view: { scale: 47, x: 25, y: 91 },
        materials: { gold: { base: '#a0a0a0', metal: 0.6, rough: 0.35 }, orb: { base: '#d0d0d0', rough: 0.1, coat: 1 }, robe: plain, hat: { base: '#8c8c8c', rough: 0.8 }, shawl: plain, hair: { base: '#c8c8c8', rough: 0.9 }, skin: { base: '#a8a8a8', rough: 0.8, soft: 0.4 }, wood: plain, leather: { base: '#8c8c8c', rough: 0.7 }, star: { base: '#c8c8c8', rough: 0.5 } },
        studio: { key: [[0.6, 0.9, 0.8], '#ffffff', 2.2], rims: [[[-0.9, 0.4, -0.6], '#ffffff', 1.4], [[0.9, 0.2, -0.6], '#ffffff', 1.0]], sky: '#9a9a9a', ground: '#4a4a4a', fill: 0.55, exposure: 0.95 },
        points: { ramps: {
            robe: ['#151c4e', '#1f2f80', '#2b49b4', '#3f6be0', '#7fa6ff'], hat: ['#151c4e', '#1f2f80', '#2b49b4', '#3f6be0', '#7fa6ff'], shawl: ['#22186a', '#37289a', '#5140c4', '#7a66e8', '#b0a0ff'],
            gold: ['#6a3a10', '#a8661a', '#e09a24', '#ffcc3c', '#fff2a0'], star: ['#c88a1c', '#f0b82c', '#ffe04a', '#fff6b0'], hair: ['#7484b0', '#a0b0d8', '#ccd8f0', '#eef4ff', '#ffffff'],
            skin: ['#8a4434', '#b8684a', '#e09468', '#f6bd90', '#ffdcb8'], wood: ['#3a2010', '#5e3618', '#8a5426', '#b87a3c', '#dca868'], leather: ['#3a1c10', '#5e321c', '#86502c', '#b07844'], orb: ['#2a5ac8', '#4a90ff', '#8ac8ff', '#d8f4ff', '#ffffff'],
        }, outline: '#0a0c22' },
    })
    return {
        fps: 15,
        height: 186,
        scale: info => 93 / info.h,
        draw(ctx, info, t) {
            const H = 93, W = Math.round((info.w * H) / info.h), act = play(info, t), { name, s, on } = act, lost = info.gap >= 0, beat = Math.floor(t * 4), mid = 80
            const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
            ctx.imageSmoothingEnabled = false
            // A magic circle on the ground, wherever something comes out of it.
            if (name !== 'road' && on > 0) for (let i = 0; i < 90; i++) { const a = (i / 90) * 6.283, x = mid + Math.cos(a) * 26 * on, y = H - 4 + Math.sin(a) * 3.4 * on, lit = (i + Math.floor(t * 14)) % 15; r(x, y, 1, 1, lit < 4 ? '#ffffff' : lit < 9 ? '#8ac8ff' : '#3a66e0') }
            if (name === 'flag' && on > 0) {
                // The flag of the server climbs out of the circle on its pole.
                const down = Math.round((1 - on) * 76), y = H - 77 + down
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, H - 3); ctx.clip()
                r(57, y - 5, 3, 90, '#5e3618'); r(57, y - 5, 2, 90, '#c89048'); r(56, y - 9, 5, 5, '#8a5010'); r(57, y - 9, 3, 4, '#ffcc3c'); r(57, y - 9, 1, 1, '#fff2a0')
                ctx.fillStyle = '#0a0c22'; ctx.fillRect(60, y - 1, 1, 33); blow(ctx, info.flag, 60, y, 46, 31, t); ctx.restore()
                if (info.ping && on > 0.95) print(ctx, info.ping + ' мс', 84, H - 26, info.ping < 200 ? '#8dff8e' : '#ffe04a')
            } else if (name === 'speed' && on > 0) {
                // A whirlwind: as tall and as quick as the line; it carries letters.
                const force = pace(info.down), tall = Math.round(lerp(18, 58, force) * on), at = (y: number) => mid + Math.sin(y * 0.11 + t * 2) * 3 * (y / 40), half = (y: number) => 2.5 + y * 0.36 + (y > tall - 5 ? 1.5 : 0)
                for (const front of [false, true]) {
                    for (let y = 0; y < tall; y++) {
                        const h = half(y), x = at(y); if (!front) { r(x - h, H - 4 - y, h * 2, 1, y % 5 < 2 ? '#1c2c6c' : '#16225a'); continue }
                        for (let i = 0; i < 3; i++) { const a = t * lerp(4, 14, force) + y * 0.42 + i * 2.09; if (Math.sin(a) > -0.15) { const c = Math.cos(a) * h, w = Math.max(1, Math.round(h * 0.34 * (0.4 + Math.sin(a)))); r(x + c - w / 2, H - 4 - y, w, 1, y % 6 === 0 ? '#ffffff' : i ? '#5a94ff' : '#a8d0ff') } }
                    }
                    for (let i = 0; i < 4; i++) { const k = (t * lerp(0.12, 0.5, force) + i / 4) % 1, a = t * lerp(3, 7, force) + i * 1.7, y = k * tall; if (Math.sin(a) > 0 === front && on > 0.8) ctx.drawImage(sprite('letter'), Math.round(at(y) + Math.cos(a) * half(y)) - 4, Math.round(H - 7 - y)) }
                }
                if (on > 0.95) { print(ctx, '↓ ' + Math.round(info.down), mid + 4, 8, '#8dff8e'); print(ctx, 'Мбит/с', mid + 4, 18, '#8dff8e') }
            } else if (name === 'load' && on > 0) {
                // Mushrooms as tall as the load: the processor, the memory, the temperature.
                const d: Draw = { ctx, r, night: true }, caps: [number, string, string][] = [[info.cpu, '#4ac8ec', '#e0ffff'], [info.ram, '#e858bc', '#ffd8f6'], [info.temp, info.temp >= 75 ? '#ff5a3a' : '#40c8a8', '#dcfff4']]
                caps.forEach(([value, cap, spots], i) => {
                    const h = Math.round(lerp(16, 48, clamp(value / 100)) * ease((s - 0.6 - i * 0.35) / 1.2) * on), x = places(W)[i]
                    if (h > 7) { mushroom(d, x - Math.round((h * 0.72 + 8) / 2) + 4, H - 3, h, cap, spots); plate(ctx, i, x + 1, H - 10, '#ffe9bc', '#4c2a14') }
                    if (on > 0.95 && value >= 0) print(ctx, Math.round(value) + (i < 2 ? '%' : '°'), x + 1, H - 66 - (i % 2) * 10, cap)
                })
                for (let i = 0; i < 9; i++) { const k = (t * 0.2 + i / 9) % 1; if (k < on) r(56 + ((i * 37) % 50) + Math.sin(t + i) * 2, H - 6 - k * 44, 1, 1, (beat + i) % 4 ? '#c8ff9a' : '#5ab06a') }
            } else if (name === 'devices' && on > 0) guests(ctx, info, act, mid + 2, H - 5, '#8dff8e', (x, y, i) => { const image = sprite(i % 3 === 1 ? 'phone' : 'screen'); ctx.drawImage(image, x - (image.width >> 1), y - image.height) })
            else if (name === 'road' && on > 0) {
                // A path of stars in the air; letters hop along it when it is whole.
                const path = way(ctx, info, t, act, W, 14, (from, to, y) => { for (let x = from; x < to; x += 1) { const k = (x + Math.floor(t * 10)) % 9; r(x, y + Math.sin(x * 0.4) * 1.4, 1, 1, k < 2 ? '#ffffff' : k < 6 ? '#ffe04a' : '#c88a1c'); if (k === 0) twinkle(ctx, x, Math.round(y + Math.sin(x * 0.4) * 1.4), 1, '#ffffff') } })
                if (path.done) letters(act, info, k => { const x = lerp(path.x(0), path.x(info.road.length - 1), k); ctx.drawImage(sprite('letter'), Math.round(x) - 4, Math.round(27 - Math.abs(Math.sin(k * 14)) * 4)) })
            }

            if (!body.ready()) return
            const { rig } = body
            body.rest(); rig.turn('root', 0, 0.42, 0)
            rig.turn('body', 0.012 * Math.sin(t * 1.3), 0.03 * Math.sin(t * 0.6), 0.012 * Math.sin(t * 0.8))
            rig.turn('head', (name === 'road' ? -0.16 : -0.06) * on + (lost ? 0.16 : 0), 0.2 * on, 0.03 * Math.sin(t * 0.7)); rig.turn('hat', 0.03 * Math.sin(t * 1.1 - 0.5), 0, 0); rig.turn('tip', 0.05 * Math.sin(t * 1.1 - 1.1), 0, 0.12 * Math.sin(t * 0.9 - 0.8))
            rig.turn('beard', 0.05 * Math.sin(t * 1.2 - 0.6), 0, 0.03 * Math.sin(t * 0.8)); rig.turn('beard2', 0.09 * Math.sin(t * 1.2 - 1.2), 0, 0.07 * Math.sin(t * 0.8 - 0.7))
            // While a spell begins the staff draws a circle, then it points at what has come.
            const swing = s < 2 && on > 0 ? 1 - s / 2 : 0, [x, y] = lead(lerp(0.36, 0.43, on) + Math.sin(s * 5) * 0.05 * swing, lerp(0.36, name === 'road' ? 0.58 : 0.52, on) + Math.cos(s * 5) * 0.05 * swing + Math.sin(t * 2) * 0.01 * on, t, info.still)
            rig.bend('fingL', body.mark('curlL'), 1.0); rig.bend('fingR', body.mark('curlR'), 0.4)
            rig.reach('upL', 'foreL', 'handL', [x, y, 0.16], [0.5, -1, -0.2], { hold: [0.04 + (name === 'road' ? 0.02 : 0.24) * on + Math.sin(s * 5 + 1) * 0.2 * swing, 1, 0.05] })
            rig.reach('upR', 'foreR', 'handR', [-0.16, 0.36, 0.24], [-1, -0.5, -0.2], { palm: [0.6, -0.2, -0.6] })
            body.dots(ctx, W, H)
            const [ox, oy] = body.project(rig.spot('staff', body.mark('orb'))).map(Math.round), spark = lost ? '#ff6a4a' : '#8ac8ff'
            if (on > 0.05) { ctx.globalAlpha = 0.18 + 0.06 * Math.sin(t * 5); for (let q = 3; q < 10; q += 3) { r(ox - q, oy - Math.round(q * 0.5), q * 2 + 1, q + 1, spark); r(ox - Math.round(q * 0.5), oy - q, q + 1, q * 2 + 1, spark) } ctx.globalAlpha = 1 }
            if (lost) { r(ox - 1, oy - 2, 3, 4, beat % 2 ? '#ff6a4a' : '#c02c2c'); r(ox, oy - 1, 1, 1, '#ffd8c0') }
            if (on > 0.05 && s < 5) for (let i = 0; i < 12; i++) { const k = (t * 1.1 + i / 12) % 1, a = i * 2.4 + t * 0.6; twinkle(ctx, Math.round(ox + Math.cos(a) * k * 17), Math.round(oy + Math.sin(a) * k * 14), k < 0.3 ? 1 : 0, k < 0.4 ? '#ffffff' : lost ? '#ff6a4a' : i % 3 ? '#ffe04a' : '#8ac8ff') }
            // At this size eyes are put in by hand.
            const shut = !info.still && t % 4.3 < 0.16
            for (const q of ['L', 'R']) { const [ex, ey] = body.project(rig.spot('head', body.mark('eye' + q))).map(Math.round); if (shut) r(ex - 1, ey, 3, 1, '#8a4434'); else { r(ex - 1, ey - 1, 3, 2, '#ffffff'); r(ex + (on > 0.3 ? 0 : -1), ey - 1, 2, 2, '#141a40') } }
        },
    }
}
