import { clamp, director, ease, lerp, pace, type Layer } from '../scenes/kit'
import { blow, flagOf, guests, letters, places, plate, print, seats, sprite, way } from '../scenes/points'
import { figure, type Vec } from '../scenes/solid'
import { follower } from '../scenes/hero'
import model from './models/pack.bin?url'

const plain = { base: '#8c8c8c', rough: 0.9 }, TURN = 0.36

/** The little one in a knapsack with a dome. An arm folds out of the knapsack, a star that winds
    thread is its hand: it weaves the flag, lays the road, turns the rope, points at things. */
export const pack = (): Layer & { height: number } => {
    const play = director(), lead = follower(9), roll = follower(7)
    const body = figure({
        model,
        view: { scale: 54, x: 25, y: 89 },
        materials: { canvas: plain, leather: { base: '#8c8c8c', rough: 0.6 }, pocket: plain, brass: { base: '#a8a8a8', metal: 0.7, rough: 0.3 }, blanket: plain, stripe: plain, tin: { base: '#b0b0b0', metal: 0.8, rough: 0.3 }, suit: { base: '#9a9a9a', rough: 1 }, skin: { base: '#b4b4b4', rough: 0.8, soft: 0.6 }, cap: { base: '#9a9a9a', rough: 1 }, cuff: { base: '#bababa', rough: 1 }, mitten: { base: '#9a9a9a', rough: 1 }, wood: { base: '#9a9a9a', rough: 0.7 }, rodw: { base: '#9a9a9a', rough: 0.6 }, thread: { base: '#a0a0a0', rough: 0.9 }, thread2: { base: '#a0a0a0', rough: 0.9 } },
        studio: { key: [[0.6, 0.9, 0.85], '#ffffff', 2.2], rims: [[[-0.9, 0.4, -0.6], '#ffffff', 1.4], [[0.9, 0.2, -0.6], '#ffffff', 1.0]], sky: '#9a9a9a', ground: '#4a4a4a', fill: 0.55, exposure: 0.95 },
        points: { ramps: {
            canvas: ['#3a1c2c', '#6a2c34', '#a04438', '#cc6844', '#f0985c'], pocket: ['#4a2030', '#7e343a', '#b4503e', '#e07a50', '#ffae74'], leather: ['#24141c', '#40242a', '#643a34', '#8e5a44'], brass: ['#5a3410', '#9a621c', '#d8982c', '#ffd048', '#fff4b0'],
            blanket: ['#1c4a4c', '#2a7470', '#40a090', '#6cccb0', '#a8f0d0'], stripe: ['#a8882c', '#d8b444', '#ffe070', '#fff4b8'], tin: ['#4a5470', '#7a86a4', '#b0bcd4', '#e8f0ff'], suit: ['#2a6a68', '#3c948a', '#5cc0a8', '#90e6c8', '#c8fce4'],
            skin: ['#a8584c', '#d88468', '#f6b08c', '#ffd2b0', '#ffe8d4'], cap: ['#8a4a10', '#c0761a', '#eca428', '#ffcc48', '#ffe88c'], cuff: ['#a89cb8', '#d0c8dc', '#f0ecf4', '#ffffff'], mitten: ['#8a2434', '#c03a44', '#ec5c5a', '#ff8c7c'],
            wood: ['#5a3418', '#8a5626', '#bc8038', '#e4b05c', '#ffdc98'], rodw: ['#3c2012', '#64381c', '#94582c', '#c48648'], thread: ['#1c6a5c', '#2ca088', '#5cd8b4', '#a8ffe0'], thread2: ['#7a2458', '#b83c80', '#f06aa8', '#ffb0d4'],
        }, outline: '#0c0a1a' },
    })
    let spun = 0, before = 0, wasAt = 0.7, ringX = 60
    return {
        fps: 15,
        height: 186,
        scale: info => 93 / info.h,
        draw(ctx, info, t) {
            const H = 93, W = Math.round((info.w * H) / info.h), act = play(info, t), { name, s, on } = act, lost = info.gap >= 0, mid = 80, force = pace(info.down)
            const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
            const thread = (x0: number, y0: number, x1: number, y1: number, sag = 0, colour = '#5cd8b4') => { const n = Math.max(2, Math.ceil(Math.max(Math.abs(x1 - x0), Math.abs(y1 - y0)))); for (let i = 0; i <= n; i++) { const k = i / n; r(lerp(x0, x1, k), lerp(y0, y1, k) + Math.sin(k * Math.PI) * sag, 1, 1, (i + Math.floor(t * 12)) % 6 === 0 ? '#e0fff4' : colour) } }
            ctx.imageSmoothingEnabled = false
            // Where the star is wanted, in points of the drawing, and how fast it spins.
            let ox = 50 + Math.sin(t * 0.9) * 2, oy = 36 + Math.sin(t * 1.3) * 2, speed = 0.5, size = 0.72
            const floor = H - 4

            if (name === 'flag' && on > 0) {
                // It runs to and fro and leaves the flag behind, row by row.
                const x0 = 58, y0 = 14, w = 46, h = 31, done = clamp((s - 0.7) / 3), sweeps = 5, at = done * sweeps, row = Math.min(sweeps - 1, Math.floor(at)), k = done < 1 ? at - row : 1, q = row % 2 ? 1 - k : k, high = h / sweeps
                r(x0 - 3, y0 - 4, w + 6, 2, '#94582c'); r(x0 - 3, y0 - 4, w + 6, 1, '#e4b05c'); r(x0 - 5, y0 - 5, 3, 4, '#bc8038'); r(x0 + w + 2, y0 - 5, 3, 4, '#bc8038')
                if (done < 1) {
                    ctx.drawImage(flagOf(info.flag, w, h), 0, 0, w, Math.max(1, Math.round(row * high)), x0, y0 - 2, w, Math.max(1, Math.round(row * high)))
                    const part = Math.max(1, Math.round(q * w)), left = row % 2 ? part : 0, wide = row % 2 ? w - part : part, top = Math.round(row * high)
                    if (wide > 0 && s > 0.7) ctx.drawImage(flagOf(info.flag, w, h), left, top, wide, Math.ceil(high), x0 + left, y0 - 2 + top, wide, Math.ceil(high))
                    // The warp waits for the thread.
                    for (let x = 0; x < w; x += 3) r(x0 + x, y0 - 2 + (row + (row % 2 ? (x > part ? 1 : 0) : x < part ? 1 : 0)) * high, 1, h - row * high, 'rgb(140 230 205 / 0.28)')
                    ox = x0 + q * w; oy = y0 + (row + 0.5) * high; speed = s > 0.7 ? 9 : 3; size = 0.62
                } else { ctx.globalAlpha = on; blow(ctx, info.flag, x0, y0 - 2, w, h, t, 1.8); ctx.globalAlpha = 1; for (let x = 1; x < w; x += 4) r(x0 + x, y0 + h - 1 + Math.sin(x * 0.21 - t * 4) * 1.8, 1, 3, x % 8 === 1 ? '#f06aa8' : '#ffcc48'); ox = 62; oy = 56 + Math.sin(t * 1.6) * 2; size = 0.72; speed = 0.6 }
                if (info.ping && done >= 1 && on > 0.9) print(ctx, info.ping + ' мс', 91, H - 18, info.ping < 200 ? '#8df0b0' : '#ffcc48')
            } else if (name === 'road' && on > 0) {
                // The road in the air: planks follow the thread.
                const path = way(ctx, info, t, act, W, 14, (from, to, y) => {
                    for (let x = from; x < to; x += 5) { const age = (to - x) / 12, drop = age < 1 ? Math.round((1 - ease(age)) * -9) : 0; r(x, y + 1 + drop, 4, 3, '#2a2440'); r(x, y + 1 + drop, 4, 1, '#c8bce8'); r(x, y + 2 + drop, 4, 1, '#8a7cb8') }
                    for (let x = from; x < to + 3; x++) r(x, y, 1, 1, (x + Math.floor(t * 12)) % 7 < 2 ? '#ffffff' : '#5cd8b4')
                }, { home: 'shelter', vpn: 'bunker', proxy: 'city' })
                if (path.done) { letters(act, info, k => { const x = lerp(path.x(0), path.x(info.road.length - 1), k); ctx.drawImage(sprite('letter'), Math.round(x) - 4, 25 + (Math.floor(t * 6) % 2)) }); ox = 60; oy = 48 + Math.sin(t * 1.4) * 2 }
                else { ox = Math.min(W - 8, path.end + 6); oy = 14; size = 0.5; speed = lost ? 0 : 8; if (lost) { oy = 26 + Math.sin(t * 2.2) * 2; ox = path.end + Math.sin(t * 1.4) * 5; thread(path.end, 15, ox, oy - 4, 0) } }
            } else if (name === 'speed' && on > 0) {
                // A ropeway: Odradek turns the rope, parcels hang on it and go as fast as the line.
                const x0 = 63, y0 = H - 21, x1 = W - 9, y1 = 34, run = t * lerp(0.05, 0.42, force), k0 = on
                r(x0 - 1, y0 + 4, 3, floor - y0 - 4, '#64381c'); r(x1 - 1, y1 + 2, 3, floor - y1 - 2, '#64381c'); r(x1 - 1, y1 + 2, 1, floor - y1 - 2, '#94582c')
                for (let i = 0; i < 40 * k0; i++) { const k = i / 40; r(lerp(x0, x1, k) - 2, lerp(y0, y1, k) - 7 + Math.sin(k * 3.14) * 3, 2, 1, '#d0c8dc'); r(lerp(x0, x1, k) + 2, lerp(y0, y1, k) + 6 + Math.sin(k * 3.14) * 3, 2, 1, '#8a7cb8') }
                for (let i = 0; i < 3; i++) { const k = (run + i / 3) % 1, x = lerp(x0, x1, k) - 2, y = lerp(y0, y1, k) - 7 + Math.sin(k * 3.14) * 3; if (k > 0.06 && k < 0.94) { r(x, y, 1, 4, '#d0c8dc'); ctx.drawImage(sprite('letter'), Math.round(x) - 4, Math.round(y) + 3) } }
                for (let a = 0; a < 16; a++) { const f = (a / 16) * 6.283 + t * lerp(2, 10, force); r(x1 + Math.cos(f) * 6, y1 + Math.sin(f) * 6, 2, 2, a % 4 ? '#bc8038' : '#ffdc98') } r(x1 - 1, y1 - 1, 3, 3, '#64381c')
                ox = x0; oy = y0; speed = lerp(2, 11, force); size = 0.86
                if (on > 0.95) { print(ctx, '↓ ' + Math.round(info.down), 72, 8, '#8df0b0'); print(ctx, 'Мбит/с', 72, 18, '#8df0b0') }
            } else if (name === 'load' && on > 0) {
                // Three bobbins, wound as full as the router is busy.
                const kinds = [['#1c6a5c', '#2ca088', '#5cd8b4', '#a8ffe0'], ['#7a2458', '#b83c80', '#f06aa8', '#ffb0d4'], info.temp >= 75 ? ['#7a1c14', '#c03424', '#ff6a4a', '#ffb8a0'] : ['#8a5a10', '#c88a1c', '#ffcc48', '#fff0a8']]
                ;[info.cpu, info.ram, info.temp].forEach((value, i) => {
                    const x = places(W)[i], top = 31, foot = floor, up = Math.round((foot - top - 11) * clamp(value / 100) * ease((s - 0.5 - i * 0.25) / 1.2) * on), show = ease((s - 0.2 - i * 0.2) / 0.5) * on
                    if (show <= 0) return
                    const dy = Math.round((1 - show) * 20)
                    r(x - 2, top + dy, 5, foot - top - dy, '#64381c'); r(x - 1, top + dy, 2, foot - top - dy, '#94582c')
                    for (let y = 0; y < up; y++) { const c = kinds[i], q = y % 3 === 2; r(x - 6, foot - 8 - y, 13, 1, c[q ? 0 : 1]); r(x - 4, foot - 8 - y, 8, 1, c[q ? 1 : 2]); r(x - 3, foot - 8 - y, 2, 1, c[q ? 2 : 3]) }
                    r(x - 7, top + dy, 15, 4, '#3c2012'); r(x - 7, top + dy, 15, 3, '#bc8038'); r(x - 7, top + dy, 15, 1, '#ffdc98'); plate(ctx, i, x, foot - 7, '#ffe9bc', '#4c2a14')
                    if (on > 0.95 && value >= 0) print(ctx, Math.round(value) + (i < 2 ? '%' : '°'), x + 1, 19 - (i % 2) * 11, kinds[i][2])
                })
                // The star runs its thread over the bobbins.
                ox = places(W)[0] + clamp((s - 0.6) / 3) * 34 + Math.sin(t * 1.2) * 2; oy = 70 + Math.sin(t * 2.2) * 5; size = 0.6; speed = 5 * on
            } else if (name === 'devices' && on > 0) {
                // A tub with a duck for every device; the star holds a line with a ring over them and counts.
                const y = H - 17, up = Math.round((1 - on) * 24), ducks = seats(info.online, mid + 2, y + 3 + up, [15, 9]), next = ducks[Math.floor(s * 0.9) % Math.max(1, ducks.length)]
                if (next) { ox = next[0] - 2; oy = 30; size = 0.6; speed = 2; const [lx, ly] = [ringX, next[1] - 12]; for (let q = 36; q < ly; q++) r(lx + Math.sin(q * 0.16 + t * 2) * 0.8, q, 1, 1, (q + Math.floor(t * 8)) % 7 ? '#5cd8b4' : '#e0fff4'); for (const [dx, dy] of [[-1, 0], [2, 0], [-1, 1], [2, 1], [0, -1], [1, -1], [0, 2], [1, 2]]) r(lx + dx, ly + dy, 1, 1, '#ffcc48') }
                guests(ctx, info, act, mid + 2, y + 3 + up, '#8df0b0', (x, q, i) => { const d = sprite('duck'); ctx.drawImage(d, x - 6, q - d.height + (Math.floor(t * 1.8 + i) % 2)) }, [15, 9], 8)
                r(56, y + up, 50, 15, '#1c1830'); for (let i = 0; i < 12; i++) r(57 + i * 4, y + 1 + up, 4, 13, i % 2 ? '#8a5626' : '#a86c34'); r(56, y + 4 + up, 50, 2, '#d0c8dc'); r(56, y + 11 + up, 50, 1, '#8a7cb8'); for (let x = 57; x < 105; x++) if ((x + Math.floor(t * 5)) % 9 < 5) r(x, y - 1 + up + ((x >> 2) % 2), 1, 1, '#a8e8f4')
            }

            if (!body.ready()) return
            const { rig, project, mark } = body, dt = clamp(t - before, 0, 0.1); before = t
            const toWorld = (x: number, y: number): [number, number] => [(x - 25) / 54, (89 - y) / 54], [wx, wy] = roll(...toWorld(ox, oy), t, info.still)
            // It rolls when it moves: the turn follows the way it goes.
            spun -= speed * dt + (wx - wasAt) * 4.6; wasAt = wx; ringX = wx * 54 + 25
            body.rest(); rig.turn('root', 0, TURN, 0)
            rig.turn('kid', 0, 0, 0.03 * Math.sin(t * 1.6)); rig.turn('head', (name === 'road' ? -0.2 : -0.05) * on + (lost ? 0.22 : 0), 0.24 * on + 0.1 * Math.sin(t * 0.5) * (1 - on), 0.07 * Math.sin(t * 0.8)); rig.turn('pom', 0.1 * Math.sin(t * 1.6 - 0.8), 0, 0.14 * Math.sin(t * 1.6)); rig.turn('cup', 0, 0, 0.06 * Math.sin(t * 1.2))
            // Hands: they follow what happens, clap when it is done, press the glass when something is wrong.
            const clap = !lost && ((name === 'flag' && s > 3.7 && s < 6) || (name === 'road' && s > 5 && s < 7.5)) ? Math.abs(Math.sin(t * 8)) : -1, [x, y] = lead(clap >= 0 ? 0.03 + clap * 0.08 : lost ? 0.17 : lerp(0.18, 0.25, on), clap >= 0 ? 0.6 : lost ? 0.66 : lerp(0.54, 0.68, on) + 0.02 * Math.sin(t * 3) * on, t, info.still)
            rig.reach('upL', 'foreL', 'handL', [x, y, clap >= 0 ? 0.24 : 0.15], [0.6, -1, 0.1]); rig.reach('upR', 'foreR', 'handR', clap >= 0 ? [-0.01 - clap * 0.08, 0.6, 0.26] : [-0.13, (lost ? 0.66 : 0.56) + 0.02 * Math.sin(t * 1.6), 0.22], [-1, -0.6, 0])
            const place: Vec = [wx, wy, 0.3]; rig.place('spool', place, 0, 0.3, spun, size)
            // The arm: lazy tongs of wood on brass pins. The farther the star, the flatter they fold out.
            const [ax, ay] = project(rig.spot('pack', mark('socket'))), [bx, by] = project(rig.spot('spool', mark('hub'))), long = Math.max(4, Math.hypot(bx - ax, by - ay)), folds = 6, ux = (bx - ax) / long, uy = (by - ay) / long, half = Math.sqrt(Math.max(3, 15 * 15 - (long / folds) ** 2)) * 0.36
            // Over the head it bends aside: the face stays clear.
            const aside = clamp(54 - (ax + bx) / 2, 0, 22)
            const bar = (x0: number, y0: number, x1: number, y1: number, pale: string, dark: string) => { const m = Math.max(1, Math.ceil(Math.max(Math.abs(x1 - x0), Math.abs(y1 - y0)))); for (const [paint, dx, dy, a, b] of [['#0c0a1a', -1, -1, 4, 4], [dark, 0, 0, 2, 2], [pale, 0, 0, 2, 1]] as const) for (let q = 0; q <= m; q++) r(lerp(x0, x1, q / m) + dx, lerp(y0, y1, q / m) + dy, a, b, paint) }
            const joint = (q: number, side: number): [number, number] => { const k = q / folds, w = half * side * (q === 0 || q === folds ? 0.35 : 1), sag = Math.sin(k * Math.PI); return [lerp(ax, bx, k) - uy * w + sag * aside, lerp(ay, by, k) + ux * w - sag * 3] }
            body.dots(ctx, W, H)
            for (let q = 0; q < folds; q++) bar(...joint(q, -1), ...joint(q + 1, 1), '#94582c', '#5a3018')
            for (let q = 0; q < folds; q++) { bar(...joint(q, 1), ...joint(q + 1, -1), '#ffd890', '#c48648'); const [x0, y0] = joint(q, 1), [x1, y1] = joint(q + 1, -1); r((x0 + x1) / 2, (y0 + y1) / 2, 2, 2, '#fff4b0') }
            body.dots(ctx, W, H, 0, 0, { only: ['wood', 'thread', 'thread2', 'rodw'] })

            // Two holes of its button look like eyes.
            { const hub = rig.spot('spool', mark('hub')), [hx, hy] = project(hub).map(Math.round), wide = size > 0.7 ? 2 : 1; for (const d of [-wide, wide - (size > 0.7 ? 1 : 0)]) r(hx + d, hy - 1, 1, size > 0.7 ? 2 : 1, '#1c0e08') }
            // At this size a face is put in by hand.
            const shut = !info.still && t % 3.9 < 0.16
            for (const q of ['L', 'R']) {
                const [ex, ey] = project(rig.spot('head', mark('eye' + q))).map(Math.round), [cx, cy] = project(rig.spot('head', mark('cheek' + q))).map(Math.round)
                if (shut || (clap >= 0 && s % 1.4 < 0.7)) { r(ex - 1, ey, 3, 1, '#4a2434'); r(ex - 1, ey + (clap >= 0 ? -0 : 0), 1, 1, '#4a2434') } else { r(ex - 1, ey - 2, 2, 4, '#2a1a2c'); r(ex - (on > 0.3 ? 0 : 1), ey - 2, 1, 1, '#ffffff') }
                r(cx - 1, cy, 3, 2, lost ? '#e88a80' : '#ff9a88'); if (lost) { const k = (t * 0.9 + (q === 'L' ? 0.5 : 0)) % 1; r(ex, ey + 2 + k * 5, 1, 2, '#7ac8ff') }
            }
            const [mx, my] = project(rig.spot('head', mark('mouth'))).map(Math.round); if (clap >= 0) { r(mx - 1, my - 1, 4, 3, '#8a2434'); r(mx, my + 1, 2, 1, '#ff8c7c') } else if (lost) { r(mx, my, 2, 1, '#8a2434'); r(mx - 1, my + 1, 1, 1, '#8a2434'); r(mx + 2, my + 1, 1, 1, '#8a2434') } else r(mx - 1, my, 3, 1, '#a83c40')
            // The dome: a rim of light, two streaks on the glass, breath on it when it is cold outside.
            const [dx, dy] = project(rig.spot('pack', mark('dome'))), R = 16.6
            for (let a = 0; a < 130; a++) { const f = -Math.PI * 1.15 + (a / 129) * Math.PI * 1.3; r(dx + Math.cos(f) * R, dy + Math.sin(f) * R * 1.03, 1, 1, a > 72 && a < 108 ? '#f4fffc' : a < 26 ? '#5aa8a4' : '#9ae4dc') }
            for (const [a0, a1, k] of [[-1.0, -0.3, 0.84], [-0.85, -0.5, 0.68]]) for (let f = a0; f < a1; f += 0.05) r(dx + Math.cos(f) * R * k, dy + Math.sin(f) * R * k, 1, 1, '#ffffff')
            // The thermometer on the pocket: how warm the router is.
            const [gx, gy] = project(rig.spot('pack', mark('gauge'))).map(Math.round), hot = info.temp >= 75, level = Math.round(clamp((info.temp < 0 ? 40 : info.temp) / 90) * 14); r(gx - 8, gy - 1, 17, 4, '#2a1420'); r(gx - 7, gy, 15, 2, '#f0ecf4'); r(gx - 7, gy, level, 2, hot ? '#ff3a2a' : '#ff7a5a'); r(gx - 7, gy, level, 1, hot ? '#ff8a7a' : '#ffb0a0')
            // Warm air goes out of the vent.
            const [vx, vy] = project(rig.spot('pack', mark('vent'))); for (let i = 0; i < 4; i++) { const k = (t * 0.4 + i / 4) % 1; ctx.fillStyle = `rgb(220 236 244 / ${0.55 * (1 - k)})`; ctx.fillRect(Math.round(vx - 1 + Math.sin(k * 6 + i) * 2 - k * 3), Math.round(vy - 1 - k * 12), 1 + Math.round(k * 2), 1 + Math.round(k * 2)) }
            // When the way is whole a thumb goes up over the dome.
            if (name === 'road' && !lost && !info.still && s > 5.2 && s < 8.4) { const k = (s - 5.2) / 3.2; ctx.globalAlpha = Math.min(1, (1 - k) * 2.5); ctx.drawImage(sprite('like'), Math.round(dx + 9), Math.round(dy - 20 - ease(k) * 12)); ctx.globalAlpha = 1 }
        },
    }
}
