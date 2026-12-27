import { clamp, director, ease, hash, lerp, pace, type Layer } from '../scenes/kit'
import { flagOf, guests, letters, places, plate, print, sprite, way } from '../scenes/points'
import { figure } from '../scenes/solid'
import { blaze, halo, painter, type Sprites } from '../scenes/sprites'
import { follower } from '../scenes/hero'
import model from './models/survivor.bin?url'

const plain = { base: '#8c8c8c', rough: 0.95 }, TURN = 0.42, SCALE = 53, MID = 23, FLOOR = 89
const DOG = ['...............g.g..', '..............gggg..', 'w............ggkwwn.', 'gg..........gggwww..', '.gg.ggggggggggww....', '..ggGGGGGGGgwww.....', '..ggGGgggGgggww.....', '...gggggggggww......', '...gwwwwwwwww.......'], RUN = [['..gg........gw......', '.gg..........gw.....', 'gw............w.....'], ['...gg......ww.......', '...gw.......w.......', '....w......w........'], ['....gg...ww.........', '.....gg.ww..........', '......w.w...........'], ['...ggg....www.......', '..g..w......ww......', '.w............w.....']]
const PACK: Sprites = {
    ...Object.fromEntries(RUN.map((legs, i) => ['dog' + i, { rows: [...DOG, ...legs], colours: { g: '#7c8ca2', G: '#54637a', w: '#f2f6fa', k: '#7ce0ff', n: '#1c2028' } }])),
    sledge: { rows: ['bB............', 'bB............', '.b............', '.b............', '.bbbbbbbbbbbb.', '.B..B....B..bb', '.B..B....B...b', 'mmmmmmmmmmmmm.'], colours: { b: '#c08a58', B: '#7c5438', m: '#a8b8c8' } },
}
const dogs = painter(PACK)

/** A man in the storm. He plants the flag of the server, lights lamps along the way out, drives dogs that run
    as fast as the line; the load burns in three barrels, and everybody in the network is thawed out of the ice. */
