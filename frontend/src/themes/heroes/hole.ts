import { clamp, css, director, ease, hash, lerp, pace, rgb, sheet, TAU, type Layer } from '../scenes/kit'
import { bend, FIRE, glow, look, set } from '../scenes/hole'
import { flagOf, letters, plate, print, sprite, way } from '../scenes/points'
import { halo } from '../scenes/sprites'
import { follower } from '../scenes/hero'

const COLD = ['#1c0e14', '#3c1a1e', '#642a26', '#8c4030', '#b0603c', '#d08a5c', '#f0b88c'].map(rgb), WHITE = ['#3a1420', '#8a2c1c', '#e8602c', '#ffa04a', '#ffdc8c', '#fff8dc', '#ffffff'].map(rgb)
const WIDE = 70, HIGH = 54, SIZE = 1.52

/** A small tame black hole. It draws things out of itself as threads and takes them back: the flag of
    the server, the way out, letters that fly by as fast as the line. The disc is bent light, counted anew
    in every frame, so the hole can lean and look round. */
export const hole = (): Layer & { height: number } => {
    const play = director(), lead = follower(4), lean = follower(3.4), field = new Float32Array(WIDE * HIGH)
    const canvas = sheet(WIDE, HIGH, () => {}), own = canvas.getContext('2d'), image = own?.createImageData(WIDE, HIGH)
    return {
        fps: 15,
        height: 186,
        scale: info => 93 / info.h,
        draw(ctx, info, t) {
            const H = 93, W = Math.round((info.w * H) / info.h), act = play(info, t), { name, s, on } = act, lost = info.gap >= 0, hot = info.temp >= 75, force = pace(info.down)
            const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
            ctx.imageSmoothingEnabled = false
            // Where it would like to be, and how it leans: towards what it is busy with.
            const wish = on <= 0 ? [40, 56, -0.14, 0.2] : name === 'flag' ? [27, 62, 0.34, 0.24] : name === 'road' ? [42, 63, -0.1, 0.16] : name === 'speed' ? [36, 60, -0.42, 0.26] : name === 'load' ? [29, 54, -0.2, 0.3] : [W / 2, 54, 0.05, 0.34]
            const [hx0, hy0] = lead(wish[0], wish[1], t, info.still), [roll0, tilt0] = lean(wish[2] * 10, wish[3] * 10, t, info.still), hx = hx0 + Math.sin(t * 0.7) * 0.8, hy = hy0 + Math.sin(t * 1.1) * 1.4, roll = roll0 / 10 + 0.05 * Math.sin(t * 0.6), tilt = tilt0 / 10 + 0.03 * Math.sin(t * 0.43)
            // Stars run round it.
            for (let i = 0; i < 26; i++) { const [a, b, c, d, far] = bend((hash(i, 1) * (W + 16) + t * 1.4) % (W + 16) - 8, hash(i, 2) * H, hx, hy, 11); if (Math.floor(t * 2 + i * 1.7) % 9 === 0) continue; r(a, b, 1, 1, i % 4 ? '#5a6498' : '#c8d4ff'); if (far > 0.4) r(c, d, 1, 1, '#7c86bc') }

            /** What lies in its disc is behind it on the far half of a turn. */
            const orbit = (a: number, far: number, flat = 0.36): [number, number, boolean] => [hx + Math.cos(a) * far * Math.cos(roll) + Math.sin(a) * far * flat * Math.sin(roll), hy + Math.sin(a) * far * flat - Math.cos(a) * far * Math.sin(roll), Math.sin(a) < 0]
            const round = (back: boolean) => {
                if (name === 'speed' && on > 0) for (let i = 0; i < 6; i++) {
                    // Letters fall in on a spiral; close to the edge they are drawn out into threads.
                    const k = (t * lerp(0.1, 0.42, force) + i / 6) % 1, far = lerp(37, 7, Math.pow(k, 0.8)), a = i * 2.2 + k * k * 9 + t * 0.4, [x, y, behind] = orbit(a, far); if (behind !== back || k < 0.04) continue
                    ctx.globalAlpha = on * Math.min(1, (k - 0.04) * 8)
                    if (far > 19) ctx.drawImage(sprite('letter'), Math.round(x) - 4, Math.round(y) - 3); else for (let q = 0; q < 9; q++) { const [px, py] = orbit(a - q * 0.075 * (24 / far), far + q * 0.35); r(px, py, q < 5 ? 2 : 1, 1, q < 3 ? '#fff8ec' : q % 3 ? '#ffd8a0' : '#ff8a6a') }
                    ctx.globalAlpha = 1
                }
                if (name === 'devices' && on > 0) { const count = clamp(info.online, 0, 9); for (let i = 0; i < count; i++) { const k = ease((s - 0.4 - i * 0.16) / 0.7) * on, [x, y, behind] = orbit((i / count) * TAU + t * 0.42, lerp(8, 43, k), 0.5), icon = sprite(i % 3 === 1 ? 'phone' : 'screen'); if (behind !== back || k <= 0) continue; ctx.globalAlpha = behind ? 0.72 : 1; const w = Math.round(icon.width * lerp(0.3, behind ? 0.8 : 1, k)), h = Math.round(icon.height * lerp(0.3, behind ? 0.8 : 1, k)); ctx.drawImage(icon, Math.round(x - w / 2), Math.round(y - h / 2), w, h); ctx.globalAlpha = 1 } }
            }
            // Two jets along its axis: the quicker the line, the longer they are.
            if (name === 'speed' && on > 0) for (const side of [1, -1]) { const long = lerp(14, 50, force) * on; for (let q = 7; q < long; q++) { const x = hx + Math.sin(-roll) * q * side, y = hy - Math.cos(roll) * q * side, knot = Math.sin(q * 0.55 - t * lerp(6, 16, force)) > 0.3, wide = 2 + q * 0.09, thin = 1 - q / long; r(x - wide / 2, y, wide + 0.6, 1, `rgb(70 130 240 / ${0.7 * thin})`); r(x - wide / 4, y, wide / 2 + 0.6, 1, `rgb(150 214 255 / ${0.95 * thin})`); if (knot) r(x - 0.5, y, 2, 1, `rgb(255 255 255 / ${Math.min(1, thin * 1.5)})`) } }

            round(true)
            if (name === 'flag' && on > 0) {
                // It pulls the flag out of itself: the near end is still a thread, the far one blows in the wind of light.
                const open = Math.min(clamp((s - 0.6) / 2.4), on), end = lerp(hx + 8, W - 3, ease(open)), cloth = flagOf(info.flag, 46, 31), x0 = Math.round(hx + 5), grown = ease(open * 1.4 - 0.4)
                for (let x = x0; x < end; x++) {
                    const k = (x - x0) / (W - 3 - x0), column = Math.min(45, Math.floor(Math.pow((x - x0) / (end - x0 + 0.01), 1.5) * 46)), wide = Math.max(1, Math.round(31 * ease(k * 2.15 - 0.08) * (0.12 + 0.88 * grown))), y = lerp(hy - 3, 27, ease(k * 1.75)) + Math.sin(x * 0.19 - t * 4) * 2.2 * ease(k * 2), slope = Math.cos(x * 0.19 - t * 4) * ease(k * 2), top = Math.round(y - wide / 2)
                    ctx.drawImage(cloth, column, 0, 1, 31, x, top, 1, wide)
                    if (slope > 0.45) r(x, top, 1, wide, `rgb(255 255 255 / ${slope > 0.85 ? 0.26 : 0.13})`); else if (slope < -0.45) r(x, top, 1, wide, `rgb(8 8 40 / ${slope < -0.85 ? 0.34 : 0.18})`)
                }
                if (info.ping && open >= 1 && on > 0.9) print(ctx, info.ping + ' мс', 84, H - 34, info.ping < 200 ? '#8df0b0' : '#ffcc48')
            }
            if (name === 'load' && on > 0) [info.cpu, info.ram, info.temp].forEach((value, i) => {
                // Three worlds filled as high as the router is busy; it drinks from them.
                const k = ease((s - 0.2 - i * 0.25) / 0.7) * on, R = 11, x = lerp(hx, Math.min(69, W - 37), k), y = lerp(hy, [16, 45, 74][i], k), level = clamp(value / 100) * ease((s - 0.6 - i * 0.25) / 1.3), tones = [['#123c5c', '#2c94d8', '#a8e8ff'], ['#4a1c50', '#c850a8', '#ffc0ec'], hot ? ['#5c1410', '#f03a20', '#ffc0a0'] : ['#5c2c10', '#f09030', '#ffe49a']][i]; if (k <= 0) return
                for (let q = 0; q < 12; q++) { const f = (t * 0.5 + q / 12 + i * 0.3) % 1, px = lerp(x - R + 1, hx + 9, f), py = lerp(y, hy, f * f) + Math.sin(f * 3) * (1 - i) * 3; if (k > 0.95) r(px, py, f < 0.5 ? 2 : 1, 1, css(rgb(tones[1]), 0.75 * (1 - f * 0.6))) }
                for (let b = -R; b <= R; b++) for (let a = -R; a <= R; a++) {
                    const q = Math.hypot(a, b); if (q > (R + 0.3) * k) continue
                    const wet = b > R - level * R * 2 + Math.sin(a * 0.6 + t * 2.4 + i) * 0.9, top = b < R - level * R * 2 + 2; ctx.fillStyle = q > R - 0.8 ? (a - b > 0 ? '#c8d4f4' : '#5a6698') : wet ? (top ? tones[2] : a + b > 4 ? tones[0] : tones[1]) : a - b > 6 && q < R - 2 ? 'rgb(200 214 255 / 0.26)' : 'rgb(120 140 210 / 0.1)'; ctx.fillRect(Math.round(x) + a, Math.round(y) + b, 1, 1)
                }
                r(x + 3, y - 7, 2, 2, '#ffffff'); if (k > 0.95) plate(ctx, i, Math.round(x), Math.round(y) - 3, '#ffffff', 'rgb(8 10 26 / 0.74)'); if (k > 0.95 && value >= 0) print(ctx, Math.round(value) + (i < 2 ? '%' : '°'), Math.min(94, W - 11), Math.round(y) - 3, tones[2])
            })

            // The hole itself.
            if (own && image) {
                const x0 = Math.round(hx - WIDE / 2), y0 = Math.round(hy - HIGH / 2), view = look(WIDE, HIGH, hx - x0, hy - y0, SIZE, tilt, roll)
                glow(view, field, t, (lost ? 0.35 : 0.7) + (name === 'speed' ? force * on * 1.6 : 0) + (hot ? 0.5 : 0), lost ? 0.95 : hot ? 1.6 : 1.42 + (name === 'speed' ? 0.25 * on * force : 0), 1.05)
                image.data.fill(0); set(view, field, image.data, lost ? COLD : hot ? WHITE : FIRE); own.putImageData(image, 0, 0)
                halo(ctx, hx, hy, 34, lost ? 'rgb(200 70 40 / 0.12)' : 'rgb(255 150 60 / 0.16)', 0.8, 0.62); ctx.drawImage(canvas, x0, y0)
            }
            round(false)
            // Two far lights in the dark look like eyes: they look at what it does.
            const busy = on > 0.4, [gx, gy] = name === 'flag' ? [1, -1] : name === 'road' ? [clamp((s - 3) / 2, -1, 1), -1] : name === 'load' ? [1, Math.sin(s * 1.2)] : name === 'speed' ? [Math.sin(t * 2), 0] : [Math.sin(t * 0.42 + 1), 0], shut = !info.still && t % 4.1 < 0.15, glad = !lost && ((name === 'road' && s > 5.2 && s < 8) || (name === 'flag' && s > 3.2 && s < 4.6))
            for (const side of [-1, 1]) {
                const ex = Math.round(hx + side * 3 + (busy ? gx * 1.4 : Math.sin(t * 0.5) * 1.2)) - (side < 0 ? 1 : 0), ey = Math.round(hy - 1.5 + (busy ? gy * 1.2 : 0)), pale = lost ? '#b8c4ff' : '#fff4d4'
                if (shut) r(ex, ey + 1, 2, 1, pale); else if (glad) { r(ex, ey, 2, 1, pale); r(ex + (side < 0 ? -1 : 2), ey + 1, 1, 1, pale); r(ex + (side < 0 ? 2 : -1), ey + 1, 1, 1, pale) } else { r(ex, ey - 1, 2, 3, pale); if (lost) r(ex + (side < 0 ? 0 : 1), ey - 1, 1, 1, '#020206') }
            }

            if (name === 'road' && on > 0) {
                // A ray leaves the hole and is bent along the stops: light goes the way the traffic goes.
                const path = way(ctx, info, t, act, W, 14, (from, to, y) => { for (let x = from; x < to; x++) { const k = (x - Math.floor(t * 16) + 900) % 12; r(x, y + (k < 1 ? -1 : 0), 1, k < 1 ? 3 : 1, k < 1 ? '#ffffff' : k < 5 ? '#ffd890' : '#c87838') } }, { home: 'world', vpn: 'tunnel', proxy: 'wheel' })
                if (path.done) letters(act, info, k => { const x = lerp(path.x(0), path.x(info.road.length - 1), k); ctx.drawImage(sprite('letter'), Math.round(x) - 4, Math.round(26 + Math.sin(k * 9) * 1.5)) })
                else if (s > 0.5) { const ex = Math.min(W - 6, path.end), ey = 17, n = 34; for (let q = 0; q < n; q++) { const f = q / n, x = lerp(hx, ex, Math.pow(f, 1.9)), y = lerp(hy - 13, ey, f), k = (q - Math.floor(t * 20) + 900) % 7; if (!lost || k < 4) r(x, y, 1, 1, k < 2 ? '#ffffff' : lost ? '#e0583c' : '#ffc878') } if (!lost) halo(ctx, ex, ey - 3, 7, 'rgb(255 230 170 / 0.5)', 1.2) }
            }
            if (on > 0.95 && name === 'speed') { print(ctx, '↓ ' + Math.round(info.down), 86, 14, '#a8dcff'); print(ctx, 'Мбит/с', 86, 24, '#a8dcff') }
            if (on > 0.95 && name === 'devices') print(ctx, 'В сети ' + info.online, W / 2, 6, '#8df0b0')
        },
    }
}
