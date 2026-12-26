import { clamp, css, director, drawFlag, ease, hash, keep, laid, lerp, mix, open, pace, ramp, rgb, sheet, tripTime, type Act, type Ctx, type Info, type RGB, type Scene, type Stop } from './kit'

// A small world cut in half: the sky follows the clock, every section has its
// own land, and under it a wizard carries letters through a real tunnel.

const cell = (info: Info) => (info.phone ? 3 : 4)
// The wizard needs 56 points of height.
const dialCell = (info: Info) => (info.h >= 165 ? 3 : 2)

type Land = {
    grass: string; turf: string; hills: [string, string]
    soil: string; speck: string; stone: string; ore: string[]
}

const LANDS: Land[] = [
    { grass: '#6ac24b', turf: '#3f8f3a', hills: ['#7fb56a', '#4f9a55'], soil: '#4a3226', speck: '#3a261d', stone: '#6d5444', ore: ['#ffcf4a', '#e8e8f0'] },
    { grass: '#c9b478', turf: '#9c8450', hills: ['#b8a878', '#8f9a62'], soil: '#4d3a2c', speck: '#3d2d22', stone: '#7a6552', ore: ['#ff8d2b', '#6fd3ff'] },
    { grass: '#7fae86', turf: '#4c7a62', hills: ['#8fa3c4', '#6a7ea6'], soil: '#39414f', speck: '#2c3340', stone: '#5a6578', ore: ['#8fe8ff', '#ffffff'] },
    { grass: '#f4f8ff', turf: '#c4d4ec', hills: ['#cfdcf0', '#a3b8d8'], soil: '#3d3a4a', speck: '#302d3b', stone: '#5c5a70', ore: ['#b7e3ff', '#ffee44'] },
    { grass: '#5a8f5a', turf: '#3c6a48', hills: ['#7f8fb0', '#5a6a90'], soil: '#40352f', speck: '#322924', stone: '#62544a', ore: ['#ffcf4a', '#ff7fb0'] },
    { grass: '#e8c069', turf: '#c4954a', hills: ['#e0b070', '#cc8f55'], soil: '#6a4a2c', speck: '#573b22', stone: '#8f6a42', ore: ['#fff2c0', '#e8e0d0'] },
    { grass: '#3fa596', turf: '#23706e', hills: ['#3f7f94', '#2c5f7c'], soil: '#1f3547', speck: '#182a39', stone: '#35566c', ore: ['#5cfff0', '#ff8fe0'] },
    { grass: '#6b4a52', turf: '#4a3038', hills: ['#7a4a50', '#5a333c'], soil: '#3a2226', speck: '#2c191d', stone: '#5c3a3c', ore: ['#ff8d2b', '#ffee44'] },
]

type Light = { top: RGB; low: RGB; tint: RGB; shade: number; night: boolean }

function light(hour: number): Light {
    const at = hour / 24
    const top = ramp([[0, '#0b1030'], [0.2, '#141a48'], [0.27, '#4a4a94'], [0.37, '#4aa3e8'], [0.62, '#3c93e6'], [0.75, '#5a63b8'], [0.82, '#4b3a86'], [0.9, '#151a44'], [1, '#0b1030']], at)
    const low = ramp([[0, '#27306b'], [0.2, '#3f3c7c'], [0.27, '#f29a76'], [0.37, '#bfe9ff'], [0.62, '#a8e0ff'], [0.75, '#ffc48a'], [0.82, '#ff8a5c'], [0.9, '#5a3a7a'], [1, '#27306b']], at)
    const shade = ramp([[0, '#8c0000'], [0.2, '#800000'], [0.27, '#400000'], [0.35, '#000000'], [0.7, '#000000'], [0.82, '#440000'], [0.9, '#780000'], [1, '#8c0000']], at)[0] / 255
    return { top, low, tint: ramp([[0, '#1b2050'], [0.24, '#53305c'], [0.3, '#ff9a70'], [0.7, '#ff9a70'], [0.84, '#8a2f50'], [1, '#1b2050']], at), shade, night: hour < 6.5 || hour > 19 }
}

const BAYER = [0, 8, 2, 10, 12, 4, 14, 6, 3, 11, 1, 9, 15, 7, 13, 5]

const SPRITES: Record<string, { rows: string[]; colours: Record<string, string> }> = {
    cart: {
        rows: ['......b.......', '.....bBb......', '....bBYBb.....', '...bBBBBBb....', '..bbbbbbbbb...', '...wsskskk....', '...WWWnWWs....', 'CCCCCCCCCCCCCC', '.cCcccccccCc..', '.cccccccccccc.', '..cccccccccc..', '..oOo....oOo..', '..ooo....ooo..'],
        colours: { b: '#1f3fa8', B: '#3a66e0', Y: '#ffe04a', W: '#ffffff', w: '#c4cee4', s: '#f2b98c', k: '#1c2240', n: '#e08a68', C: '#c4783a', c: '#8a4c22', o: '#3c3c4c', O: '#9a9ab0' },
    },
    letters: { rows: ['WWWWW', 'WrWrW', 'WWrWW', 'WWWWW'], colours: { W: '#ffffff', r: '#e05050' } },
    digger: {
        rows: ['....b.....', '...bBb....', '..bBYBb...', '.bbbbbbb..', '..WsksnYY.', '..WWWWWYY.', '..RWWWR.S.', '.RRRWRRRS.', '..RRRRR.S.', '..RRRRR.S.', '..rrrrr.S.'],
        colours: { b: '#1f3fa8', B: '#3a66e0', Y: '#ffe04a', W: '#ffffff', s: '#f2b98c', k: '#1c2240', n: '#e08a68', R: '#3458c8', r: '#213b92', S: '#a8703a' },
    },
    cat: {
        rows: ['..k...k.........', '..kk.kk.........', '..kkkkk.......k.', '..kEkEk........k', '..kkpkk........k', '..kkkkkkkkkk...k', '...kkkkkkkkkk.kk', '...kkkkkkkkkkkk.', '...kkkkkkkkkkk..', '...kk.kk..kk.kk.', '...ww.ww..ww.ww.'],
        colours: { k: '#5c5c70', E: '#ffee44', p: '#ff8fb0', w: '#ffffff' },
    },
    nap: {
        rows: ['..k...k.........', '..kk.kk.........', '..kkkkk.........', '..kekek.kkkkkk..', '..kkpkkkkkkkkkk.', '..kkkkkkkkkkkkkk', '...kkkkkkkkkkkkk', '....ww...ww.....'],
        colours: { k: '#5c5c70', e: '#2a2a33', p: '#ff8fb0', w: '#ffffff' },
    },
    chest: {
        rows: ['..aaaaaaaaaa..', '.abbbbbbbbbba.', 'abbbbbggbbbbba', 'aaaaaaggaaaaaa', 'abbbbbggbbbbba', 'abbbbbbbbbbbba', 'abbbbbbbbbbbba', 'aaaaaaaaaaaaaa'],
        colours: { a: '#5a3018', b: '#a8602c', g: '#ffd23c' },
    },
    // A dragon asleep on its gold at the bottom of every page.
    dragon: {
        rows: [
            '..................................',
            '..........s..s....................',
            '.........sGs.Gs.s.................',
            '........sGGGsGGsGs.s..............',
            '...hh..sGGGGGGGGGGsGs.............',
            '..hGGhsGGGGGGGGGGGGGGs............',
            '.hGGGGGGGGgggggGGGGGGGGs..........',
            'GGGeeGGGGggggggggGGGGGGGGs........',
            'GGGGGGGGGgggggggggGGGGGGGGGs......',
            'nGGGGGGGGGggggggggGGGGGGGGGGGGs...',
            '.wGwGGGGyyyyGGGGGGGyyyyyGGGGGGGGGs',
        ],
        colours: { G: '#3f9a5a', g: '#2c7446', s: '#ffb84a', h: '#ffe9b0', e: '#14301e', n: '#2c7446', w: '#ffffff', y: '#8fd07a' },
    },
    // The wizard of the side menu; his arms and the staff are drawn apart, they move.
    wizard: {
        rows: [
            '...........bb...........', '..........bBBb..........', '.........bBBBb..........', '.........bBYBBb.........', '........bBYYYBb.........', '........bBBYBBBb........', '.......bBBBBBBBb........', '.......bBBBBBBYBb.......',
            '......bBYBBBBBBBb.......', '......bBBBBBBBBBBb......', '.....bBBBBYBBBBYBb......', '.....yYyYyYyYyYyYyy.....', '..bbBBBBBBBBBBBBBBBBbb..', '.bBBBBBBBBBBBBBBBBBBBBb.', '..bbbbbbbbbbbbbbbbbbbb..',
            '.....WssssssssssssW.....', '.....WsWWWssssWWWsW.....', '.....WssKKsnnsKKssW.....', '.....WWsssnnnnsssWW.....', '.....WWWWWwnnwWWWWW.....', '....WWWWWWWmmWWWWWWW....', '...RWWWWWWWWWWWWWWWWR...',
            '...RRWWWWwWWWWwWWWWRR...', '..RRRRWWWWWwWWWWWWRRRR..', '..RRRRRWWWWWWWWWWRRRRR..', '..RRrRRRWWWwWWWWRRRrRR..', '..RRrRRRRWWWWWWRRRRrRR..', '...RrRRRRRWWWWRRRRRrR...', '...RrYRRRRRWWRRRRRYrR...',
            '...RRRRRRRRRRRRRRRRRR...', '..RRRRRRRRRRRRRRRRRRRR..', '..RrRRRRrRRRRRRrRRRRrR..', '..rrrrrrrrrrrrrrrrrrrr..', '....oooooo....oooooo....',
        ],
        colours: { b: '#1f3fa8', B: '#3a66e0', Y: '#ffe04a', y: '#d9a01c', W: '#ffffff', w: '#c4cee4', s: '#f2b98c', n: '#e08a68', K: '#1c2240', m: '#b8604c', R: '#3458c8', r: '#213b92', o: '#7a4a28' },
    },
}

