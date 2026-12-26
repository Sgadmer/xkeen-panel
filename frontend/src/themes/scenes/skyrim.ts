import { clamp, css, dense, ease, fbm, glow, hash, keep, lerp, linear, mix, random, rgb, sheet, TAU, type Ctx, type Info, type Scene } from './kit'

// The night sky as a map of the panel: every section is a constellation in a
// nebula of its own colour, and the camera glides from one to the next.

type Point = [number, number]
type Sign = { art: string; stars: Point[]; lines: [number, number][]; hue: [string, string, string] }

// Drawn in a box from -100 to 100.
const SIGNS: Sign[] = [
    { // Shield: the main page
        hue: ['#04222f', '#1a8296', '#a8f0e6'],
        art: 'M0-98C28-84 56-80 82-82C86-8 58 60 0 98C-58 60-86-8-82-82C-56-80-28-84 0-98ZM0-76C22-66 44-62 64-62C66-6 44 46 0 76C-44 46-66-6-64-62C-44-62-22-66 0-76ZM-22-6A22 22 0 1 0 22-6A22 22 0 1 0-22-6M-9-6A9 9 0 1 0 9-6A9 9 0 1 0-9-6M0-76V-28M0 16V76M-62-34L-20-14M62-34L20-14M-48 28L-17 8M48 28L17 8',
        stars: [[0, -98], [82, -82], [70, 4], [44, 58], [0, 98], [-44, 58], [-70, 4], [-82, -82], [0, -6]],
        lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [6, 7], [7, 0], [8, 0], [8, 4]],
    },
    { // Scales: services
        hue: ['#0e1236', '#4553b4', '#c0ccff'],
        art: 'M0-92V78M-44 90H44M-30 82H30M-86-58C-50-72-20-66 0-60C20-66 50-72 86-58M-7-92A7 7 0 1 0 7-92A7 7 0 1 0-7-92M-86-58L-108 20M-86-58L-62 20M86-58L62 4M86-58L108 4M-114 20C-108 48-62 48-56 20ZM56 4C62 32 108 32 114 4ZM-98 14C-94 4-86 2-84 12C-80 2-72 4-72 14M-12 78L-6 40H6L12 78',
        stars: [[0, -92], [-86, -58], [86, -58], [-110, 20], [-60, 20], [60, 4], [110, 4], [0, -20], [0, 78], [-44, 90], [44, 90]],
        lines: [[1, 0], [0, 2], [1, 3], [1, 4], [3, 4], [2, 5], [2, 6], [5, 6], [0, 7], [7, 8], [8, 9], [8, 10]],
    },
    { // Longship: servers
        hue: ['#042338', '#1f86ba', '#b8f0ff'],
        art: 'M-104-30C-118-52-96-70-86-54C-82-46-90-40-94-46C-96-4-70 44 0 46C70 44 92 0 98-54C100-74 84-84 74-74C66-66 76-56 82-62M-92-10C-60 16 60 16 92-14M-86 8C-56 30 56 30 86 6M0 46V-96M-54-82C-20-72 20-72 54-82L48 0C18 12-18 12-48 0ZM-28-77L-25 5M28-77L25 5M0-96L22-102L0-108M-62 26L-80 66M-34 34L-46 76M-6 38L-10 80M22 37L26 78M50 32L62 72M-112 66C-96 56-84 76-68 66C-52 56-40 76-24 66C-8 56 4 76 20 66C36 56 48 76 64 66C80 56 92 76 108 66',
        stars: [[-94, -54], [-92, -8], [-50, 36], [0, 46], [52, 34], [92, -10], [88, -72], [0, -96], [-54, -82], [54, -82], [48, 0], [-48, 0]],
        lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [3, 7], [7, 8], [7, 9], [9, 10], [8, 11], [11, 10]],
    },
    { // Raven: the journal
        hue: ['#1c0c30', '#8046a4', '#ecc4ff'],
        art: 'M100-34L66-46C54-62 30-60 20-42C6-34-4-30-14-22L-52-100C-60-70-60-56-54-38C-68-48-76-58-82-72C-84-46-74-22-56-4C-74-8-86-14-98-24C-94 2-70 22-42 28L-104 66L-66 62L-88 86L-50 72L-52 94C-20 82 30 60 50 22C62 6 66-14 66-28L100-34ZM54-44A4 4 0 1 0 46-44A4 4 0 1 0 54-44M-14-22C-2-4 4 14 2 34M-34-12C-20 4-14 22-18 44M14 70L18 94M-4 78L-2 100',
        stars: [[100, -34], [46, -56], [20, -42], [-14, -22], [-52, -100], [-82, -72], [-98, -24], [-42, 28], [-104, 66], [-50, 80], [50, 22]],
        lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [6, 7], [7, 8], [8, 9], [9, 10], [10, 0], [7, 3]],
    },
    { // Horned helm: devices
        hue: ['#300a0c', '#b04430', '#ffc8a4'],
        art: 'M-58 16C-64-76 64-76 58 16L46 16L38 74L12 96L14 24C6 16-6 16-14 24L-12 96L-38 74L-46 16ZM-58 0C-104-6-112-58-84-104C-86-66-74-44-52-38M58 0C104-6 112-58 84-104C86-66 74-44 52-38M0-54V20M-46-4C-20-14 20-14 46-4M-34 30C-28 22-20 22-14 30M34 30C28 22 20 22 14 30M-30-38C-20-20-20-14-20-10M30-38C20-20 20-14 20-10',
        stars: [[-84, -104], [-98, -40], [-58, 0], [-38, 74], [-12, 96], [0, 20], [12, 96], [38, 74], [58, 0], [98, -40], [84, -104], [0, -54]],
        lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [6, 7], [7, 8], [8, 9], [9, 10], [2, 11], [11, 8]],
    },
    { // Key: exclusions
        hue: ['#291703', '#b07a2a', '#ffe6ac'],
        art: 'M-52 52A34 34 0 1 1-28 28L70-70L84-56M-28 28L-36 36M52-52L70-34L58-22L40-40M28-28L40-16L28-4L16-16M-58 58A20 20 0 1 1-78 38A20 20 0 1 1-58 58M-84 84L-96 96M70-70L82-82M-20 20L-12 28M-10 10L-2 18',
        stars: [[82, -82], [84, -56], [70, -34], [40, -40], [28, -4], [0, 0], [-28, 28], [-44, 62], [-78, 70], [-86, 40], [-58, 18]],
        lines: [[0, 3], [0, 1], [3, 2], [3, 5], [5, 4], [5, 6], [6, 7], [7, 8], [8, 9], [9, 10], [10, 6]],
    },
    { // Eye: diagnostics
        hue: ['#06230f', '#3e9656', '#d2f8bc'],
        art: 'M-104 0C-60-56 60-56 104 0C60 56-60 56-104 0ZM-34 0A34 34 0 1 0 34 0A34 34 0 1 0-34 0M-13 0A13 13 0 1 0 13 0A13 13 0 1 0-13 0M0-34V-13M0 34V13M-34 0H-13M34 0H13M-24-24L-9-9M24-24L9-9M-24 24L-9 9M24 24L9 9M-88-40L-104-62M-50-58L-60-86M0-66V-98M50-58L60-86M88-40L104-62M-60 56C-40 78-46 92-58 96M0 60C10 78 6 92 0 100',
        stars: [[-104, 0], [-50, -40], [0, -48], [50, -40], [104, 0], [50, 40], [0, 48], [-50, 40], [0, 0], [0, -98]],
        lines: [[0, 1], [1, 2], [2, 3], [3, 4], [4, 5], [5, 6], [6, 7], [7, 0], [8, 2], [2, 9]],
    },
    { // Hammer and anvil: settings
        hue: ['#2e0f03', '#c05c1e', '#ffd89a'],
        art: 'M-20-92L56-56L40-22L-36-58ZM-20-92L-34-88L-46-64L-36-58M2-40L-32 32L-46 26L-12-46M-92 28H92L78 52C50 54 34 60 30 72L46 96H-46L-30 72C-34 60-46 54-92 44ZM-92 28V44M-24 78H24M60 8L78-8M44 4L50-16M72 18L94 10M-4-70L20-58M4-52L12-48',
        stars: [[-20, -92], [56, -56], [40, -22], [-40, -60], [-6, -44], [-38, 28], [-92, 28], [92, 28], [30, 72], [46, 96], [-46, 96], [-30, 72]],
        lines: [[0, 1], [1, 2], [2, 4], [4, 3], [3, 0], [4, 5], [5, 6], [5, 7], [7, 8], [8, 9], [9, 10], [10, 11], [11, 6]],
    },
]

