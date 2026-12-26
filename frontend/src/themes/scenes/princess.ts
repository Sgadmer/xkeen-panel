import { clamp, css, dense, drawFlag, ease, glow, hash, keep, lerp, linear, open, ramp, random, sheet, TAU, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'

// A kingdom in the clouds. The way out is a rainbow, the postman is a unicorn.

const BOW = ['#ff7eb0', '#ffae7e', '#ffe07e', '#98e2a4', '#86c8ff', '#bf9bff']
const PINK: RGB = [255, 126, 176]

const heart = (ctx: Ctx, x: number, y: number, s: number) => {
    ctx.beginPath(); ctx.moveTo(x, y + s * 0.9)
    ctx.bezierCurveTo(x - s * 1.5, y - s * 0.1, x - s * 0.8, y - s * 1.1, x, y - s * 0.35)
    ctx.bezierCurveTo(x + s * 0.8, y - s * 1.1, x + s * 1.5, y - s * 0.1, x, y + s * 0.9); ctx.fill()
}
const star = (ctx: Ctx, x: number, y: number, r: number, turn = 0) => {
    ctx.beginPath()
    for (let i = 0; i < 8; i++) { const a = turn + (i / 8) * TAU, d = i % 2 ? r * 0.26 : r; ctx[i ? 'lineTo' : 'moveTo'](x + Math.cos(a) * d, y + Math.sin(a) * d) }
    ctx.closePath(); ctx.fill()
}

function cloud(ctx: Ctx, x: number, y: number, s: number, colour = '#ffffff', shade = '#ffd9ec') {
    const puffs: [number, number, number][] = [[-1.5, 0.1, 0.55], [-0.85, -0.3, 0.75], [0, -0.55, 0.95], [0.85, -0.25, 0.78], [1.5, 0.12, 0.52]]
    ctx.fillStyle = shade
    ctx.beginPath(); for (const [dx, dy, r] of puffs) { ctx.moveTo(x + dx * s + r * s, y + dy * s + s * 0.1); ctx.arc(x + dx * s, y + dy * s + s * 0.1, r * s, 0, TAU) } ctx.rect(x - 1.55 * s, y, 3.1 * s, s * 0.72); ctx.fill()
    ctx.fillStyle = colour
    ctx.beginPath(); for (const [dx, dy, r] of puffs) { ctx.moveTo(x + dx * s + r * s * 0.94, y + dy * s); ctx.arc(x + dx * s, y + dy * s, r * s * 0.94, 0, TAU) } ctx.rect(x - 1.5 * s, y, 3 * s, s * 0.5); ctx.fill()
}

function smile(ctx: Ctx, x: number, y: number, s: number, t: number, asleep = false) {
    ctx.strokeStyle = ctx.fillStyle = '#8a4a78'; ctx.lineWidth = s * 0.13; ctx.lineCap = 'round'
    const blink = asleep || t % 4.2 < 0.16
    for (const side of [-1, 1]) { ctx.beginPath(); if (blink) { ctx.arc(x + side * s * 0.75, y - s * 0.1, s * 0.24, 0.15 * Math.PI, 0.85 * Math.PI); ctx.stroke() } else { ctx.arc(x + side * s * 0.75, y, s * 0.17, 0, TAU); ctx.fill() } }
    ctx.beginPath(); ctx.arc(x, y + s * 0.12, s * 0.26, 0.15 * Math.PI, 0.85 * Math.PI); ctx.stroke()
    ctx.fillStyle = 'rgb(255 130 175 / 0.55)'; for (const side of [-1, 1]) { ctx.beginPath(); ctx.ellipse(x + side * s * 1.2, y + s * 0.32, s * 0.27, s * 0.18, 0, 0, TAU); ctx.fill() }
}

/** A unicorn galloping to the right; `s` is the length of its body, `beat` the phase of the gallop. */
function unicorn(ctx: Ctx, x: number, y: number, s: number, beat: number, tilt: number, asleep = false) {
    const k = s / 60
    ctx.save(); ctx.translate(x, y); ctx.rotate(tilt); ctx.scale(k, k)
    const hop = asleep ? 0 : Math.sin(beat) * 3
    ctx.translate(0, hop)
    ctx.lineCap = ctx.lineJoin = 'round'
    const wave = (base: number, i: number) => Math.sin(beat * 0.9 - i * 0.5 + base) * 5
    // Tail
    BOW.slice(0, 5).forEach((colour, i) => { ctx.strokeStyle = colour; ctx.lineWidth = 6; ctx.beginPath(); ctx.moveTo(-25, -4 + i); ctx.bezierCurveTo(-42, -14 + i * 4 + wave(0, i), -52, -2 + i * 5 + wave(1, i), -64, -12 + i * 7 + wave(2, i)); ctx.stroke() })
    const leg = (hx: number, hy: number, phase: number, far: boolean) => {
        const a = asleep ? 1.35 : Math.sin(beat + phase) * 0.95, bend = asleep ? -2.4 : -Math.max(0, Math.cos(beat + phase)) * 1.25 - 0.15
        const kx = hx + Math.sin(a) * 15, ky = hy + Math.cos(a) * 15, fx = kx + Math.sin(a + bend) * 14, fy = ky + Math.cos(a + bend) * 14
        ctx.strokeStyle = far ? '#f0d4e6' : '#ffffff'; ctx.lineWidth = 6.6; ctx.beginPath(); ctx.moveTo(hx, hy); ctx.lineTo(kx, ky); ctx.lineTo(fx, fy); ctx.stroke()
        ctx.strokeStyle = far ? '#e0a03c' : '#ffc45a'; ctx.lineWidth = 7; ctx.beginPath(); ctx.moveTo(fx, fy); ctx.lineTo(fx + Math.sin(a + bend) * 1.6, fy + Math.cos(a + bend) * 1.6); ctx.stroke()
    }
    leg(16, 6, 0.6, true); leg(-17, 5, 2.4, true)
    // Body, neck, head
    ctx.fillStyle = '#ffffff'
    ctx.beginPath(); ctx.ellipse(0, 0, 27, 14.5, 0, 0, TAU); ctx.fill()
    ctx.beginPath(); ctx.moveTo(10, -10); ctx.bezierCurveTo(18, -20, 22, -32, 28, -40); ctx.lineTo(42, -30); ctx.bezierCurveTo(34, -20, 30, -6, 24, 8); ctx.closePath(); ctx.fill()
    ctx.save(); ctx.translate(38, -36); ctx.rotate(asleep ? 0.8 : 0.42 + Math.sin(beat) * 0.06)
    ctx.fillStyle = '#ffffff'; ctx.beginPath(); ctx.ellipse(0, 0, 13.5, 8.8, 0, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.ellipse(12, 1.8, 7, 6, 0, 0, TAU); ctx.fill()
    ctx.fillStyle = '#ffd3e6'; ctx.beginPath(); ctx.ellipse(14.4, 2.4, 4.4, 4.2, 0, 0, TAU); ctx.fill()
    ctx.fillStyle = '#ffffff'; ctx.beginPath(); ctx.moveTo(-9, -6); ctx.lineTo(-10, -17); ctx.lineTo(-2, -8.4); ctx.fill(); ctx.fillStyle = '#ffb8d4'; ctx.beginPath(); ctx.moveTo(-8, -8); ctx.lineTo(-9, -14); ctx.lineTo(-4.4, -8.8); ctx.fill()
    ctx.fillStyle = linear(ctx, 0, -8, 9, -30, [[0, '#ffb03c'], [1, '#fff3b8']]); ctx.beginPath(); ctx.moveTo(-1, -8); ctx.lineTo(9, -31); ctx.lineTo(6, -7); ctx.fill()
    ctx.strokeStyle = '#e8962c'; ctx.lineWidth = 1.1; for (const [a, b] of [[-12, 1], [-17, 2.6], [-22, 4.6]]) { ctx.beginPath(); ctx.moveTo(b, a); ctx.lineTo(b + 4, a - 1.6); ctx.stroke() }
    ctx.strokeStyle = ctx.fillStyle = '#5a1a4a'
    if (asleep) { ctx.lineWidth = 1.8; ctx.beginPath(); ctx.arc(2, -1, 3, 0.1, Math.PI - 0.1); ctx.stroke() } else { ctx.beginPath(); ctx.ellipse(2, -1.4, 2.3, 3, 0, 0, TAU); ctx.fill(); ctx.fillStyle = '#fff'; ctx.beginPath(); ctx.arc(2.8, -2.6, 0.95, 0, TAU); ctx.fill() }
    ctx.fillStyle = 'rgb(255 126 170 / 0.55)'; ctx.beginPath(); ctx.arc(4, 4.6, 2.7, 0, TAU); ctx.fill()
    ctx.restore()
    // Mane
    BOW.forEach((colour, i) => { ctx.strokeStyle = colour; ctx.lineWidth = 6.6; ctx.beginPath(); ctx.moveTo(33 - i * 3.2, -47 + i * 5.4); ctx.bezierCurveTo(22 - i * 3, -50 + i * 5 + wave(0, i) * 0.4, 14 - i * 3.4, -40 + i * 5 + wave(1, i) * 0.7, 2 - i * 3, -42 + i * 7 + wave(2, i)); ctx.stroke() })
    ctx.strokeStyle = BOW[0]; ctx.lineWidth = 5.4; ctx.beginPath(); ctx.moveTo(33, -47); ctx.quadraticCurveTo(41, -50, 43, -43); ctx.stroke()
    leg(18, 7, 0, false); leg(-15, 6, 1.8, false)
    // The mail bag
    ctx.strokeStyle = '#d8408c'; ctx.lineWidth = 2.6; ctx.beginPath(); ctx.moveTo(5, -13.6); ctx.quadraticCurveTo(-2, -2, 1, 8); ctx.stroke()
    ctx.fillStyle = '#ff6aa8'; ctx.beginPath(); ctx.roundRect(-9, 1, 16, 12, 3.4); ctx.fill(); ctx.fillStyle = '#fff'; heart(ctx, -1, 6.4, 2.9)
    ctx.restore()
}

function castle(ctx: Ctx, x: number, y: number, s: number) {
    const tower = (dx: number, w: number, h: number, roof: string, wall = '#fff4fb') => {
        const l = x + (dx - w / 2) * s, t = y - h * s
        ctx.fillStyle = linear(ctx, l, 0, l + w * s, 0, [[0, wall], [0.6, '#ffe0f0'], [1, '#f0b8d8']]); ctx.fillRect(l, t, w * s, h * s)
        ctx.fillStyle = '#f7a8cf'; ctx.fillRect(l - 1.6 * s, t, (w + 3.2) * s, 3 * s)
        ctx.fillStyle = linear(ctx, l, 0, l + w * s, 0, [[0, roof], [1, '#a94fc4']]); ctx.beginPath(); ctx.moveTo(l - 3 * s, t); ctx.quadraticCurveTo(l + (w / 2) * s - 1 * s, t - w * 0.7 * s, l + (w / 2) * s, t - w * 1.9 * s); ctx.quadraticCurveTo(l + (w / 2) * s + 1 * s, t - w * 0.7 * s, l + (w + 3) * s, t); ctx.fill()
        ctx.fillStyle = '#ffd86b'; ctx.beginPath(); ctx.arc(l + (w / 2) * s, t - w * 1.9 * s, 1.5 * s, 0, TAU); ctx.fill()
        ctx.fillStyle = '#8f5bd0'; ctx.beginPath(); ctx.arc(l + (w / 2) * s, t + 11 * s, 2.5 * s, Math.PI, 0); ctx.fillRect(l + (w / 2 - 2.5) * s, t + 11 * s, 5 * s, 5 * s); ctx.fill()
    }
    tower(-26, 13, 40, '#ff8ac0'); tower(26, 13, 44, '#ff8ac0'); tower(-13, 12, 56, '#c78bff'); tower(14, 12, 60, '#c78bff')
    ctx.fillStyle = linear(ctx, 0, y - 36 * s, 0, y, [[0, '#fff6fc'], [1, '#ffd6ea']]); ctx.fillRect(x - 21 * s, y - 34 * s, 42 * s, 34 * s)
    ctx.fillStyle = '#f7a8cf'; for (let i = 0; i < 6; i++) ctx.fillRect(x + (-21 + i * 7.6) * s, y - 38 * s, 4.4 * s, 5 * s)
    tower(0, 15, 72, '#ff6aa8')
    ctx.fillStyle = '#a94fc4'; ctx.beginPath(); ctx.arc(x, y - 12 * s, 7 * s, Math.PI, 0); ctx.fillRect(x - 7 * s, y - 12 * s, 14 * s, 12 * s); ctx.fill()
    ctx.fillStyle = '#ffd86b'; ctx.beginPath(); ctx.arc(x + 3.6 * s, y - 7 * s, 1.1 * s, 0, TAU); ctx.fill()
    ctx.fillStyle = '#ff7eb0'; heart(ctx, x, y - 25 * s, 3.4 * s)
}

export default function princess(): Scene {
    const sky = keep<HTMLCanvasElement>(), meadow = keep<HTMLCanvasElement>(), jar = keep<HTMLCanvasElement>()

    const road = (info: Info) => {
        const { phone, base } = info
        const x0 = phone ? 44 : info.left + 360, x1 = phone ? info.w - 66 : info.right - 104, foot = base - (phone ? 34 : 38)
        return { x0, x1: Math.max(x1, x0 + 120), foot, high: phone ? 62 : 96 }
    }
    const onBow = (info: Info, u: number) => {
        const { x0, x1, foot, high } = road(info), a = Math.PI * (1 - u)
        const rx = (x1 - x0) / 2
        return { x: (x0 + x1) / 2 + Math.cos(a) * rx, y: foot - Math.sin(a) * high, tilt: Math.atan2(-Math.cos(a) * high, Math.sin(a) * rx) }
    }

    const paintSky = (info: Info, k: number) => sheet(info.w * k, info.h * k, ctx => {
        ctx.setTransform(k, 0, 0, k, 0, 0)
        const { w, h, base, phone, hour } = info
        const at = hour / 24
        const top = ramp([[0, '#cdb8ff'], [0.25, '#ffd0d8'], [0.4, '#a8dcff'], [0.65, '#9ed4ff'], [0.8, '#ffc0dc'], [0.92, '#c4b0ff'], [1, '#cdb8ff']], at)
        const low = ramp([[0, '#ffd9f0'], [0.25, '#ffe9c8'], [0.4, '#ffe6f6'], [0.65, '#ffe0f2'], [0.8, '#ffe2b8'], [0.92, '#ffcfe8'], [1, '#ffd9f0']], at)
        ctx.fillStyle = linear(ctx, 0, 0, 0, base, [[0, css(top)], [1, css(low)]]); ctx.fillRect(0, 0, w, h)
        for (let i = 0; i < 9; i++) { const x = hash(i, 1) * w; ctx.save(); ctx.translate(x, base * hash(i, 2)); ctx.scale(2.6, 0.8); glow(ctx, 0, 0, lerp(50, 110, hash(i, 3)), i % 2 ? [255, 255, 255] : [255, 205, 232], 0.42); ctx.restore() }
        // The rainbow is a real bridge: from the home cloud to the castle.
        const { x0, x1, foot, high } = road(info), fine = info.tone !== 'bad'
        BOW.forEach((colour, i) => { ctx.strokeStyle = fine ? colour : '#d8cbe0'; ctx.globalAlpha = fine ? 0.92 : 0.5; ctx.lineWidth = (phone ? 5 : 7.4) + 0.6; ctx.beginPath(); ctx.ellipse((x0 + x1) / 2, foot, (x1 - x0) / 2 - (i + 0.5) * (phone ? 5 : 7.4), high - (i + 0.5) * (phone ? 5 : 7.4), 0, Math.PI, 0); ctx.stroke() })
        ctx.globalAlpha = 1
        // Home: a mushroom house on a cloud.
        const s = phone ? 0.62 : 0.86, hx = x0 - (phone ? 6 : 16), hy = foot + 4
        cloud(ctx, hx, foot + 18, phone ? 26 : 34)
        ctx.fillStyle = '#fff1dc'; ctx.beginPath(); ctx.roundRect(hx - 13 * s, hy - 26 * s, 26 * s, 26 * s, 6 * s); ctx.fill()
        ctx.fillStyle = '#ff6a96'; ctx.beginPath(); ctx.ellipse(hx, hy - 25 * s, 25 * s, 21 * s, 0, Math.PI, 0); ctx.fill(); ctx.fillStyle = '#ffffff'; for (const [dx, dy, r] of [[-13, -32, 3.6], [2, -39, 4.4], [14, -31, 3.2]]) { ctx.beginPath(); ctx.arc(hx + dx * s, hy + dy * s, r * s, 0, TAU); ctx.fill() }
        ctx.fillStyle = '#b06a3c'; ctx.beginPath(); ctx.roundRect(hx - 4 * s, hy - 14 * s, 8 * s, 14 * s, [4 * s, 4 * s, 0, 0]); ctx.fill(); ctx.fillStyle = '#8fd4ff'; ctx.beginPath(); ctx.arc(hx + 8 * s, hy - 15 * s, 3 * s, 0, TAU); ctx.fill()
        castle(ctx, x1 + (phone ? 10 : 22), foot + 6, phone ? 0.86 : 1.22)
        cloud(ctx, x1 + (phone ? 10 : 22), foot + 26, phone ? 30 : 42)
        // Clouds the page stands on.
        for (let i = -1; i < w / 92 + 1; i++) cloud(ctx, i * 92 + hash(i, 7) * 34, base + 4 + hash(i, 8) * 8, lerp(24, 40, hash(i, 9)))
        ctx.fillStyle = '#ffffff'; ctx.fillRect(0, base + 6, w, h - base)
        // …and melt into the page below.
        ctx.globalCompositeOperation = 'destination-in'; ctx.fillStyle = linear(ctx, 0, base + 16, 0, h, [[0, 'rgb(0 0 0 / 1)'], [1, 'rgb(0 0 0 / 0)']]); ctx.fillRect(0, 0, w, h)
    })

    return {
        pointer: 'dust',
        voice: (info, place) => {
            if (info.tone === 'bad') return 'Туча закрыла радугу. Единорог ждёт дома.'
            if (info.tone === 'warn') return 'На радуге скользко, скачем осторожнее.'
            if (info.tone === 'idle') return 'Единорог проснулся и умывается.'
            return [
                place ? `Единорог скачет в замок: ${place}. Все письма целы!` : 'Единорог в пути. Все письма целы!',
                'У каждой игрушки своя волшебная тропинка.',
                'Замков много, а сердечко выбирает самый быстрый.',
                'Дневничок с секретами. Никому не показывать!',
                'Все друзья в сборе.',
                'Сюда можно и без единорога.',
                'Доктор послушал сердечко. Стучит ровно.',
                'Осторожно, палочка волшебная. Она работает!',
            ][info.page] ?? ''
        },
        tile: () => ({
            size: 260,
            image: sheet(520, 520, ctx => {
                ctx.scale(2, 2)
                const next = random(8)
                for (let i = 0; i < 15; i++) {
                    const x = (i % 4) * 65 + 20 + next() * 24, y = Math.floor(i / 4) * 65 + 20 + next() * 24
                    ctx.fillStyle = i % 3 ? 'rgb(255 160 205 / 0.3)' : 'rgb(190 155 255 / 0.32)'
                    if (i % 2) heart(ctx, x, y, 4.4); else star(ctx, x, y, 7, 0.3)
                }
            }),
        }),
        top: {
            fps: 30,
            extra: 130,
            scale: () => Math.min(devicePixelRatio || 1, 2),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, base, phone } = info
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(sky([w, info.h, base, info.left, info.right, Math.floor(info.hour), info.tone === 'bad', k].join(), () => paintSky(info, k)), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                // The sun looks out and smiles; at night it sleeps.
                const night = info.hour > 21 || info.hour < 6
                const { x0, x1, foot, high } = road(info)
                const sx = phone ? w * 0.52 : (x0 + x1) / 2, sy = foot - high * 0.28, r = phone ? 17 : 25
                ctx.save(); ctx.translate(sx, sy); ctx.rotate(t * 0.12)
                ctx.fillStyle = 'rgb(255 214 110 / 0.75)'; for (let i = 0; i < 12; i++) { ctx.rotate(TAU / 12); ctx.beginPath(); ctx.moveTo(r * 1.12, -r * 0.16); ctx.lineTo(r * (1.45 + 0.08 * Math.sin(t * 3 + i)), 0); ctx.lineTo(r * 1.12, r * 0.16); ctx.fill() }
                ctx.restore()
                ctx.fillStyle = '#ffe28a'; ctx.beginPath(); ctx.arc(sx, sy, r, 0, TAU); ctx.fill(); smile(ctx, sx, sy - 1, r * 0.46, t, night)
                for (let i = 0; i < (phone ? 2 : 4); i++) { const x = ((hash(i, 21) * (w + 200) + t * (6 + i * 2)) % (w + 200)) - 100, y = base * (0.3 + (i % 3) * 0.13), s = phone ? 13 : 18; ctx.globalAlpha = 0.92; cloud(ctx, x, y, s); ctx.globalAlpha = 1; if (i % 2 === 0) smile(ctx, x, y - s * 0.24, s * 0.4, t + i, night) }
                // Flag on the great tower.
                const cx = x1 + (phone ? 10 : 22), cs = phone ? 0.86 : 1.22, fy = foot + 6 - (72 + 28.5) * cs
                ctx.strokeStyle = '#c78bff'; ctx.lineWidth = 1.4; ctx.beginPath(); ctx.moveTo(cx, fy); ctx.lineTo(cx, fy - 15 * cs); ctx.stroke()
                if (info.flag) drawFlag(ctx, info.flag, cx + 8.5 * cs, fy - 10.4 * cs + Math.sin(t * 4) * 0.7, 14 * cs); else { ctx.fillStyle = '#ff6aa8'; ctx.beginPath(); ctx.moveTo(cx, fy - 15 * cs); ctx.quadraticCurveTo(cx + 8, fy - 14 * cs + Math.sin(t * 5) * 2, cx + 15 * cs, fy - 9 * cs); ctx.lineTo(cx, fy - 5 * cs); ctx.fill() }

                const size = phone ? 30 : 46
                if (info.tone === 'bad') {
                    // A grey cloud on the road; the unicorn sleeps at home until it passes.
                    const x = (x0 + x1) / 2 + Math.sin(t * 0.4) * 14, y = foot - high * 0.86
                    cloud(ctx, x, y, phone ? 26 : 40, '#b9b2cc', '#9a92b4'); smile(ctx, x, y - 6, phone ? 9 : 13, t, true)
                    ctx.strokeStyle = 'rgb(110 150 220 / 0.7)'; ctx.lineWidth = 1.8; for (let i = 0; i < 16; i++) { const a = (t * 1.1 + hash(i, 5)) % 1, rx = x + (hash(i, 6) - 0.5) * (phone ? 80 : 120); ctx.beginPath(); ctx.moveTo(rx, y + 14 + a * 60); ctx.lineTo(rx - 2, y + 21 + a * 60); ctx.stroke() }
                    unicorn(ctx, x0 + (phone ? 34 : 58), foot + 3, size, 0, 0, true)
                    ctx.fillStyle = '#8b46d8'; ctx.font = "700 13px 'XKP Comfortaa', sans-serif"; for (let i = 0; i < 3; i++) { const a = (t * 0.4 + i / 3) % 1; ctx.globalAlpha = 1 - a; ctx.fillText('z', x0 + (phone ? 60 : 96) + a * 14, foot - 26 - a * 26) } ctx.globalAlpha = 1
                } else if (!open(info)) unicorn(ctx, x0 + (phone ? 34 : 58), foot - size * 0.42, size, Math.sin(t * 1.2) * 0.12, 0)
                else {
                    const trip = tripTime(info, 13, 6), phase = (t / trip) % 1.12, u = clamp(phase)
                    const p = onBow(info, lerp(0.05, 0.95, u))
                    // Stardust stays in the air where it ran.
                    for (let i = 1; i < 26; i++) { const back = u - i * 0.013; if (back < 0) break; const q = onBow(info, lerp(0.05, 0.95, back)); ctx.globalAlpha = (1 - i / 26) * 0.95; ctx.fillStyle = BOW[i % 6]; const wob = Math.sin(t * 5 + i * 2) * 5; if (i % 3) star(ctx, q.x - 6, q.y - size * 0.4 + wob, 5.4 * (1 - i / 34), t * 2 + i); else heart(ctx, q.x - 6, q.y - size * 0.5 + wob, 3.4) }
                    ctx.globalAlpha = phase > 1 ? clamp(1 - (phase - 1) / 0.06) : clamp(u / 0.03)
                    unicorn(ctx, p.x, p.y - size * 0.46, size, t * (tripTime(info, 9, 13)), p.tilt * 0.85)
                    ctx.globalAlpha = 1
                    if (phase > 1) { const b = (phase - 1) / 0.12; for (let i = 0; i < 18; i++) { const a = (i / 18) * TAU, d = ease(b) * (phone ? 44 : 70); ctx.globalAlpha = 1 - b; ctx.fillStyle = BOW[i % 6]; star(ctx, cx + Math.cos(a) * d, foot - 40 * cs + Math.sin(a) * d * 0.8, 6, a) } ctx.globalAlpha = 1 }
                }
                for (let i = 0; i < (phone ? 12 : 26); i++) { const p = 0.5 + 0.5 * Math.sin(t * lerp(1.2, 2.6, hash(i, 31)) + i * 3); ctx.globalAlpha = p; ctx.fillStyle = '#ffffff'; star(ctx, hash(i, 32) * w, hash(i, 33) * base * 0.86, 3 + p * 4, 0) }
                ctx.globalAlpha = 1
            },
        },
        // The end of the page is a sweet meadow, and a rabbit that never hurries.
        bottom: {
            fps: 24,
            height: 250,
            scale: () => Math.min(devicePixelRatio || 1, 2),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 70 : 0, floor = h - nav
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(meadow([w, h, info.right, k].join(), () => sheet(w * k, h * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    for (const [seed, y, colour, edge] of [[1, 128, '#e8d0ff', '#f4e6ff'], [2, 92, '#ffc4de', '#ffdcec'], [3, 54, '#b4ecc8', '#d4f7de']] as const) {
                        const line = (x: number) => floor - y - Math.sin(x * 0.006 + seed * 2) * 16 - Math.sin(x * 0.015 + seed) * 7
                        for (const [lift, paint] of [[0, edge], [5, colour]] as const) { inner.fillStyle = paint; inner.beginPath(); inner.moveTo(0, h); for (let x = 0; x <= w + 8; x += 8) inner.lineTo(x, line(x) + lift); inner.lineTo(w, h); inner.fill() }
                        if (seed === 2) for (let i = 0; i < w / 130; i++) { // Lollipop trees
                            const x = 50 + i * 130 + hash(i, 41) * 50, y0 = line(x) + 12, r = lerp(11, 18, hash(i, 42)), tall = r * 2.5
                            inner.strokeStyle = '#ffffff'; inner.lineWidth = 3.4; inner.beginPath(); inner.moveTo(x, y0); inner.lineTo(x, y0 - tall); inner.stroke()
                            for (let j = 0; j < 12; j++) { inner.fillStyle = j % 2 ? '#ffffff' : BOW[i % 6]; inner.beginPath(); inner.moveTo(x, y0 - tall); inner.arc(x, y0 - tall, r, (j / 12) * TAU, ((j + 1) / 12) * TAU); inner.fill() }
                            inner.strokeStyle = 'rgb(255 255 255 / 0.9)'; inner.lineWidth = 1.6; inner.beginPath(); inner.arc(x, y0 - tall, r, 0, TAU); inner.stroke()
                        }
                    }
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const line = (x: number) => floor - 54 - Math.sin(x * 0.006 + 6) * 16 - Math.sin(x * 0.015 + 3) * 7
                for (let i = 0; i < w / 26; i++) {
                    const x = i * 26 + hash(i, 51) * 18, y = line(x) + 14 + hash(i, 52) * 30, bend = Math.sin(t * 1.4 + i * 0.7) * 2.6, tall = lerp(9, 17, hash(i, 53))
                    ctx.strokeStyle = '#5cc48a'; ctx.lineWidth = 1.7; ctx.beginPath(); ctx.moveTo(x, y); ctx.quadraticCurveTo(x, y - tall * 0.6, x + bend, y - tall); ctx.stroke()
                    ctx.fillStyle = BOW[i % 6]; for (let j = 0; j < 5; j++) { const a = (j / 5) * TAU + i; ctx.beginPath(); ctx.arc(x + bend + Math.cos(a) * 2.7, y - tall + Math.sin(a) * 2.7, 2.2, 0, TAU); ctx.fill() }
                    ctx.fillStyle = '#fff2a8'; ctx.beginPath(); ctx.arc(x + bend, y - tall, 1.8, 0, TAU); ctx.fill()
                }
                // The rabbit: three hops, then it stops to look at you.
                const pace = t / 5.4, step = Math.floor(pace), move = clamp((pace % 1) / 0.45), room = (phone ? w : info.right - info.left) - 80
                const from = phone ? 40 : info.left + 40, spot = (n: number) => from + Math.abs(((n * 0.23) % 2) - 1) * room
                const x = lerp(spot(step), spot(step + 1), move), way = Math.sign(spot(step + 1) - spot(step)) || 1
                const jump = move < 1 ? Math.abs(Math.sin(move * Math.PI * 3)) * 15 : 0, y = line(x) + 16 - jump
                ctx.save(); ctx.translate(x, y); ctx.scale(way, 1)
                ctx.fillStyle = 'rgb(90 140 110 / 0.2)'; ctx.beginPath(); ctx.ellipse(0, jump + 1, 14, 3, 0, 0, TAU); ctx.fill()
                ctx.fillStyle = '#ffffff'; ctx.beginPath(); ctx.ellipse(-3, -10, 13, 10.5, 0, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.arc(-15, -12, 4.6, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.arc(9, -19, 8.4, 0, TAU); ctx.fill()
                const ear = move < 1 ? -0.7 : -0.08 + Math.sin(t * 3) * 0.05
                for (const dx of [5, 11]) { ctx.save(); ctx.translate(dx, -25); ctx.rotate(ear + (dx - 8) * 0.04); ctx.fillStyle = '#ffffff'; ctx.beginPath(); ctx.ellipse(0, -9, 3.4, 10, 0, 0, TAU); ctx.fill(); ctx.fillStyle = '#ffc0d8'; ctx.beginPath(); ctx.ellipse(0, -8.6, 1.7, 7, 0, 0, TAU); ctx.fill(); ctx.restore() }
                ctx.fillStyle = '#ffffff'; ctx.beginPath(); ctx.ellipse(-6, -1.6, 7, 3.4, 0, 0, TAU); ctx.ellipse(7, -1.6, 5, 3, 0, 0, TAU); ctx.fill()
                ctx.fillStyle = '#5a1a4a'; if (t % 3.7 > 0.14) { ctx.beginPath(); ctx.arc(11.6, -20, 1.5, 0, TAU); ctx.fill() } else ctx.fillRect(10, -20, 3.4, 1)
                ctx.fillStyle = '#ff8ab4'; ctx.beginPath(); ctx.arc(17, -17.4, 1.4, 0, TAU); ctx.fill(); ctx.fillStyle = css(PINK, 0.5); ctx.beginPath(); ctx.arc(11.4, -15.6, 2.2, 0, TAU); ctx.fill()
                ctx.restore()
                for (let i = 0; i < 4; i++) { const bx = (hash(i, 61) * w + t * 12 + Math.sin(t * 0.8 + i) * 40) % w, by = floor - 120 - Math.sin(t * 1.1 + i * 2) * 26 - i * 9, flap = Math.abs(Math.sin(t * 9 + i)); ctx.save(); ctx.translate(bx, by); ctx.rotate(0.3); ctx.fillStyle = BOW[(i * 2 + 5) % 6]; for (const side of [-1, 1]) { ctx.beginPath(); ctx.ellipse(side * 4.4 * flap, -2, 4.6 * flap + 0.4, 5.4, side * 0.4, 0, TAU); ctx.fill(); ctx.beginPath(); ctx.ellipse(side * 3.4 * flap, 3.6, 3.2 * flap + 0.3, 3.6, side * -0.3, 0, TAU); ctx.fill() } ctx.fillStyle = '#8a4a78'; ctx.fillRect(-0.7, -5, 1.4, 11); ctx.restore() }
            },
        },
        // A jar of caught stars: as full as the router's memory.
        dial: {
            fps: 24,
            height: 150,
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const cx = info.w / 2, top = 36, low = 142, r = 46
                const body = new Path2D(); body.roundRect(cx - r, top, r * 2, low - top, [20, 20, 26, 26])
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.fillStyle = 'rgb(255 255 255 / 0.55)'; ctx.fill(body)
                ctx.save(); ctx.clip(body)
                const fill = info.ram < 0 ? 0.4 : clamp(info.ram / 100, 0.08, 1), level = lerp(low, top + 12, fill)
                glow(ctx, cx, low - 26, 70, [255, 205, 110], 0.5 + 0.1 * Math.sin(t * 2))
                const count = Math.round(8 + fill * 44)
                for (let i = 0; i < count; i++) {
                    const x = cx - r + 9 + hash(i, 1) * (r * 2 - 18) + Math.sin(t * 0.8 + i) * 1.8, y = lerp(low - 7, level, (i + hash(i, 2)) / count) + Math.sin(t * 1.3 + i * 1.7) * 2.4
                    ctx.globalAlpha = 0.75 + 0.25 * Math.sin(t * 2.4 + i * 2); ctx.fillStyle = i % 4 === 3 ? '#ff7eb0' : BOW[(i * 5) % 6]
                    if (i % 4 === 3) heart(ctx, x, y, 4.6); else star(ctx, x, y, lerp(6, 9.5, hash(i, 3)), Math.sin(t * 0.7 + i) * 0.5 + i)
                }
                ctx.globalAlpha = 1; ctx.restore()
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.drawImage(jar([info.w, k].join(), () => sheet(info.w * k, 150 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    inner.strokeStyle = '#f7a8cf'; inner.lineWidth = 3; inner.stroke(body)
                    inner.strokeStyle = 'rgb(255 255 255 / 0.95)'; inner.lineWidth = 5; inner.lineCap = 'round'; inner.beginPath(); inner.moveTo(cx - r + 11, top + 24); inner.lineTo(cx - r + 11, low - 40); inner.stroke()
                    inner.fillStyle = linear(inner, 0, 18, 0, 38, [[0, '#ffd0e4'], [1, '#ff8ebc']]); inner.beginPath(); inner.roundRect(cx - 36, 18, 72, 20, 7); inner.fill()
                    inner.fillStyle = '#c78bff'; inner.beginPath(); inner.moveTo(cx, 38); inner.bezierCurveTo(cx - 26, 22, cx - 30, 52, cx, 41); inner.bezierCurveTo(cx + 30, 52, cx + 26, 22, cx, 38); inner.fill(); inner.beginPath(); inner.moveTo(cx - 2, 41); inner.lineTo(cx - 13, 60); inner.lineTo(cx - 5, 56); inner.lineTo(cx, 42); inner.lineTo(cx + 5, 56); inner.lineTo(cx + 13, 60); inner.lineTo(cx + 2, 41); inner.fill(); inner.fillStyle = '#e0bcff'; inner.beginPath(); inner.arc(cx, 40, 4.6, 0, TAU); inner.fill()
                })), 0, 0)
            },
        },
    }
}
