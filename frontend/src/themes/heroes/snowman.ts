import { clamp, director, ease, lerp, pace, TAU, type Layer } from '../scenes/kit'
import { blow, letters, print, sprite, way } from '../scenes/points'
import { figure, type Vec } from '../scenes/solid'
import { halo, painter, pen, twinkle, type Sprites } from '../scenes/sprites'
import { BULBS, fir } from '../scenes/village'
import { follower } from '../scenes/hero'
import model from './models/snowman.bin?url'

const plain = { base: '#8c8c8c', rough: 0.9 }, TURN = 0.3, SCALE = 47, MID = 25, FLOOR = 90
const TOYS: Sprites = {
    engine: { rows: ['...........yyy...', '.kkkkkk....kYk...', '.RRRRRr.....k....', '.RwwRRr....kkk...', '.RwwRRrRRRRRRRR..', '.RRRRRrRRRRRRRRRy', '.RRRRRrrrrrrrrrrl', 'gggggggggggggggg.', '.kmkkkmkkkkmkkkr.', 'kmMmkmMmkkmMmkkrr', '.kmk.kmk..kmk....'], colours: { R: '#e84840', r: '#a42c38', k: '#20243a', w: '#ffe49a', g: '#ffc84c', m: '#6c7498', M: '#c8d0ec', y: '#ffd860', Y: '#c8902c', l: '#fff6c8' } },
    wagon: { rows: ['bb.........bb', 'bBBBBBBBBBBBb', 'bBBBBBBBBBBBb', 'gggggggggggggg', '.kmk.....kmk.', 'kmMmk...kmMmk', '.kmk.....kmk.'], colours: { b: '#24583c', B: '#48a868', g: '#ffc84c', k: '#20243a', m: '#6c7498', M: '#c8d0ec' } },
}
const toy = painter(TOYS)

/** A snowman with a pipe. The flag of the server comes out of his hat; the way out is a string of lamps;
    a toy train runs round him as fast as the line; candles burn as high as the load. */