const RUNES = ['M0-9V9M0-9L7-3L0 2M0 2L7 9', 'M-5-9V9M-5-9L5-3V9', 'M0-9V9M-6-3L0-9L6-3', 'M-5-9V9M-5-7L5 0M-5 0L5 7', 'M-5 9V-9L5 9V-9', 'M-6-9L6 9M6-9L-6 9', 'M0-9V9M-6-9L0-3L6-9', 'M-5-9V9M5-9V9M-5-9L5 0M5-9L-5 0']

function nebula(sign: Sign, seed: number, wide: boolean) {
    const w = wide ? 340 : 170, h = wide ? 220 : 300
    const [deep, mid, high] = sign.hue.map(rgb)
    return sheet(w, h, ctx => {
        const image = ctx.createImageData(w, h)
        const size = 150
        for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
            const u = x / size + seed * 9.7, v = y / size + seed * 3.1
            const a = fbm(u * 1.7, v * 1.7, 3, 1), b = fbm(u * 1.7 + 5.2, v * 1.7 + 1.3, 3, 2)
            const cloud = fbm(u * 2.1 + a * 2.6, v * 2.1 + b * 2.6, 4, 3)
            const thread = 1 - Math.abs(2 * fbm(u * 3.1 + b * 2.2, v * 3.1 + a * 1.8, 3, 7) - 1)
            const mass = ease((cloud - 0.36) / 0.36)
            const fade = lerp(1, 0.5, y / h)
            const bright = mass * fade
            const rim = Math.pow(thread, 6) * mass * fade
            let c = mix([3, 5, 9], deep, 0.55 + mass * 0.45)
            c = mix(c, mid, bright * 0.76)
            c = mix(c, high, clamp(rim * 0.62 + Math.pow(bright, 5) * 0.42))
            const i = (y * w + x) * 4
            image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255
        }
        ctx.putImageData(image, 0, 0)
    })
}