export const survivor = (): Layer & { height: number } => {
    const play = director(), lead = follower(8), other = follower(6)
    const body = figure({
        model,
        view: { scale: SCALE, x: MID, y: FLOOR },
        materials: { skin: { base: '#a8a8a8', rough: 0.8, soft: 0.4 }, beard: plain, frost: { base: '#c0c0c0', rough: 1 }, cap: { base: '#7a7a7a', rough: 1 }, cuff: plain, coat: { base: '#787878', rough: 1 }, fleece: { base: '#8c8c8c', rough: 1 }, leather: { base: '#8c8c8c', rough: 0.6 }, brass: { base: '#b0b0b0', metal: 0.6, rough: 0.3 }, pocket: plain, canvas: plain, roll: plain, trousers: plain, boot: { base: '#8c8c8c', rough: 0.6 }, glove: { base: '#8c8c8c', rough: 0.8 } },
        studio: { key: [[0.65, 0.8, 0.85], '#ffffff', 2.2], rims: [[[-0.9, 0.4, -0.6], '#ffffff', 1.5], [[0.9, 0.2, -0.6], '#ffffff', 1.0]], sky: '#9a9a9a', ground: '#4a4a4a', fill: 0.55, exposure: 0.95 },
        points: { ramps: {
            skin: ['#7c4438', '#b06c50', '#dc9a74', '#f6c49c'], beard: ['#1a1210', '#33221a', '#54382a', '#7c5a44'], frost: ['#94a8c0', '#ccdcec', '#ffffff'], cap: ['#1c2638', '#2f4060', '#486490', '#6c8cbc', '#a0bce0'], cuff: ['#2f4060', '#486490', '#7494c4', '#b0c8e8'],
            coat: ['#42240f', '#7c4a24', '#b87434', '#e09c50', '#ffcc88'], pocket: ['#42240f', '#8c5428', '#c8823c', '#f0ae60'], fleece: ['#6c5844', '#a08a6c', '#d4c09c', '#f4e8cc'], leather: ['#24160f', '#4c2f20', '#7c5236', '#a87c54'], brass: ['#7c5420', '#c8902c', '#ffd060', '#fff4b8'],
            canvas: ['#1f2a1c', '#38482f', '#5a7048', '#849c68'], roll: ['#4c1c1c', '#8c3430', '#c8544a', '#f08a74'], trousers: ['#161e2c', '#28344a', '#40506c', '#64789a'], boot: ['#1c1210', '#3c2820', '#66452f', '#946c4c'], glove: ['#201814', '#40302a', '#684f42', '#94786a'],
        }, outline: '#080c14' },
    })
    let swept = 0, before = 0
    return {
        fps: 15,
        height: 186,
        scale: info => 93 / info.h,
        draw(ctx, info, t) {
            const H = 93, W = Math.round((info.w * H) / info.h), act = play(info, t), { name, s, on } = act, lost = info.gap >= 0, hot = info.temp >= 75, force = pace(info.down), foot = H - 5, storm = lost ? 1 : 0.45 + 0.35 * Math.sin(t * 0.37)
            const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
            ctx.imageSmoothingEnabled = false; swept += clamp(t - before, 0, 0.1) * (0.4 + storm); before = t
            /** Flakes that fly with the wind, behind him or in front. */
            const flakes = (front: boolean) => { for (let i = 0; i < 30; i++) { if (i % 4 === 0 !== front) continue; const k = (hash(i, 1) + swept * (0.5 + hash(i, 2) * 0.6)) % 1, x = k * (W + 14) - 8, y = (hash(i, 3) * H + k * 22) % (H - 4); r(x, y, 1 + Math.round(storm * (front ? 3 : 2)), 1, front ? 'rgb(255 255 255 / 0.75)' : 'rgb(200 218 236 / 0.4)') } }
            flakes(false)
            for (let x = 0; x < W; x++) { const y = H - 5 + Math.round(Math.sin(x * 0.075 + 2) * 1.4); r(x, y, 1, 1, '#f4f8fc'); r(x, y + 1, 1, 7, '#a8bacc') }
            // Where his hands want to be, in points of the drawing; what burns in the right one.
            let hx = 40 + Math.sin(t * 0.7), hy = 59 + Math.sin(t * 1.2), torch = 0, grip = 0.5

            if (name === 'flag' && on > 0) {
                // The flag of an expedition: the storm has eaten its edge.
                const down = Math.round((1 - on) * 84), y = 7 + down, x0 = 51, cloth = flagOf(info.flag, 50, 31)
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, foot); ctx.clip(); r(x0 - 2, y - 4, 3, 100, '#3c2820'); r(x0 - 2, y - 4, 2, 100, '#a87c54'); for (let q = 6; q < 90; q += 9) r(x0 - 2, y + q, 3, 1, '#d8c8a8'); r(x0 - 3, y - 6, 5, 3, '#94a0ac'); r(x0 - 3, y - 6, 3, 1, '#e4ecf4')
                for (let i = 0; i < 50; i++) { const pull = Math.min(1, i / 9), a = i * 0.24 - t * (6 + storm * 3), dy = Math.round((Math.sin(a) * 2.6 + Math.sin(a * 0.43 + 1) * 1.6) * pull), slope = Math.cos(a) * pull, torn = i > 38 ? Math.floor(hash(i, 5) * (i - 38) * 1.5) : 0, bite = i > 43 ? Math.floor(hash(i, 6) * 4) : 0, tall = 31 - torn; ctx.drawImage(cloth, i, bite, 1, tall - bite, x0 + 1 + i, y + dy + bite, 1, tall - bite); if (Math.abs(slope) > 0.45) r(x0 + 1 + i, y + dy + bite, 1, tall - bite, slope > 0 ? 'rgb(255 255 255 / 0.16)' : 'rgb(6 12 30 / 0.28)') }
                for (let q = 0; q < 7; q++) { const h = 5 - Math.abs(q - 3); r(x0 - 4 + q, foot - h, 1, h, q < 4 ? '#f4f8fc' : '#b8c8d8') } ctx.restore(); hx = x0 - 3; hy = 57; grip = 1
                if (info.ping && on > 0.95) print(ctx, info.ping + ' мс', 82, H - 30, info.ping < 200 ? '#8df0b0' : '#ffcc48')
            } else if (name === 'road' && on > 0) {
                // Lamps on a rope from stop to stop: he lights them one after another.
                const path = way(ctx, info, t, act, W, 14, (from, to, y) => { for (let x = Math.round(from); x < to; x++) { r(x, y - 1 + Math.sin(((x - from) / 11) * Math.PI) ** 2 * 1.6, 1, 1, '#a08a70'); if ((x - Math.round(from)) % 7 === 4) { const lick = hash(x, Math.floor(t * 9)) > 0.25; halo(ctx, x, y + 3, 5, 'rgb(255 190 90 / 0.35)', 1.2); r(x - 1, y + 1, 3, 4, '#ffb84c'); r(x, y + (lick ? 1 : 2), 1, 2, '#fff6d0') } } })
                torch = 1; grip = 1
                if (path.done) { letters(act, info, (k, i) => { const x = lerp(path.x(0), path.x(info.road.length - 1), k); ctx.drawImage(sprite('letter'), Math.round(x) - 4, Math.round(25 + Math.sin(k * 11 + i * 2) * 2.5)) }); hx = 45; hy = 44 + Math.sin(t * 2.4) * 2 } else { hx = Math.min(50, 38 + path.far * 5); hy = 40 + Math.sin(t * 5) * 1.5 }
            } else if (name === 'speed' && on > 0) {
                // The dogs run, the snow flies back under them.
                const run = t * lerp(5, 17, force), shift = Math.round((1 - on) * 60), near = (q: number) => 66 + q * 19 + shift
                for (let i = 0; i < 20; i++) { const k = (hash(i, 11) + t * lerp(0.35, 1.9, force) * (0.7 + hash(i, 12) * 0.5)) % 1; r(W + 6 - k * (W - 34), foot - 1 + (i % 5), 3 + force * 9, 1, i % 3 ? '#ffffff' : '#8ca0b8') }
                ctx.globalAlpha = on; ctx.drawImage(dogs('sledge'), 47 + shift, foot - 8); for (let q = 0; q < 2; q++) ctx.drawImage(sprite('letter'), 50 + q * 4 + shift, foot - 12 - q * 5 + (Math.floor(run * 0.5 + q) % 2)); for (let q = 0; q < 26; q++) r(60 + q * 1.6 + shift, foot - 4 - Math.sin((q / 26) * Math.PI) * 2, 1, 1, '#c8544a')
                for (let q = 1; q >= 0; q--) { const hop = Math.round(Math.abs(Math.sin(run * 0.5 + q * 1.3)) * 2); ctx.drawImage(dogs('dog' + (Math.floor(run + q * 1.7) % 4)), near(q), foot - 11 - hop - q); for (let p = 0; p < 4; p++) { const f = (t * 2 + p / 4 + q * 0.3) % 1; r(near(q) - f * 9 * (0.4 + force), foot - 1 - Math.sin(f * 3) * 5, 1, 1, '#ffffff') } } ctx.globalAlpha = 1
                hx = 43; hy = 60 + Math.sin(run * 0.5); grip = 1; if (on > 0.95) { print(ctx, '↓ ' + Math.round(info.down), 80, 26, '#a8dcff'); print(ctx, 'Мбит/с', 80, 37, '#a8dcff') }
            } else if (name === 'load' && on > 0) {
                // Fire in three barrels: as high as the router is busy.
                ;[info.cpu, info.ram, info.temp].forEach((value, i) => {
                    const show = ease((s - 0.2 - i * 0.2) / 0.5) * on, x = places(W)[i], dy = Math.round((1 - show) * 24), top = foot - 17 + dy, tall = 4 + clamp(value / 100) * 34 * ease((s - 0.5 - i * 0.25) / 1.2) * on, burning = i === 2 && hot; if (show <= 0) return
                    ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, foot + 1); ctx.clip(); halo(ctx, x, top - tall * 0.4, 12 + tall * 0.3, burning ? 'rgb(255 90 50 / 0.24)' : 'rgb(255 170 80 / 0.2)', 1.1); if (show > 0.8) blaze(ctx, x, top + 2, 4, tall, t + i * 5, burning ? ['#fff0d8', '#ffa070', '#ff5a30', '#b8281c'] : undefined)
                    for (let q = -6; q <= 6; q++) r(x + q, top, 1, 18, q < -4 ? '#6c4030' : q < -1 ? '#b8704c' : q < 3 ? '#94543a' : '#54302a'); for (const y of [0, 6, 12]) { r(x - 7, top + y, 15, 1, '#54302a'); r(x - 6, top + y, 6, 1, '#d8966c') } for (const [a, b] of [[-3, 3], [2, 3], [-1, 9], [4, 9], [-4, 9], [1, 15]]) { r(x + a, top + b, 2, 2, burning ? '#ff6a3c' : '#ffb04c'); r(x + a, top + b, 1, 1, '#fff0b0') } plate(ctx, i, x, top + 6, '#ffe2b8', '#241410'); ctx.restore()
                    if (on > 0.95 && value >= 0) print(ctx, Math.round(value) + (i < 2 ? '%' : '°'), x + 1, 19 - (i % 2) * 11, ['#a8dcff', '#ffcc88', burning ? '#ff8a6c' : '#ffe08a'][i])
                }); hx = 46; hy = 57 + Math.sin(t * 2) * 1.5; grip = 0
            } else if (name === 'devices' && on > 0) {
                // Blocks of ice with a device in each: his torch thaws them out.
                guests(ctx, info, act, 82, foot, '#8df0b0', (x, y, i, k) => { const icon = sprite(i % 3 === 1 ? 'phone' : 'screen'), X = x - 9, Y = y - 15, wet = clamp((s - 1.4 - i * 0.3) / 1.6); r(X, Y, 18, 15, '#2c4c6c'); r(X + 1, Y + 1, 16, 13, wet > 0.5 ? '#4c8cb8' : '#7cacd0'); ctx.globalAlpha = 0.35 + wet * 0.65; ctx.drawImage(icon, x - (icon.width >> 1), Y + 2); ctx.globalAlpha = 1; r(X + 1, Y + 1, 16, 1, '#ffffff'); r(X + 1, Y + 2, 1, 11, '#d8f0ff'); r(X + 3, Y + 3, 1, 5 - wet * 3, '#ffffff'); r(X + 4, Y + 3, 3 - wet * 2, 1, '#ffffff'); if (wet > 0.2 && k >= 1) { const f = (t * 0.7 + i * 0.37) % 1; r(X + 3 + (i % 4) * 4, y + f * 4 - 2, 1, 2, '#a8e4ff') } }, [20, 17]); torch = 1; grip = 1; hx = 46; hy = 58 + Math.sin(t * 1.6) * 5
            } else if (lost) { hx = 38; hy = 44 }

            if (!body.ready()) return flakes(true)
            const { rig, project, mark } = body, toWorld = (x: number, y: number): [number, number] => [(x - MID) / SCALE, (FLOOR - y) / SCALE], sway = Math.sin(t * 1.4)
            body.rest(); rig.turn('root', 0, TURN, 0); rig.turn('chest', 0.03 * storm + 0.012 * sway, 0.04 * Math.sin(t * 0.5), 0.015 * sway); rig.turn('head', (name === 'road' ? -0.18 : 0.02) * on + (lost ? 0.1 : 0), 0.16 * on + 0.2 * Math.sin(t * 0.42) * (1 - on), 0.03 * Math.sin(t * 0.8)); rig.turn('pack', 0.02 * sway, 0, 0.01 * sway)
            const [lx, ly] = lead(...toWorld(hx, hy), t, info.still), [qx, qy] = other(...toWorld(7 + sway * 0.7, 62), t, info.still)
            rig.bend('fingL', mark('curlL'), 0.9 * grip); rig.bend('fingR', mark('curlR'), 0.9)
            rig.reach('upL', 'foreL', 'handL', [lx, ly, 0.24], [0.5, -1, -0.2], grip ? { hold: [0.1, 1, 0.08] } : { palm: [0.3, -0.75, 0.5] }); rig.reach('upR', 'foreR', 'handR', [qx, qy, 0.16], [-0.8, -0.8, -0.2], { hold: [0, 1, 0.1] })
            body.dots(ctx, W, H)

            // The lantern in his other hand: it swings, and lights him from below.
            const [gx, gy] = project(rig.spot('handR', mark('palmR'))).map(Math.round), lx0 = gx + Math.round(Math.sin(t * 2.1) * (0.6 + storm)); r(gx, gy, 1, 3, '#c8d0d8'); r(lx0 - 2, gy + 3, 5, 1, '#94a0ac'); r(lx0 - 1, gy + 2, 3, 1, '#48525e'); r(lx0 - 2, gy + 4, 5, 6, '#ffb84c'); r(lx0 - 1, gy + 5, 3, 4, '#ffe49a'); r(lx0, gy + 5 + (hash(Math.floor(t * 8), 3) > 0.5 ? 0 : 1), 1, 3, '#ffffff'); r(lx0 - 2, gy + 4, 1, 6, '#5c6c78'); r(lx0 + 2, gy + 4, 1, 6, '#48525e'); r(lx0 - 3, gy + 10, 7, 1, '#94a0ac'); halo(ctx, lx0, gy + 7, 16, 'rgb(255 184 84 / 0.22)', 1.1)
            // The torch: it is raised for the lamps and for the ice.
            if (torch * on > 0.3) { const [px, py] = project(rig.spot('handL', mark('palmL'))).map(Math.round); r(px, py - 9, 2, 14, '#7c5438'); r(px, py - 9, 1, 14, '#b88658'); r(px - 1, py - 10, 4, 3, '#48332a'); halo(ctx, px + 1, py - 13, 13, 'rgb(255 160 70 / 0.26)', 1.15); blaze(ctx, px + 1, py - 9, 2, 9, t) } else if (name === 'speed' && on > 0.3) { const [px, py] = project(rig.spot('handL', mark('palmL'))); for (let q = 0; q <= 16; q++) r(lerp(px, 66, q / 16), lerp(py, foot - 6, q / 16) + Math.sin((q / 16) * Math.PI) * 3, 1, 1, '#c8544a') }

            // Eyes are put in by hand; his breath turns to steam.
            const shut = !info.still && t % 4.7 < 0.16
            for (const q of ['L', 'R']) { const [ex, ey] = project(rig.spot('head', mark('eye' + q))).map(Math.round); if (shut) r(ex - 1, ey, 2, 1, '#5c3428'); else { r(ex - 1, ey - 1, 2, 2, '#ffffff'); r(ex - (on > 0.3 ? 0 : 1), ey - 1, 1, 2, '#20304c') } }
            const [mx, my] = project(rig.spot('head', mark('mouth'))); for (let q = 0; q < 5; q++) { const f = (t * 0.55 + q / 5) % 1, gone = Math.max(0, Math.sin(t * 1.4)); if (gone > 0.1) r(mx + 3 + f * 13, my - f * 5 + Math.sin(f * 6 + q), 1 + f * 2.4, 1 + f * 2, `rgb(232 242 252 / ${0.5 * (1 - f) * gone})`) }
            if (hot) for (let q = 0; q < 2; q++) { const [ex, ey] = project(rig.spot('head', mark('eyeR'))), f = (t * 0.8 + q / 2) % 1; r(ex - 4, ey - 2 + f * 9, 1, 2, '#8ad4ff') }
            flakes(true)
        },
    }
}
