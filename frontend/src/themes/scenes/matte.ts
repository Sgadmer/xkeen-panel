import { clamp, dense, drawFlag, hash, keep, lerp, linear, noise, open, sheet, TAU, type Ctx, type Info, type Scene } from './kit'
import { DOTS } from './dots'

// A thing you want to pick up: a soft black box with one good knob, a grille of
// lamps instead of a screen, and on its back the sockets of the real router.

const ORANGE = [255, 98, 38], WARM = [255, 240, 214]

type Lamp = (x: number, y: number) => number // 0…1, above 1 is orange

const word = (text: string, x0: number, y0: number): Lamp => (x, y) => {
    let left = x0
    const row = y - y0
    if (row < 0 || row > 6) return 0
    for (const letter of text) {
        const bits = DOTS[letter] ?? DOTS['-']
        if (x >= left && x < left + bits[0]) return (bits[row + 1] >> (bits[0] - 1 - (x - left))) & 1
        left += bits[0] + 1
    }
    return 0
}
const width = (text: string) => [...text].reduce((sum, letter) => sum + (DOTS[letter] ?? DOTS['-'])[0] + 1, -1)

const LAND = ['.....####...........######........', '..#######.#......#############....', '..#######.......###############...', '....####........##############....', '.....##..........###.########.....', '......##........######.####.......', '.......###......######..#..#......', '.......####......####......##.....', '.......###.......###........###...', '........##........#.........###...', '........#.........................']