// A dragon seen from below, flying to the right; `beat` folds and spreads the wings.
function dragon(ctx: Ctx, x: number, y: number, size: number, beat: number, colour: string, turn = 1, bank = 0) {
    const spread = 0.8 + Math.sin(beat) * 0.24
    ctx.save()
    ctx.translate(x, y - Math.sin(beat) * size * 0.05)
    ctx.scale(size * turn, size)
    ctx.rotate(bank)
    ctx.fillStyle = colour
    for (const side of [-1, 1]) {
        const s = spread * side * (side > 0 ? 0.86 : 1), sweep = (1 - spread) * 0.34
        ctx.beginPath()
        ctx.moveTo(0.26, 0.02 * side)
        ctx.quadraticCurveTo(0.38, 0.3 * s, 0.27, 0.54 * s)
        ctx.quadraticCurveTo(0.2, 0.82 * s, -0.06 - sweep, 1.06 * s)
        ctx.quadraticCurveTo(-0.02 - sweep, 0.78 * s, -0.16 - sweep, 0.64 * s)
        ctx.quadraticCurveTo(-0.28 - sweep, 0.72 * s, -0.42 - sweep, 0.8 * s)
        ctx.quadraticCurveTo(-0.32 - sweep, 0.56 * s, -0.36 - sweep, 0.42 * s)
        ctx.quadraticCurveTo(-0.46, 0.44 * s, -0.58, 0.46 * s)
        ctx.quadraticCurveTo(-0.42, 0.26 * s, -0.2, 0.06 * side)
        ctx.closePath()
        ctx.fill()
        // A hind leg tucked under the tail.
        ctx.beginPath(); ctx.moveTo(-0.16, 0.04 * side); ctx.lineTo(-0.4, 0.15 * side); ctx.lineTo(-0.34, 0.06 * side); ctx.closePath(); ctx.fill()
    }
    const sway = Math.sin(beat * 0.5) * 0.06
    ctx.beginPath()
    // Head with horns, a long neck, the body, a tail with a blade.
    ctx.moveTo(1.06, 0); ctx.lineTo(0.94, -0.045); ctx.lineTo(0.8, -0.13); ctx.lineTo(0.83, -0.045)
    ctx.quadraticCurveTo(0.62, -0.035, 0.42, -0.075); ctx.quadraticCurveTo(0.16, -0.12, -0.14, -0.06)
    ctx.quadraticCurveTo(-0.6, -0.02 + sway, -1.08, -0.02 + sway * 2)
    ctx.lineTo(-1.2, -0.1 + sway * 2); ctx.lineTo(-1.34, 0.005 + sway * 2); ctx.lineTo(-1.2, 0.09 + sway * 2)
    ctx.lineTo(-1.08, 0.02 + sway * 2)
    ctx.quadraticCurveTo(-0.6, 0.045 + sway, -0.14, 0.06); ctx.quadraticCurveTo(0.16, 0.12, 0.42, 0.075); ctx.quadraticCurveTo(0.62, 0.035, 0.83, 0.045)
    ctx.lineTo(0.8, 0.13); ctx.lineTo(0.94, 0.045)
    ctx.closePath()
    ctx.fill()
    ctx.restore()
}