const cache = new Map<string, HTMLCanvasElement>()
function sprite(name: string, tone?: (hex: string) => string, key = '') {
    const id = name + key
    let image = cache.get(id)
    if (!image) {
        const { rows, colours } = SPRITES[name]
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

type Pen = (x: number, y: number, w: number, h: number, colour: string) => void
const pen = (ctx: Ctx, tone: (hex: string) => string): Pen => (x, y, w, h, colour) => {
    ctx.fillStyle = tone(colour)
    ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h))
}

// ---- Buildings and plants. x is the left edge, g the ground. ----
type Draw = { ctx: Ctx; r: Pen; night: boolean }
const pane = (d: Draw, x: number, y: number, w: number, h: number, lit = true) => {
    d.ctx.fillStyle = d.night ? (lit ? '#ffd35a' : '#1c2240') : '#8fc4e8'
    d.ctx.fillRect(Math.round(x), Math.round(y), w, h)
}

function cottage(d: Draw, x: number, g: number, roof = '#c8483a') {
    const { r } = d
    r(x + 17, g - 22, 3, 8, '#8a5a4a')
    for (let k = 0; k < 10; k++) r(x + 9 - k, g - 20 + k, 6 + 2 * k, 1, k % 3 === 2 ? '#8f2f28' : roof)
    r(x + 3, g - 10, 18, 10, '#f0dcb4'); r(x + 3, g - 1, 18, 1, '#b89a70')
    r(x + 6, g - 7, 4, 7, '#7a4a2c'); r(x + 9, g - 4, 1, 1, '#ffd23c')
    pane(d, x + 13, g - 8, 5, 4); r(x + 15, g - 8, 1, 4, '#7a4a2c')
}

function castle(d: Draw, x: number, g: number, big = true) {
    const { r } = d
    const h = big ? 26 : 16
    const tower = (tx: number, th: number) => {
        r(tx, g - th, 8, th, '#a8acc0'); r(tx + 6, g - th, 2, th, '#84889e')
        r(tx - 1, g - th - 1, 10, 2, '#c4c8d8')
        for (let i = 0; i < 3; i++) r(tx - 1 + i * 4, g - th - 3, 2, 2, '#c4c8d8')
        pane(d, tx + 3, g - th + 5, 2, 3)
    }
    r(x + 6, g - h + 8, big ? 20 : 12, h - 8, '#9498ae')
    for (let i = 0; i < (big ? 5 : 3); i++) r(x + 7 + i * 4, g - h + 6, 2, 2, '#b4b8ca')
    tower(x, h); tower(x + (big ? 24 : 16), h)
    r(x + (big ? 13 : 9), g - 9, 6, 9, '#4a3020'); r(x + (big ? 14 : 10), g - 10, 4, 1, '#4a3020')
    r(x + (big ? 15 : 11), g - h - 4, 1, 12, '#5a4030')
}

function pine(d: Draw, x: number, g: number, h: number, snow = false) {
    const { r } = d
    r(x + 4, g - 3, 2, 3, '#6a4428')
    for (let y = 0; y < h - 3; y++) {
        const w = 1 + Math.floor(((y % 6) + (y / (h - 3)) * 5) * 0.8)
        r(x + 5 - w, g - h + y, w * 2, 1, snow && y % 6 < 2 ? '#ffffff' : y % 6 > 4 ? '#1f5a3a' : '#2f7a4a')
    }
}

function oak(d: Draw, x: number, g: number, colour = '#4fa83f', dark = '#357a30') {
    const { r } = d
    r(x + 6, g - 7, 3, 7, '#7a4e2c')
    r(x + 2, g - 16, 11, 9, colour); r(x, g - 14, 15, 5, colour); r(x + 4, g - 18, 7, 3, colour)
    r(x + 2, g - 9, 11, 2, dark); r(x + 9, g - 13, 4, 3, dark); r(x + 4, g - 15, 2, 2, '#8fd86a')
}

function shop(d: Draw, x: number, g: number, colour: string, sign: string[], signColour: string) {
    const { r } = d
    r(x, g - 21, 18, 21, '#e8d4ac'); r(x, g - 23, 18, 2, '#8a5a38'); r(x + 15, g - 21, 3, 21, '#c8b088')
    for (let i = 0; i < 6; i++) r(x - 1 + i * 3 + (i > 5 ? 1 : 0), g - 12, 3, 4, i % 2 ? '#ffffff' : colour)
    r(x + 17, g - 12, 2, 4, colour)
    pane(d, x + 2, g - 7, 8, 5); r(x + 12, g - 8, 4, 8, '#6a4028')
    sign.forEach((row, y) => [...row].forEach((mark, i) => mark === '#' && r(x + 6 + i, g - 20 + y, 1, 1, signColour)))
}

function flats(d: Draw, x: number, g: number, cols: number, rows: number, colour: string, lit: (index: number) => boolean) {
    const { r } = d
    const w = cols * 5 + 3, h = rows * 6 + 4
    r(x, g - h, w, h, colour); r(x + w - 2, g - h, 2, h, '#3c3c56'); r(x - 1, g - h - 1, w + 2, 1, '#c4c8d8')
    for (let row = 0; row < rows; row++) for (let col = 0; col < cols; col++) pane(d, x + 2 + col * 5, g - h + 3 + row * 6, 3, 3, lit(row * cols + col))
    r(x + Math.floor(w / 2) - 1, g - 4, 3, 4, '#5a3a28')
}

function cactus(d: Draw, x: number, g: number, h: number) {
    const { r } = d
    r(x + 4, g - h, 4, h, '#4f9a4a'); r(x + 7, g - h, 1, h, '#357a38')
    r(x, g - h + 5, 2, 6, '#4f9a4a'); r(x, g - h + 9, 5, 2, '#4f9a4a')
    r(x + 10, g - h + 3, 2, 6, '#4f9a4a'); r(x + 7, g - h + 7, 5, 2, '#4f9a4a')
    r(x + 5, g - h - 1, 2, 1, '#ff7fa0')
}

