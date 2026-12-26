import { clamp, drawFlag, ease, hash, keep, laid, lerp, ramp, sheet, type Act, type Ctx, type Info, type RGB, type Stop } from './kit'

// What the worlds made of points have in common: sprites, letters, small flags, the light of the day.

export type Light = { top: RGB; low: RGB; tint: RGB; shade: number; night: boolean }

export function light(hour: number): Light {
    const at = hour / 24
    const top = ramp([[0, '#0b1030'], [0.2, '#141a48'], [0.27, '#4a4a94'], [0.37, '#4aa3e8'], [0.62, '#3c93e6'], [0.75, '#5a63b8'], [0.82, '#4b3a86'], [0.9, '#151a44'], [1, '#0b1030']], at)
    const low = ramp([[0, '#27306b'], [0.2, '#3f3c7c'], [0.27, '#f29a76'], [0.37, '#bfe9ff'], [0.62, '#a8e0ff'], [0.75, '#ffc48a'], [0.82, '#ff8a5c'], [0.9, '#5a3a7a'], [1, '#27306b']], at)
    const shade = ramp([[0, '#8c0000'], [0.2, '#800000'], [0.27, '#400000'], [0.35, '#000000'], [0.7, '#000000'], [0.82, '#440000'], [0.9, '#780000'], [1, '#8c0000']], at)[0] / 255
    return { top, low, tint: ramp([[0, '#1b2050'], [0.24, '#53305c'], [0.3, '#ff9a70'], [0.7, '#ff9a70'], [0.84, '#8a2f50'], [1, '#1b2050']], at), shade, night: hour < 6.5 || hour > 19 }
}

export const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]

export type Sprites = Record<string, { rows: string[]; colours: Record<string, string> }>
/** Paints sprites from letters, each once; `tone` changes the colours, `key` names the change. */
export function painter(sprites: Sprites) {
    const cache = new Map<string, HTMLCanvasElement>()
    return (name: string, tone?: (hex: string) => string, key = '') => {
        const id = name + key
        let image = cache.get(id)
        if (!image) {
            const { rows, colours } = sprites[name]
            image = sheet(Math.max(...rows.map(row => row.length)), rows.length, ctx => rows.forEach((row, y) => [...row].forEach((mark, x) => {
                if (!colours[mark]) return
                ctx.fillStyle = tone ? tone(colours[mark]) : colours[mark]
                ctx.fillRect(x, y, 1, 1)
            })))
            if (cache.size > 60) cache.clear()
            cache.set(id, image)
        }
        return image
    }
}

export type Pen = (x: number, y: number, w: number, h: number, colour: string) => void
export const pen = (ctx: Ctx, tone: (hex: string) => string): Pen => (x, y, w, h, colour) => {
    ctx.fillStyle = tone(colour)
    ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h))
}

export function smallFlag(flag: string, w = 12, h = 9) {
    const large = sheet(72, 72, ctx => drawFlag(ctx, flag, 36, 38, 64))
    return sheet(w, h, ctx => { ctx.imageSmoothingQuality = 'high'; ctx.drawImage(large, 2, 13, 68, 48, 0, 0, w, h) })
}

// A star of one point, or a cross of five.
export function twinkle(ctx: Ctx, x: number, y: number, size: number, colour: string) {
    ctx.fillStyle = colour
    ctx.fillRect(x - size, y, size * 2 + 1, 1)
    if (size) ctx.fillRect(x, y - size, 1, size * 2 + 1)
}

export const GLYPHS: Record<string, string[]> = {
    0: ['###', '#.#', '#.#', '#.#', '###'], 1: ['.#.', '##.', '.#.', '.#.', '###'], 2: ['###', '..#', '###', '#..', '###'], 3: ['###', '..#', '.##', '..#', '###'], 4: ['#.#', '#.#', '###', '..#', '..#'],
    5: ['###', '#..', '###', '..#', '###'], 6: ['###', '#..', '###', '#.#', '###'], 7: ['###', '..#', '..#', '.#.', '.#.'], 8: ['###', '#.#', '###', '#.#', '###'], 9: ['###', '#.#', '###', '..#', '###'],
    '%': ['#.#', '..#', '.#.', '#..', '#.#'], '°': ['##', '##', '..', '..', '..'], б: ['###', '#..', '###', '#.#', '###'], и: ['#..#', '#..#', '#.##', '##.#', '#..#'], т: ['###', '.#.', '.#.', '.#.', '.#.'], '/': ['..#', '..#', '.#.', '#..', '#..'],
    м: ['#...#', '##.##', '#.#.#', '#...#', '#...#'], с: ['###', '#..', '#..', '#..', '###'], '↓': ['..#..', '..#..', '#.#.#', '.###.', '..#..'], ' ': ['.', '.', '.', '.', '.'],
}
export function write(ctx: Ctx, text: string, x: number, y: number, colour: string) {
    ctx.fillStyle = colour
    for (const letter of text) {
        const rows = GLYPHS[letter]
        rows.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') ctx.fillRect(x + dx, y + dy, 1, 1) }))
        x += rows[0].length + 1
    }
}
export const wide = (text: string) => [...text].reduce((sum, letter) => sum + GLYPHS[letter][0].length + 1, -1)

