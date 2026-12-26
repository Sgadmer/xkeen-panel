import { clamp, css, dense, drawFlag, ease, hash, keep, lerp, linear, mix, open, ramp, rgb, sheet, TAU, tripTime, type Ctx, type Info, type Scene } from './kit'

// A white wall, a window and a tree behind it. The sun moves with the clock;
// letters leave as paper planes, every section is a folded figure on the shelf.

type Facet = [string, number] // points "x,y x,y …" and the shade of the paper, 0 dark … 1 bright

const FIGURES: { hue: string; facets: Facet[] }[] = [
    { hue: '#3f8f63', facets: [['-60,-8 0,-62 0,-8', 0.95], ['0,-62 60,-8 0,-8', 0.72], ['-46,-8 0,-8 0,52 -46,52', 0.84], ['0,-8 46,-8 46,52 0,52', 0.6], ['-14,52 -14,18 0,10 0,52', 0.35], ['0,10 14,18 14,52 0,52', 0.25]] }, // house
    { hue: '#c98a2c', facets: [['-56,-10 -20,-44 -14,-4', 0.95], ['-20,-44 16,-44 -14,-4', 0.8], ['16,-44 52,-10 -14,-4', 0.68], ['-56,-10 -14,-4 -44,50', 0.74], ['-14,-4 52,-10 40,50', 0.55], ['-14,-4 40,50 -44,50', 0.88], ['-20,-44 -4,-64 16,-44', 0.6]] }, // box of gifts
    { hue: '#3a7fc0', facets: [['-72,2 0,2 -44,38', 0.7], ['0,2 72,2 44,38', 0.52], ['-44,38 0,2 44,38', 0.86], ['0,2 -34,-2 0,-60', 0.96], ['0,2 34,-2 0,-60', 0.66], ['-44,38 44,38 34,46 -34,46', 0.4]] }, // boat
    { hue: '#7a62b8', facets: [['0,10 -78,-34 -18,-14', 0.95], ['0,10 -18,-14 0,-20', 0.72], ['0,10 78,-40 18,-14', 0.8], ['0,10 18,-14 0,-20', 0.6], ['0,10 -30,30 -8,40', 0.56], ['0,10 -8,40 10,38', 0.8], ['10,38 0,10 40,-2', 0.68], ['40,-2 60,-20 46,2', 0.5], ['60,-20 74,-12 58,-14', 0.32], ['-30,30 -52,52 -20,36', 0.44]] }, // crane
    { hue: '#c85a4a', facets: [['-40,-46 -14,-26 -46,-10', 0.62], ['40,-46 14,-26 46,-10', 0.5], ['-14,-26 14,-26 0,10', 0.96], ['-46,-10 -14,-26 0,10', 0.82], ['46,-10 14,-26 0,10', 0.7], ['-46,-10 0,10 0,46', 0.6], ['46,-10 0,10 0,46', 0.44], ['0,34 -7,26 7,26', 0.1]] }, // fox
    { hue: '#2f8f8a', facets: [['-64,20 -10,-6 -22,24', 0.92], ['-10,-6 24,-22 6,18', 0.76], ['-22,24 -10,-6 6,18', 0.6], ['24,-22 64,-44 34,-2', 0.95], ['24,-22 34,-2 6,18', 0.5], ['64,-44 74,-20 34,-2', 0.7]] }, // swallow
    { hue: '#d0487c', facets: [['0,52 -52,-4 -14,0', 0.72], ['0,52 52,-4 14,0', 0.5], ['0,52 -14,0 14,0', 0.88], ['-52,-4 -44,-38 -14,0', 0.95], ['-44,-38 -14,-46 -14,0', 0.82], ['-14,-46 0,-30 -14,0', 0.64], ['52,-4 44,-38 14,0', 0.66], ['44,-38 14,-46 14,0', 0.8], ['14,-46 0,-30 14,0', 0.56], ['0,-30 -14,0 14,0', 0.96]] }, // heart
    { hue: '#7d8794', facets: Array.from({ length: 8 }, (_, i): Facet => { const a = (i / 8) * TAU, b = ((i + 1) / 8) * TAU, p = (r: number, c: number) => `${(Math.cos(c) * r).toFixed(1)},${(Math.sin(c) * r).toFixed(1)}`; return [`${p(20, a)} ${p(58, a + 0.12)} ${p(58, b - 0.3)} ${p(20, b)}`, 0.5 + 0.45 * Math.abs(Math.cos(a + 0.7))] }) }, // pinwheel gear
]