function mushroom(d: Draw, x: number, g: number, h: number, cap: string, spots: string) {
    const { ctx, r } = d
    const w = Math.round(h * 0.9)
    r(x + w / 2 - 2, g - h + 4, 4, h - 4, '#cfe8e0')
    for (let y = 0; y < Math.round(h * 0.42); y++) {
        const half = Math.round(Math.sqrt(1 - (1 - y / (h * 0.42)) ** 2) * w / 2)
        ctx.fillStyle = cap; ctx.fillRect(Math.round(x + w / 2 - half), g - h + y, half * 2, 1)
    }
    ctx.fillStyle = spots
    ctx.fillRect(Math.round(x + w * 0.3), g - h + 2, 2, 2); ctx.fillRect(Math.round(x + w * 0.62), g - h + 3, 2, 1)
}

function signpost(d: Draw, x: number, g: number) {
    const { r } = d
    r(x + 9, g - 22, 2, 22, '#7a4e2c')
    r(x + 2, g - 20, 16, 5, '#c08a50'); r(x + 18, g - 19, 1, 3, '#c08a50'); r(x + 19, g - 18, 1, 1, '#c08a50')
    r(x + 2, g - 13, 16, 5, '#a87040'); r(x + 1, g - 12, 1, 3, '#a87040'); r(x, g - 11, 1, 1, '#a87040')
    r(x + 5, g - 18, 9, 1, '#5a3418'); r(x + 6, g - 11, 9, 1, '#5a3418')
}

function volcano(d: Draw, x: number, g: number, h: number) {
    const { ctx, r } = d
    for (let y = 0; y < h; y++) { const half = 5 + Math.round(y * 0.95); r(x + h - half, g - h + y, half * 2, 1, y % 7 === 6 ? '#4a2c34' : '#5f3a42') }
    ctx.fillStyle = '#ff7a2b'; ctx.fillRect(x + h - 4, g - h, 8, 2)
    // Lava runs down along the slopes and splits.
    for (let y = 2; y < h * 0.8; y++) for (const [side, start, end, slope] of [[-1, 0, 0.8, 0.42], [1, 0, 0.55, 0.3], [1, 0.25, 0.8, 0.72]] as const) {
        if (y < h * start || y > h * end) continue
        ctx.fillStyle = (y + side) % 4 ? '#ff5a1f' : '#ffc23c'
        ctx.fillRect(Math.round(x + h + side * (y * slope + hash(y >> 1, side + 5) * 1.6) - 1), g - h + y, y < h * 0.4 ? 3 : 2, 1)
    }
}

function forge(d: Draw, x: number, g: number) {
    const { ctx, r } = d
    r(x + 18, g - 26, 6, 14, '#6a6a7c'); r(x + 17, g - 27, 8, 2, '#8a8a9c')
    r(x, g - 14, 28, 14, '#7c6a64'); r(x - 1, g - 17, 30, 4, '#4a3838')
    for (let i = 0; i < 7; i++) r(x + 1 + i * 4, g - 9 + (i % 2) * 4, 3, 1, '#5c4c48')
    ctx.fillStyle = '#ff8d2b'; ctx.fillRect(x + 4, g - 8, 8, 8)
    ctx.fillStyle = '#ffe066'; ctx.fillRect(x + 6, g - 5, 4, 5)
    r(x + 16, g - 8, 7, 8, '#3a2824')
}

function tower(d: Draw, x: number, g: number) {
    const { r } = d
    r(x + 3, g - 22, 12, 22, '#7f8fa8'); r(x + 12, g - 22, 3, 22, '#5f6f8a')
    for (let k = 0; k < 9; k++) r(x + 8 - k, g - 31 + k, 2 + 2 * k, 1, k % 3 === 2 ? '#4a2f7a' : '#7a4fc0')
    pane(d, x + 7, g - 18, 4, 4); pane(d, x + 7, g - 9, 3, 3)
    r(x + 6, g - 4, 4, 4, '#4a3020')
}

const ICONS = {
    play: ['##..', '####', '####', '##..'],
    chat: ['######', '######', '######', '.##...', '.#....'],
    pad: ['.######.', '##.##.##', '########', '##....##'],
    note: ['...##', '...#.', '...#.', '.###.', '.##..'],
}

// A «Z» of a sleeper, four points high.
function snore(ctx: Ctx, x: number, y: number) {
    ctx.fillRect(x, y, 4, 1); ctx.fillRect(x + 2, y + 1, 1, 1); ctx.fillRect(x + 1, y + 2, 1, 1); ctx.fillRect(x, y + 3, 4, 1)
}

function smallFlag(flag: string, w = 12, h = 9) {
    const large = sheet(72, 72, ctx => drawFlag(ctx, flag, 36, 38, 64))
    return sheet(w, h, ctx => { ctx.imageSmoothingQuality = 'high'; ctx.drawImage(large, 2, 13, 68, 48, 0, 0, w, h) })
}

// A star of one point, or a cross of five.
function twinkle(ctx: Ctx, x: number, y: number, size: number, colour: string) {
    ctx.fillStyle = colour
    ctx.fillRect(x - size, y, size * 2 + 1, 1)
    if (size) ctx.fillRect(x, y - size, 1, size * 2 + 1)
}

const GLYPHS: Record<string, string[]> = {
    0: ['###', '#.#', '#.#', '#.#', '###'], 1: ['.#.', '##.', '.#.', '.#.', '###'], 2: ['###', '..#', '###', '#..', '###'], 3: ['###', '..#', '.##', '..#', '###'], 4: ['#.#', '#.#', '###', '..#', '..#'],
    5: ['###', '#..', '###', '..#', '###'], 6: ['###', '#..', '###', '#.#', '###'], 7: ['###', '..#', '..#', '.#.', '.#.'], 8: ['###', '#.#', '###', '#.#', '###'], 9: ['###', '#.#', '###', '..#', '###'],
    м: ['#...#', '##.##', '#.#.#', '#...#', '#...#'], с: ['###', '#..', '#..', '#..', '###'], '↓': ['..#..', '..#..', '#.#.#', '.###.', '..#..'], ' ': ['.', '.', '.', '.', '.'],
}
function write(ctx: Ctx, text: string, x: number, y: number, colour: string) {
    ctx.fillStyle = colour
    for (const letter of text) {
        const rows = GLYPHS[letter]
        rows.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') ctx.fillRect(x + dx, y + dy, 1, 1) }))
        x += rows[0].length + 1
    }
}
const wide = (text: string) => [...text].reduce((sum, letter) => sum + GLYPHS[letter][0].length + 1, -1)

const STOPS: Record<Stop['kind'], { rows: string[]; colours: Record<string, string> }> = {
    home: { rows: ['.....rr.....', '....rrrr....', '...rrrrrr...', '..rrrrrrrr..', '.rrrrrrrrrr.', '..wwwwwwww..', '..wyywwddw..', '..wyywwddw..', '..wwwwwddw..'], colours: { r: '#e04848', w: '#f4e6c8', y: '#6cc8ff', d: '#7a4a28' } },
    vpn: { rows: ['..bbbbbbbb..', '..bBBBBBBb..', '..bBBBBBBb..', '..bBBBBwBb..', '..bBwBwBBb..', '..bBBwBBBb..', '...bBBBBb...', '....bBBb....', '.....bb.....'], colours: { b: '#2f9a48', B: '#6ad86a', w: '#ffffff' } },
    proxy: { rows: ['s.s.ss.s.s..', 'sssssssssss.', '.sssssssss..', '.ssskkksss..', '.sskkkkkss..', '.sskkkkkss..', '.sskkkkkss..', '.sskkkkkss..', 'sssssssssss.'], colours: { s: '#a8b4d8', k: '#7a4fc0' } },
    net: { rows: ['....gggg....', '..bbggggbb..', '.bbbbggbbbb.', '.bgbbbbbggb.', 'bgggbbbgggbb', '.bggbbbbggb.', '.bbgbbbbbbb.', '..bbbbggbb..', '....bggb....'], colours: { b: '#3f8fe8', g: '#6ad86a' } },
}

type Gear = { x: number; y: number; r: number; teeth: number; colour: string; dark: string; way: number }

