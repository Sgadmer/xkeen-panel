import { clamp, css, dense, drawFlag, ease, fbm, glow, hash, keep, lerp, linear, open, ramp, random, sheet, TAU, tripTime, type Ctx, type Info, type Scene } from './kit'

// A foundry: a ladle pours, ingots cool on the rollers and leave with the
// stamp of the country. Everything in the theme has been hot once.

const HEAT: [number, string][] = [[0, '#fff8dc'], [0.12, '#ffe08a'], [0.3, '#ff9a34'], [0.52, '#e0481a'], [0.74, '#7a2a1c'], [1, '#4b5258']]

export default function steel(): Scene {
    const hall = keep<HTMLCanvasElement>(), river = keep<HTMLCanvasElement>(), face = keep<HTMLCanvasElement>()

    const spot = (info: Info) => {
        const x = info.phone ? info.w * 0.3 : lerp(info.left, info.right, 0.5)
        return { x, press: info.phone ? info.w - 52 : info.right - 70, lip: info.base * (info.phone ? 0.52 : 0.42), belt: info.base - 30 }
    }

    const paintHall = (info: Info, k: number) => sheet(info.w * k, info.h * k, ctx => {
        ctx.setTransform(k, 0, 0, k, 0, 0)
        const { w, base, phone } = info
        const { x, press, belt } = spot(info)
        ctx.fillStyle = linear(ctx, 0, 0, 0, base, [[0, '#0a0d10'], [0.6, '#151b20'], [1, '#1d242a']]); ctx.fillRect(0, 0, w, base)
        // Tall windows at the far end, daylight through dust.
        const pane = phone ? 84 : 128
        for (let i = -1; i < w / pane + 1; i++) {
            const px = i * pane + 16
            ctx.fillStyle = linear(ctx, 0, 0, 0, base * 0.8, [[0, 'rgb(130 165 190 / 0.34)'], [1, 'rgb(130 165 190 / 0.05)']]); ctx.fillRect(px, -4, pane * 0.62, base * 0.72)
            ctx.strokeStyle = '#0b0f12'; ctx.lineWidth = 2
            for (let j = 1; j < 4; j++) { ctx.beginPath(); ctx.moveTo(px + (j * pane * 0.62) / 4, 0); ctx.lineTo(px + (j * pane * 0.62) / 4, base * 0.72); ctx.stroke() }
            for (let y = 16; y < base * 0.72; y += 22) { ctx.beginPath(); ctx.moveTo(px, y); ctx.lineTo(px + pane * 0.62, y); ctx.stroke() }
            ctx.save(); ctx.globalAlpha = 0.5; ctx.fillStyle = linear(ctx, px, 0, px - 70, base, [[0, 'rgb(150 185 210 / 0.12)'], [1, 'rgb(150 185 210 / 0)']]); ctx.beginPath(); ctx.moveTo(px, 0); ctx.lineTo(px + pane * 0.62, 0); ctx.lineTo(px + pane * 0.3, base); ctx.lineTo(px - pane * 0.5, base); ctx.fill(); ctx.restore()
        }
        // Columns, a lattice girder and the crane rail.
        const lit = (cx: number) => clamp(1 - Math.abs(cx - x) / (phone ? 240 : 420))
        for (let i = 0; i < w / 190 + 1; i++) {
            const cx = (phone ? -30 : info.left - 60) + (i - 2) * 190
            ctx.fillStyle = '#0d1114'; ctx.fillRect(cx - 9, 0, 18, base)
            ctx.fillStyle = `rgb(255 140 60 / ${0.5 * lit(cx)})`; ctx.fillRect(cx < x ? cx + 6 : cx - 9, 0, 3, base)
            ctx.fillStyle = 'rgb(160 185 205 / 0.12)'; ctx.fillRect(cx - 9, 0, 1.4, base)
        }
        ctx.strokeStyle = '#0c1013'; ctx.lineWidth = 4; ctx.beginPath(); ctx.moveTo(0, 9); ctx.lineTo(w, 9); ctx.moveTo(0, 32); ctx.lineTo(w, 32); ctx.stroke(); ctx.lineWidth = 2.4
        ctx.beginPath(); for (let i = 0; i < w / 24; i++) { ctx.moveTo(i * 24, 9); ctx.lineTo(i * 24 + 12, 32); ctx.lineTo(i * 24 + 24, 9) } ctx.stroke()
        ctx.strokeStyle = 'rgb(170 195 215 / 0.2)'; ctx.lineWidth = 1; ctx.beginPath(); ctx.moveTo(0, 7); ctx.lineTo(w, 7); ctx.stroke()
        // Furnaces behind, their mouths half open.
        for (const [fx, s] of [[x - (phone ? 150 : 250), 0.8], [press + (phone ? 20 : 110), 1]] as const) {
            ctx.fillStyle = linear(ctx, fx - 46 * s, 0, fx + 46 * s, 0, [[0, '#0c1012'], [0.4, '#2b3238'], [1, '#0a0d0f']]); ctx.beginPath(); ctx.moveTo(fx - 46 * s, base); ctx.lineTo(fx - 40 * s, base - 92 * s); ctx.lineTo(fx - 18 * s, base - 120 * s); ctx.lineTo(fx + 18 * s, base - 120 * s); ctx.lineTo(fx + 40 * s, base - 92 * s); ctx.lineTo(fx + 46 * s, base); ctx.fill()
            for (const y of [86, 60, 34]) { ctx.fillStyle = 'rgb(0 0 0 / 0.5)'; ctx.fillRect(fx - 42 * s, base - y * s, 84 * s, 2.4) }
            glow(ctx, fx, base - 26 * s, 52 * s, [255, 130, 40], 0.55); ctx.fillStyle = '#ffb04a'; ctx.beginPath(); ctx.arc(fx, base - 24 * s, 9 * s, Math.PI, 0); ctx.fill()
        }
        // The rollers' bed and the press.
        ctx.fillStyle = '#0a0d0f'; ctx.fillRect(x - 40, belt + 12, press - x + 84, 6); for (let i = x - 30; i < press + 40; i += 46) ctx.fillRect(i, belt + 16, 6, 18)
        ctx.fillStyle = linear(ctx, press - 28, 0, press + 28, 0, [[0, '#39424a'], [0.3, '#7d8992'], [1, '#1f262b']]); ctx.fillRect(press - 30, belt - 74, 9, 90); ctx.fillRect(press + 21, belt - 74, 9, 90); ctx.fillRect(press - 34, belt - 86, 68, 18)
        for (let i = 0; i < 7; i++) { ctx.fillStyle = i % 2 ? '#12161a' : '#f2b41c'; ctx.beginPath(); ctx.moveTo(press - 32 + i * 9.4, belt - 82); ctx.lineTo(press - 25 + i * 9.4, belt - 82); ctx.lineTo(press - 29 + i * 9.4, belt - 72); ctx.lineTo(press - 36 + i * 9.4, belt - 72); ctx.fill() }
        // The floor joins the plates the page is laid on.
        ctx.fillStyle = linear(ctx, 0, base - 13, 0, base + 14, [[0, '#6d7880'], [0.12, '#39424a'], [0.8, '#20262b'], [1, '#0b0e10']]); ctx.fillRect(0, base - 13, w, 16)
        for (let i = 12; i < w; i += 44) { ctx.fillStyle = '#0c1012'; ctx.beginPath(); ctx.arc(i, base - 5, 3, 0, TAU); ctx.fill(); ctx.fillStyle = '#8f9aa3'; ctx.beginPath(); ctx.arc(i - 0.5, base - 5.6, 2, 0, TAU); ctx.fill() }
        const quiet = ctx.createRadialGradient(info.left + 130, 44, 0, info.left + 130, 44, phone ? 230 : 380)
        quiet.addColorStop(0, 'rgb(9 12 15 / 0.8)'); quiet.addColorStop(1, 'rgb(9 12 15 / 0)'); ctx.fillStyle = quiet; ctx.fillRect(0, 0, w, base - 14)
    })

    const chain = (ctx: Ctx, x: number, y0: number, y1: number) => { ctx.strokeStyle = '#4a545c'; ctx.lineWidth = 1.4; for (let y = y0, i = 0; y < y1; y += 5, i++) { ctx.beginPath(); ctx.ellipse(x, y + 2.5, i % 2 ? 0.8 : 2.2, 3.2, 0, 0, TAU); ctx.stroke() } }

    return {
        voice: (info, place) => {
            if (info.tone === 'bad') return 'Линия стоит.'
            if (info.tone === 'warn') return 'Один участок греется. Следим.'
            if (info.tone === 'idle') return 'Печь выходит на режим.'
            return [
                place ? `Плавка идёт. Отгрузка: ${place}.` : 'Плавка идёт. Отгрузка по плану.',
                'Каждой детали свой пресс.',
                'Цеха на связи. Заказ берёт самый быстрый.',
                'Сменный журнал. Записи не стирать.',
                'Пропуска проверены. Смена на местах.',
                'Этот груз идёт мимо проходной.',
                'Стучим молотком по швам. Звенит чисто.',
                'Дальше только в каске.',
            ][info.page] ?? ''
        },
        tile: () => ({
            size: 380,
            image: sheet(760, 760, ctx => {
                ctx.scale(2, 2)
                ctx.fillStyle = '#1b2025'; ctx.fillRect(0, 0, 380, 380)
                for (let y = 0; y < 380; y += 1) { ctx.fillStyle = `rgb(${hash(y, 1) > 0.5 ? '200 220 235' : '0 0 0'} / ${hash(y, 2) * 0.035})`; ctx.fillRect(0, y, 380, 1) }
                const seam = (x: number, y: number, w: number, h: number) => { ctx.fillStyle = 'rgb(0 0 0 / 0.55)'; ctx.fillRect(x, y, w, h); ctx.fillStyle = 'rgb(190 210 225 / 0.09)'; ctx.fillRect(x + (w < h ? w : 0), y + (w < h ? 0 : h), w < h ? 1 : w, w < h ? h : 1) }
                seam(0, 0, 380, 2); seam(0, 190, 380, 2); seam(96, 0, 2, 190); seam(286, 190, 2, 190)
                const bolt = (x: number, y: number) => { ctx.fillStyle = '#0d1013'; ctx.beginPath(); ctx.arc(x, y, 3.6, 0, TAU); ctx.fill(); ctx.fillStyle = '#4a545c'; ctx.beginPath(); ctx.arc(x - 0.5, y - 0.6, 2.6, 0, TAU); ctx.fill() }
                for (const [x, y] of [[84, 14], [110, 14], [84, 178], [110, 178], [274, 204], [300, 204], [274, 368], [300, 368]]) bolt(x, y)
                // Heat tint around the weld.
                for (const [x, y] of [[97, 96], [287, 286]]) { ctx.save(); ctx.translate(x, y); ctx.scale(0.24, 1); glow(ctx, 0, 0, 96, [120, 90, 160], 0.09); glow(ctx, 0, 0, 60, [190, 130, 70], 0.09); ctx.restore() }
            }),
        }),
        top: {
            fps: 30,
            extra: 8,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, base, phone } = info
                const { x, press, lip, belt } = spot(info)
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(hall([w, info.h, base, info.left, info.right, k].join(), () => paintHall(info, k)), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const stop = !open(info)
                const fire = 0.86 + 0.09 * Math.sin(t * 7) + 0.05 * Math.sin(t * 17)
                if (!stop) { glow(ctx, x, belt - 10, phone ? 150 : 240, [255, 130, 40], 0.36 * fire); glow(ctx, x, lip, 90, [255, 170, 70], 0.26 * fire) }
                // The ladle on its chains: a full bucket, tipped.
                const lx = x - 34, ly = lip - 8 + Math.sin(t * 0.7) * 0.8, tilt = stop ? 0 : 0.34
                chain(ctx, lx - 20, 32, ly - 26); chain(ctx, lx + 20, 32, ly - 26)
                ctx.fillStyle = '#20272c'; ctx.fillRect(lx - 34, 26, 68, 9); ctx.fillStyle = '#f2b41c'; ctx.fillRect(lx - 34, 33, 68, 2)
                ctx.strokeStyle = '#39424a'; ctx.lineWidth = 4; ctx.beginPath(); ctx.moveTo(lx - 24, ly); ctx.lineTo(lx - 24, ly - 27); ctx.lineTo(lx + 24, ly - 27); ctx.lineTo(lx + 24, ly); ctx.stroke()
                ctx.save(); ctx.translate(lx, ly); ctx.rotate(tilt)
                ctx.fillStyle = linear(ctx, -22, 0, 22, 0, [[0, '#12171a'], [0.35, '#5a656d'], [0.7, '#2a3238'], [1, '#6a3a1c']])
                ctx.beginPath(); ctx.moveTo(-22, -20); ctx.lineTo(24, -20); ctx.lineTo(31, -15); ctx.lineTo(18, 24); ctx.lineTo(-17, 24); ctx.closePath(); ctx.fill()
                ctx.fillStyle = 'rgb(0 0 0 / 0.4)'; ctx.fillRect(-21, -6, 42, 3); ctx.fillRect(-19, 10, 38, 3)
                ctx.fillStyle = `rgb(255 ${210 * fire} 110 / ${stop ? 0.35 : 1})`; ctx.beginPath(); ctx.ellipse(1, -20, 22, 3.4, 0, 0, TAU); ctx.fill()
                ctx.restore()

                const y0 = lip - 16, y1 = belt - 2
                if (!stop) {
                    // The stream: thicker at the lip, trembling, white inside.
                    for (const [wide, colour] of [[9, 'rgb(255 110 30 / 0.35)'], [5.4, 'rgb(255 170 60 / 0.9)'], [2.6, '#fff4cc']] as const) {
                        ctx.fillStyle = colour; ctx.beginPath()
                        for (let s = 0; s <= 1; s += 0.1) { const y = lerp(y0, y1, s); ctx.lineTo(x - wide * lerp(1, 0.55, s) / 2 + Math.sin(s * 9 - t * 16) * 0.7 + (1 - s) * (1 - s) * -4, y) }
                        for (let s = 1; s >= 0; s -= 0.1) { const y = lerp(y0, y1, s); ctx.lineTo(x + wide * lerp(1, 0.55, s) / 2 + Math.sin(s * 9 - t * 16 + 0.4) * 0.7 + (1 - s) * (1 - s) * -4, y) }
                        ctx.fill()
                    }
                }
                // Ingots on the rollers, each one cooler than the last.
                const trip = tripTime(info, 15, 8), step = phone ? 54 : 68, road = press + 60 - x, run = stop ? 0 : (t / trip) * road
                for (let i = x - 28; i < press + 44; i += 13) { ctx.save(); ctx.translate(i, belt + 10); ctx.rotate(run / 5); ctx.fillStyle = '#5b666e'; ctx.beginPath(); ctx.arc(0, 0, 5, 0, TAU); ctx.fill(); ctx.fillStyle = '#1b2125'; ctx.fillRect(-4.4, -0.8, 8.8, 1.6); ctx.restore() }
                for (let i = 0; i * step < road; i++) {
                    const s = (i * step + (run % step)) / road, ix = x + s * road
                    if (ix > press + 48) continue
                    const c = ramp(HEAT, stop ? 0.9 : Math.pow(s, 0.8)), hot = 1 - ease(s * 1.25)
                    if (hot > 0.02 && !stop) glow(ctx, ix, belt, 36, [255, 130, 40], 0.5 * hot)
                    ctx.fillStyle = css(c); ctx.beginPath(); ctx.moveTo(ix - 13, belt + 5); ctx.lineTo(ix - 10, belt - 7); ctx.lineTo(ix + 10, belt - 7); ctx.lineTo(ix + 13, belt + 5); ctx.closePath(); ctx.fill()
                    ctx.fillStyle = `rgb(255 255 255 / ${0.16 + hot * 0.4})`; ctx.fillRect(ix - 9.6, belt - 7, 19, 1.4)
                    ctx.fillStyle = 'rgb(0 0 0 / 0.28)'; ctx.fillRect(ix + 8, belt - 5.6, 3, 10)
                    if (ix > press) drawFlag(ctx, info.flag, ix, belt - 0.6, 9)
                }
                // The press comes down when an ingot stands under it.
                const under = stop ? 0.5 : (((run - (press - x)) % step) + step) % step / step
                const hit = stop ? 0 : clamp(1 - Math.min(under, 1 - under) * 9)
                ctx.fillStyle = '#98a4ad'; ctx.fillRect(press - 4, belt - 70, 8, 26 + hit * 30); ctx.fillStyle = linear(ctx, press - 17, 0, press + 17, 0, [[0, '#39424a'], [0.35, '#a8b4bd'], [1, '#2a3238']]); ctx.fillRect(press - 17, belt - 48 + hit * 34, 34, 8)
                drawFlag(ctx, info.flag, press, belt - 58 - 19, 16)
                if (hit > 0.75) for (let i = 0; i < 9; i++) { ctx.fillStyle = '#ffe9a8'; const a = Math.PI + (i / 8) * Math.PI, d = 14 + hash(i, Math.floor(t * 12)) * 16; ctx.fillRect(press + Math.cos(a) * d, belt - 4 + Math.sin(a) * d * 0.6, 2, 1.4) }

                // Sparks: thrown up, pulled down, bouncing once on the floor.
                if (!stop) for (let i = 0; i < (phone ? 44 : 90); i++) {
                    const life = (t * lerp(0.7, 1.3, hash(i, 1)) + hash(i, 2)) % 1, n = Math.floor(t * lerp(0.7, 1.3, hash(i, 1)) + hash(i, 2))
                    const vx = (hash(i, n, 3) - 0.46) * (phone ? 150 : 230), vy = lerp(40, 150, hash(i, n, 4))
                    let sy = y1 - vy * life + 230 * life * life
                    if (sy > base - 14) sy = base - 14 - Math.abs(sy - base + 14) * 0.3
                    const c = ramp(HEAT, life * 0.62), px = x + vx * life
                    ctx.strokeStyle = css(c, 1 - life * life); ctx.lineWidth = 1.3; ctx.beginPath(); ctx.moveTo(px, sy); ctx.lineTo(px - vx * 0.022, sy - (-vy + 460 * life) * 0.022); ctx.stroke()
                }
                for (let i = 0; i < 6; i++) { const a = (t * 0.09 + i / 6) % 1; glow(ctx, x + Math.sin(a * 5 + i) * 26 + a * 40, belt - 20 - a * base * 0.7, 14 + a * 46, [150, 130, 120], 0.12 * Math.sin(a * Math.PI)) }
                if (info.tone === 'bad' || info.tone === 'warn') { // The beacon turns.
                    const bx = lx, a = t * 3.4, colour = info.tone === 'bad' ? [255, 50, 30] as const : [255, 180, 40] as const
                    ctx.save(); ctx.globalCompositeOperation = 'lighter'
                    for (const side of [0, Math.PI]) { ctx.fillStyle = css([...colour], 0.13 * Math.abs(Math.cos(a))); ctx.beginPath(); ctx.moveTo(bx, 42); const reach = Math.cos(a + side) * w * 0.7; ctx.lineTo(bx + reach, 42 - 56); ctx.lineTo(bx + reach, 42 + 86); ctx.fill() }
                    ctx.restore(); glow(ctx, bx, 42, 26, [...colour], 0.9); ctx.fillStyle = '#fff'; ctx.fillRect(bx - 2.5, 39, 5, 6)
                }
            },
        },
        // The end of the hall: a channel of iron and a man who has worked here for thirty years.
        bottom: {
            fps: 20,
            height: 230,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 72 : 0, top = h - nav - 46
                const long = 900
                const crust = river([k].join(), () => sheet(long * k, 60 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = linear(inner, 0, 0, 0, 60, [[0, '#ffdf8a'], [0.25, '#ffa53a'], [0.7, '#e8561c'], [1, '#8a2410']]); inner.fillRect(0, 0, long, 60)
                    const next = random(12)
                    for (let i = 0; i < 150; i++) {
                        const x = next() * long, y = 4 + next() * 54, s = lerp(5, 22, next())
                        for (const shift of [0, -long, long]) {
                            inner.fillStyle = `rgb(60 16 8 / ${lerp(0.35, 0.8, next())})`; inner.beginPath()
                            for (let a = 0; a < 7; a++) inner.lineTo(x + shift + Math.cos((a / 7) * TAU) * s * lerp(0.6, 1.2, hash(i, a)), y + Math.sin((a / 7) * TAU) * s * 0.3 * lerp(0.6, 1.2, hash(i, a, 2)))
                            inner.fill()
                        }
                    }
                }))
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const fire = 0.88 + 0.08 * Math.sin(t * 5) + 0.04 * Math.sin(t * 13)
                ctx.fillStyle = linear(ctx, 0, 0, 0, top, [[0, 'rgb(255 110 30 / 0)'], [1, `rgb(255 110 30 / ${0.36 * fire})`]]); ctx.fillRect(0, 0, w, top)
                for (const [speed, y, high, alpha] of [[16, 0, 60, 1], [27, 14, 46, 0.45]] as const) { const shift = (t * speed) % long; ctx.globalAlpha = alpha; for (let x = -shift; x < w; x += long) ctx.drawImage(crust, x, top + y, long, high); ctx.globalAlpha = 1 }
                ctx.fillStyle = linear(ctx, 0, top - 9, 0, top + 5, [[0, '#6d7880'], [0.3, '#2b3238'], [1, '#0c0f11']]); ctx.fillRect(0, top - 9, w, 12)
                for (let i = 0; i < 26; i++) { const a = (t * lerp(0.2, 0.5, hash(i, 1)) + hash(i, 2)) % 1; ctx.fillStyle = css(ramp(HEAT, a * 0.7), 1 - a); ctx.fillRect(hash(i, 3) * w + Math.sin(a * 6 + i) * 12, top - a * 130, 1.8, 1.8) }
                // The founder with a long rod, dark against the glow.
                const x = phone ? w * 0.72 : info.right - 150, y = top - 8, sway = Math.sin(t * 1.1) * 0.05
                glow(ctx, x - 60, top + 6, 80, [255, 190, 90], 0.4 * fire)
                ctx.fillStyle = '#07090b'
                ctx.beginPath(); ctx.moveTo(x - 7, y); ctx.lineTo(x - 5, y - 34); ctx.lineTo(x + 1, y - 36); ctx.lineTo(x + 3, y - 34); ctx.lineTo(x + 8, y); ctx.lineTo(x + 14, y); ctx.lineTo(x + 11, y - 40); ctx.lineTo(x + 12, y - 62); ctx.quadraticCurveTo(x + 4, y - 72, x - 7, y - 64); ctx.lineTo(x - 11, y - 36); ctx.lineTo(x - 14, y); ctx.fill()
                ctx.beginPath(); ctx.arc(x - 1, y - 74, 7, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.arc(x - 1, y - 76, 9.4, Math.PI, 0); ctx.fill(); ctx.fillRect(x - 14, y - 77, 15, 2.4)
                ctx.save(); ctx.translate(x + 8, y - 50); ctx.rotate(sway)
                ctx.strokeStyle = '#07090b'; ctx.lineWidth = 6; ctx.lineCap = 'round'; ctx.beginPath(); ctx.moveTo(-10, -8); ctx.lineTo(-30, 8); ctx.moveTo(0, -8); ctx.lineTo(-14, 6); ctx.stroke()
                ctx.lineWidth = 2.6; ctx.beginPath(); ctx.moveTo(22, -14); ctx.lineTo(-92, 58); ctx.stroke()
                ctx.strokeStyle = '#ffb04a'; ctx.beginPath(); ctx.moveTo(-74, 46.6); ctx.lineTo(-92, 58); ctx.stroke()
                ctx.restore()
                ctx.strokeStyle = `rgb(255 150 70 / ${0.75 * fire})`; ctx.lineWidth = 1.4; ctx.beginPath(); ctx.moveTo(x - 14, y - 2); ctx.lineTo(x - 11, y - 36); ctx.lineTo(x - 7, y - 64); ctx.stroke()
            },
        },
        // The pyrometer: the real temperature of the router.
        dial: {
            fps: 20,
            height: 124,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w } = info
                const cx = w / 2, cy = 104, r = 88
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(face([w, k].join(), () => sheet(w * k, 124 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.fillStyle = linear(inner, 0, 0, 0, 120, [[0, '#5b666e'], [0.5, '#2f373d'], [1, '#1a1f23']]); inner.beginPath(); inner.arc(cx, cy, r + 9, Math.PI, 0); inner.lineTo(cx + r + 9, cy + 16); inner.lineTo(cx - r - 9, cy + 16); inner.fill()
                    inner.strokeStyle = 'rgb(255 255 255 / 0.35)'; inner.lineWidth = 1; inner.beginPath(); inner.arc(cx, cy, r + 8, Math.PI, 0); inner.stroke()
                    inner.fillStyle = '#0b0e10'; inner.beginPath(); inner.arc(cx, cy, r, Math.PI, 0); inner.lineTo(cx + r, cy + 8); inner.lineTo(cx - r, cy + 8); inner.fill()
                    for (let i = 0; i < 60; i++) { const a = Math.PI + (i / 60) * Math.PI; inner.strokeStyle = css(ramp([[0, '#4a7a94'], [0.5, '#c8b45a'], [0.75, '#ff8a2a'], [1, '#ff3a1a']], i / 60)); inner.lineWidth = 7; inner.beginPath(); inner.arc(cx, cy, r - 10, a, a + 0.036); inner.stroke() }
                    inner.strokeStyle = '#d5dde3'; inner.fillStyle = '#d5dde3'; inner.font = "400 9px 'XKP Russo', sans-serif"; inner.textAlign = 'center'
                    for (let i = 0; i <= 10; i++) { const a = Math.PI + (i / 10) * Math.PI, long = i % 2 ? 5 : 9; inner.lineWidth = i % 2 ? 1 : 1.8; inner.beginPath(); inner.moveTo(cx + Math.cos(a) * (r - 16), cy + Math.sin(a) * (r - 16)); inner.lineTo(cx + Math.cos(a) * (r - 16 - long), cy + Math.sin(a) * (r - 16 - long)); inner.stroke(); if (i % 2 === 0) inner.fillText(String(i * 10), cx + Math.cos(a) * (r - 36), cy + Math.sin(a) * (r - 36) + 3) }
                    inner.fillText('°C', cx, cy - 24)
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const value = info.temp < 0 ? 0 : info.temp, a = Math.PI + clamp(value / 100) * Math.PI + (info.still ? 0 : (fbm(t * 1.4, 2, 2, 6) - 0.5) * 0.03)
                ctx.strokeStyle = 'rgb(0 0 0 / 0.5)'; ctx.lineWidth = 4; ctx.beginPath(); ctx.moveTo(cx + 1, cy + 2); ctx.lineTo(cx + 1 + Math.cos(a) * (r - 20), cy + 2 + Math.sin(a) * (r - 20)); ctx.stroke()
                ctx.strokeStyle = '#ff8a1f'; ctx.lineWidth = 2.6; ctx.lineCap = 'round'; ctx.beginPath(); ctx.moveTo(cx - Math.cos(a) * 12, cy - Math.sin(a) * 12); ctx.lineTo(cx + Math.cos(a) * (r - 20), cy + Math.sin(a) * (r - 20)); ctx.stroke()
                ctx.fillStyle = linear(ctx, cx - 9, cy - 9, cx + 9, cy + 9, [[0, '#e8eef2'], [1, '#56616a']]); ctx.beginPath(); ctx.arc(cx, cy, 9, 0, TAU); ctx.fill()
                ctx.fillStyle = 'rgb(255 255 255 / 0.06)'; ctx.beginPath(); ctx.arc(cx, cy, r, Math.PI * 1.08, Math.PI * 1.56); ctx.lineTo(cx, cy); ctx.fill()
            },
        },
    }
}