export const snowman = (): Layer & { height: number } => {
    const play = director(), lead = follower(8), idle = follower(6)
    const body = figure({
        model,
        view: { scale: SCALE, x: MID, y: FLOOR },
        materials: { snow: { base: '#868686', rough: 1, soft: 0.35 }, coal: { base: '#707070', rough: 0.5 }, carrot: plain, scarf: { base: '#8c8c8c', rough: 1 }, stripe: { base: '#a8a8a8', rough: 1 }, hat: { base: '#808080', rough: 0.6 }, ribbon: { base: '#8c8c8c', rough: 0.5 }, leaf: { base: '#8c8c8c', rough: 0.5 }, berry: { base: '#a0a0a0', rough: 0.3 }, pipe: { base: '#8c8c8c', rough: 0.4 }, ember: { base: '#c0c0c0' }, twig: plain, cuff: { base: '#b8b8b8', rough: 1 }, mitten: { base: '#8c8c8c', rough: 1 } },
        studio: { key: [[0.55, 0.95, 0.8], '#ffffff', 2.1], rims: [[[-0.9, 0.4, -0.6], '#ffffff', 1.5], [[0.9, 0.2, -0.6], '#ffffff', 1.0]], sky: '#a8a8a8', ground: '#585858', fill: 0.6, exposure: 0.95 },
        points: { ramps: {
            snow: ['#5470b8', '#86a4dc', '#b8cef2', '#e2edfd', '#ffffff'], coal: ['#10121e', '#23273c', '#454c6c', '#8a94b8'], carrot: ['#a8441c', '#dc6824', '#ff9838', '#ffc878'], scarf: ['#701a2c', '#ac2838', '#e44444', '#ff7e6c'], stripe: ['#8c9cc8', '#c8d2ee', '#ffffff'],
            hat: ['#0e101c', '#1c2036', '#303858', '#56628e', '#8c98c4'], ribbon: ['#701a2c', '#b02c3a', '#ec4a48', '#ff8c78'], leaf: ['#1c5438', '#2f8850', '#58bc74', '#a0eca8'], berry: ['#a82030', '#ff4c44', '#ffb0a0'], pipe: ['#40201a', '#743e28', '#a86840', '#dca070'], ember: ['#ff7a2c', '#ffc04c', '#fff0a8'],
            twig: ['#38241c', '#60402c', '#94684a', '#c49468'], cuff: ['#a8b4dc', '#dce4f8', '#ffffff'], mitten: ['#1a5440', '#2c8458', '#4cb478', '#90e4a8'],
        }, outline: '#0a1a24' },
    })
    return {
        fps: 15,
        height: 186,
        scale: info => 93 / info.h,
        draw(ctx, info, t) {
            const H = 93, W = Math.round((info.w * H) / info.h), act = play(info, t), { name, s, on } = act, lost = info.gap >= 0, hot = info.temp >= 75, force = pace(info.down), beat = Math.floor(t * 4)
            const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
            ctx.imageSmoothingEnabled = false
            // Snow falls on the snow he stands on.
            for (let i = 0; i < 16; i++) { const y = (i * 37.7 + t * (4 + (i % 3) * 2)) % (H - 6), x = (i * 23.3 + Math.sin(t * 0.7 + i) * 3 + W) % W; r(x, y, 1, 1, i % 3 ? 'rgb(200 220 255 / 0.5)' : 'rgb(255 255 255 / 0.8)') }
            for (let x = 0; x < W; x++) { const y = H - 4 + Math.round(Math.sin(x * 0.09 + 1) * 1.2); r(x, y, 1, 1, '#ffffff'); r(x, y + 1, 1, 6, '#b4c8f0') }
            // Where his mitten wants to be, in points of the drawing.
            let hx = 40 + Math.sin(t * 0.8), hy = 60 + Math.sin(t * 1.3), rx = 6, ry = 64 + Math.sin(t * 1.1)

            // The hat: at rest on the head; for the flag it is turned over in his hand.
            const trick = name === 'flag' ? ease((s - 0.15) / 0.9) * on : 0, turned = name === 'flag' ? ease((s - 0.5) / 0.7) * on : 0, out = name === 'flag' ? Math.min(ease((s - 1.1) / 1.8), on > 0.98 ? 1 : ease(on * 2 - 1)) : 0, hatX = 57, hatY = 68
            if (name === 'flag' && out > 0) {
                const down = Math.round((1 - out) * 62), y = 7 + down
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, hatY - 1); ctx.clip()
                for (let q = 0; q < 66; q++) r(hatX - 1, y - 3 + q, 3, 1, (q + 100) % 6 < 3 ? '#ffffff' : '#e44444'); r(hatX - 2, y - 7, 5, 4, '#c8902c'); r(hatX - 1, y - 7, 3, 3, '#ffd860'); r(hatX - 1, y - 7, 1, 1, '#ffffff'); ctx.fillStyle = '#0a1a24'; ctx.fillRect(hatX + 2, y - 1, 1, 33); blow(ctx, info.flag, hatX + 2, y, 46, 31, t); ctx.restore()
                for (let q = 0; q < 10; q++) { const f = (t * 0.9 + q / 10) % 1, a = q * 2.4 + t; if (out < 1 || q % 3 === 0) twinkle(ctx, Math.round(hatX + Math.cos(a) * f * 15), Math.round(hatY - 4 - f * 16 + Math.sin(a) * 4), f < 0.3 ? 1 : 0, q % 2 ? '#ffe27a' : '#ffffff') }
                if (info.ping && out >= 1 && on > 0.95) print(ctx, info.ping + ' мс', 88, H - 38, info.ping < 200 ? '#90f0a8' : '#ffd860')
            } else if (name === 'road' && on > 0) {
                // A string of lamps from stop to stop; letters slide along it.
                const path = way(ctx, info, t, act, W, 14, (from, to, y) => { for (let x = Math.round(from); x < to; x++) { const sag = Math.round(Math.sin(((x - from) / 9) * Math.PI) ** 2 * 1.4); r(x, y + sag, 1, 1, '#4c8c64'); if ((x - Math.round(from)) % 5 === 3) { const n = Math.floor((x - from) / 5), lit = (n + Math.floor(t * 3)) % 4 > 0; r(x - 1, y + sag + 1, 2, 3, lit ? BULBS[n % 5] : '#3c4460'); if (lit) r(x - 1, y + sag + 1, 1, 1, '#ffffff') } } })
                if (path.done) { letters(act, info, k => { const x = lerp(path.x(0), path.x(info.road.length - 1), k); r(x, 22, 1, 4, '#c8d4f0'); ctx.drawImage(sprite('letter'), Math.round(x) - 4, 26 + (Math.floor(t * 4) % 2)) }); hx = 46; hy = 52 + Math.abs(Math.sin(t * 5)) * -4; rx = 4; ry = 54 - Math.abs(Math.sin(t * 5)) * 4 }
                else { hx = Math.min(52, 34 + path.far * 7); hy = 40 + Math.sin(t * 3); if (lost) hy = 46 }
            } else if (name === 'load' && on > 0) {
                // Three candles as tall as the router is busy.
                const wax = [['#1f7a54', '#40b87c', '#a4f4c4'], ['#8c2438', '#e84c50', '#ffa898'], hot ? ['#8c1c14', '#ff4a24', '#ffc0a0'] : ['#a86c1c', '#ffc040', '#fff0a8']]
                ;[info.cpu, info.ram, info.temp].forEach((value, i) => {
                    const show = ease((s - 0.2 - i * 0.2) / 0.5) * on, x = 63 + i * 17, tall = Math.round(6 + clamp(value / 100) * 44 * ease((s - 0.5 - i * 0.25) / 1.2) * on), foot = H - 5, c = wax[i]; if (show <= 0) return
                    for (let y = 0; y < tall; y++) { const stripe = (y + i) % 6 < 2; r(x - 3, foot - 3 - y, 7, 1, stripe ? c[2] : c[1]); r(x + 2, foot - 3 - y, 2, 1, stripe ? c[1] : c[0]) } r(x - 4, foot - tall - 2, 2, 4, c[2]); r(x + 3, foot - tall - 2, 1, 6, c[1]); r(x - 3, foot - tall - 3, 7, 1, '#ffffff')
                    r(x - 6, foot - 3, 13, 3, '#a8742c'); r(x - 6, foot - 3, 13, 1, '#ffd860'); r(x - 4, foot, 9, 2, '#7c4c1c'); halo(ctx, x, foot - tall - 8, 9, 'rgb(255 214 110 / 0.35)', 1.2 * on); if (show > 0.9) { const y = foot - tall - 4, lick = Math.sin(t * 9 + i * 2) > 0.2 ? 1 : 0, lean = Math.round(Math.sin(t * 5 + i * 3) * 0.7); r(x, y, 1, 1, '#4c3024'); r(x - 1, y - 4, 3, 4, '#ff9a30'); r(x + lean, y - 7 - lick, 1, 3 + lick, '#ff9a30'); r(x - 1, y - 3, 3, 2, '#ffd860'); r(x, y - 5, 1, 4, '#fff8d8') }
                    if (on > 0.95 && value >= 0) print(ctx, Math.round(value) + (i < 2 ? '%' : '°'), x + 1, 19 - (i % 2) * 11, c[2])
                })
                const at = clamp((s - 0.5) / 2.4); hx = 44 + at * 5; hy = 48 + Math.sin(t * 2) * 1.5
            } else if (name === 'devices' && on > 0) {
                // A tree with a toy for everybody in the network.
                const up = Math.round((1 - on) * 66), d = { r: pen(ctx, c => c), lamp: pen(ctx, c => c), night: true }, count = clamp(info.online, 0, 9), cx = 82
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, H - 3); ctx.clip(); fir(d, cx - 1, H - 3 + up, 62, 0, '#1a5c44', '#2f8c60'); twinkle(ctx, cx, H - 68 + up, 3, '#ffe27a'); r(cx - 1, H - 69 + up, 3, 3, '#fff8d0'); halo(ctx, cx, H - 68 + up, 9, 'rgb(255 232 130 / 0.4)', 1.1)
                for (let i = 0; i < 16; i++) { const k = (i + 0.6) / 16; r(cx + Math.sin(i * 2.4) * (3 + k * 14), H - 58 + k * 50 + up, 1, 1, (i + Math.floor(t * 2)) % 3 ? BULBS[i % 5] : '#fff8e0') }
                ;[[82, 39], [74, 52], [91, 52], [67, 67], [83, 66], [98, 68], [63, 81], [79, 81], [96, 82]].slice(0, count).forEach(([x, y], i) => { const k = ease((s - 0.9 - i * 0.2) / 0.4) * on, icon = sprite(i % 3 === 1 ? 'phone' : 'screen'); if (k <= 0) return; if (k < 0.7) return twinkle(ctx, x, y + up, 3, '#ffe04a'); const sway = Math.round(Math.sin(t * 1.6 + i) * 0.7); r(x + sway, y - 8 + up, 1, 3, '#ffd860'); ctx.drawImage(icon, x - (icon.width >> 1) + sway, y - 5 + up) }); ctx.restore()
                if (on > 0.95) print(ctx, 'В сети ' + info.online, cx, 5, '#90f0a8'); const next = Math.min(count, Math.floor(clamp((s - 0.7) / 0.2, 0, 9))); hx = 45 + (next % 3) * 2; hy = 46 + next * 1.6
            }

            // The toy train: a half of the ring is behind him.
            const cx = 54, cy = H - 11, A = 46, B = 6.5, run = t * lerp(0.45, 3.4, force)
            const train = (back: boolean) => {
                if (name !== 'speed' || on <= 0) return
                for (let q = 0; q < 150 * on; q++) { const a = (q / 150) * TAU; if (Math.sin(a) < 0 !== back) continue; const x = cx + Math.cos(a) * A, y = cy + Math.sin(a) * B; if (q % 5 === 0) r(x - 1, y + 5, 3, 2, back ? '#5c4030' : '#8c6040'); r(x, y + 5, 1, 1, back ? '#7c88b0' : '#c8d4f0') }
                for (const [q, what] of [[0, 'engine'], [0.36, 'wagon'], [0.68, 'wagon'], [1, 'wagon']] as const) {
                    // It goes to the left in front and to the right behind.
                    const a = run - q * (1 + 0.12 * Math.sin(run)), behind = Math.sin(a) < 0; if (behind !== back) continue
                    const x = Math.round(cx + Math.cos(a) * A), y = Math.round(cy + Math.sin(a) * B), image = toy(what), w = image.width; ctx.save(); ctx.globalAlpha = on; if (!behind) { ctx.translate(x * 2, 0); ctx.scale(-1, 1) } if (what === 'wagon') ctx.drawImage(sprite('letter'), x - 4, y - 8 - ((beat + Math.round(q * 9)) & 1)); ctx.drawImage(image, x - (w >> 1), y + 5 - image.height + 1); ctx.restore()
                    if (what === 'engine') for (let p = 0; p < 5; p++) { const f = (t * 1.1 + p / 5) % 1, side = behind ? 1 : -1; r(x + side * 4 - side * f * 9 * (0.4 + force), y - 8 - f * 13, 2 + f * 3, 2 + f * 3, `rgb(226 234 255 / ${0.75 * (1 - f) * on})`) }
                }
            }
            train(true)
            if (name === 'speed' && on > 0) { hx = 44; hy = 42 + Math.sin(t * 6) * 3; if (on > 0.95) { print(ctx, '↓ ' + Math.round(info.down), 82, 20, '#90f0a8'); print(ctx, 'Мбит/с', 82, 31, '#90f0a8') } }

            if (!body.ready()) return train(false)
            const { rig, project, mark } = body, toWorld = (x: number, y: number): [number, number] => [(x - MID) / SCALE, (FLOOR - y) / SCALE]
            body.rest(); rig.turn('root', 0, TURN, 0)
            const glad = !lost && name === 'road' && s > 5 && s < 9 ? Math.abs(Math.sin(t * 5)) : 0
            rig.turn('body', 0.015 * Math.sin(t * 1.2), 0.05 * Math.sin(t * 0.6), 0.03 * Math.sin(t * 0.9) + 0.03 * glad); rig.turn('head', (name === 'road' ? -0.14 : 0) * on + (lost ? 0.16 : 0), 0.16 * on + 0.12 * Math.sin(t * 0.45) * (1 - on), 0.05 * Math.sin(t * 0.8)); rig.turn('tail', 0.1 * Math.sin(t * 1.7), 0, 0.12 * Math.sin(t * 1.3 - 0.7))
            const [ax, ay] = toWorld(hatX, hatY), rest = rig.spot('hat', mark('top')), hat: Vec = [lerp(rest[0], ax, trick), lerp(rest[1], ay, trick) + Math.sin(trick * Math.PI) * 0.34, lerp(rest[2], 0.3, trick)]
            if (trick > 0) { rig.place('hat', hat, 0.24 * turned, TURN * (1 - trick), Math.PI * turned * -1); const [px, py] = project(hat); hx = px - 7; hy = py + 3 }
            if (name === 'flag' && trick <= 0) { hx = 38; hy = 50 }
            const [lx, ly] = lead(...toWorld(hx, hy), t, info.still), [qx, qy] = idle(...toWorld(rx, ry), t, info.still)
            rig.reach('upL', 'foreL', 'handL', [lx, ly, 0.24], [0.3, -1, -0.1]); rig.reach('upR', 'foreR', 'handR', [qx, qy, 0.16], [-0.5, -1, 0])
            body.dots(ctx, W, H)

            // The face is put in by hand: coals for the eyes and the smile, red cheeks.
            const shut = !info.still && t % 4.4 < 0.16
            for (const q of ['L', 'R']) {
                const [ex, ey] = project(rig.spot('head', mark('eye' + q))).map(Math.round), [bx, by] = project(rig.spot('head', mark('cheek' + q))).map(Math.round)
                if (shut || glad > 0.05) { r(ex - 1, ey, 3, 1, '#20243a'); if (glad > 0.05) r(ex, ey - 1, 1, 1, '#20243a') } else { r(ex - 1, ey - 1, 2, 3, '#181a2a'); r(ex - (on > 0.3 ? 0 : 1), ey - 1, 1, 1, '#c8d8ff') } if (lost) { r(ex + (q === 'L' ? 1 : -2), ey - 3, 2, 1, '#454c6c'); r(ex + (q === 'L' ? -1 : 0), ey - 4, 2, 1, '#454c6c') }
                r(bx - 1, by, 2, 1, '#ff9c9c')
            }
            const [mx, my] = project(rig.spot('head', mark('mouth'))).map(Math.round); [[-4, -1], [-3, 1], [-1, 2], [1, 2], [3, 1]].forEach(([dx, dy]) => r(mx + dx, my + (lost ? 1 - dy : dy), 1, 1, '#20243a'))
            // Smoke of the pipe goes up in small rings.
            const [px, py] = project(rig.spot('pipe', mark('bowl'))); for (let q = 0; q < 5; q++) { const f = (t * 0.26 + q / 5) % 1, x = px + Math.sin(f * 6 + q) * 2.2 + f * 3, y = py - 2 - f * 24, size = 1 + f * 2.6; if (f > 0.35) { for (let a = 0; a < 9; a++) { const w = (a / 9) * TAU; r(x + Math.cos(w) * size, y + Math.sin(w) * size * 0.6, 1, 1, `rgb(226 234 255 / ${0.8 * (1 - f)})`) } } else r(x, y, 2, 2, `rgb(226 234 255 / ${0.7 * (1 - f)})`) }
            // When the router is hot he begins to melt.
            if (hot) { const [dx, dy] = project(rig.spot('head', mark('drip'))); for (let q = 0; q < 4; q++) { const f = (t * 0.7 + q / 4) % 1; r(dx + [0, 5, -2, 8][q], dy + f * f * 46, 1, 2, '#8ad4ff') } r(MID - 17, H - 3, 36, 1, '#8ad4ff'); r(MID - 13, H - 2, 28, 1, '#c8f0ff') }
            train(false)
        },
    }
}