function ridge(w: number, h: number, seed: number, low: number, tall: number, step: number) {
    const next = random(seed)
    const points: Point[] = []
    let up = next() > 0.5
    for (let x = -step; x < w + step * 2; x += step * lerp(0.6, 1.35, next())) { points.push([x, h - low - tall * (up ? lerp(0.55, 1, next()) : lerp(0, 0.3, next()))]); up = !up }
    const line: Point[] = []
    for (let i = 1; i < points.length; i++) {
        const [x1, y1] = points[i - 1], [x2, y2] = points[i]
        line.push(points[i - 1])
        for (let k = 1; k < 6; k++) line.push([lerp(x1, x2, k / 6), lerp(y1, y2, k / 6) + (next() - 0.5) * Math.abs(y2 - y1) * 0.2])
    }
    return { points, line }
}

export default function skyrim(): Scene {
    const skies = new Map<string, HTMLCanvasElement>()
    const land = keep<HTMLCanvasElement>()
    const stone = keep<HTMLCanvasElement>()
    const arts = SIGNS.map(() => keep<HTMLCanvasElement>())
    const paths = SIGNS.map(sign => new Path2D(sign.art))
    let shown = 0, from = 0

    const sky = (page: number, info: Info) => {
        const id = page + (info.phone ? 'p' : 'w')
        let image = skies.get(id)
        if (!image) skies.set(id, image = nebula(SIGNS[page] ?? SIGNS[0], page + 1, !info.phone))
        return image
    }
    // Where the camera looks now: between the section it left and the one it goes to.
    const track = (info: Info) => { if (info.page !== shown) { from = shown; shown = info.page } }
    const glide = (since: number) => lerp(from, shown, ease(since / 1.5))

    const sign = (ctx: Ctx, index: number, x: number, y: number, size: number, alpha: number, t: number, drawn: number, ratio: number) => {
        const { stars, lines, hue } = SIGNS[index]
        const light = rgb(hue[2])
        const k = size / 100
        const image = arts[index]([size, ratio].join(), () => sheet(size * 3 * ratio, size * 3 * ratio, inner => {
            inner.setTransform(k * ratio, 0, 0, k * ratio, size * 1.5 * ratio, size * 1.5 * ratio)
            inner.lineJoin = inner.lineCap = 'round'
            inner.strokeStyle = css(light, 0.16); inner.lineWidth = 9; inner.stroke(paths[index])
            inner.strokeStyle = css(light, 0.24); inner.lineWidth = 4.5; inner.stroke(paths[index])
            inner.strokeStyle = css(mix(light, [255, 255, 255], 0.35), 0.9); inner.lineWidth = 1.3; inner.stroke(paths[index])
        }))
        ctx.globalAlpha = alpha * 0.62 * (0.92 + 0.08 * Math.sin(t * 1.3))
        ctx.drawImage(image, x - size * 1.5, y - size * 1.5, size * 3, size * 3)
        ctx.globalAlpha = alpha
        ctx.lineWidth = 1.2
        ctx.strokeStyle = 'rgb(232 246 255 / 0.85)'
        ctx.beginPath()
        lines.forEach(([a, b], i) => {
            const part = clamp(drawn * lines.length - i)
            if (!part) return
            const [x1, y1] = stars[a], [x2, y2] = stars[b]
            ctx.moveTo(x + x1 * k, y + y1 * k)
            ctx.lineTo(x + lerp(x1, x2, part) * k, y + lerp(y1, y2, part) * k)
        })
        ctx.stroke()
        stars.forEach(([sx, sy], i) => {
            const pulse = 0.75 + 0.25 * Math.sin(t * (1.1 + hash(i, index) * 1.6) + i * 2)
            const px = x + sx * k, py = y + sy * k, r = (i % 3 ? 7 : 10) * pulse
            glow(ctx, px, py, r, mix(light, [255, 255, 255], 0.5), 0.9 * alpha)
            ctx.fillStyle = '#ffffff'
            ctx.beginPath(); ctx.arc(px, py, i % 3 ? 1.3 : 1.9, 0, TAU); ctx.fill()
            if (i % 3 === 0) { ctx.fillStyle = `rgb(255 255 255 / ${0.55 * pulse})`; ctx.fillRect(px - r, py - 0.4, r * 2, 0.8); ctx.fillRect(px - 0.4, py - r, 0.8, r * 2) }
        })
        ctx.globalAlpha = 1
    }

    return {
        voice: (info, place) => {
            if (info.tone === 'bad') return 'Дракон над перевалом. Этим путём не пройти.'
            if (info.tone === 'warn') return 'На одной из троп неспокойно.'
            if (info.tone === 'idle') return 'Дозорный ещё не вернулся с вестями.'
            return [
                place ? `Щит держит. Дорога свободна: ${place}.` : 'Щит держит. Дорога свободна.',
                'У каждого ремесла своя тропа через горы.',
                'Ладьи у причала. Уйдёт та, что быстрее.',
                'Вороны видели всех, кто прошёл сегодня.',
                'Под этим шлемом весь ваш отряд.',
                'Ключ от тропы, что идёт мимо стражи.',
                'Око не спит. Оно видит, где рвётся путь.',
                'Куйте, пока горячо. И помните, каким был меч.',
            ][info.page] ?? ''
        },
        back: {
            fps: 30,
            scale: info => (info.phone ? 1 : 0.9),
            draw(ctx, info, _t, since) {
                const k = dense(ctx, info)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const { w, h } = info
                track(info)
                const go = info.still ? 1 : ease(since / 1.5)
                const way = Math.sign(shown - from) || 1
                ctx.imageSmoothingQuality = 'high'
                const place = (page: number, shift: number, alpha: number) => {
                    const image = sky(page, info)
                    const zoom = Math.max((w * 1.3) / image.width, h / image.height)
                    ctx.globalAlpha = alpha
                    ctx.drawImage(image, (w - image.width * zoom) / 2 + shift, 0, image.width * zoom, image.height * zoom)
                }
                if (go < 1) place(from, -way * go * w * 0.14, 1)
                place(shown, way * (1 - go) * w * 0.14, go)
                ctx.globalAlpha = 1
                // Far stars run faster than the cloud: this gives the sky its depth.
                const camera = info.still ? shown : glide(since)
                const count = Math.round((w * h) / 2600)
                for (let i = 0; i < count; i++) {
                    const depth = 0.5 + hash(i, 3) * 0.9
                    const x = (((hash(i, 1) * w * 1.2 - camera * w * 0.42 * depth) % (w * 1.2)) + w * 1.2) % (w * 1.2) - w * 0.1
                    const size = hash(i, 4) > 0.93 ? 1.8 : hash(i, 4) > 0.6 ? 1.1 : 0.8
                    ctx.fillStyle = `rgb(235 244 255 / ${0.25 + hash(i, 5) * 0.6})`
                    ctx.fillRect(x, hash(i, 2) * h, size, size)
                }
                if (info.tone === 'bad') { ctx.fillStyle = 'rgb(150 20 10 / 0.28)'; ctx.fillRect(0, 0, w, h) }
                // Text outside the plates needs calm: dusk settles over the lower part.
                ctx.fillStyle = linear(ctx, 0, 0, 0, h, [[0, 'rgb(3 5 9 / 0.06)'], [0.2, 'rgb(3 5 9 / 0.3)'], [0.34, 'rgb(3 5 9 / 0.52)'], [1, 'rgb(3 5 9 / 0.66)']])
                ctx.fillRect(0, 0, w, h)
                return go < 1
            },
        },
        top: {
            fps: 24,
            extra: 0,
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const { w, h, phone } = info
                track(info)
                const size = phone ? 52 : 74
                const cx = (info.left + info.right) / 2, cy = (phone ? 22 : 34) + size
                const camera = info.still ? shown : glide(since)
                const gap = phone ? w * 0.56 : Math.min(330, (info.right - info.left) * 0.33)

                // A dragon crosses the sky now and then. When the road is closed it circles here.
                if (info.tone === 'bad') {
                    const a = t * 0.5
                    dragon(ctx, cx + Math.cos(a) * gap * 0.8, cy + Math.sin(a * 2) * size * 0.4, phone ? 34 : 54, t * 4.4, 'rgb(4 4 7 / 0.96)', Math.sin(a) > 0 ? -1 : 1, Math.cos(a * 2) * 0.22)
                    const side = Math.sin(a) > 0 ? -1 : 1, burn = Math.max(0, Math.sin(t * 1.4))
                    const mx = cx + Math.cos(a) * gap * 0.8 + side * (phone ? 38 : 60), my = cy + Math.sin(a * 2) * size * 0.4
                    for (let i = 0; i < 9 * burn; i++) glow(ctx, mx + side * i * 7, my + i * 2.6 + Math.sin(t * 20 + i) * 2, 6 + i * 2.4, i < 3 ? [255, 230, 150] : [255, 120, 40], 0.5 * burn)
                } else {
                    const pass = ((t + 14) % 44) / 17
                    if (pass < 1) dragon(ctx, lerp(-60, w + 60, pass), cy - size * 0.35 + Math.sin(pass * 5) * 16, phone ? 21 : 32, t * 5, 'rgb(3 4 8 / 0.92)', 1, Math.cos(pass * 5) * 0.12)
                }
                for (let i = 0; i < SIGNS.length; i++) {
                    const d = i - camera
                    if (Math.abs(d) > 1.7) continue
                    const near = clamp(1 - Math.abs(d))
                    sign(ctx, i, cx + d * gap, cy + Math.abs(d) * size * 0.14, Math.round(size * (phone ? 1 : 1)), lerp(phone ? 0.16 : 0.3, 1, near), t, i === shown ? clamp((since - 0.5) / 1.1) : 1, k)
                }
                // Snow, only a little of it.
                ctx.fillStyle = 'rgb(240 246 255 / 0.6)'
                for (let i = 0; i < (phone ? 14 : 34); i++) {
                    const fall = (hash(i, 7) + t * (0.02 + hash(i, 8) * 0.03)) % 1
                    const x = (hash(i, 9) * w + Math.sin(t * 0.5 + i) * 18 + fall * 60) % w
                    ctx.globalAlpha = Math.sin(fall * Math.PI)
                    ctx.beginPath(); ctx.arc(x, fall * h, 0.6 + hash(i, 10) * 1.1, 0, TAU); ctx.fill()
                }
                ctx.globalAlpha = 1
            },
        },
        // Mountains at the end of the page, and a longhouse where someone keeps the fire.
        bottom: {
            fps: 15,
            height: 340,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t) {
                const k = dense(ctx, info)
                const { w, h, phone } = info
                const nav = phone ? 74 : 0
                const hx = phone ? w * 0.6 : info.right - 210, hy = h - nav - 40
                ctx.drawImage(land([w, h, info.left, k].join(), () => sheet(w * k, h * k, inner => {
                    inner.setTransform(k, 0, 0, k, 0, 0)
                    const layers: [number, number, number, number, string, string][] = [[11, 96, 190, 190, '#141d28', '#8296a8'], [23, 56, 130, 140, '#0e151d', '#4c5e6e'], [37, 20, 60, 90, '#090d13', '']]
                    for (const [seed, low, tall, step, colour, snow] of layers) {
                        const { points, line } = ridge(w, h - nav, seed, low, tall, step)
                        inner.beginPath(); inner.moveTo(-20, h)
                        for (const [x, y] of line) inner.lineTo(x, y)
                        inner.lineTo(w + 40, h); inner.closePath()
                        inner.fillStyle = linear(inner, 0, h - low - tall, 0, h - 10, [[0, colour], [1, '#05070a']])
                        inner.fill()
                        if (!snow) continue
                        // Snow lies on the side the moon does not reach, and thins out downwards.
                        for (let i = 1; i < points.length - 1; i++) {
                            const [px, py] = points[i]
                            if (py > points[i - 1][1] || py > points[i + 1][1]) continue
                            const [rx, ry] = points[i + 1], [lx, ly] = points[i - 1]
                            const at = line.findIndex(([x]) => x >= px)
                            // The lit face, from the summit along the right slope and back through the middle.
                            inner.beginPath(); inner.moveTo(px, py)
                            for (let s = at; s < line.length && line[s][0] <= rx; s++) inner.lineTo(line[s][0], line[s][1])
                            for (let s = 5; s > 0; s--) { const f = s / 6; inner.lineTo(px + (rx - px) * f * 0.42 + (hash(i, s, seed) - 0.5) * 22, lerp(py, ry, f)) }
                            inner.closePath()
                            inner.fillStyle = linear(inner, 0, py, 0, ry, [[0, snow], [0.35, snow + '99'], [1, snow + '00']]); inner.fill()
                            // Snow left in the gullies of the dark side.
                            for (let s = 0; s < 4; s++) { const f = 0.05 + s * 0.09, gx = lerp(px, lx, f), gy = lerp(py, ly, f); inner.beginPath(); inner.moveTo(gx, gy); inner.lineTo(gx + 3 + s, gy + (ry - py) * 0.2); inner.lineTo(gx + 7 + s, gy + (ry - py) * 0.1); inner.closePath(); inner.fillStyle = snow + '66'; inner.fill() }
                        }
                    }
                    // Firs along the edge.
                    const next = random(5)
                    for (let x = -6; x < w; x += lerp(9, 24, next())) {
                        if (x > hx - 100 && x < hx + 110) continue
                        const tall = lerp(22, 58, next()), y = h - nav - 12 + next() * 10
                        inner.fillStyle = '#05080c'
                        inner.beginPath(); inner.moveTo(x, y - tall)
                        for (let s = 1; s < 6; s++) { const f = s / 5; inner.lineTo(x + f * tall * 0.24, y - tall * (1 - f)); inner.lineTo(x + f * tall * 0.11, y - tall * (1 - f) - 1) }
                        inner.lineTo(x, y + 2)
                        for (let s = 5; s > 0; s--) { const f = s / 5; inner.lineTo(x - f * tall * 0.11, y - tall * (1 - f) - 1); inner.lineTo(x - f * tall * 0.24, y - tall * (1 - f)) }
                        inner.closePath(); inner.fill()
                    }
                    inner.fillStyle = '#04060a'; inner.fillRect(0, h - nav - 8, w, nav + 8)
                    // The longhouse: a boat turned over, with carved dragon heads on the gables.
                    inner.fillStyle = '#0c0a09'
                    inner.fillRect(hx - 78, hy, 156, 34)
                    inner.fillStyle = '#17130f'
                    inner.beginPath(); inner.moveTo(hx - 98, hy + 6); inner.quadraticCurveTo(hx - 60, hy - 42, hx - 46, hy - 50); inner.quadraticCurveTo(hx, hy - 42, hx + 46, hy - 50); inner.quadraticCurveTo(hx + 60, hy - 42, hx + 98, hy + 6); inner.closePath(); inner.fill()
                    inner.strokeStyle = '#2a231b'; inner.lineWidth = 1
                    for (let i = 1; i < 6; i++) { inner.beginPath(); inner.moveTo(hx - 98 + i * 8, hy + 6 - i * 9); inner.quadraticCurveTo(hx, hy + 8 - i * 8.4, hx + 98 - i * 8, hy + 6 - i * 9); inner.stroke() }
                    inner.strokeStyle = '#17130f'; inner.lineWidth = 4; inner.lineCap = 'round'
                    for (const s of [-1, 1]) { inner.beginPath(); inner.moveTo(hx + s * 44, hy - 48); inner.quadraticCurveTo(hx + s * 62, hy - 62, hx + s * 70, hy - 74); inner.quadraticCurveTo(hx + s * 78, hy - 78, hx + s * 84, hy - 70); inner.stroke() }
                    inner.fillStyle = '#e8eef4'; inner.globalAlpha = 0.5
                    inner.beginPath(); inner.moveTo(hx - 52, hy - 45); inner.quadraticCurveTo(hx, hy - 37, hx + 52, hy - 45); inner.quadraticCurveTo(hx, hy - 47, hx - 52, hy - 45); inner.fill(); inner.globalAlpha = 1
                })), 0, 0)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const fire = 0.8 + 0.12 * Math.sin(t * 9) + 0.08 * Math.sin(t * 23)
                for (const [x, wide, tall] of [[-54, 12, 13], [-28, 12, 13], [28, 12, 13], [54, 12, 13], [0, 16, 26]] as const) {
                    glow(ctx, hx + x, hy + 17, 34, [255, 150, 60], 0.32 * fire)
                    ctx.fillStyle = `rgb(255 ${170 + fire * 30} 90 / ${0.95 * fire})`
                    ctx.fillRect(hx + x - wide / 2, hy + 32 - tall - (x ? 6 : 0), wide, tall)
                    ctx.fillStyle = '#17100a'; ctx.fillRect(hx + x - 0.8, hy + 32 - tall - (x ? 6 : 0), 1.6, tall)
                }
                // Smoke, a campfire and mist in the valley.
                for (let i = 0; i < 9; i++) { const a = (t * 0.07 + i / 9) % 1; glow(ctx, hx + 6 + Math.sin(a * 6 + i) * 8 + a * 46, hy - 48 - a * 120, 6 + a * 26, [150, 165, 180], 0.13 * Math.sin(a * Math.PI)) }
                const fx = hx - (phone ? 130 : 150)
                glow(ctx, fx, hy + 26, 58, [255, 130, 40], 0.42 * fire)
                for (let i = 0; i < 6; i++) { const a = (t * 1.3 + i / 6) % 1; ctx.fillStyle = `rgb(255 ${220 - a * 140} ${110 - a * 90} / ${1 - a})`; ctx.beginPath(); ctx.ellipse(fx + Math.sin(i * 7 + t * 6) * 3, hy + 28 - a * 20, 4.5 * (1 - a) + 0.5, 7 * (1 - a) + 1, 0, 0, TAU); ctx.fill() }
                for (let i = 0; i < 8; i++) { const a = (t * 0.35 + i / 8) % 1; ctx.fillStyle = `rgb(255 180 90 / ${0.9 * (1 - a)})`; ctx.fillRect(fx + Math.sin(a * 9 + i * 3) * 14, hy + 16 - a * 80, 1.5, 1.5) }
                for (let i = 0; i < 4; i++) { const x = ((hash(i, 61) * w * 1.6 + t * (4 + i * 2)) % (w * 1.6)) - w * 0.3; ctx.save(); ctx.translate(x, h - nav - 58 - i * 14); ctx.scale(6, 1); glow(ctx, 0, 0, 34, [150, 170, 190], 0.1); ctx.restore() }
            },
        },
        // The ring door of an old barrow: it turns until the rune of the section stands on top.
        dial: {
            fps: 24,
            height: 168,
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, h } = info
                const cx = w / 2, cy = 88
                track(info)
                const camera = info.still ? shown : glide(since)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                const image = stone([k].join(), () => sheet(180 * k, 180 * k, inner => {
                    inner.setTransform(k, 0, 0, k, 90 * k, 90 * k)
                    for (const [r, a, b] of [[76, '#59605f', '#23282b'], [54, '#4a5150', '#1b2023'], [30, '#5e6663', '#262b2d']] as const) {
                        inner.beginPath(); inner.arc(0, 0, r, 0, TAU)
                        inner.fillStyle = linear(inner, -r, -r, r, r, [[0, a], [1, b]]); inner.fill()
                        inner.lineWidth = 2; inner.strokeStyle = '#0a0d0f'; inner.stroke()
                        inner.beginPath(); inner.arc(0, 0, r - 2, Math.PI * 0.95, Math.PI * 1.7); inner.lineWidth = 1; inner.strokeStyle = 'rgb(220 232 230 / 0.4)'; inner.stroke()
                    }
                    for (let i = 0; i < 1500; i++) { const a = hash(i, 71) * TAU, r = Math.sqrt(hash(i, 72)) * 75; inner.fillStyle = hash(i, 73) > 0.5 ? 'rgb(0 0 0 / 0.16)' : 'rgb(255 255 255 / 0.07)'; inner.fillRect(Math.cos(a) * r, Math.sin(a) * r, 1.3, 1.3) }
                    // A plait between the rings.
                    inner.lineWidth = 2.4
                    for (const [phase, colour] of [[0, '#0d1113'], [Math.PI, '#0d1113'], [0.28, '#7d8683'], [Math.PI + 0.28, '#7d8683']] as const) {
                        inner.beginPath()
                        for (let i = 0; i <= 240; i++) { const a = (i / 240) * TAU, r = 42 + Math.sin(a * 12 + phase) * 5.6; inner[i ? 'lineTo' : 'moveTo'](Math.cos(a) * r, Math.sin(a) * r) }
                        inner.lineWidth = colour === '#7d8683' ? 1.1 : 2.8; inner.strokeStyle = colour; inner.stroke()
                    }
                }))
                ctx.save()
                ctx.beginPath(); ctx.rect(0, 0, w, h); ctx.clip()
                ctx.drawImage(image, cx - 90, cy - 90, 180, 180)
                ctx.lineCap = ctx.lineJoin = 'round'
                for (let i = 0; i < 8; i++) {
                    const angle = ((i - camera) / 8) * TAU - Math.PI / 2
                    const lit = i === shown ? clamp((since - 1) / 0.6) : 0
                    ctx.save()
                    ctx.translate(cx + Math.cos(angle) * 65, cy + Math.sin(angle) * 65)
                    ctx.rotate(angle + Math.PI / 2)
                    const rune = new Path2D(RUNES[i])
                    ctx.lineWidth = 2.6; ctx.strokeStyle = '#0b0f11'; ctx.stroke(rune)
                    ctx.translate(0.7, 0.9); ctx.lineWidth = 0.8; ctx.strokeStyle = 'rgb(230 240 238 / 0.35)'; ctx.stroke(rune)
                    if (lit) { ctx.translate(-0.7, -0.9); const pulse = 0.8 + 0.2 * Math.sin(t * 2); glow(ctx, 0, 0, 20, [130, 215, 245], 0.6 * lit * pulse); ctx.lineWidth = 2; ctx.strokeStyle = `rgb(205 244 255 / ${lit * pulse})`; ctx.stroke(rune) }
                    ctx.restore()
                }
                // The heart of the door follows the state of the road.
                const mood = info.tone === 'good' ? [120, 210, 240] as const : info.tone === 'bad' ? [255, 80, 50] as const : [240, 190, 90] as const
                glow(ctx, cx, cy, 30, [...mood], 0.35 + 0.12 * Math.sin(t * 1.7))
                ctx.strokeStyle = css([...mood], 0.95); ctx.lineWidth = 2
                ctx.beginPath(); ctx.moveTo(cx, cy - 14); ctx.lineTo(cx + 10, cy); ctx.lineTo(cx, cy + 14); ctx.lineTo(cx - 10, cy); ctx.closePath(); ctx.stroke()
                ctx.fillStyle = css([...mood], 0.9); ctx.beginPath(); ctx.arc(cx, cy, 3, 0, TAU); ctx.fill()
                ctx.fillStyle = linear(ctx, 0, h - 26, 0, h, [[0, 'rgb(8 10 13 / 0)'], [1, 'rgb(8 10 13 / 0.9)']])
                ctx.fillRect(0, h - 26, w, 26)
                ctx.restore()
            },
        },
    }
}