export default function light(): Scene {
    const figures = keep<HTMLCanvasElement>(), pot = keep<HTMLCanvasElement>()

    const sunlight = (info: Info) => {
        const at = info.hour / 24
        return {
            wall: ramp([[0, '#e3e4e8'], [0.25, '#e8e4e4'], [0.4, '#ece9e2'], [0.7, '#ece8df'], [0.82, '#e9e1dc'], [1, '#e3e4e8']], at),
            warm: ramp([[0, '#eef1f8'], [0.24, '#f0ecf2'], [0.3, '#fff0dc'], [0.42, '#fffcf2'], [0.62, '#fffdf4'], [0.74, '#fff3dc'], [0.81, '#ffe4c4'], [0.88, '#f1e8f0'], [1, '#eef1f8']], at),
            power: ramp([[0, '#5a0000'], [0.24, '#5a0000'], [0.3, '#e60000'], [0.42, '#ff0000'], [0.78, '#f00000'], [0.88, '#6a0000'], [1, '#5a0000']], at)[0] / 255,
            slope: lerp(-0.62, 0.42, clamp((info.hour - 6) / 14)),
        }
    }

    const figure = (ctx: Ctx, index: number, x: number, y: number, size: number) => {
        const { hue, facets } = FIGURES[index] ?? FIGURES[0], s = size / 100
        for (const [points, shade] of facets) {
            ctx.beginPath(); points.split(' ').forEach((point, i) => { const [px, py] = point.split(',').map(Number); ctx[i ? 'lineTo' : 'moveTo'](x + px * s, y + py * s) }); ctx.closePath()
            const c = css(mix(mix(rgb(hue), [40, 40, 60], 0.28 * (1 - shade)), [255, 255, 255], shade * 0.52))
            ctx.fillStyle = c; ctx.strokeStyle = c; ctx.lineWidth = 0.7; ctx.fill(); ctx.stroke()
        }
    }

    const plane = (ctx: Ctx, x: number, y: number, s: number, angle: number) => {
        ctx.save(); ctx.translate(x, y); ctx.rotate(angle)
        for (const [points, colour] of [[[[1, 0], [-0.9, -0.62], [-0.5, 0]], '#ffffff'], [[[1, 0], [-0.5, 0], [-0.62, 0.34]], '#c4ccd4'], [[[1, 0], [-0.62, 0.34], [-0.95, 0.52]], '#eef1f4']] as [number[][], string][]) { ctx.fillStyle = colour; ctx.beginPath(); points.forEach(([px, py], i) => ctx[i ? 'lineTo' : 'moveTo'](px * s, py * s)); ctx.closePath(); ctx.fill() }
        ctx.strokeStyle = 'rgb(70 90 100 / 0.35)'; ctx.lineWidth = 0.6; ctx.beginPath(); ctx.moveTo(s, 0); ctx.lineTo(-0.9 * s, -0.62 * s); ctx.moveTo(s, 0); ctx.lineTo(-0.5 * s, 0); ctx.stroke()
        ctx.restore()
    }

    return {
        voice: (info, place) => {
            if (info.tone === 'bad') return 'Ветер стих. Самолётик лежит на полке.'
            if (info.tone === 'warn') return 'Сквозит. Придерживаю листки.'
            if (info.tone === 'idle') return 'Открываю окно.'
            return [
                place ? `Окно открыто. Письма улетели: ${place}.` : 'Окно открыто. Письма улетели.',
                'Каждому листку своя папка.',
                'Попутный ветер сегодня оттуда, где ближе.',
                'Записано карандашом, но не стирается.',
                'Дома сейчас хорошо.',
                'А это можно отдать через дверь.',
                'Дышит ровно, листья не дрожат.',
                'Порядок на столе, порядок в проводах.',
            ][info.page] ?? ''
        },
        // Sun on the wall: panes of the window and a branch that sways in it.
        back: {
            fps: 15,
            scale: () => 0.3,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info, { wall, warm, power, slope } = sunlight(info)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.fillStyle = css(wall); ctx.fillRect(0, 0, w, h)
                // Two sashes of three panes, thrown aslant on the wall.
                const wide = phone ? w * 0.42 : Math.min(340, w * 0.25), tall = phone ? 210 : 270, bar = phone ? 11 : 16
                const cx = phone ? w * 0.56 : w * 0.66
                ctx.save()
                ctx.transform(1, 0.05, slope, 1, cx - slope * h * 0.42, -36)
                ctx.fillStyle = linear(ctx, 0, 0, 0, (tall + bar) * 4, [[0, css(warm, power)], [0.6, css(warm, power * 0.9)], [1, css(warm, 0)]])
                for (let col = 0; col < 2; col++) for (let row = 0; row < 4; row++) ctx.fillRect((col - 1) * (wide + bar * 1.6), row * (tall + bar), wide, tall)
                ctx.restore()
                // Leaves keep the sun off: their shadow is the plain wall again.
                const sway = info.still ? 0 : 1, scale = phone ? 0.66 : 1
                ctx.fillStyle = css(wall, 0.86)
                const boughs: [number, number, number, number][] = [[0.42, -0.06, 2.35, 9], [0.02, -0.08, 2.05, 8], [-0.3, 0.12, 1.5, 7], [0.5, 0.34, 2.7, 8], [0.16, 0.42, 2.2, 6]]
                boughs.forEach(([dx, dy, lean, count], branch) => {
                    const gust = Math.sin(t * 0.46 + branch * 1.3) * 0.045 + Math.sin(t * 1.13 + branch) * 0.018
                    let x = cx + dx * wide * 2.2, y = dy * h, a = lean + gust * sway
                    for (let i = 0; i < count; i++) {
                        const nx = x + Math.cos(a) * 38 * scale, ny = y + Math.sin(a) * 38 * scale
                        ctx.strokeStyle = css(wall, 0.86); ctx.lineWidth = lerp(6, 2.4, i / count) * scale; ctx.beginPath(); ctx.moveTo(x, y); ctx.lineTo(nx, ny); ctx.stroke()
                        for (const side of [-1, 1]) {
                            const long = lerp(92, 58, i / count) * scale * lerp(0.8, 1.15, hash(i, branch, side + 2)), turn = a + side * (0.72 + 0.2 * hash(i, branch, side + 5)) + Math.sin(t * 1.05 + i * 1.4 + branch * 2 + side) * 0.07 * sway
                            ctx.save(); ctx.translate(nx, ny); ctx.rotate(turn); ctx.beginPath(); ctx.moveTo(0, 0); ctx.bezierCurveTo(long * 0.28, -long * 0.24, long * 0.7, -long * 0.17, long, 0); ctx.bezierCurveTo(long * 0.7, long * 0.17, long * 0.28, long * 0.24, 0, 0); ctx.fill(); ctx.restore()
                        }
                        x = nx; y = ny; a += (hash(i, branch, 9) - 0.5) * 0.22 + 0.03
                    }
                })
            },
        },
        top: {
            fps: 30,
            extra: 6,
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, base, phone } = info, { power } = sunlight(info)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const shelf = base - 13, x1 = info.right - (phone ? 34 : 74), x0 = phone ? info.left + 26 : lerp(info.left, info.right, 0.44)
                // The shelf the figures stand on.
                ctx.fillStyle = linear(ctx, 0, shelf + 8, 0, shelf + 22, [[0, 'rgb(70 60 50 / 0.2)'], [1, 'rgb(70 60 50 / 0)']]); ctx.fillRect(x0 - 30, shelf + 7, info.right - x0 + 30, 15)
                ctx.fillStyle = linear(ctx, 0, shelf, 0, shelf + 8, [[0, '#e8cfa8'], [0.3, '#d6b384'], [1, '#b98f5e']]); ctx.beginPath(); ctx.roundRect(x0 - 30, shelf, info.right - x0 + 30, 8, 2); ctx.fill()
                const size = phone ? 56 : 84
                const place = (index: number, x: number, s: number, lift = 0) => {
                    const image = figures([k].join(), () => sheet(8 * 200 * k, 200 * k, inner => { inner.setTransform(k, 0, 0, k, 0, 0); FIGURES.forEach((_, i) => figure(inner, i, i * 200 + 100, 100, 100)) }))
                    ctx.save(); ctx.translate(x + s * 0.24, shelf + 1); ctx.scale(1, 0.13); ctx.fillStyle = 'rgb(80 66 54 / 0.24)'; ctx.beginPath(); ctx.arc(0, 0, s * 0.62, 0, TAU); ctx.fill(); ctx.restore()
                    ctx.drawImage(image, index * 200 * k, 0, 200 * k, 200 * k, x - s, shelf - s * 1.5 - lift, s * 2, s * 2)
                }
                // The open section hops onto the shelf; the others wait behind it, small.
                const drop = info.still ? 1 : clamp(since / 0.6), bounce = drop < 1 ? Math.abs(Math.cos(drop * Math.PI * 1.5)) * (1 - drop) * 46 : 0
                const mid = phone ? (x0 + x1) / 2 : lerp(x0, x1, 0.52)
                if (!phone) for (const [shift, s] of [[-1, 0.44], [1, 0.4]] as const) { ctx.globalAlpha = 0.85; place((info.page + shift + 8) % 8, mid + shift * 128, size * s); ctx.globalAlpha = 1 }
                place(info.page, mid, size, bounce)
                // The flag stands in a glass on the far end.
                ctx.strokeStyle = '#9a7a52'; ctx.lineWidth = 1.6; ctx.beginPath(); ctx.moveTo(x1, shelf); ctx.lineTo(x1, shelf - (phone ? 40 : 56)); ctx.stroke()
                if (info.flag) drawFlag(ctx, info.flag, x1 + (phone ? 10 : 13), shelf - (phone ? 34 : 48) + Math.sin(t * 2.4) * 0.6, phone ? 20 : 27)
                else { ctx.fillStyle = '#3f8f63'; ctx.beginPath(); ctx.moveTo(x1, shelf - (phone ? 40 : 56)); ctx.lineTo(x1 + 20, shelf - (phone ? 34 : 49)); ctx.lineTo(x1, shelf - (phone ? 28 : 42)); ctx.fill() }
                ctx.fillStyle = 'rgb(190 215 225 / 0.45)'; ctx.beginPath(); ctx.moveTo(x1 - 8, shelf - 18); ctx.lineTo(x1 + 8, shelf - 18); ctx.lineTo(x1 + 6, shelf); ctx.lineTo(x1 - 6, shelf); ctx.fill(); ctx.strokeStyle = 'rgb(140 170 185 / 0.7)'; ctx.lineWidth = 0.8; ctx.stroke()

                const way = (u: number) => { const x = lerp(phone ? info.left : x0 - 60, x1, u); return { x, y: shelf - (phone ? 66 : 92) - Math.sin(u * Math.PI) * (phone ? 22 : 40) + Math.sin(u * 9.5) * (phone ? 5 : 9) } }
                if (!open(info)) plane(ctx, x0 + (phone ? 6 : 14), shelf - 9, phone ? 15 : 21, 0.1)
                else {
                    const trip = tripTime(info, 10, 4.6), u = (t / trip) % 1.25
                    ctx.strokeStyle = 'rgb(63 143 99 / 0.5)'; ctx.lineWidth = 1.5; ctx.setLineDash([2, 7]); ctx.lineCap = 'round'; ctx.beginPath()
                    for (let i = 0; i <= 40; i++) { const p = way((i / 40) * Math.min(1, u)); ctx[i ? 'lineTo' : 'moveTo'](p.x, p.y) } ctx.stroke(); ctx.setLineDash([])
                    if (u < 1.04) { const p = way(Math.min(u, 1)), q = way(Math.min(u, 1) + 0.01); ctx.globalAlpha = u > 1 ? 1 - (u - 1) / 0.04 : ease(u / 0.05); plane(ctx, p.x, p.y, phone ? 14 : 19, Math.atan2(q.y - p.y, q.x - p.x)); ctx.globalAlpha = 1 }
                }
                // Dust in the light.
                for (let i = 0; i < (phone ? 16 : 40); i++) { const a = (t * lerp(0.012, 0.03, hash(i, 1)) + hash(i, 2)) % 1, p = Math.sin(a * Math.PI) * (0.5 + 0.5 * Math.sin(t + i)); ctx.fillStyle = css([240, 190, 110], 0.7 * p * power); ctx.beginPath(); ctx.arc((hash(i, 3) * w + Math.sin(t * 0.3 + i) * 24) % w, base * (1 - a), 1 + hash(i, 4) * 1.2, 0, TAU); ctx.fill() }
            },
        },
        // The window sill at the end of the page, and the one who owns it.
        bottom: {
            fps: 15,
            height: 170,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 78 : 0, sill = h - nav - 26, x = phone ? w - 128 : info.right - 210
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.fillStyle = linear(ctx, 0, sill + 12, 0, sill + 34, [[0, 'rgb(90 75 60 / 0.16)'], [1, 'rgb(90 75 60 / 0)']]); ctx.fillRect(0, sill + 12, w, 24)
                ctx.fillStyle = linear(ctx, 0, sill, 0, sill + 13, [[0, '#ffffff'], [0.35, '#f6f2ea'], [1, '#d9d1c4']]); ctx.fillRect(0, sill, w, 13)
                // A stack of books and a mug.
                const bx = x - (phone ? 150 : 190)
                for (const [dx, dy, bw, colour, band] of [[0, 0, 74, '#c25e48', '#f0d8b0'], [6, 11, 64, '#2f7d5a', '#e8f0dc'], [-2, 22, 70, '#d9a441', '#7a4e18']] as const) { ctx.fillStyle = colour; ctx.beginPath(); ctx.roundRect(bx + dx, sill - dy - 11, bw, 11, 2); ctx.fill(); ctx.fillStyle = '#fbf6ea'; ctx.fillRect(bx + dx + bw - 5, sill - dy - 9.4, 5, 7.8); ctx.fillStyle = band; ctx.fillRect(bx + dx + 9, sill - dy - 11, 3, 11) }
                const mx = bx + 34, my = sill - 33
                ctx.strokeStyle = '#3a6f9a'; ctx.lineWidth = 3.4; ctx.beginPath(); ctx.arc(mx + 13, my - 9, 6, -1.2, 1.4); ctx.stroke()
                ctx.fillStyle = linear(ctx, mx - 13, 0, mx + 13, 0, [[0, '#6ba3cc'], [1, '#3a6f9a']]); ctx.beginPath(); ctx.roundRect(mx - 13, my - 20, 26, 20, [2, 2, 6, 6]); ctx.fill(); ctx.fillStyle = '#7a4a26'; ctx.beginPath(); ctx.ellipse(mx, my - 19.6, 11, 1.7, 0, 0, TAU); ctx.fill()
                for (let i = 0; i < 3; i++) { ctx.strokeStyle = `rgb(150 140 130 / ${0.3 + 0.12 * Math.sin(t + i)})`; ctx.lineWidth = 1.8; ctx.lineCap = 'round'; ctx.beginPath(); for (let j = 0; j <= 8; j++) ctx.lineTo(mx - 6 + i * 6 + Math.sin(j * 0.8 - t * 1.6 + i * 2) * 2.6, my - 25 - j * 3.6); ctx.stroke() }
                // The cat, a loaf of ginger, breathing.
                const breath = info.still ? 0 : Math.sin(t * 1.5) * 1.1, fur = '#e2924a', dark = '#c4702c', tail = Math.sin(t * 0.9) * 5
                ctx.fillStyle = 'rgb(90 75 60 / 0.16)'; ctx.beginPath(); ctx.ellipse(x + 34, sill + 1, 66, 4, 0, 0, TAU); ctx.fill()
                ctx.strokeStyle = fur; ctx.lineWidth = 10; ctx.lineCap = 'round'; ctx.beginPath(); ctx.moveTo(x + 84, sill - 9); ctx.bezierCurveTo(x + 112, sill - 6, x + 108, sill + 20, x + 100 + tail, sill + 32); ctx.stroke(); ctx.strokeStyle = '#fbeedd'; ctx.beginPath(); ctx.moveTo(x + 101.4 + tail * 0.8, sill + 27); ctx.lineTo(x + 100 + tail, sill + 32); ctx.stroke()
                ctx.fillStyle = fur; ctx.beginPath(); ctx.moveTo(x - 18, sill); ctx.bezierCurveTo(x - 22, sill - 40, x + 14, sill - 50 - breath, x + 44, sill - 48 - breath); ctx.bezierCurveTo(x + 84, sill - 48 - breath, x + 98, sill - 20, x + 92, sill); ctx.fill()
                ctx.strokeStyle = dark; ctx.lineWidth = 3.4; for (const [sx, sy] of [[36, 47], [50, 47.6], [64, 45]]) { ctx.beginPath(); ctx.moveTo(x + sx, sill - sy - breath + 1); ctx.quadraticCurveTo(x + sx + 4, sill - sy + 8, x + sx + 2, sill - sy + 17); ctx.stroke() }
                ctx.fillStyle = fur; ctx.beginPath(); ctx.ellipse(x - 6, sill - 29, 23, 19, 0, 0, TAU); ctx.fill()
                for (const s of [-1, 1]) { ctx.fillStyle = fur; ctx.beginPath(); ctx.moveTo(x - 6 + s * 20, sill - 36); ctx.lineTo(x - 6 + s * 19 + (s < 0 ? Math.max(0, Math.sin(t * 0.7)) * 1.5 : 0), sill - 58); ctx.lineTo(x - 6 + s * 5, sill - 46); ctx.fill(); ctx.fillStyle = '#f4b8a0'; ctx.beginPath(); ctx.moveTo(x - 6 + s * 17, sill - 40); ctx.lineTo(x - 6 + s * 17, sill - 52); ctx.lineTo(x - 6 + s * 9, sill - 46); ctx.fill() }
                ctx.fillStyle = '#fbeedd'; ctx.beginPath(); ctx.ellipse(x - 6, sill - 21, 11, 8, 0, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.ellipse(x + 8, sill - 4, 11, 5, 0, 0, TAU); ctx.ellipse(x - 14, sill - 4, 9, 5, 0, 0, TAU); ctx.fill()
                ctx.strokeStyle = dark; ctx.lineWidth = 2.4; for (const dx of [-7, 0, 7]) { ctx.beginPath(); ctx.moveTo(x - 6 + dx, sill - 47); ctx.lineTo(x - 6 + dx * 0.8, sill - 40); ctx.stroke() }
                ctx.strokeStyle = '#4a2f1c'; ctx.lineWidth = 1.7; for (const s of [-1, 1]) { ctx.beginPath(); ctx.arc(x - 6 + s * 9.5, sill - 32, 4, 0.12 * Math.PI, 0.88 * Math.PI); ctx.stroke() }
                ctx.fillStyle = '#d8705c'; ctx.beginPath(); ctx.moveTo(x - 9, sill - 26); ctx.lineTo(x - 3, sill - 26); ctx.lineTo(x - 6, sill - 22.6); ctx.fill()
                ctx.lineWidth = 1.2; ctx.beginPath(); ctx.arc(x - 9, sill - 21.6, 3, 0, 0.8 * Math.PI); ctx.moveTo(x - 0.4, sill - 20); ctx.arc(x - 3, sill - 21.6, 3, 0.2 * Math.PI, Math.PI); ctx.stroke()
                ctx.strokeStyle = 'rgb(255 255 255 / 0.9)'; ctx.lineWidth = 0.9; for (const s of [-1, 1]) for (const dy of [-1.6, 1.4]) { ctx.beginPath(); ctx.moveTo(x - 6 + s * 9, sill - 22 + dy); ctx.lineTo(x - 6 + s * 27, sill - 23 + dy * 2.6); ctx.stroke() }
            },
        },
        // A plant on the sill. It grows while the router remembers, and wilts in the heat.
        dial: {
            fps: 15,
            height: 176,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const cx = info.w / 2, soil = 128, sway = info.still ? 0 : 1
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const grown = info.ram < 0 ? 0.6 : lerp(0.45, 1, clamp(info.ram / 100)), tired = info.temp > 0 ? clamp((info.temp - 68) / 22) : 0
                const stems = 7
                for (let i = 0; i < stems; i++) {
                    const side = (i / (stems - 1) - 0.5) * 2, tall = grown * lerp(104, 62, Math.abs(side)), lean = side * lerp(0.62, 1.15, tired) + Math.sin(t * 0.9 + i) * 0.03 * sway
                    const ex = cx + Math.sin(lean) * tall, ey = soil - Math.cos(lean) * tall + tired * 26
                    ctx.strokeStyle = css(mix(rgb('#4f9a5e'), rgb('#b8a04a'), tired)); ctx.lineWidth = 2; ctx.beginPath(); ctx.moveTo(cx + side * 6, soil); ctx.quadraticCurveTo(cx + side * 9, soil - tall * 0.6, ex, ey); ctx.stroke()
                    for (let j = 1; j <= 4; j++) for (const s of [-1, 1]) {
                        const f = j / 4.2, px = lerp(lerp(cx + side * 6, cx + side * 9, f), lerp(cx + side * 9, ex, f), f), py = lerp(lerp(soil, soil - tall * 0.6, f), lerp(soil - tall * 0.6, ey, f), f), long = lerp(11, 20, Math.sin(f * 2.6))
                        ctx.save(); ctx.translate(px, py); ctx.rotate(lean - Math.PI / 2 + s * (0.85 + tired * 0.7) + Math.sin(t * 1.2 + i + j) * 0.04 * sway)
                        ctx.fillStyle = css(mix(mix(rgb('#2f7d4c'), rgb('#7cc48a'), hash(i, j, s + 3)), rgb('#c8a850'), tired)); ctx.beginPath(); ctx.moveTo(0, 0); ctx.quadraticCurveTo(long * 0.5, -long * 0.34, long, 0); ctx.quadraticCurveTo(long * 0.5, long * 0.34, 0, 0); ctx.fill(); ctx.strokeStyle = 'rgb(255 255 255 / 0.28)'; ctx.lineWidth = 0.7; ctx.beginPath(); ctx.moveTo(1, 0); ctx.lineTo(long * 0.86, 0); ctx.stroke(); ctx.restore()
                    }
                }
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(pot([info.w, k].join(), () => sheet(info.w * k, 176 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = 'rgb(80 66 54 / 0.16)'; inner.beginPath(); inner.ellipse(cx + 8, 170, 44, 5, 0, 0, TAU); inner.fill()
                    inner.fillStyle = linear(inner, cx - 34, 0, cx + 34, 0, [[0, '#ffffff'], [0.45, '#f2ede4'], [1, '#cfc6b8']]); inner.beginPath(); inner.moveTo(cx - 32, soil); inner.lineTo(cx + 32, soil); inner.lineTo(cx + 25, 170); inner.quadraticCurveTo(cx, 173, cx - 25, 170); inner.fill()
                    inner.beginPath(); inner.roundRect(cx - 36, soil - 7, 72, 13, 3); inner.fill(); inner.fillStyle = 'rgb(90 74 60 / 0.14)'; inner.fillRect(cx - 32, soil + 6, 64, 2.4)
                    inner.fillStyle = '#6a4f38'; inner.beginPath(); inner.ellipse(cx, soil - 6, 30, 3, 0, 0, TAU); inner.fill()
                })), 0, 0)
            },
        },
    }
}