export default function matte(): Scene {
    const plate = keep<HTMLCanvasElement>(), back = keep<HTMLCanvasElement>(), knob = keep<HTMLCanvasElement>()
    let shown = 0, from = 0
    const track = (info: Info) => { if (info.page !== shown) { from = shown; shown = info.page } }

    // Little programmes for the lamps, one for a section.
    const programme = (info: Info, page: number, cols: number, rows: number, t: number): Lamp => {
        const top = Math.floor((rows - 7) / 2)
        if (info.tone === 'bad' && page === info.page) { const text = 'НЕТ СИГНАЛА', shift = Math.floor(t * 9) % (width(text) + cols); return (x, y) => word(text, cols - shift, top)(x, y) * 2 }
        if (page === 0) {
            // Two stations and what runs between them; the answer time in figures.
            const ms = !info.ping ? (cols < 56 ? '' : 'СВЯЗЬ') : cols < 56 ? String(info.ping) : info.ping + ' МС', name = info.code || 'VPN'
            const right = cols - width(name) - 2, left = 2 + width(ms) + 4, tag = word(name, right, top), time = word(ms, 2, top)
            const speed = info.ping ? lerp(26, 9, clamp(info.ping / 300)) : 14
            return (x, y) => {
                if (tag(x, y) || time(x, y)) return 1
                if (y !== top + 3 || x < left || x > right - 4) return 0
                if (!open(info)) return (x - left) % 4 ? 0 : 0.2
                const p = (((x - t * speed) % 11) + 11) % 11
                return p > 9.6 ? 2 : p > 7 ? (p - 7) * 0.24 : 0.12
            }
        }
        if (page === 1) return (x, y) => { const cx = Math.floor(x / 6), cy = Math.floor((y - 1) / 5); if (x % 6 > 3 || (y - 1) % 5 > 2 || y < 1 || cy * 5 + 4 > rows) return 0; const beat = (t * 0.7 + hash(cx, cy, 3) * 5) % 5; return beat < 0.7 ? 2 : 0.25 + 0.5 * hash(cx, cy) }
        if (page === 2) return (x, y) => { const row = LAND[Math.floor(((y + 0.5) / rows) * LAND.length)] ?? '', u = Math.floor((x + t * 2.6) * 0.62) % row.length; return row[u] === '#' ? ((x + y) % 2 ? 0.75 : 0.5) + (hash(Math.floor(t * 1.6), x, y) > 0.994 ? 2 : 0) : 0.05 }
        if (page === 3) return (x, y) => { const v = noise((x + t * 8) * 0.17, 3, 5) * noise((x + t * 8) * 0.6, 9, 2) * 1.9, mid = Math.round(rows / 2 + (hash(Math.floor(x + t * 8), 1) - 0.5) * v * rows); return y === mid ? (x > cols - 4 ? 2 : 1) : Math.abs(y - rows / 2) < 0.6 ? 0.14 : 0 }
        if (page === 4) { const text = info.online < 0 ? 'ДОМА' : `ДОМА ${info.online}`; const w = width(text), lamp = word(text, 2, top); return (x, y) => { if (lamp(x, y)) return 1; const i = Math.floor((x - w - 6) / 5); if (i < 0 || (x - w - 6) % 5 > 2 || y < top + 2 || y > top + 4) return 0; return i < info.online ? (Math.floor(t * 1.4 + i * 0.7) % 7 ? 1 : 2) : 0.14 } }
        if (page === 5) return (x, y) => { const fork = Math.floor(cols * 0.4), mid = Math.floor(rows / 2); const rise = clamp((x - fork) / 5) * (mid - 1); const p = (((x - t * 12) % 13) + 13) % 13; if (x <= fork ? y === mid : Math.round(mid - rise) === y) return p > 11 ? 1.6 : 0.4; if (x > fork && Math.round(mid + rise) === y) return p > 11 ? 2 : 0.4; return 0 }
        if (page === 6) return (x, y) => { const u = (((x - t * 13) % 26) + 26) % 26, wave = u > 12 && u < 14 ? 2 : u >= 14 && u < 15 ? -4.4 : u >= 15 && u < 16.4 ? 3.2 : u > 19 && u < 22 ? -1 : 0; const mid = Math.round(rows / 2 + wave * (rows / 11)); return y === mid ? (wave < -3 ? 2 : 1) : wave && Math.abs(y - mid) < 1.5 ? 0.35 : 0 }
        return (x, y) => {
            let best = 0
            for (const [cx, r, n, way] of [[cols * 0.36, rows * 0.46, 8, 1], [cols * 0.36 + rows * 0.86, rows * 0.34, 6, -1.33]] as const) {
                const dx = x - cx, dy = y - (rows - 1) / 2, d = Math.hypot(dx, dy), a = Math.atan2(dy, dx) + t * 0.5 * way
                if (d < r * 0.3) continue
                if (d < r * 0.78 || (d < r + 0.3 && Math.cos(a * n) > 0.1)) best = Math.max(best, way > 0 ? 0.95 : 0.5)
            }
            return best
        }
    }

    const socket = (ctx: Ctx, x: number, y: number, w: number, h: number, r: number) => {
        ctx.fillStyle = 'rgb(255 255 255 / 0.08)'; ctx.beginPath(); ctx.roundRect(x - 0.5, y + 1, w + 1, h, r); ctx.fill()
        ctx.fillStyle = '#0b0b0b'; ctx.beginPath(); ctx.roundRect(x, y, w, h, r); ctx.fill()
    }

    return {
        voice: (info, place) => {
            const ms = info.ping ? `, ${info.ping} мс` : ''
            if (info.tone === 'bad') return 'нет сигнала'
            if (info.tone === 'warn') return 'сигнал слабый, но есть'
            if (info.tone === 'idle') return 'прогрев'
            return [
                place ? `станция поймана: ${place}${ms}` : 'станция поймана',
                'каждому сервису своя ручка',
                'крутите сами или доверьтесь прибору',
                'лента самописца',
                'что включено в сеть',
                'обходной провод',
                'стрелка не дрожит',
                'четыре винта и крышка',
            ][info.page] ?? ''
        },
        top: {
            fps: 24,
            extra: 0,
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, base, phone } = info
                track(info)
                const pitch = phone ? 8 : 9, rows = phone ? 13 : 17
                const x0 = phone ? info.left + 2 : info.quiet ? info.right - 232 : lerp(info.left, info.right, 0.46), cols = Math.floor((info.right - x0) / pitch) - 1
                const left = info.right - cols * pitch, top = base - 26 - rows * pitch
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(plate([w, info.h, base, info.left, info.right, k].join(), () => sheet(w * k, info.h * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    // The window over the lamps is only a shallow dent.
                    inner.shadowColor = 'rgb(255 255 255 / 0.07)'; inner.shadowOffsetY = 1.4 * k; inner.fillStyle = '#131313'
                    inner.beginPath(); inner.roundRect(left - 14, top - 12, cols * pitch + 20, rows * pitch + 17, 16); inner.fill()
                    inner.shadowColor = 'transparent'; inner.strokeStyle = 'rgb(0 0 0 / 0.55)'; inner.lineWidth = 1.4; inner.stroke()
                    for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
                        const cx = left + x * pitch, cy = top + y * pitch
                        inner.fillStyle = 'rgb(255 255 255 / 0.06)'; inner.beginPath(); inner.arc(cx, cy + 0.8, 2.3, 0, TAU); inner.fill()
                        inner.fillStyle = '#080808'; inner.beginPath(); inner.arc(cx, cy, 2.2, 0, TAU); inner.fill()
                    }
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const now = programme(info, shown, cols, rows, t), old = programme(info, from, cols, rows, t)
                const sweep = info.still ? 99 : since * 60
                for (let y = 0; y < rows; y++) for (let x = 0; x < cols; x++) {
                    // The picture changes in a wave, a few lamps at a time.
                    const edge = sweep - x - hash(x, y) * 7
                    const v = edge > 0 ? now(x, y) : old(x, y), flash = edge > 0 && edge < 5 ? 0.35 : 0
                    const light = Math.min(1, v > 1 ? v - 1 : v) + flash
                    if (light < 0.04) continue
                    const c = v > 1 ? ORANGE : WARM, cx = left + x * pitch, cy = top + y * pitch
                    if (light > 0.6) { ctx.fillStyle = `rgb(${c.join(' ')} / ${0.13 * light})`; ctx.beginPath(); ctx.arc(cx, cy, 5.4, 0, TAU); ctx.fill() }
                    ctx.fillStyle = `rgb(${c.join(' ')} / ${clamp(light) * 0.96})`; ctx.beginPath(); ctx.arc(cx, cy, 2, 0, TAU); ctx.fill()
                }
                if (info.page === 0 && !phone) drawFlag(ctx, info.flag, left - 40, top + (rows * pitch) / 2 - 4, 22)
            },
        },
        // The back of the box: real sockets, a lamp for every device at home.
        bottom: {
            fps: 10,
            height: 190,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 74 : 0, y = h - nav - 78
                const x = phone ? 22 : info.right - 416
                const ports = ['WAN', '1', '2', '3', '4']
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(back([w, h, x, k].join(), () => sheet(w * k, h * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = 'rgb(0 0 0 / 0.42)'; inner.fillRect(0, y - 34, w, 1.4); inner.fillStyle = 'rgb(255 255 255 / 0.05)'; inner.fillRect(0, y - 32.6, w, 1)
                    inner.font = '500 9px ui-monospace, Consolas, monospace'; inner.textAlign = 'center'; inner.fillStyle = '#8f8c85'
                    ports.forEach((name, i) => {
                        const px = x + i * 47 + (i ? 14 : 0)
                        socket(inner, px, y, 36, 30, 4); inner.fillStyle = '#171717'; inner.fillRect(px + 9, y + 24, 18, 6)
                        for (let j = 0; j < 8; j++) { inner.fillStyle = '#7a6a3c'; inner.fillRect(px + 7.6 + j * 2.7, y + 3, 1.2, 7) }
                        inner.fillStyle = '#8f8c85'; inner.fillText(name, px + 18, y + 47)
                    })
                    if (!phone) {
                        socket(inner, x + 268, y + 9, 34, 13, 2.4); inner.fillStyle = '#3a6fb0'; inner.fillRect(x + 272, y + 13, 26, 4); inner.fillStyle = '#8f8c85'; inner.fillText('USB', x + 285, y + 47)
                        socket(inner, x + 322, y + 4, 22, 22, 11); inner.fillStyle = '#5c5a55'; inner.beginPath(); inner.arc(x + 333, y + 15, 3.4, 0, TAU); inner.fill(); inner.fillStyle = '#8f8c85'; inner.fillText('12 В', x + 333, y + 47)
                        socket(inner, x + 366, y + 11, 8, 8, 4); inner.fillStyle = '#8f8c85'; inner.fillText('СБРОС', x + 370, y + 47)
                    }
                    for (const sx of [phone ? w - 24 : x + 408, phone ? 10 : info.left - 26]) { if (phone && sx === 10) continue; inner.fillStyle = 'rgb(255 255 255 / 0.08)'; inner.beginPath(); inner.arc(sx, y + 16, 8.6, 0, TAU); inner.fill(); inner.fillStyle = '#0f0f0f'; inner.beginPath(); inner.arc(sx, y + 15, 8.4, 0, TAU); inner.fill(); inner.strokeStyle = '#3a3937'; inner.lineWidth = 2; inner.beginPath(); inner.moveTo(sx - 4, y + 12); inner.lineTo(sx + 4, y + 18); inner.moveTo(sx + 4, y + 12); inner.lineTo(sx - 4, y + 18); inner.stroke() }
                    // Vents.
                    if (!phone) for (let i = 0; i < 26; i++) { inner.fillStyle = '#0c0c0c'; inner.beginPath(); inner.roundRect(info.left + i * 9, y - 2, 3.4, 36, 2); inner.fill() }
                    inner.fillStyle = '#6d6a64'; inner.textAlign = phone ? 'left' : 'right'
                    inner.fillText('СДЕЛАНО ДОМА. НЕ МЫТЬ В ПОСУДОМОЕЧНОЙ МАШИНЕ', phone ? x : x + 416, y + 68)
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                // Lamps blink with traffic: the first is the line to the world.
                ports.forEach((_, i) => {
                    const px = x + i * 47 + (i ? 14 : 0) + 3, alive = i === 0 ? info.tone !== 'bad' : info.online < 0 || info.online >= i
                    const on = alive && hash(Math.floor(t * 7), i, 3) > (i ? 0.4 : 0.22)
                    ctx.fillStyle = !alive ? '#26251f' : i ? (on ? '#cfe8b0' : '#4a5a3a') : on ? '#ff8a4a' : '#7a3a1c'
                    ctx.beginPath(); ctx.arc(px, y - 9, 2.2, 0, TAU); ctx.fill()
                    if (on) { ctx.globalAlpha = 0.2; ctx.beginPath(); ctx.arc(px, y - 9, 6, 0, TAU); ctx.fill(); ctx.globalAlpha = 1 }
                })
            },
        },
        // The knob turns to the open section.
        dial: {
            fps: 30,
            height: 186,
            draw(ctx, info, _t, since) {
                const k = dense(ctx, info)
                const cx = info.w / 2, cy = 96, r = 50
                track(info)
                const angle = (page: number) => ((page - 3.5) / 7) * 2.32 * Math.PI * 0.62
                const go = info.still ? 1 : clamp(since / 0.55), over = go < 1 ? 1 - Math.pow(1 - go, 3) * Math.cos(go * 7) : 1
                const turn = lerp(angle(from), angle(shown), over)
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(knob([info.w, k].join(), () => sheet(info.w * k, 186 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    // Soft shadow of a real thing, then the skirt and the cap.
                    const shade = inner.createRadialGradient(cx + 6, cy + 18, r * 0.5, cx + 6, cy + 18, r * 1.7); shade.addColorStop(0, 'rgb(0 0 0 / 0.62)'); shade.addColorStop(1, 'rgb(0 0 0 / 0)'); inner.fillStyle = shade; inner.fillRect(0, 0, info.w, 186)
                    inner.fillStyle = linear(inner, cx - r, cy - r, cx + r, cy + r, [[0, '#3b3b3b'], [1, '#171717']]); inner.beginPath(); inner.arc(cx, cy, r, 0, TAU); inner.fill()
                    inner.fillStyle = linear(inner, cx - r, cy - r, cx + r, cy + r, [[0, '#2c2c2c'], [1, '#202020']]); inner.beginPath(); inner.arc(cx, cy, r - 5, 0, TAU); inner.fill()
                    inner.strokeStyle = 'rgb(255 255 255 / 0.1)'; inner.lineWidth = 1; inner.beginPath(); inner.arc(cx, cy, r - 5, Math.PI * 1.05, Math.PI * 1.75); inner.stroke()
                    inner.font = '600 10px ui-monospace, Consolas, monospace'; inner.textAlign = 'center'; inner.textBaseline = 'middle'
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.font = '600 10px ui-monospace, Consolas, monospace'; ctx.textAlign = 'center'; ctx.textBaseline = 'middle'
                for (let i = 0; i < 8; i++) {
                    const a = angle(i) - Math.PI / 2, on = i === info.page
                    ctx.strokeStyle = on ? '#ff6226' : '#5a5853'; ctx.lineWidth = on ? 2.4 : 1.4; ctx.beginPath(); ctx.moveTo(cx + Math.cos(a) * (r + 7), cy + Math.sin(a) * (r + 7)); ctx.lineTo(cx + Math.cos(a) * (r + 13), cy + Math.sin(a) * (r + 13)); ctx.stroke()
                    ctx.fillStyle = on ? '#f2f0eb' : '#8f8c85'; ctx.fillText(String(i + 1), cx + Math.cos(a) * (r + 24), cy + Math.sin(a) * (r + 24))
                }
                ctx.save(); ctx.translate(cx, cy); ctx.rotate(turn)
                ctx.fillStyle = '#141414'; ctx.beginPath(); ctx.roundRect(-2.6, -r + 8, 5.2, 22, 2.6); ctx.fill(); ctx.fillStyle = '#ff6226'; ctx.beginPath(); ctx.roundRect(-1.7, -r + 9, 3.4, 20, 1.7); ctx.fill()
                ctx.restore()
                return go < 1
            },
        },
    }
}