/** The spells, one for every section: they rise from the ground to the right of the wizard. */
function trick(ctx: Ctx, info: Info, t: number, act: Act, W: number, H: number) {
    const { on, s } = act, x0 = 32, mid = Math.round((x0 + W) / 2), beat = Math.floor(t * 4)
    const r: Pen = (x, y, w, h, colour) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
    const d: Draw = { ctx, r, night: true }
    const lost = info.gap >= 0
    if (info.page === 0) {
        // A house under a dome: the VPN holds it, or it does not.
        const rise = Math.round((1 - on) * 26)
        cottage(d, mid - 13, H - 1 + rise)
        const R = 18 * on
        for (let a = 0; a <= 64; a++) {
            const angle = Math.PI + (a / 64) * Math.PI
            if (lost && hash(a, beat, 5) > 0.45) continue
            const flow = (a + Math.floor(t * 12)) % 16
            r(mid + Math.cos(angle) * R, H - 1 + Math.sin(angle) * R * 1.5, 1, 1, lost ? '#ff5a4a' : flow < 3 ? '#ffffff' : flow < 8 ? '#7dd8ff' : '#3a66e0')
        }
    } else if (info.page === 1) {
        // Pictures of the services circle over his palm.
        const signs: [keyof typeof ICONS, string][] = [['play', '#ff5a4a'], ['chat', '#4ac8ff'], ['pad', '#b48cff'], ['note', '#6ad86a']]
        signs.forEach(([name, colour], i) => {
            const a = t * 0.9 + (i / 4) * Math.PI * 2, x = mid + Math.cos(a) * 14 * on, y = H - 24 + Math.sin(a) * 13 * on
            r(x - 6, y - 5, 12, 11, '#10142c'); r(x - 5, y - 6, 10, 13, '#10142c'); r(x - 5, y - 5, 10, 11, colour)
            ICONS[name].forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') r(x - row.length / 2 + dx, y - 2 + dy, 1, 1, '#ffffff') }))
        })
    } else if (info.page === 2) {
        // The globe turns in a crystal ball.
        const R = 13, cy = H - 24
        for (let y = -R; y <= R; y++) for (let x = -R; x <= R; x++) {
            const far = Math.hypot(x, y)
            if (far > R + 0.3 || far > (R + 1) * on) continue
            const lon = Math.asin(clamp(x / Math.sqrt(R * R - y * y + 1), -1, 1)) * 5 + t * 3.4, land = Math.sin(lon * 0.7) + Math.cos(y * 0.42 + lon * 0.31) * 0.9 + Math.sin(lon * 1.9 + y) * 0.35 > 0.55
            r(mid + x, cy + y, 1, 1, far > R - 1.2 ? '#a8d8ff' : land ? (x + y > 5 ? '#3f9a48' : '#6ad86a') : x + y > 7 ? '#2454a8' : '#3a7ae0')
        }
        r(mid - 6, cy - 9, 4, 1, '#ffffff'); r(mid - 8, cy - 7, 1, 3, '#ffffff')
        if (on > 0.9) { r(mid - 8, cy + R + 2, 17, 2, '#d9a01c'); r(mid - 6, cy + R + 4, 13, 3, '#8a5a18') }
    } else if (info.page === 3) {
        // The book writes itself.
        const y = H - 34 + Math.round((1 - on) * 30) + (beat % 4 < 2 ? 0 : 1)
        r(x0 + 1, y, 36, 24, '#7a3a1c'); r(x0 + 2, y - 1, 16, 23, '#fff4d8'); r(x0 + 20, y - 1, 16, 23, '#f4e4bc'); r(x0 + 18, y, 2, 23, '#c8a878')
        const written = Math.max(0, (s - 1) * 16)
        for (let i = 0; i < 12; i++) { const px = x0 + (i < 6 ? 4 : 22), py = y + 2 + (i % 6) * 3, long = clamp(written - i * 9, 0, 8 + Math.round(hash(i, 3) * 4)); r(px, py, long, 1, i % 4 === 1 ? '#c8483a' : '#5a4a3a') }
        const row = Math.min(11, Math.floor(written / 9)), nx = x0 + (row < 6 ? 4 : 22) + (written % 9), ny = y + 2 + (row % 6) * 3
        for (let i = 0; i < 9; i++) r(nx + i * 0.7, ny - 1 - i, i > 3 ? 3 : 1, 1, i > 3 ? (i % 2 ? '#7db4ff' : '#ffffff') : '#d9a01c')
    } else if (info.page === 4) {
        // One screen for every device in the network.
        const count = Math.min(Math.max(info.online, 1), 12)
        for (let i = 0; i < count; i++) {
            const k = ease((s - 0.7 - i * 0.16) / 0.4) * on, x = x0 + (i % 3) * 13, y = H - 11 - Math.floor(i / 3) * 12
            if (k <= 0) continue
            if (k < 0.7) { twinkle(ctx, x + 5, y + 4, 2, '#ffe04a'); continue }
            if (i % 3 === 1) { r(x + 2, y - 1, 6, 10, '#c8d0e8'); r(x + 3, y, 4, 7, (beat + i) % 9 ? '#4ac8ff' : '#ffffff') }
            else { r(x, y, 11, 7, '#c8d0e8'); r(x + 1, y + 1, 9, 5, (beat + i) % 7 ? (i % 2 ? '#6ad86a' : '#4ac8ff') : '#ffffff'); r(x + 4, y + 7, 3, 1, '#8a94b8'); r(x + 2, y + 8, 7, 1, '#c8d0e8') }
        }
    } else if (info.page === 5) {
        // Two ways: one through the gate, another past it.
        const up = Math.round((1 - on) * 34)
        r(mid + 1, H - 24 + up, 14, 24, '#7f8fa8'); r(mid + 4, H - 18 + up, 8, 18, '#5a2f9a'); for (let i = 0; i < 4; i++) r(mid + 1 + i * 4, H - 27 + up, 2, 3, '#7f8fa8')
        for (let i = 0; i < 10; i++) r(mid + 4 + hash(i, beat >> 1) * 7, H - 17 + up + hash(i, beat >> 1, 3) * 15, 1, 1, '#c8a0ff')
        for (let i = 0; i < 2; i++) for (let j = 0; j < 7; j++) {
            const k = (t * 0.34 + i * 0.5 - j * 0.022) % 1
            if (k < 0) continue
            const x = lerp(x0 - 2, W, k), y = i ? H - 8 : H - 12 - Math.sin(clamp((k - 0.15) / 0.75) * Math.PI) * 25
            if (i && x > mid + 3 && x < mid + 12) continue
            twinkle(ctx, Math.round(x), Math.round(y), j ? 0 : 1, i ? '#7db4ff' : j ? '#ffe04a' : '#ffffff')
        }
    } else if (info.page === 6) {
        // Mushrooms as tall as the load: the processor, the memory, the temperature.
        const caps: [number, string, string][] = [[info.cpu, '#5ad0e8', '#e0ffff'], [info.ram, '#e05ab8', '#ffd0f4'], [info.temp, info.temp >= 75 ? '#ff5a3a' : '#48c8b0', '#d8fff4']]
        caps.forEach(([value, cap, spots], i) => { const h = Math.round(lerp(7, 34, clamp(value / 100)) * ease((s - 0.6 - i * 0.35) / 1.2) * on); if (h > 5) mushroom(d, x0 + i * 12 - Math.round((h * 0.72 - 8) / 2), H - 1, h, cap, spots) })
        for (let i = 0; i < 9; i++) { const k = (t * 0.22 + hash(i, 2)) % 1; if (k < on) r(x0 + hash(i, 1) * 40 + Math.sin(t + i) * 2, H - 6 - k * 40, 1, 1, (beat + i) % 4 ? '#c8ff9a' : '#5ab06a') }
    } else {
        // Gears turn in the air.
        const gears: Gear[] = [{ x: mid - 7, y: H - 18, r: 9, teeth: 8, colour: '#ffcf4a', dark: '#b8801c', way: 1 }, { x: mid + 9, y: H - 32, r: 6, teeth: 6, colour: '#c8d0e8', dark: '#7a86a8', way: -1.4 }]
        for (const gear of gears) {
            const R = gear.r * on
            for (let y = -14; y <= 14; y++) for (let x = -14; x <= 14; x++) {
                const far = Math.hypot(x, y), a = Math.atan2(y, x) + t * 0.9 * gear.way
                if (far < R * 0.36 || far > R + (Math.cos(a * gear.teeth) > 0.1 ? 3 : 0)) continue
                r(gear.x + x, gear.y + y, 1, 1, far < R * 0.56 || x + y > R * 0.9 ? gear.dark : gear.colour)
            }
        }
    }
}

