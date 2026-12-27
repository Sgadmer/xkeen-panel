import { clamp, drawFlag, ease, hash, keep, laid, lerp, LOAD, sheet, type Act, type Ctx, type Info, type Stop } from './kit'
import { painter, twinkle, type Sprites } from './sprites'

// The stage of the characters made of points: letters, flags, the way out, devices. A point is two pixels.

const FONT: Record<string, string[]> = {
    0: ['.###.', '#...#', '#..##', '#.#.#', '##..#', '#...#', '.###.'], 1: ['..#..', '.##..', '..#..', '..#..', '..#..', '..#..', '.###.'], 2: ['.###.', '#...#', '....#', '...#.', '..#..', '.#...', '#####'], 3: ['#####', '...#.', '..#..', '...#.', '....#', '#...#', '.###.'],
    4: ['...#.', '..##.', '.#.#.', '#..#.', '#####', '...#.', '...#.'], 5: ['#####', '#....', '####.', '....#', '....#', '#...#', '.###.'], 6: ['..##.', '.#...', '#....', '####.', '#...#', '#...#', '.###.'], 7: ['#####', '....#', '...#.', '..#..', '.#...', '.#...', '.#...'],
    8: ['.###.', '#...#', '#...#', '.###.', '#...#', '#...#', '.###.'], 9: ['.###.', '#...#', '#...#', '.####', '....#', '...#.', '.##..'],
    М: ['#...#', '##.##', '#.#.#', '#.#.#', '#...#', '#...#', '#...#'], В: ['####.', '#...#', '#...#', '####.', '#...#', '#...#', '####.'], б: ['...##', '.##..', '#....', '####.', '#...#', '#...#', '.###.'], и: ['', '', '#...#', '#..##', '#.#.#', '##..#', '#...#'],
    т: ['', '', '#####', '..#..', '..#..', '..#..', '..#..'], с: ['', '', '.###.', '#...#', '#....', '#...#', '.###.'], м: ['', '', '#...#', '##.##', '#.#.#', '#...#', '#...#'], е: ['', '', '.###.', '#...#', '#####', '#....', '.###.'],
    '/': ['....#', '....#', '...#.', '..#..', '.#...', '#....', '#....'], '%': ['##..#', '##..#', '...#.', '..#..', '.#...', '#..##', '#..##'], '°': ['.##.', '#..#', '#..#', '.##.'], '↓': ['..#..', '..#..', '..#..', '#.#.#', '.###.', '..#..'], '—': ['', '', '', '#####'], ' ': ['...'],
}
const widthOf = (text: string) => [...text].reduce((sum, letter) => sum + Math.max(...(FONT[letter] ?? FONT[' ']).map(row => row.length)) + 1, -1)
/** Letters five by seven with a dark edge; `x` is the middle of the line. */
export function print(ctx: Ctx, text: string, x: number, y: number, colour: string, edge = '#05060c') {
    const start = Math.min(Math.round(x - widthOf(text) / 2), ctx.canvas.width - widthOf(text) - 1)
    for (const [paint, spread] of [[edge, 1], [colour, 0]] as const) {
        ctx.fillStyle = paint; let at = start
        for (const letter of text) { const rows = FONT[letter] ?? FONT[' ']; rows.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') ctx.fillRect(at + dx - spread, y + dy - spread, 1 + spread * 2, 1 + spread * 2) })); at += Math.max(...rows.map(row => row.length)) + 1 }
    }
}

const SMALL: Record<string, string[]> = {
    C: ['.##', '#..', '#..', '#..', '.##'], P: ['##.', '#.#', '##.', '#..', '#..'], U: ['#.#', '#.#', '#.#', '#.#', '###'],
    M: ['#...#', '##.##', '#.#.#', '#...#', '#...#'], E: ['###', '#..', '##.', '#..', '###'], T: ['###', '.#.', '.#.', '.#.', '.#.'],
}
/** Where the three gauges of the load stand on a stage this wide: their names fit side by side, the last one up to the edge. */
export const places = (wide: number) => { const last = Math.min(97, wide - 11); return [last - 35, last - 19, last] }
/** The name of a gauge in letters five points high, on a plate; `x` is its middle, `y` its upper edge. */
export function plate(ctx: Ctx, index: number, x: number, y: number, ink: string, ground = '#0b0d18') {
    const word = [...LOAD[index]], wide = word.reduce((sum, letter) => sum + SMALL[letter][0].length + 1, 1), start = Math.round(x - (wide - 1) / 2)
    ctx.fillStyle = ground; ctx.fillRect(start, y, wide, 7); ctx.fillStyle = ink; let at = start + 1
    for (const letter of word) { SMALL[letter].forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') ctx.fillRect(at + dx, y + 1 + dy, 1, 1) })); at += SMALL[letter][0].length + 1 }
}

const flags = new Map<string, () => HTMLCanvasElement>()
/** A flag made of points: cut out of the letter that shows it, without its round corners. */
export function flagOf(flag: string, w: number, h: number) {
    const key = flag + w + 'x' + h; let made = flags.get(key)
    if (!made) {
        const kept = keep<HTMLCanvasElement>()
        flags.set(key, (made = () => kept(key, () => { const large = sheet(144, 144, ctx => drawFlag(ctx, flag, 72, 76, 128)); return sheet(w, h, ctx => { ctx.imageSmoothingQuality = 'high'; ctx.drawImage(large, 8, 33, 128, 82, 0, 0, w, h) }) })))
    }
    return made()
}
/** The same flag in the wind: columns go up and down by whole points, folds are lighter and darker. `rows` of it are there. */
export function blow(ctx: Ctx, flag: string, x: number, y: number, w: number, h: number, t: number, deep = 2.6, rows = h) {
    const image = flagOf(flag, w, h)
    for (let i = 0; i < w; i++) {
        const pull = Math.min(1, i / 9), a = i * 0.21 - t * 4, dy = Math.round(Math.sin(a) * deep * pull), slope = Math.cos(a) * pull
        ctx.drawImage(image, i, 0, 1, rows, x + i, y + dy, 1, rows)
        if (slope > 0.45) { ctx.fillStyle = slope > 0.85 ? 'rgb(255 255 255 / 0.28)' : 'rgb(255 255 255 / 0.14)'; ctx.fillRect(x + i, y + dy, 1, rows) } else if (slope < -0.45) { ctx.fillStyle = slope < -0.85 ? 'rgb(10 10 50 / 0.34)' : 'rgb(10 10 50 / 0.18)'; ctx.fillRect(x + i, y + dy, 1, rows) }
    }
}

const SPRITES: Sprites = {
    home: { rows: ['.........oo........', '........oRro.......', '.......oRRrro..oo..', '......oRRRrrro.oko.', '.....oRRRRrrrrooko.', '....oRRRRRrrrrrrko.', '...oRRRRRRrrrrrrro.', '..oRRRRRRRrrrrrrrro', '..ooWWWWWWwwwwwwwoo', '...oWyyyWWwwdddwwo.', '...oWyyyWWwwdddwwo.', '...oWyyyWWwwddkwwo.', '...oWWWWWWwwdddwwo.', '...oooooooooooooo..'], colours: { o: '#2a1420', R: '#ff6a5a', r: '#c83a40', W: '#fff0d0', w: '#d8bc94', y: '#6cd0ff', d: '#7a4226', k: '#ffc84a' } },
    shield: { rows: ['oooooooooooooo', 'oGGGGGGggggggo', 'oGGGGGGggggggo', 'oGGGGGGgggwwgo', 'oGGGGGGggwwggo', 'oGwwGGGgwwgggo', 'oGGwwGwwwggggo', '.oGGwwwwgggGo.', '.oGGGwwgggggo.', '..oGGGGggggo..', '...oGGGgggo...', '....oGGggo....', '......oo......'], colours: { o: '#0c2a1c', G: '#6ae87a', g: '#36a854', w: '#ffffff' } },
    gate: { rows: ['oo.ooo.oo.ooo.oo', 'oSoSSSoSsossssso', 'oSSSSSSSssssssso', '.oSSSSSSsssssso.', '.oSSSooooosssso.', '.oSSoppPPpossso.', '.oSoppPPPPposso.', '.oSopPPPPPposso.', '.oSopPPpPPposso.', '.oSopPPPPPposso.', '.oSopPPPPPposso.', '.ooooooooooooo..'], colours: { o: '#1a1c34', S: '#c4ccec', s: '#8892bc', p: '#5a34a8', P: '#a87aff' } },
    shelter: { rows: ['.......oooooo.......', '.....ooGGGGGGoo.....', '...ooGGGGGGGGGGoo...', '..oGGooooooooooGGo..', '.oGGoWWWWWWWWwwoGGo.', '.oGoWWWWooooWWwwoGo.', 'oGGoWWWoyyyyoWwwoGGo', 'oGoWWWoyyYYyyoWwwoGo', 'oGoWWWoyYYYYyoWwwoGo', 'oGoWWWoyYYYYyoWwwoGo', 'oGoWWWoyyYYyyoWwwoGo', 'oGoWWWWoyyyyoWWwwoGo', 'oooooooooooooooooooo'], colours: { o: '#1c1c38', G: '#7cc47c', W: '#ffffff', w: '#c0c8e4', y: '#ffc04a', Y: '#fff0b0' } },
    bunker: { rows: ['.....oooooooo...', '.....oWWWWwwo...', '.....oWmMmwwo...', '.....oWMmMwwo...', '....oWWmMmwwoo..', '...ooWWMmMwwoSo.', '..oSoWWWWWwwosSo', '.oSSoWWWWWwwosso', 'oSSsoWoooowwosso', 'oSssoWokkowwosso', 'oSssoWokkowwosso', 'ooooooooooooooo.'], colours: { o: '#1c1c38', W: '#ffffff', w: '#b8c0de', m: '#5cd8b4', M: '#c8fff0', S: '#8a94b4', s: '#606a8c', k: '#ffc04a' } },
    city: { rows: ['.......oooo.......', '.......oWwo.......', '.oooo..oWmo..oooo.', '.oWwo..oWwo..oWwo.', '.oWmo..oWmo..oWmo.', '.oWwooooWwooooWwo.', '.oWmoWWWWWWWwoWmo.', '.oWwoWyWyWyWwoWwo.', 'ooooooooooooooooo.', 'oWWWWWWooooWWWWwwo', 'oWmmmWWokkoWmmmwwo', 'oWWWWWWokkoWWWWwwo', 'oooooooooooooooooo'], colours: { o: '#1c1c38', W: '#ffffff', w: '#b8c0de', m: '#5cd8b4', y: '#ffc04a', k: '#ffc04a' } },
    world: { rows: ['....ooo.....r..', '...oCCCoo...S..', '..oCgCgCCo..S..', '..oCGgGgCo.oS..', '.oooyyyyoooooo.', '.oGGGbbbGGGgbo.', 'oGGbbbbbbGgggbo', 'obbbWWbbbbbggdo', 'obbWWWWbbGgbbdo', 'obGGbbbbGGggbdo', 'obGGGbbbbGgbbdo', '.obGGbbWWbbbdo.', '..obbbbbbbddo..', '...ooddddoo....', '.....oooo......'], colours: { o: '#101830', C: '#a8ecf8', g: '#4cb868', G: '#6ad880', y: '#ffd860', b: '#3a8ae0', W: '#ffffff', d: '#1c4a98', S: '#c8d4f0', r: '#ff6a5a' } },
    tunnel: { rows: ['....ooooooo....', '..ooTTTTTTToo..', '.oTTccccccTTTo.', '.oTcctttttccTo.', 'oTcctbbbbttccTo', 'oTctbbwbbbbtcTo', 'oTctbwwwbbbtcTo', 'oTctbbwbbwbtcTo', 'oTctbbbbbbbtcTo', 'oTcctbbbbbtccTo', '.oTcctttttccTo.', '.oTTccccccTTTo.', '..ooTTTTTTToo..', '....ooooooo....'], colours: { o: '#0c1a2c', T: '#c8fff0', c: '#46c0ac', t: '#1a7682', b: '#0c3048', w: '#ffffff' } },
    wheel: { rows: ['....ooooooooo....', '..ooWWWWWWWWWoo..', '.oWWyoyoyoyoyWWo.', 'oWyoo..oSSo..ooyWo', 'oWo.ooSSSSSoo.oWo', 'oWyoo..oSSo..ooyWo', '.oWWyoyoyoyoyWWo.', '..oosssssssssoo..', '....ooooooooo....'], colours: { o: '#1a1c34', W: '#f4f6ff', S: '#a8b4d8', s: '#6c78a4', y: '#ffd060' } },
    letter: { rows: ['ooooooooo', 'oWWWWWWWo', 'oWrWWWrWo', 'oWWrWrWWo', 'oWWWrWWWo', 'oWWWWWWWo', 'ooooooooo'], colours: { o: '#3a2430', W: '#fff8ec', r: '#e0504a' } },
    screen: { rows: ['ooooooooooooooo', 'oSSSSSSSSSSSSSo', 'oSbbbbbbbbbbbSo', 'oSbBBbbbbbbbbSo', 'oSbBbbbbbbbbbSo', 'oSbbbbbbbbbbbSo', 'oSbbbbbbbbbbbSo', 'oSSSSSSSSSSSSSo', 'ooooooSSSoooooo', '...oSSSSSSSo...', '...ooooooooo...'], colours: { o: '#141a34', S: '#c8d2f0', b: '#38a8f0', B: '#c8f0ff' } },
    phone: { rows: ['ooooooooo', 'oSSSSSSSo', 'oSggggGSo', 'oSgGgggSo', 'oSggggGSo', 'oSggggGSo', 'oSggggGSo', 'oSggggGSo', 'oSggggGSo', 'oSSSoSSSo', 'ooooooooo'], colours: { o: '#141a34', S: '#c8d2f0', g: '#3cc878', G: '#a8ffc4' } },
    duck: { rows: ['...ooo.......', '..oYYYo......', '.oYYkYYo.....', 'ooYYYYYo...oo', 'OOOYYYYooooYo', '.ooYYYYYYYYYo', '.oYYYyyyyYYYo', '.oYYYYyyYYYyo', '..oYYYYYYYyo.', '...ooooooooo.'], colours: { o: '#6a3a0c', Y: '#ffd83c', y: '#e8a41c', k: '#1c1420', O: '#ff7a2c' } },
    like: { rows: ['......oo...', '.....oYYo..', '.....oYYo..', '....oYYo...', 'oooooYYoooo', 'obboYYYYYYo', 'obboYYYYYYo', 'obboYYYYYYo', 'obboYYYYYo.', 'ooooooooo..'], colours: { o: '#3a2408', Y: '#ffcc40', b: '#5cd8b4' } },
}
export const sprite = painter(SPRITES)

/** The world, turning. */
export function globe(ctx: Ctx, cx: number, cy: number, R: number, t: number) {
    for (let y = -R; y <= R; y++) for (let x = -R; x <= R; x++) {
        const far = Math.hypot(x, y); if (far > R + 0.35) continue
        const lon = Math.asin(clamp(x / Math.sqrt(R * R - y * y + 1), -1, 1)) * 4.6 + t * 1.1, land = Math.sin(lon * 0.8) + Math.cos(y * (3.4 / R) + lon * 0.34) * 0.9 + Math.sin(lon * 1.9 + y * (6 / R)) * 0.35 > 0.5, dark = x + y > R * 0.55
        ctx.fillStyle = far > R - 0.6 ? '#10284a' : land ? (dark ? '#2f8a48' : '#6ae07a') : dark ? '#1f56a8' : '#48a0f0'; ctx.fillRect(cx + x, cy + y, 1, 1)
    }
    ctx.fillStyle = '#e0f6ff'; ctx.fillRect(cx - Math.round(R * 0.5), cy - Math.round(R * 0.6), 2, 1)
}

/** One stop of the way: a flag in a white frame, or a picture. */
type Icons = Record<Exclude<Stop['kind'], 'net'>, string>
function stopAt(ctx: Ctx, stop: Stop, x: number, y: number, t: number, icons: Icons) {
    if (stop.flag) { ctx.fillStyle = '#1a1c34'; ctx.fillRect(x - 12, y - 8, 24, 17); ctx.fillStyle = '#ffffff'; ctx.fillRect(x - 11, y - 7, 22, 15); ctx.drawImage(flagOf(stop.flag, 20, 13), x - 10, y - 6); return }
    if (stop.kind === 'net') return globe(ctx, x, y, 8, t)
    const image = sprite(icons[stop.kind]); ctx.drawImage(image, x - (image.width >> 1), y - (image.height >> 1))
}

/**
 * The way out in the air: stop by stop, `lay` draws what joins them up to the given point.
 * Behind a stop that does not answer everything is pale, and the place of the break is crossed out.
 */
export function way(ctx: Ctx, info: Info, t: number, act: Act, W: number, y: number, lay: (from: number, to: number, y: number) => void, icons: Icons = { home: 'home', vpn: 'shield', proxy: 'gate' }) {
    const { on, s } = act, lost = info.gap >= 0, n = info.road.length, step = (W - 26) / (n - 1), far = laid(info, act), x = (i: number) => Math.round(13 + i * step), end = x(0) + far * step
    if (on > 0.3) lay(x(0), end, y)
    info.road.forEach((stop, i) => {
        const cut = lost && i >= info.gap, k = cut ? ease(s - 2.2) : i ? ease((far - i + 0.35) / 0.35) : 1
        if (k <= 0 || on < 0.3) return
        if (k < 0.8) { twinkle(ctx, x(i), y, 4, '#ffffff'); return }
        const hop = far >= i && far < i + 0.3 ? 2 : 0
        ctx.globalAlpha = cut ? 0.38 : 1; stopAt(ctx, stop, x(i), y - hop, t, icons); ctx.globalAlpha = 1
    })
    if (lost && far >= info.gap - 0.46) {
        const bx = Math.round(x(0) + (info.gap - 0.42) * step), hot = Math.floor(t * 4) % 2 ? '#ff6a5a' : '#c02c2c'
        for (let i = -5; i <= 5; i++) { ctx.fillStyle = '#2a0808'; ctx.fillRect(bx + i - 1, y + i - 1, 4, 3); ctx.fillRect(bx + i - 1, y - i - 1, 4, 3) }
        for (let i = -4; i <= 4; i++) { ctx.fillStyle = hot; ctx.fillRect(bx + i, y + i, 2, 1); ctx.fillRect(bx + i, y - i, 2, 1) }
        for (let i = 0; i < 7; i++) { const k = (t * 0.9 + i / 7) % 1; ctx.fillStyle = k < 0.5 ? '#ffc04a' : '#8a3a2a'; ctx.fillRect(Math.round(bx + (hash(i, 3) - 0.5) * 20 * k), Math.round(y + 6 + k * 22), 1, 1) }
    }
    return { x, y, end, done: !lost && far >= n - 1, far }
}
/** Letters on the finished way. */
export const letters = (act: Act, info: Info, draw: (k: number, i: number) => void) => { for (let i = 0; i < 2; i++) draw((act.s * lerp(0.36, 0.16, clamp(info.ping / 300)) + i / 2) % 1, i) }
/** Places for everybody in the network: rows from the top down, the last one stands at `foot`. */
export function seats(online: number, x: number, foot: number, cell: [number, number] = [17, 14]): [number, number][] {
    const count = clamp(online, 0, 9), cols = count > 4 ? 3 : Math.min(count, 2), rows = Math.ceil(count / cols)
    return Array.from({ length: count }, (_, i) => { const line = Math.floor(i / cols), wide = Math.min(cols, count - line * cols); return [Math.round(x + ((i % cols) - (wide - 1) / 2) * cell[0]), foot - (rows - 1 - line) * cell[1]] })
}
/** Everybody in the network. */
export function guests(ctx: Ctx, info: Info, act: Act, x: number, foot: number, ink: string, draw: (x: number, y: number, i: number, k: number) => void, cell?: [number, number], top?: number) {
    const places = seats(info.online, x, foot, cell)
    places.forEach(([px, py], i) => {
        const k = ease((act.s - 0.6 - i * 0.16) / 0.4) * act.on
        if (k <= 0) return
        if (k < 0.7) twinkle(ctx, px, py - 5, 3, '#ffe04a'); else draw(px, py, i, k)
    })
    if (act.on > 0.95) print(ctx, 'В сети ' + info.online, x, top ?? (places[0]?.[1] ?? foot) - (cell?.[1] ?? 14) - 11, ink)
}