export const STOPS: Record<Stop['kind'], { rows: string[]; colours: Record<string, string> }> = {
    home: { rows: ['.....rr.....', '....rrrr....', '...rrrrrr...', '..rrrrrrrr..', '.rrrrrrrrrr.', '..wwwwwwww..', '..wyywwddw..', '..wyywwddw..', '..wwwwwddw..'], colours: { r: '#e04848', w: '#f4e6c8', y: '#6cc8ff', d: '#7a4a28' } },
    vpn: { rows: ['..bbbbbbbb..', '..bBBBBBBb..', '..bBBBBBBb..', '..bBBBBwBb..', '..bBwBwBBb..', '..bBBwBBBb..', '...bBBBBb...', '....bBBb....', '.....bb.....'], colours: { b: '#2f9a48', B: '#6ad86a', w: '#ffffff' } },
    proxy: { rows: ['s.s.ss.s.s..', 'sssssssssss.', '.sssssssss..', '.ssskkksss..', '.sskkkkkss..', '.sskkkkkss..', '.sskkkkkss..', '.sskkkkkss..', 'sssssssssss.'], colours: { s: '#a8b4d8', k: '#7a4fc0' } },
    net: { rows: ['....gggg....', '..bbggggbb..', '.bbbbggbbbb.', '.bgbbbbbggb.', 'bgggbbbgggbb', '.bggbbbbggb.', '.bbgbbbbbbb.', '..bbbbggbb..', '....bggb....'], colours: { b: '#3f8fe8', g: '#6ad86a' } },
}

/** Everybody in the network, one screen for a device, and how many they are. */
export function screens(ctx: Ctx, info: Info, t: number, act: Act, x0: number, W: number, H: number, ink: string) {
    const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), w, h) }
    const count = Math.min(info.online, 9), beat = Math.floor(t * 4), text = String(info.online)
    for (let i = 0; i < count; i++) {
        const k = ease((act.s - 0.7 - i * 0.16) / 0.4) * act.on, x = x0 + (i % 3) * 13, y = H - 11 - Math.floor(i / 3) * 12
        if (k <= 0) continue
        if (k < 0.7) { twinkle(ctx, x + 5, y + 4, 2, '#ffe04a'); continue }
        if (i % 3 === 1) { r(x + 2, y - 1, 6, 10, '#c8d0e8'); r(x + 3, y, 4, 7, (beat + i) % 9 ? '#4ac8ff' : '#ffffff') }
        else { r(x, y, 11, 7, '#c8d0e8'); r(x + 1, y + 1, 9, 5, (beat + i) % 7 ? (i % 2 ? '#6ad86a' : '#4ac8ff') : '#ffffff'); r(x + 4, y + 7, 3, 1, '#8a94b8'); r(x + 2, y + 8, 7, 1, '#c8d0e8') }
    }
    if (act.on > 0.95) write(ctx, text, Math.round((x0 + W - wide(text)) / 2), H - 48, ink)
}

/** Four small flags of the road, each kept until it changes. */
export const smallFlags = () => [0, 1, 2, 3].map(() => keep<HTMLCanvasElement>())

/** The way out in the air above the character, stop by stop; letters fly along what is already laid. */
export function pixelRoad(ctx: Ctx, info: Info, t: number, act: Act, W: number, pennants: ReturnType<typeof smallFlags>, letter: HTMLCanvasElement, spark: string) {
    const { on, s } = act, lost = info.gap >= 0, beat = Math.floor(t * 4)
    const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
    // Stop by stop in the air above him; letters fly along what is already laid.
    const n = info.road.length, step = (W - 14) / (n - 1), far = laid(info, act), y = 9
    const x = (i: number) => Math.round(7 + i * step)
    for (let px = x(0) + 7; px < Math.min(x(0) + far * step, W - 14); px++) { const i = Math.floor((px - 7) / step + 0.5); if (Math.abs(px - x(i)) < 7) continue; if ((px + Math.floor(t * 6)) % 3) r(px, y + (px % 2), 1, 1, px % 4 ? spark : '#ffffff') }
    info.road.forEach((stop, i) => {
        // Stops behind a break stay pale.
        const cut = lost && i >= info.gap, k = cut ? ease(s - 2.2) : i ? ease((far - i + 0.35) / 0.35) : 1
        if (k <= 0 || on < 0.3) return
        if (k < 0.8) { twinkle(ctx, x(i), y, 3, '#ffffff'); return }
        ctx.globalAlpha = cut ? 0.4 : 1
        const hop = far >= i && far < i + 0.3 ? 1 : 0
        if (stop.flag) { r(x(i) - 7, y - 5 - hop, 14, 11, '#ffffff'); ctx.drawImage(pennants[i % 4](stop.flag, () => smallFlag(stop.flag)), x(i) - 6, y - 4 - hop) }
        else STOPS[stop.kind].rows.forEach((row, dy) => [...row].forEach((mark, dx) => { const c = STOPS[stop.kind].colours[mark]; if (c) r(x(i) - 6 + dx, y - 4 - hop + dy, 1, 1, c) }))
        ctx.globalAlpha = 1
    })
    if (lost && far >= info.gap - 0.46) {
        // The spell breaks here.
        const bx = Math.round(x(0) + (info.gap - 0.42) * step)
        for (let i = -3; i <= 3; i++) { r(bx + i, y + i, 1, 1, beat % 2 ? '#ff5a4a' : '#a82a20'); r(bx + i, y - i, 1, 1, beat % 2 ? '#ff5a4a' : '#a82a20') }
        for (let i = 0; i < 5; i++) { const k = (t * 0.9 + i / 5) % 1; r(bx + (hash(i, 3) - 0.5) * 12 * k, y + 4 + k * 14, 1, 1, k < 0.5 ? '#ffb04a' : '#7a3a2a') }
    } else if (far >= n - 1) for (let i = 0; i < 2; i++) {
        const k = (s * lerp(0.42, 0.2, clamp(info.ping / 300)) + i / 2) % 1, lx = lerp(x(0), x(n - 1), k)
        ctx.drawImage(letter, Math.round(lx) - 2, y + 7 + (beat % 2))
    }
}