export default function pixel(): Scene {
    const skyLayer = keep<HTMLCanvasElement>()
    const landLayer = keep<HTMLCanvasElement>()
    const caveLayer = keep<HTMLCanvasElement>()
    const pennant = keep<HTMLCanvasElement>()
    const banner = keep<HTMLCanvasElement>()
    const pennants = [0, 1, 2, 3].map(() => keep<HTMLCanvasElement>())
    const play = director()

    // Everything is counted from the line where the page's blocks begin.
    const plan = (info: Info) => {
        const p = cell(info)
        const base = Math.round(info.base / p)
        const left = Math.round(info.left / p), right = Math.round(info.right / p)
        return { p, W: Math.max(1, Math.round(info.w / p)), H: Math.max(1, Math.round(info.h / p)), base, ground: base - 27, roof: base - 20, floor: base - 5, left, right, tall: info.phone ? left : left + 112 }
    }

    const soil = (ctx: Ctx, land: Land, x0: number, y0: number, w: number, h: number, seed: number) => {
        ctx.fillStyle = land.soil
        ctx.fillRect(x0, y0, w, h)
        for (let y = 0; y < h; y += 2) for (let x = 0; x < w; x += 2) {
            const v = hash(x, y, seed)
            if (v > 0.93) { ctx.fillStyle = land.speck; ctx.fillRect(x0 + x, y0 + y, 2 + (v > 0.97 ? 2 : 0), 1) }
            else if (v < 0.012) { ctx.fillStyle = land.stone; ctx.fillRect(x0 + x, y0 + y, 4, 2); ctx.fillStyle = land.speck; ctx.fillRect(x0 + x, y0 + y + 2, 4, 1) }
        }
    }

    const paintSky = (info: Info) => {
        const { W, ground } = plan(info)
        const sky = light(info.hour)
        const h = Math.max(1, ground + 8)
        return sheet(W, h, ctx => {
            const image = ctx.createImageData(W, h)
            for (let y = 0; y < h; y++) for (let x = 0; x < W; x++) {
                const band = Math.min(9, Math.floor((y / h) * 9 + BAYER[(y % 4) * 4 + (x % 4)] / 16)) / 9
                const c = mix(sky.top, sky.low, band)
                const i = (y * W + x) * 4
                image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255
            }
            ctx.putImageData(image, 0, 0)
            // The sun or the moon goes over the free part of the sky with the clock.
            const { tall, right } = plan(info)
            const pass = sky.night ? ((info.hour + 5) % 24) / 11.5 : (info.hour - 6.5) / 12.5
            const cx = Math.round(lerp(tall + 6, right - 10, clamp(pass))), cy = Math.round(ground * 0.62 - Math.sin(clamp(pass) * Math.PI) * ground * 0.42)
            const radius = 6
            for (let y = -radius; y <= radius; y++) for (let x = -radius; x <= radius; x++) {
                const d = Math.hypot(x, y)
                if (d > radius + 0.3) continue
                if (sky.night && Math.hypot(x + 3, y + 2) < radius - 0.6) continue
                ctx.fillStyle = sky.night ? '#f4f0d8' : d > radius - 1.4 ? '#ffd35a' : '#fff0a0'
                ctx.fillRect(cx + x, cy + y, 1, 1)
            }
        })
    }

    const paintLand = (info: Info) => {
        const { W, H, base, ground, roof, floor, left, right, tall } = plan(info)
        const land = LANDS[info.page] ?? LANDS[0]
        const sky = light(info.hour)
        const tone = (hex: string) => css(mix(rgb(hex), sky.tint, sky.shade * 0.9))
        return sheet(W, H, ctx => {
            const r = pen(ctx, tone)
            const d: Draw = { ctx, r, night: sky.night }
            // Hills, or mountains with snow for the servers.
            for (let layer = 0; layer < 2; layer++) for (let x = 0; x < W; x++) {
                const u = x * (layer ? 0.05 : 0.031) + info.page * 7 + layer * 3
                let y = Math.sin(u) * 4 + Math.sin(u * 2.3 + 1) * 2.4
                if (info.page === 2) y = (Math.abs(((u * 1.9) % 2) - 1) * 2 - 1) * (layer ? 6 : 10) + (layer ? 0 : -3)
                const height = Math.round((layer ? 7 : 13) + y)
                r(x, ground - height, 1, height + 4, land.hills[layer])
                if (info.page === 2 && !layer && height > 14) r(x, ground - height, 1, 2 + ((x * 7) % 3), '#ffffff')
            }
            const span = right - tall
            const at = (share: number) => Math.round(tall + share * span)
            if (info.page === 0) {
                cottage(d, info.phone ? left : left + 2, ground)
                for (const [share, h] of [[0.27, 17], [0.36, 13], [0.62, 15]] as const) pine(d, at(share), ground, h)
                if (!info.phone) { oak(d, left + 36, ground); oak(d, left + 78, ground, '#6ab84a'); oak(d, at(0.08), ground) }
                castle(d, right - 34, ground)
            } else if (info.page === 1) {
                const shops = [['#e04848', ICONS.play, '#e02020'], ['#3f8fe0', ICONS.chat, '#2f7fe0'], ['#4fa84a', ICONS.pad, '#3a8a3a'], ['#9a5ad0', ICONS.note, '#7a3ac0'], ['#e8a030', ICONS.chat, '#c07a10']] as const
                const count = info.phone ? 5 : 6
                for (let i = 0; i < count; i++) { const [colour, sign, ink] = shops[i % 5]; shop(d, Math.round(tall + 2 + i * ((span - 20) / (count - 1))), ground, colour, [...sign], ink) }
                if (!info.phone) { oak(d, left + 4, ground, '#d8a040', '#b07a28'); oak(d, left + 60, ground, '#c8883a', '#a06824') }
            } else if (info.page === 2) {
                castle(d, at(0.02), ground - 1, false); castle(d, at(0.4), ground - 2); castle(d, right - 30, ground - 1, false)
                pine(d, at(0.29), ground, 14); pine(d, at(0.74), ground, 16)
                if (!info.phone) { pine(d, left + 10, ground, 14); pine(d, left + 22, ground, 18); castle(d, left + 62, ground, false) }
            } else if (info.page === 3) {
                cottage(d, at(0.42), ground, '#ffffff')
                r(at(0.42) + 30, ground - 8, 2, 8, '#6a4428'); r(at(0.42) + 28, ground - 12, 7, 5, '#c83a3a'); r(at(0.42) + 34, ground - 14, 1, 3, '#ffd23c')
                for (const [share, h] of [[0.02, 20], [0.14, 15], [0.27, 22], [0.76, 21], [0.88, 16], [0.97, 19]] as const) pine(d, at(share) - 4, ground, h, true)
                if (!info.phone) for (const x of [6, 24, 48, 80]) pine(d, left + x, ground, 12 + (x % 9), true)
            } else if (info.page === 4) {
                // One lit window for every device that is in the network now.
                let count = 0
                const lit = () => (info.online < 0 ? hash(count++, 4) > 0.5 : count++ < info.online)
                flats(d, at(0.02), ground, 4, 3, '#a87860', lit); flats(d, at(0.3), ground, 5, 4, '#8a90b0', lit); flats(d, at(0.66), ground, 3, 3, '#b89a68', lit)
                r(right - 6, ground - 20, 1, 20, '#3c3c50'); r(right - 9, ground - 21, 5, 2, '#3c3c50')
                if (!info.phone) { flats(d, left + 6, ground, 3, 2, '#9a8078', () => hash(count++, 9) > 0.6); oak(d, left + 40, ground); oak(d, left + 72, ground, '#5a9a4a') }
            } else if (info.page === 5) {
                cactus(d, at(0.08), ground, 17); signpost(d, at(0.42), ground); cactus(d, at(0.7), ground, 13); cactus(d, at(0.9), ground, 19)
                r(at(0.24), ground - 4, 6, 4, '#f4ecd8'); r(at(0.24) + 1, ground - 3, 1, 1, '#4a3020'); r(at(0.24) + 4, ground - 3, 1, 1, '#4a3020')
                if (!info.phone) { cactus(d, left + 18, ground, 13); cactus(d, left + 70, ground, 10) }
            } else if (info.page === 6) {
                mushroom(d, at(0.02), ground, 20, '#e05ab8', '#ffd0f4'); mushroom(d, at(0.2), ground, 13, '#5ad0e8', '#e0ffff'); tower(d, at(0.44), ground)
                mushroom(d, at(0.7), ground, 25, '#48c8b0', '#d8fff4'); mushroom(d, at(0.9), ground, 15, '#a86ae8', '#f0dcff')
                if (!info.phone) { mushroom(d, left + 8, ground, 13, '#5ad0e8', '#e0ffff'); mushroom(d, left + 40, ground, 10, '#e05ab8', '#ffd0f4'); mushroom(d, left + 82, ground, 15, '#48c8b0', '#d8fff4') }
            } else {
                volcano(d, at(0.5), ground, info.phone ? 27 : 30); forge(d, at(0.06), ground)
                if (!info.phone) { forge(d, left + 60, ground); r(left + 12, ground - 6, 14, 6, '#5c4c50') }
            }
            // Turf, soil, and the tunnel in it.
            soil(ctx, land, 0, ground, W, H - ground, 3)
            for (let x = 0; x < W; x++) {
                const tuft = hash(x, 1, info.page)
                r(x, ground - (tuft > 0.82 ? 2 : tuft > 0.6 ? 1 : 0), 1, 3, land.grass)
                r(x, ground + 2, 1, 1 + Math.floor(hash(x, 2) * 2.4), land.turf)
            }
            // Below the first line of blocks the ground is the same as on the rest of the page.
            soil(ctx, land, 0, base, W, H - base, 5)
            ctx.fillStyle = '#17100f'
            for (let x = 0; x < W; x++) ctx.fillRect(x, roof - Math.floor(hash(x >> 1, 7) * 2), 1, floor - roof + 1 + Math.floor(hash(x >> 1, 7) * 2))
            ctx.fillStyle = '#241a18'
            for (let x = 0; x < W; x += 3) if (hash(x, 11) > 0.55) ctx.fillRect(x, roof + 2 + Math.floor(hash(x, 12) * 9), 2, 1)
            for (let x = 8; x < W; x += 26) {
                ctx.fillStyle = '#8a5a30'; ctx.fillRect(x, roof, 2, floor - roof); ctx.fillRect(x + 13, roof, 2, floor - roof)
                ctx.fillStyle = '#a87040'; ctx.fillRect(x - 1, roof - 1, 17, 2)
            }
            ctx.fillStyle = '#5a4030'
            for (let x = 0; x < W; x += 4) ctx.fillRect(x, floor, 2, 1)
            ctx.fillStyle = '#a8a8bc'
            ctx.fillRect(0, floor - 1, W, 1)
        })
    }

    const outside = (x: number, info: Info) => (((x * cell(info)) % info.w) + info.w) % info.w / cell(info)

    return {
        tile: info => {
            const p = cell(info), n = 96
            const land = LANDS[info.page] ?? LANDS[0]
            return {
                size: n * p,
                image: sheet(n * p, n * p, ctx => {
                    ctx.imageSmoothingEnabled = false
                    const small = sheet(n, n, inner => {
                        soil(inner, land, 0, 0, n, n, 5)
                        // Finds: ore, a fossil, an old bone.
                        land.ore.forEach((colour, i) => {
                            const x = 14 + i * 47, y = 20 + i * 41
                            inner.fillStyle = land.stone; inner.fillRect(x - 1, y - 1, 7, 5)
                            inner.fillStyle = colour
                            for (const [dx, dy] of [[0, 0], [2, 1], [4, 0], [1, 2], [3, 3]]) inner.fillRect(x + dx, y + dy, 1, 1)
                        })
                        inner.fillStyle = land.stone
                        inner.fillRect(58, 14, 9, 1); inner.fillRect(57, 13, 1, 1); inner.fillRect(57, 15, 1, 1); inner.fillRect(67, 13, 1, 1); inner.fillRect(67, 15, 1, 1)
                        for (const [dx, dy] of [[0, 2], [1, 0], [3, 0], [4, 1], [4, 3], [2, 4], [0, 4], [2, 2]]) inner.fillRect(26 + dx, 70 + dy, 1, 1)
                    })
                    ctx.drawImage(small, 0, 0, n * p, n * p)
                }),
            }
        },
        top: {
            fps: 12,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t, since) {
                const { W, ground, roof, floor, left, right, tall } = plan(info)
                const sky = light(info.hour)
                const key = [info.w, info.h, info.base, info.left, info.right, info.page, info.phone, Math.floor(info.hour * 4), info.online].join()
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info)), 0, 0)
                if (sky.night) for (let i = 0; i < W / 5; i++) {
                    const on = Math.floor(t * 2 + hash(i, 3) * 40) % 9
                    ctx.fillStyle = on ? '#ffffff' : '#8f9ad8'
                    ctx.fillRect(Math.floor(hash(i, 1) * W), Math.floor(hash(i, 2) * ground * 0.75), 1, 1)
                }
                for (let i = 0; i < 4; i++) {
                    const x = outside(hash(i, 5) * W + t * (0.7 + i * 0.35), info) - 12, y = 5 + Math.floor(hash(i, 6) * ground * 0.4)
                    ctx.fillStyle = css(mix([255, 255, 255], sky.tint, sky.shade), sky.night ? 0.35 : 0.92)
                    for (const [dx, dy, w, h] of [[0, 3, 22, 3], [3, 1, 9, 3], [10, 0, 7, 3]]) ctx.fillRect(Math.round(x) + dx, y + dy, w, h)
                }
                ctx.drawImage(landLayer(key, () => paintLand(info)), 0, 0)

                const at = (share: number) => Math.round(tall + share * (right - tall))
                const beat = Math.floor(t * 4)
                // Smoke, flags, weather: what lives above the ground.
                const smoke = (x: number, y: number) => { for (let i = 0; i < 4; i++) { const k = (t * 0.6 + i / 4) % 1; ctx.fillStyle = `rgb(235 235 245 / ${0.6 * (1 - k)})`; ctx.fillRect(Math.round(x + Math.sin(k * 5 + i) * 2 + k * 3), Math.round(y - k * 13), 2 + Math.round(k * 2), 2 + Math.round(k * 2)) } }
                const banner = (x: number, y: number) => {
                    if (!info.flag) { ctx.fillStyle = '#e04848'; for (let i = 0; i < 9; i++) ctx.fillRect(x + i, y + (Math.floor(i / 3 + beat) % 2), 1, 5); return }
                    const image = pennant(info.flag, () => smallFlag(info.flag))
                    for (let i = 0; i < 12; i++) ctx.drawImage(image, i, 0, 1, 9, x + i, y + (Math.floor(i / 4 + beat) % 2), 1, 9)
                }
                if (info.page === 0) { smoke((info.phone ? left : left + 2) + 18, ground - 23); banner(right - 34 + 16, ground - 31) }
                if (info.page === 2) banner(at(0.4) + 16, ground - 33)
                if (info.page === 3) {
                    smoke(at(0.42) + 18, ground - 23)
                    ctx.fillStyle = '#ffffff'
                    for (let i = 0; i < W / 4; i++) ctx.fillRect(Math.floor(outside(hash(i, 1) * W + Math.sin(t + i) * 3, info)), Math.floor((hash(i, 2) * ground + t * (5 + hash(i, 3) * 6)) % ground), 1, 1)
                }
                if (info.page === 6) for (let i = 0; i < 14; i++) { ctx.fillStyle = (beat + i) % 5 ? '#c8ff9a' : '#5ab06a'; ctx.fillRect(Math.round(outside(hash(i, 1) * W + Math.sin(t * 0.7 + i) * 6, info)), Math.round(ground - 5 - hash(i, 2) * 20 + Math.sin(t + i * 2) * 3), 1, 1) }
                if (info.page === 7) { smoke(at(0.06) + 20, ground - 28); smoke(at(0.5) + (info.phone ? 27 : 30), ground - 33) }
                if (!sky.night && info.page !== 3) for (let i = 0; i < 2; i++) { const x = Math.round(outside(t * (5 + i) + i * 60, info)), y = 9 + i * 5; ctx.fillStyle = '#30304a'; if ((beat + i) % 2) { ctx.fillRect(x, y, 1, 1); ctx.fillRect(x + 1, y + 1, 1, 1); ctx.fillRect(x + 2, y, 1, 1) } else ctx.fillRect(x, y + 1, 3, 1) }
                const asleep = info.hour >= 22 || info.hour < 7
                const tone = (hex: string) => css(mix(rgb(hex), sky.tint, sky.shade * 0.5))
                const cat = sprite(asleep ? 'nap' : 'cat', tone, 'c' + Math.floor(info.hour * 4))
                const catX = info.phone ? at(0.46) : left + 58
                if (info.page === 0) {
                    ctx.drawImage(cat, catX, ground - cat.height + 1)
                    if (asleep) { ctx.fillStyle = '#ffffff'; const k = Math.floor(t * 1.5) % 3; snore(ctx, catX + 10 + k * 2, ground - 13 - k * 3) }
                }

                // A section opens with a spell: stars run over the land and go out behind.
                if (since < 2.6) for (let i = 0; i < 46; i++) {
                    const born = 0.1 + (i / 46) * 1.1, age = (since - born) / 1.2
                    if (age < 0 || age > 1) continue
                    const x = Math.round(lerp(left, right, i / 46) + (hash(i, 61) - 0.5) * 6), y = Math.round(ground - 20 - Math.sin((i / 46) * Math.PI) * 14 + (hash(i, 62) - 0.5) * 12 + age * age * 14)
                    twinkle(ctx, x, y, age < 0.35 ? 1 : 0, age < 0.35 ? '#ffffff' : i % 3 ? '#ffe04a' : '#7db4ff')
                }

                // The tunnel: lanterns, then the wizard in his cart.
                const dead = info.tone === 'bad'
                for (let x = 15, i = 0; x < W; x += 26, i++) {
                    const on = !dead && (info.tone !== 'warn' || (beat + i) % 5 > 0)
                    if (on) { ctx.fillStyle = 'rgb(255 190 90 / 0.13)'; const k = (beat + i * 3) % 7 ? 0 : 1; ctx.fillRect(x - 6 + k, roof + 1, 13 - 2 * k, floor - roof - 2); ctx.fillRect(x - 3, roof + 1, 7, floor - roof - 2) }
                    ctx.fillStyle = on ? '#ffe08a' : '#4a4038'; ctx.fillRect(x, roof + 1, 1, 2)
                }
                if (dead) {
                    const x = info.phone ? at(0.58) : at(0.3)
                    for (let i = 0; i < 26; i++) { ctx.fillStyle = i % 3 ? '#6d5444' : '#8a6a54'; const a = hash(i, 21) * 20, b = hash(i, 22) * 13; ctx.fillRect(Math.round(x + a), Math.round(floor - 2 - b * (1 - Math.abs(a - 10) / 14)), 3 + (i % 2), 3) }
                    const dig = beat % 2
                    ctx.drawImage(sprite('digger'), x - 13, floor - 12)
                    // His staff burns the way through.
                    ctx.fillStyle = dig ? '#fff6c0' : '#7db4ff'; ctx.fillRect(x - 3, floor - 8, 4 + dig * 2, 1)
                    ctx.fillStyle = '#8a6a54'
                    for (let i = 0; i < 4; i++) { const k = (t * 1.6 + i / 4) % 1; ctx.fillRect(Math.round(x - 4 - k * 9), Math.round(floor - 5 - Math.sin(k * Math.PI) * 7), 1, 1) }
                    ctx.drawImage(sprite('letters'), x - 30, floor - 5); ctx.drawImage(sprite('letters'), x - 24, floor - 5)
                    return
                }
                const trip = tripTime(info, 22, 9)
                const x = open(info) ? Math.round(((t / trip) % 1.15) * (W + 40) - 20) : Math.round(info.phone ? left + 8 : tall - 40)
                const jolt = open(info) && Math.floor(t * 8) % 9 === 0 ? 1 : 0
                ctx.fillStyle = 'rgb(255 240 170 / 0.22)'
                for (let i = 0; i < 26; i++) { const spread = Math.min(6, 1 + i * 0.3); ctx.fillRect(x + 11 + i, Math.round(floor - 11 - spread), 1, Math.round(spread * 2)) }
                ctx.drawImage(sprite('letters'), x - 4, floor - 9 - jolt); ctx.drawImage(sprite('letters'), x - 1, floor - 11 - jolt)
                ctx.drawImage(sprite('cart'), x, floor - 13 - jolt)
            },
        },
        // The page ends in a cave: crystals, a chest and a dragon that has slept through it all.
        bottom: {
            fps: 4,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info)
                const W = Math.round(info.w / p), H = Math.round(info.h / p)
                const left = Math.round(info.left / p), right = Math.round(info.right / p)
                const land = LANDS[info.page] ?? LANDS[0]
                const nav = info.phone ? 28 : 4
                const floor = H - nav
                const hot = info.page === 7
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(caveLayer([W, H, info.page].join(), () => sheet(W, H, inner => {
                    const top = info.phone ? 10 : 12
                    for (let x = 0; x < W; x++) {
                        const edge = top + Math.floor(hash(x >> 2, 31) * 4) + (hash(x >> 3, 33) > 0.72 ? Math.floor(hash(x, 32) * 3) + 4 : 0)
                        inner.fillStyle = land.speck; inner.fillRect(x, edge - 2, 1, 2)
                        inner.fillStyle = css(mix(rgb(land.speck), [8, 6, 16], 0.72)); inner.fillRect(x, edge, 1, H - edge)
                        const bump = Math.floor(hash(x >> 2, 35) * 3)
                        inner.fillStyle = land.stone; inner.fillRect(x, floor - bump, 1, 1)
                        inner.fillStyle = land.speck; inner.fillRect(x, floor - bump + 1, 1, H)
                    }
                    const gem = (x: number, h: number, colour: string, shine: string) => { for (let y = 0; y < h; y++) { const half = y < 3 ? y * 0.5 : 1.6; inner.fillStyle = colour; inner.fillRect(Math.round(x - half), floor - h + y, Math.round(half * 2) + 1, 1) } inner.fillStyle = shine; inner.fillRect(x, floor - h + 2, 1, h - 4) }
                    const colours: [string, string][] = hot ? [['#ff7a2b', '#ffe066'], ['#e04848', '#ffb0a0']] : [['#3fc8e8', '#d8ffff'], ['#c86ae8', '#ffe0ff'], ['#5ae89a', '#e0ffe8']]
                    for (let i = 0; i < W / 12; i++) { const x = Math.floor(hash(i, 41) * W); if (x > right - 62 && x < right - 2) continue; const [a, b] = colours[i % colours.length]; gem(x, 5 + Math.floor(hash(i, 42) * 8), a, b); gem(x + 3, 4 + Math.floor(hash(i, 43) * 4), a, b) }
                    // Gold under the dragon.
                    for (let x = right - 58; x < right - 4; x++) { const h = Math.round(5 * Math.sin(((x - right + 58) / 54) * Math.PI) + hash(x, 44) * 2); for (let y = 0; y < h; y++) { inner.fillStyle = hash(x, y, 45) > 0.75 ? '#fff0a0' : hash(x, y, 46) > 0.4 ? '#ffd23c' : '#d99a1c'; inner.fillRect(x, floor - y, 1, 1) } }
                    inner.drawImage(sprite('chest'), left + (info.phone ? 6 : 10), floor - 8)
                })), 0, 0)
                const breath = Math.floor(t * 0.8) % 2
                ctx.drawImage(sprite('dragon'), right - 50, floor - 15 + breath)
                ctx.fillStyle = '#ffffff'
                const k = Math.floor(t * 1.2) % 4
                snore(ctx, right - 54 - k, floor - 15 - k * 3)
                for (let i = 0; i < 6; i++) if ((Math.floor(t * 2) + i * 3) % 7 === 0) { const x = Math.floor(hash(i, 51) * W), y = floor - 4 - Math.floor(hash(i, 52) * 10); ctx.fillRect(x, y, 1, 1); ctx.fillRect(x - 1, y + 1, 3, 1); ctx.fillRect(x, y + 2, 1, 1) }
            },
        },
        // The wizard. He has one stage for everything: the ground to the right of him and the air above.
        dial: {
            fps: 12,
            height: 168,
            scale: info => 1 / dialCell(info),
            draw(ctx, info, t) {
                const W = Math.round(info.w / dialCell(info)), H = Math.round(info.h / dialCell(info))
                ctx.imageSmoothingEnabled = false
                const act = play(info, t), { name, s, on } = act, beat = Math.floor(t * 4), lost = info.gap >= 0
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                const top = H - 34, breath = beat % 8 < 4 ? 0 : 1
                // The staff goes up with a spell; the orb is where the magic comes from.
                const lift = Math.round(on * 9), handX = 25 + Math.round(on * 2), handY = top + 27 - lift, orbX = handX + 1, orbY = handY - 12
                const spark = lost ? '#ff6a4a' : '#7db4ff'

                // A magic circle on the ground, wherever something comes out of it.
                if (name === 'flag' || name === 'speed' || name === 'trick') {
                    const cx = Math.round((32 + W) / 2), half = Math.round(19 * on)
                    for (let x = -half; x <= half; x++) { const lit = (x + 40 + Math.floor(t * 9)) % 7 < 3; r(cx + x, H - 1, 1, 1, lit ? '#bfe0ff' : '#3a66e0') }
                }
                if (name === 'trick') trick(ctx, info, t, act, W, H)
                if (name === 'flag') {
                    // The flag of the server climbs out of the circle on its pole.
                    const rise = Math.round((1 - on) * 50), px = 33, py = H - 48 + rise
                    ctx.save(); ctx.beginPath(); ctx.rect(0, 0, W, H - 1); ctx.clip()
                    r(px, py, 2, 60, '#c8a05a'); r(px, py - 2, 2, 2, '#ffe04a')
                    const cloth = banner([info.flag, W].join(), () => smallFlag(info.flag, 33, 23))
                    for (let i = 0; i < 33; i++) ctx.drawImage(cloth, i, 0, 1, 23, px + 2 + i, py + 1 + Math.round(Math.sin(i * 0.32 - t * 4) * Math.min(1.4, i * 0.12)), 1, 23)
                    ctx.restore()
                    if (info.ping && on > 0.95) { const text = info.ping + ' мс', x = Math.round((37 + W - wide(text)) / 2); write(ctx, text, x + 1, H - 14, '#10142c'); write(ctx, text, x, H - 15, info.ping < 200 ? '#8dff8e' : '#ffe04a') }
                }
                if (name === 'speed') {
                    // A whirlwind: as tall and as quick as the line.
                    const force = pace(info.down), tall = Math.round(lerp(10, 40, force) * on), cx = 50
                    for (let y = 0; y < tall; y++) {
                        const half = 1.5 + y * 0.36 + (y > tall - 4 ? 1 : 0), x = cx + Math.sin(y * 0.22 + t * 2) * 2 * (y / 20), turn = t * lerp(4, 15, force) + y * 0.8
                        r(x - half, H - 2 - y, half * 2, 1, y % 3 ? '#2c4a9c' : '#223a80')
                        for (let i = 0; i < 2; i++) { const a = turn + i * Math.PI, front = Math.sin(a) > -0.2; if (front) r(x + Math.cos(a) * half - 1, H - 2 - y, 3, 1, y % 4 === 0 ? '#ffffff' : '#8fc0ff') }
                    }
                    for (let i = 0; i < 4; i++) { const k = (t * lerp(0.15, 0.6, force) + i / 4) % 1, a = t * 5 + i * 2, y = k * tall; if (on > 0.8) { const x = cx + Math.cos(a) * (3 + y * 0.36); ctx.drawImage(sprite('letters'), Math.round(x) - 2, Math.round(H - 4 - y)) } }
                    if (on > 0.95) { const text = '↓' + Math.round(info.down); const x = W - wide(text); r(x - 1, 4, wide(text) + 2, 7, '#000000'); write(ctx, text, x, 5, '#8dff8e') }
                }
                if (name === 'road' && on > 0) {
                    // Stop by stop in the air above him; letters fly along what is already laid.
                    const n = info.road.length, step = (W - 14) / (n - 1), far = laid(info, act), y = 9
                    const x = (i: number) => Math.round(7 + i * step)
                    for (let px = x(0) + 7; px < Math.min(x(0) + far * step, W - 14); px++) { const i = Math.floor((px - 7) / step + 0.5); if (Math.abs(px - x(i)) < 7) continue; if ((px + Math.floor(t * 6)) % 3) r(px, y + (px % 2), 1, 1, px % 4 ? '#ffe04a' : '#ffffff') }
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
                        ctx.drawImage(sprite('letters'), Math.round(lx) - 2, y + 7 + (beat % 2))
                    }
                }

                // The wizard himself: he breathes, blinks and sweats when the router is hot.
                const image = sprite('wizard')
                ctx.drawImage(image, 0, 0, 24, 24, 0, top + breath, 24, 24)
                ctx.drawImage(image, 0, 24, 24, 10, 0, top + 24, 24, 10)
                if (beat % 17 === 0) { r(8, top + 17 + breath, 2, 1, '#f2b98c'); r(14, top + 17 + breath, 2, 1, '#f2b98c') }
                if (lost) { r(7, top + 15 + breath, 3, 1, '#ffffff'); r(14, top + 15 + breath, 3, 1, '#ffffff'); r(11, top + 20 + breath, 2, 2, '#7a3028') }
                if (info.temp >= 75) { const drop = beat % 6; r(5, top + 15 + drop, 1, 2, '#6cc8ff'); r(18, top + 15 + ((drop + 3) % 6), 1, 2, '#6cc8ff') }
                // Stars of the hat light up one after another.
                const stars = [[11, 4], [14, 7], [8, 8], [10, 10], [15, 10]] as const, bright = stars[Math.floor(t * 1.5) % 5]
                r(bright[0], top + bright[1] + breath, 1, 1, '#ffffff')
                // The sleeve, the hand and the staff.
                for (let i = 0; i <= 8; i++) { const k = i / 8; r(lerp(19, handX - 2, k), lerp(top + 23, handY - 1, k) + breath * (1 - k), 4, 5, i > 5 ? '#3a66e0' : '#3458c8') }
                r(handX - 1, handY + 4, 2, 1, '#213b92')
                r(orbX, orbY + 3, 1, H - lift - orbY - 3, '#a8703a'); r(orbX + 1, orbY + 3, 1, H - lift - orbY - 3, '#7a4a28')
                r(orbX - 1, orbY + 2, 4, 1, '#d9a01c'); r(orbX - 2, orbY, 1, 2, '#d9a01c'); r(orbX + 3, orbY, 1, 2, '#d9a01c')
                r(handX, handY, 3, 3, '#f2b98c')
                const flare = on > 0.1 && beat % 2 === 0
                r(orbX - 1, orbY - 2, 4, 4, flare ? '#ffffff' : spark); r(orbX, orbY - 3, 2, 1, spark); r(orbX - 1, orbY - 2, 1, 1, '#ffffff')
                if (on > 0.1 && s < 4) for (let i = 0; i < 7; i++) { const k = (t * 1.3 + hash(i, 1)) % 1, a = hash(i, 2) * 6.28; twinkle(ctx, Math.round(orbX + 0.5 + Math.cos(a) * k * 9), Math.round(orbY - 1 + Math.sin(a) * k * 8), k < 0.3 ? 1 : 0, k < 0.4 ? '#fff6c0' : lost ? '#ff6a4a' : i % 2 ? '#ffe04a' : '#7db4ff') }
            },
        },
    }
}
