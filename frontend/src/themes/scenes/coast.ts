import { clamp, css, director, ease, hash, keep, lerp, mix, open, pace, rgb, sheet, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'
import { BAYER, light, painter, pen, pixelRoad, smallFlag, smallFlags, wide, write, type Pen, type Sprites } from './sprites'

// The Quiet Coast: a rainy shore at the end of the map. A messenger in a yellow
// raincoat walks from beacon to beacon with letters, rays of fog sail over the
// cliffs, seaweed waves from the water. Everything here is drawn for this panel.

const cell = (info: Info) => (info.phone ? 3 : 4)
const dialCell = (info: Info) => (info.h >= 165 ? 3 : 2)

const HOLO = '#7fe3e0', MUSTARD = '#f2b632', CREAM = '#f2e8d0', CORAL = '#d8604a'

type Shore = { moss: string; edge: string; rock: string; cliffs: [string, string]; speck: string }
const SHORES: Shore[] = [
    { moss: '#5f8064', edge: '#3a5a4c', rock: '#26343a', cliffs: ['#5d7680', '#3f565f'], speck: '#33454b' },
    { moss: '#7a7f5e', edge: '#525a44', rock: '#2c3336', cliffs: ['#6d7478', '#4b5459'], speck: '#3b4447' },
    { moss: '#4f7f7c', edge: '#2f5a5c', rock: '#20323a', cliffs: ['#54788a', '#375766'], speck: '#2d444e' },
    { moss: '#6a7488', edge: '#475066', rock: '#282d3c', cliffs: ['#66708c', '#474f68'], speck: '#383f52' },
    { moss: '#6b8458', edge: '#465e40', rock: '#29332e', cliffs: ['#6b7c72', '#48574f'], speck: '#38443d' },
    { moss: '#8a7a58', edge: '#5e5340', rock: '#332d2a', cliffs: ['#7c7268', '#564e48'], speck: '#443c37' },
    { moss: '#4c8a78', edge: '#2c5e56', rock: '#1f3134', cliffs: ['#4c7a80', '#31565d'], speck: '#2b4448' },
    { moss: '#7a6470', edge: '#54444f', rock: '#2e2830', cliffs: ['#74687a', '#504757'], speck: '#3e3640' },
]

const SPRITES: Sprites = {
    walk0: { rows: ['...YYYY...', '..YYYYYY..', '..YYYYss..', '..YYYsks..', '...YYss...', '..rrrrrr..', '.YYYYYYr..', '.YYYYYYYs.', '.YYyYYYY..', '.YYyYYYY..', '.YYYYYYY..', '..yyyyyy..', '...bb.bb..', '..bb...bb.', '..oo...oo.'], colours: { Y: '#f2b632', y: '#c48a1c', s: '#e8b48c', k: '#1c2428', r: '#d8604a', b: '#38505c', o: '#5a3a28' } },
    walk1: { rows: ['...YYYY...', '..YYYYYY..', '..YYYYss..', '..YYYsks..', '...YYss...', '..rrrrrr..', '.rYYYYYY..', '.YYYYYYYs.', '.YYyYYYY..', '.YYyYYYY..', '.YYYYYYY..', '..yyyyyy..', '...bbbb...', '...bbbb...', '...oooo...'], colours: { Y: '#f2b632', y: '#c48a1c', s: '#e8b48c', k: '#1c2428', r: '#d8604a', b: '#38505c', o: '#5a3a28' } },
    rest: { rows: ['...YYYY...', '..YYYYYY..', '..YYYYss..', '..YYYsks..', '...YYss...', '..rrrrrr..', '.YYYYYYY..', '.YYyYYYYs.', '.YYyYYbbb.', '.YYYYbbbbb', '..yyyoo.oo'], colours: { Y: '#f2b632', y: '#c48a1c', s: '#e8b48c', k: '#1c2428', r: '#d8604a', b: '#38505c', o: '#5a3a28' } },
    cart: { rows: ['...wwwww......', '...wrwrw.ccc..', '...wwrww.cCc..', '.cccccc..ccc..', '.cCCCCc.wwwww.', '.cCCCCc.wrwrw.', 'hhhhhhhhhhhhhh', '.hhhhhhhhhhhh.', '...oOo..oOo...', '...oOo..oOo...', '...ooo..ooo...'], colours: { w: '#f8f4e8', r: '#d8604a', c: '#8a6238', C: '#b8864c', h: '#4a7a80', o: '#20282c', O: '#8a9aa0' } },
    like: { rows: ['....aa...', '...aaa...', '...aa....', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', '..aaaaa..'], colours: { a: '#f2b632', b: '#7fe3e0' } },
    duck: { rows: ['..YYY....', '.YYkYY...', 'ooYYYY..Y', '..YYYYYYY', '.YYYyyYYY', '.YYYYYYY.'], colours: { Y: '#ffd23c', y: '#d99a1c', k: '#20282c', o: '#ff7a2c' } },
    palm: { rows: ['.g..g..g.', '.g..g..g.', '.gg.g.gg.', '..g.g.g.g', '..ggggg.g', '..gGgGggg', '..ggggggg', '...ggggg.', '....ggg..', '....gG...', '....gg...'], colours: { g: '#4fae94', G: '#2c7a68' } },
    thumb: { rows: ['....gg...', '....gg...', '...ggg...', '..ggggg..', '..gGGGg..', '..ggggg..', '..gGGGg..', '..ggggg..', '...ggg...', '....gG...', '....gg...'], colours: { g: '#4fae94', G: '#2c7a68' } },
    letter: { rows: ['..w..', '.ww..', 'wwwww', '.www.'], colours: { w: '#ffffff' } },
    // A ray of fog with a lantern in its tail.
    ray0: { rows: ['............mm............', '..........mmmmmm..........', 'm......mmmmmmmmmmmm......m', '.mmmmmmmmmmMMMMmmmmmmmmmm.', '...mmmmmmmMMMMMMmmmmmmm...', '......mmmmmMMMMmmmmm......', '.........mmmmmmmm.........', '...........mmmm...........', '............mm............', '............m.............', '...........m..............'], colours: { m: '#dfeeec', M: '#b4d2d0' } },
    ray1: { rows: ['..........................', '...........mmmm...........', '........mmmmmmmmmm........', '.....mmmmmmMMMMmmmmmm.....', '...mmmmmmmMMMMMMmmmmmmm...', '.mmmm.mmmmmMMMMmmmmm.mmmm.', 'm........mmmmmmmm........m', '...........mmmm...........', '............mm............', '.............m............', '..............m...........'], colours: { m: '#dfeeec', M: '#b4d2d0' } },
}
const sprite = painter(SPRITES)

/** Signs of the sections, projected over the shore. */
const SIGNS = [
    ['#########', '#.......#', '#.....#.#', '#....##.#', '#.#.##..#', '#.####..#', '.#.##..#.', '..#...#..', '...###...'],
    ['####.####', '#..#.#..#', '#..#.#..#', '####.####', '.........', '####.####', '#..#.#..#', '#..#.#..#', '####.####'],
    ['..#####..', '.#..#..#.', '#...#...#', '#########', '#...#...#', '#########', '#...#...#', '.#..#..#.', '..#####..'],
    ['#######..', '#.....##.', '#.###..#.', '#......#.', '#.####.#.', '#......#.', '#.###..#.', '#......#.', '########.'],
    ['#########', '#.......#', '#.......#', '#.......#', '#.......#', '#########', '...###...', '...###...', '.#######.'],
    ['##.....##', '###...###', '.##...##.', '..##.##..', '...###...', '....#....', '....#....', '....#....', '....#....'],
    ['...#.....', '...#.....', '..##.....', '..#.#....', '###.#.###', '....#.#..', '.....##..', '.....#...', '.....#...'],
    ['...###...', '.#.###.#.', '..#####..', '###...###', '###...###', '###...###', '..#####..', '.#.###.#.', '...###...'],
]

type Draw = { ctx: Ctx; r: Pen; night: boolean }
const glass = (d: Draw, x: number, y: number, w: number, h: number, lit = true) => { d.ctx.fillStyle = d.night ? (lit ? '#ffd888' : '#1a262c') : '#a8d0d4'; d.ctx.fillRect(Math.round(x), Math.round(y), w, h) }
function hut(d: Draw, x: number, g: number) {
    const { r } = d
    r(x + 1, g - 10, 20, 10, '#7a5a44'); for (let i = 0; i < 5; i++) r(x + 1, g - 9 + i * 2, 20, 1, '#644836')
    for (let i = 0; i < 6; i++) r(x - 2 + i, g - 11 - i, 26 - i * 2, 1, i > 3 ? '#6f8f6a' : '#4f6f58')
    r(x + 16, g - 20, 3, 6, '#5c5450'); glass(d, x + 4, g - 7, 4, 4); r(x + 12, g - 7, 5, 7, '#3c2a22')
}
function beacon(d: Draw, x: number, g: number, h: number) {
    const { r } = d
    for (let y = 0; y < h; y++) { const half = Math.round(lerp(5, 3, y / h)); r(x - half, g - 1 - y, half * 2 + 1, 1, Math.floor(y / 5) % 2 ? CORAL : CREAM); r(x + half - 1, g - 1 - y, 2, 1, Math.floor(y / 5) % 2 ? '#a84434' : '#c8bca0') }
    r(x - 5, g - h - 1, 11, 1, '#3a464c'); r(x - 3, g - h - 6, 7, 5, '#2a343a'); r(x - 4, g - h - 7, 9, 1, '#3a464c'); r(x - 2, g - h - 9, 5, 2, '#3a464c'); r(x, g - h - 11, 1, 2, '#3a464c')
    glass(d, x - 1, g - 9, 2, 3); r(x - 1, g - 4, 3, 4, '#3c2a22')
}
function crates(d: Draw, x: number, g: number) {
    const { r } = d
    for (const [dx, dy, w, colour] of [[0, 0, 20, '#a8564a'], [21, 0, 18, '#4a7a80'], [4, 9, 19, '#c4943c'], [24, 9, 14, '#6f8f6a']] as const) { r(x + dx, g - dy - 8, w, 8, colour); for (let i = 2; i < w - 1; i += 3) r(x + dx + i, g - dy - 7, 1, 6, i % 2 ? '#26343a' : '#3a464c') }
    r(x + 46, g - 34, 2, 34, '#8a7a58'); r(x + 30, g - 33, 30, 2, '#8a7a58'); r(x + 33, g - 31, 1, 9, '#c8d0d0'); r(x + 31, g - 22, 5, 4, '#c4943c')
}
function mast(d: Draw, x: number, g: number) {
    const { r } = d
    for (let y = 0; y < 36; y++) { const half = Math.round(lerp(6, 1, y / 36)); r(x - half, g - y, 1, 1, '#8a9aa0'); r(x + half, g - y, 1, 1, '#6a7a80'); if (y % 6 === 0) r(x - half, g - y, half * 2, 1, '#6a7a80') }
    for (const [dx, dy] of [[-9, 24], [4, 17]]) { r(x + dx, g - dy, 7, 1, CREAM); r(x + dx + 1, g - dy + 1, 5, 1, CREAM); r(x + dx + 2, g - dy + 2, 3, 1, '#c8bca0') }
}
function pods(d: Draw, x: number, g: number, lit: (i: number) => boolean) {
    const { r } = d
    for (let row = 0; row < 2; row++) for (let i = 0; i < 5; i++) { const px = x + i * 13 + row * 6, py = g - row * 10; if (row && i > 3) continue; r(px + 1, py - 9, 10, 9, '#c8c0a8'); r(px, py - 7, 12, 6, '#c8c0a8'); r(px + 8, py - 8, 3, 7, '#a09880'); glass(d, px + 3, py - 6, 5, 3, lit(row * 5 + i)) }
}
function mill(d: Draw, x: number, g: number) { const { r } = d; for (let y = 0; y < 30; y++) { const half = y < 12 ? 2 : 1; r(x - half, g - y, half * 2 + 1, 1, CREAM); r(x + half, g - y, 1, 1, '#a8a08c') } r(x - 4, g - 2, 9, 2, '#6a7a80') }
function shed(d: Draw, x: number, g: number) {
    const { r } = d
    r(x, g - 15, 30, 15, '#6a5a60'); for (let i = 0; i < 30; i += 3) r(x + i, g - 15, 1, 15, '#58494f'); r(x - 2, g - 17, 34, 3, '#8a4a40'); r(x + 5, g - 10, 12, 10, '#2a2226'); r(x + 7, g - 5, 8, 2, '#ff9a3c'); glass(d, x + 21, g - 11, 5, 4)
}

export default function coast(): Scene {
    const skyLayer = keep<HTMLCanvasElement>(), landLayer = keep<HTMLCanvasElement>(), poolLayer = keep<HTMLCanvasElement>(), pennant = keep<HTMLCanvasElement>(), banner = keep<HTMLCanvasElement>()
    const pennants = smallFlags(), play = director()

    // Everything is counted from the line where the page's blocks begin.
    const plan = (info: Info) => {
        const p = cell(info), base = Math.round(info.base / p), left = Math.round(info.left / p), right = Math.round(info.right / p)
        return { W: Math.max(1, Math.round(info.w / p)), H: Math.max(1, Math.round(info.h / p)), base, shore: base - 11, sea: base - 26, left, right, tall: info.phone ? left : left + 104 }
    }
    const overcast = (c: RGB, night: boolean): RGB => mix(c, night ? [24, 38, 48] : [150, 170, 172], night ? 0.5 : 0.62)

    const paintSky = (info: Info) => {
        const { W, sea } = plan(info), sky = light(info.hour), h = Math.max(1, sea + 2)
        const top = overcast(sky.top, sky.night), low = overcast(sky.low, sky.night)
        return sheet(W, h, ctx => {
            const image = ctx.createImageData(W, h)
            for (let y = 0; y < h; y++) for (let x = 0; x < W; x++) {
                const c = mix(top, low, Math.min(7, Math.floor((y / h) * 7 + BAYER[(y % 4) * 4 + (x % 4)] / 16)) / 7), i = (y * W + x) * 4
                image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255
            }
            ctx.putImageData(image, 0, 0)
        })
    }
    const paintLand = (info: Info) => {
        const { W, H, base, shore, sea, left, right, tall } = plan(info), land = SHORES[info.page] ?? SHORES[0], sky = light(info.hour)
        const tone = (hex: string) => css(mix(rgb(hex), sky.tint, sky.shade * 0.85))
        return sheet(W, H, ctx => {
            const r = pen(ctx, tone), d: Draw = { ctx, r, night: sky.night }
            // Flat-topped cliffs in two rows, with streams that fall into the sea.
            for (let layer = 0; layer < 2; layer++) {
                let x = 0
                for (let i = 0; x < W; i++) {
                    const w = 12 + Math.floor(hash(i, layer, info.page + 3) * 26), h = Math.round((layer ? 5 : 13) + hash(i, layer + 5, info.page) * (layer ? 9 : 15))
                    for (let k = 0; k < w; k++) { const slope = Math.min(k, w - k, 4), y = sea - h - slope + (hash(x + k, layer) > 0.7 ? 1 : 0); r(x + k, y, 1, sea - y, land.cliffs[layer]); r(x + k, y, 1, 1, layer ? land.moss : '#8fa89a'); if (hash(x + k, 9, layer) > 0.8) r(x + k, y + 3, 1, h * 0.6, land.speck) }
                    if (hash(i, 7, info.page) > 0.8) for (let y = sea - h - 3; y < sea; y++) if (hash(y, i, 8) > 0.25) r(x + w * 0.5 + (y % 9 === 0 ? 1 : 0), y, 1, 1, '#9fbcc0')
                    x += w - 2
                }
            }
            // The sea and the shore.
            for (let y = sea; y < base; y++) { r(0, y, W, 1, (y - sea) % 5 === 0 ? '#6f9aa0' : y < sea + 6 ? '#557f88' : '#466e78') }
            r(0, shore + 3, W, H - shore, land.rock)
            for (let x = 0; x < W; x++) { const up = Math.round(Math.sin(x * 0.07 + info.page) * 1.4 + hash(x >> 1, 2) * 1.2); r(x, shore - up, 1, 5 + up, land.moss); r(x, shore + 3, 1, 1 + Math.floor(hash(x, 4) * 3), land.edge); if (hash(x, 5) > 0.93) r(x, shore - up - 2, 1, 2, land.moss) }
            ctx.fillStyle = land.speck; for (let y = shore + 8; y < H; y += 3) for (let x = 0; x < W; x += 3) if (hash(x, y, 6) > 0.9) ctx.fillRect(x, y, 2, 1)
            const span = right - tall, at = (share: number) => Math.round(tall + share * span), g = shore
            if (info.page === 0) { hut(d, info.phone ? left : left + 2, g); beacon(d, right - 12, g, 26); if (!info.phone) { beacon(d, left + 78, sea + 3, 12); beacon(d, at(0.42), sea + 2, 10) } }
            else if (info.page === 1) { crates(d, at(0.06), g); if (!info.phone) crates(d, at(0.6), g) }
            else if (info.page === 2) { beacon(d, at(0.12), g, 20); beacon(d, at(0.48), g, 28); beacon(d, at(0.86), g, 17) }
            else if (info.page === 3) { mast(d, at(0.2), g); mast(d, at(0.82), g); hut(d, at(0.4), g) }
            else if (info.page === 4) { let count = 0; const lit = () => (info.online < 0 ? hash(count++, 4) > 0.5 : count++ < info.online); pods(d, at(info.phone ? 0.02 : 0.05), g, lit); if (!info.phone) pods(d, at(0.6), g, lit) }
            else if (info.page === 5) { r(at(0.44), g - 17, 2, 17, '#7a5a3a'); r(at(0.44) - 11, g - 16, 12, 5, '#c4943c'); r(at(0.44) + 1, g - 10, 12, 5, '#4a7a80'); for (const s of [0.14, 0.72]) { const x = at(s); for (let i = 0; i < 22; i++) { const y = Math.round(Math.sin((i / 21) * Math.PI) * 3); r(x + i, g - 9 + y, 1, 1, '#c8a878'); if (i % 2) r(x + i, g - 5 + y, 1, 1, '#8a6238') } r(x - 1, g - 12, 2, 13, '#7a5a3a'); r(x + 21, g - 12, 2, 13, '#7a5a3a') } }
            else if (info.page === 6) { mill(d, at(0.2), g); mill(d, at(0.78), g); r(at(0.46), g - 12, 14, 12, '#c8c0a8'); r(at(0.46) + 2, g - 10, 4, 7, '#2a343a'); r(at(0.46) + 3, g - 7, 2, 4, CORAL); glass(d, at(0.46) + 8, g - 10, 4, 4) }
            else { shed(d, at(0.06), g); shed(d, at(0.66), g) }
        })
    }
    const thumbs = (ctx: Ctx, x: number, y: number, t: number, count: number) => { for (let i = 0; i < count; i++) { const k = (t * 0.16 + i / count) % 1; ctx.globalAlpha = Math.min(1, (1 - k) * 2); ctx.drawImage(sprite('like'), Math.round(x + Math.sin(k * 6 + i * 2) * 4), Math.round(y - k * 26)) } ctx.globalAlpha = 1 }
    const boat = (ctx: Ctx, x: number, y: number) => { ctx.fillStyle = '#ffffff'; for (let i = 0; i < 4; i++) ctx.fillRect(x + 5 - i, y - 4 + i, 1 + i, 1); ctx.fillRect(x, y, 11, 1); ctx.fillRect(x + 1, y + 1, 9, 1); ctx.fillStyle = '#a8c8cc'; ctx.fillRect(x + 6, y - 4, 1, 4); ctx.fillRect(x + 2, y + 2, 7, 1) }

    return {
        pointer: 'likes',
        tile: info => {
            const p = cell(info), n = 96, land = SHORES[info.page] ?? SHORES[0]
            return { size: n * p, image: sheet(n * p, n * p, ctx => {
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(sheet(n, n, inner => {
                    inner.fillStyle = land.rock; inner.fillRect(0, 0, n, n)
                    inner.fillStyle = land.speck
                    for (let y = 0; y < n; y += 3) for (let x = 0; x < n; x += 3) if (hash(x, y, 6) > 0.9) inner.fillRect(x, y, 2, 1)
                    // Shells, pebbles and the prints of somebody's boots.
                    for (const [x, y] of [[14, 20], [60, 66], [82, 12]]) { inner.fillRect(x, y + 1, 5, 3); inner.fillRect(x + 1, y, 3, 1); inner.fillStyle = land.edge; inner.fillRect(x + 1, y + 1, 1, 2); inner.fillRect(x + 3, y + 1, 1, 2); inner.fillStyle = land.speck }
                    for (let i = 0; i < 5; i++) { inner.fillRect(28 + i * 11, 44 + (i % 2) * 4, 3, 2); inner.fillRect(32 + i * 11, 44 + (i % 2) * 4, 1, 2) }
                }), 0, 0, n * p, n * p)
            }) }
        },
        top: {
            fps: 12,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t, since) {
                const { W, shore, sea, left, right, tall } = plan(info), sky = light(info.hour), beat = Math.floor(t * 4), dead = info.tone === 'bad'
                const key = [info.w, info.h, info.base, info.left, info.right, info.page, info.phone, Math.floor(info.hour * 4), info.online].join()
                const at = (share: number) => Math.round(tall + share * (right - tall))
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info)), 0, 0)
                // Low clouds.
                for (let i = 0; i < 6; i++) { const x = (((hash(i, 5) * W + t * (0.6 + i * 0.22)) % (W + 60)) + W + 60) % (W + 60) - 40, y = 2 + Math.floor(hash(i, 6) * sea * 0.45); ctx.fillStyle = sky.night ? 'rgb(120 150 165 / 0.2)' : 'rgb(235 244 244 / 0.42)'; for (const [dx, dy, w, h] of [[0, 3, 38, 3], [6, 1, 17, 3], [18, 0, 12, 3]]) ctx.fillRect(Math.round(x) + dx, y + dy, w, h) }
                // Rays of fog sail over the cliffs, a lantern in the tail of each.
                for (let i = 0; i < 2; i++) {
                    const x = Math.round((((t * (2.6 + i) + i * W * 0.55) % (W + 60)) + W) % (W + 60) - 30), y = Math.round(sea * (0.34 + i * 0.16) + Math.sin(t * 0.5 + i * 2) * 3)
                    ctx.globalAlpha = sky.night ? 0.62 : 0.8; ctx.drawImage(sprite(Math.floor(t * 1.1 + i) % 2 ? 'ray0' : 'ray1'), x, y); ctx.globalAlpha = 1
                    ctx.fillStyle = dead ? '#ff7a5a' : '#ffd888'; ctx.fillRect(x + (Math.floor(t * 1.1 + i) % 2 ? 11 : 14), y + 11, 1, 1)
                }
                ctx.drawImage(landLayer(key, () => paintLand(info)), 0, 0)
                // Light on the water.
                ctx.fillStyle = 'rgb(230 246 244 / 0.4)'; for (let i = 0; i < W / 9; i++) ctx.fillRect(Math.round((hash(i, 11) * W + t * 1.4) % W), sea + 1 + Math.floor(hash(i, 12) * 12), 2 + (beat + i) % 3, 1)

                const lamp = (x: number, y: number, turn: number) => {
                    const on = !dead && (info.tone !== 'warn' || (beat + turn) % 5 > 0)
                    if (on) { const a = Math.sin(t * 0.9 + turn); ctx.fillStyle = 'rgb(255 226 150 / 0.2)'; for (let i = 0; i < 34; i++) { const spread = 1 + i * 0.14, dir = a > 0 ? 1 : -1; ctx.fillRect(x + dir * Math.round((4 + i) * Math.abs(a)), Math.round(y - spread / 2), 1, Math.ceil(spread)) } }
                    ctx.fillStyle = on ? '#fff0b8' : dead ? '#a83a30' : '#4a5458'; ctx.fillRect(x - 2, y - 2, 5, 4)
                }
                const flag = (x: number, y: number) => { if (!info.flag) return; const image = pennant(info.flag, () => smallFlag(info.flag)); ctx.fillStyle = '#6a5a48'; ctx.fillRect(x - 1, y - 1, 1, 14); for (let i = 0; i < 12; i++) ctx.drawImage(image, i, 0, 1, 9, x + i, y + (Math.floor(i / 4 + beat) % 2), 1, 9) }
                if (info.page === 0) { lamp(right - 12, shore - 29, 0); flag(right - 12 - 22, shore - 38); if (!info.phone) { lamp(left + 78, sea - 12, 1); lamp(at(0.42), sea - 11, 2) } }
                if (info.page === 2) { lamp(at(0.12), shore - 23, 0); lamp(at(0.48), shore - 31, 1); lamp(at(0.86), shore - 20, 2); flag(at(0.48) + 9, shore - 42) }
                if (info.page === 3) for (const s of [0.2, 0.82]) { ctx.fillStyle = beat % 4 < 2 ? '#ff6a4a' : '#6a2a24'; ctx.fillRect(at(s) - 1, shore - 38, 2, 2); ctx.fillStyle = 'rgb(127 227 224 / 0.55)'; const k = (t * 0.7) % 1; for (let i = -2; i <= 2; i++) { ctx.fillRect(at(s) - Math.round(6 + k * 9) + Math.abs(i), shore - 36 + i * 2, 1, 2); ctx.fillRect(at(s) + Math.round(6 + k * 9) - Math.abs(i), shore - 36 + i * 2, 1, 2) } }
                if (info.page === 6) for (const s of [0.2, 0.78]) for (let i = 0; i < 3; i++) { const a = t * lerp(0.6, 4, pace(info.down)) + (i / 3) * 6.283; ctx.fillStyle = sky.night ? '#c8d4d4' : '#ffffff'; for (let k = 2; k < 13; k++) ctx.fillRect(Math.round(at(s) + Math.cos(a) * k), Math.round(shore - 31 + Math.sin(a) * k), 1, 1); ctx.fillStyle = CORAL; ctx.fillRect(at(s) - 1, shore - 32, 3, 3) }
                // The sign of the section stands over the shore as a hologram.
                const hx = info.phone ? at(0.5) : left + 50, hy = shore - (info.phone ? 31 : 26), sign = SIGNS[info.page] ?? SIGNS[0], grown = info.still ? 1 : ease((since - 0.1) / 0.4)
                if (!(info.phone && info.page !== 0)) {
                    ctx.fillStyle = 'rgb(127 227 224 / 0.16)'; for (let y = 0; y < 14; y++) { const half = Math.round(1 + y * 0.45); ctx.fillRect(hx - half, shore - 3 - y, half * 2 + 1, 1) }
                    ctx.fillStyle = '#2a343a'; ctx.fillRect(hx - 3, shore - 2, 7, 2); ctx.fillStyle = HOLO; ctx.fillRect(hx - 1, shore - 3, 3, 1)
                    sign.forEach((row, dy) => { if (dy > 9 * grown) return; const slip = (dy + Math.floor(t * 3)) % 23 === 0 ? 1 : 0; ctx.fillStyle = (dy + beat) % 5 ? HOLO : '#c8fffc'; [...row].forEach((mark, dx) => { if (mark === '#') ctx.fillRect(hx - 4 + dx + slip, hy + dy, 1, 1) }) })
                }

                // The messenger walks along the shore; without a way he waits by a fire.
                const y = shore + 1
                if (dead || !open(info)) {
                    const x = at(info.phone ? 0.3 : 0.24)
                    ctx.drawImage(sprite('cart'), x - 16, y - 10); ctx.drawImage(sprite('rest'), x + 1, y - 10)
                    ctx.fillStyle = '#5a3a28'; ctx.fillRect(x + 15, y, 7, 1)
                    for (let i = 0; i < 9; i++) { const k = (t * 1.3 + hash(i, 3)) % 1; ctx.fillStyle = k < 0.35 ? '#fff0b8' : k < 0.7 ? '#ff9a3c' : '#c8482c'; ctx.fillRect(Math.round(x + 18 + (hash(i, 4) - 0.5) * 6 * (1 - k)), Math.round(y - 1 - k * 9), 2, 2) }
                } else {
                    const x = Math.round(((t / tripTime(info, 26, 12)) % 1.12) * (W + 40) - 20), step = Math.floor(t * 4) % 2
                    ctx.drawImage(sprite('cart'), x - 16, y - 10 - (Math.floor(t * 4) % 5 ? 0 : 1)); ctx.fillStyle = '#8a9aa0'; ctx.fillRect(x - 2, y - 6, 5, 1)
                    ctx.drawImage(sprite(step ? 'walk1' : 'walk0'), x + 1, y - 14 - step)
                }
                // Rain falls aslant, quietly.
                ctx.fillStyle = sky.night ? 'rgb(170 205 215 / 0.34)' : 'rgb(240 250 250 / 0.5)'
                for (let i = 0; i < W / 5; i++) { const v = 26 + hash(i, 3) * 16, yy = (hash(i, 2) * (shore + 10) + t * v) % (shore + 10), xx = ((hash(i, 1) * W - yy * 0.24) % W + W) % W; ctx.fillRect(Math.round(xx), Math.round(yy), 1, 2); ctx.fillRect(Math.round(xx) - 1, Math.round(yy) + 2, 1, 1) }
            },
        },
        // The page ends in a rock pool: ducks, and seaweed that waves to whoever got this far.
        bottom: {
            fps: 6,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), left = Math.round(info.left / p), right = Math.round(info.right / p)
                const land = SHORES[info.page] ?? SHORES[0], water = H - (info.phone ? 38 : 19), beat = Math.floor(t * 3)
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(poolLayer([W, H, info.page, info.phone].join(), () => sheet(W, H, inner => {
                    for (let x = 0; x < W; x++) {
                        const rim = water - 5 + Math.round(Math.sin(x * 0.06) * 2 + hash(x >> 1, 21) * 2)
                        inner.fillStyle = land.moss; inner.fillRect(x, rim, 1, 2); inner.fillStyle = land.edge; inner.fillRect(x, rim + 2, 1, 4)
                        inner.fillStyle = '#2f5a64'; inner.fillRect(x, water, 1, H - water); inner.fillStyle = '#244852'; inner.fillRect(x, water + 9, 1, H - water)
                    }
                })), 0, 0)
                ctx.fillStyle = 'rgb(190 232 232 / 0.55)'; for (let i = 0; i < W / 8; i++) ctx.fillRect(Math.round((hash(i, 1) * W + t * 1.2) % W), water + Math.floor(hash(i, 2) * 12), 2 + ((beat + i) % 3), 1)
                for (let i = 0; i < (info.phone ? 5 : 11); i++) {
                    const x = Math.round(lerp(info.phone ? left : left - 24, right - 8, (i + 0.3 + hash(i, 31) * 0.5) / (info.phone ? 5 : 11))), up = Math.round(Math.sin(t * 0.6 + i * 1.9) * 3 + 9), sway = Math.round(Math.sin(t * 1.3 + i) * 1.4), liked = i % 3 === 1
                    ctx.drawImage(sprite(liked ? 'thumb' : 'palm'), x + sway, water - up); ctx.fillStyle = '#4fae94'; ctx.fillRect(x + 4, water - up + 11, 2, Math.max(0, up - 10))
                    if (liked && !info.still) thumbs(ctx, x, water - up - 9, t + i * 2.3, 1)
                }
                // One duck for every device in the network.
                const count = Math.min(Math.max(info.online, 0), info.phone ? 7 : 14)
                for (let i = 0; i < count; i++) { const x = Math.round(lerp(left + 4, right - 14, (i + 0.5) / count) + Math.sin(t * 0.3 + i * 2) * 4), y = water - 2 + (i % 3) * 3 + (Math.floor(t * 1.6 + i) % 2); ctx.drawImage(sprite('duck'), x, y); ctx.fillStyle = 'rgb(190 232 232 / 0.7)'; ctx.fillRect(x - 1, y + 6, 11, 1) }
            },
        },
        // The keeper: a snail with a lighthouse for a shell. Its light shows everything there is to show.
        dial: {
            fps: 12,
            height: 168,
            scale: info => 1 / dialCell(info),
            draw(ctx, info, t) {
                const W = Math.round(info.w / dialCell(info)), H = Math.round(info.h / dialCell(info)), act = play(info, t), { name, s, on } = act, beat = Math.floor(t * 4), lost = info.gap >= 0
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                ctx.imageSmoothingEnabled = false
                const floor = H - 2, lampX = 14, lampY = H - 33, stage = 53
                const holo = (x: number, y: number, w: number, h: number) => { ctx.fillStyle = 'rgb(6 16 20 / 0.3)'; for (let i = Math.floor(t * 5) % 3; i < h; i += 3) ctx.fillRect(x, y + i, w, 1) }

                // The beam fans out over the stage; at the road it sweeps along the sky.
                if (on > 0) {
                    const reach = name === 'road' ? lerp(16, W, clamp(s / 5)) : W, up = name === 'road' ? -24 : -16, down = name === 'road' ? -14 : name === 'flag' ? 14 : 26
                    for (let x = lampX + 4; x < reach; x++) { const k = (x - lampX) / (W - lampX), y0 = lampY + up * k, y1 = lampY + 2 + down * k; ctx.fillStyle = lost ? `rgb(255 110 80 / ${0.16 * on * (1 - k * 0.5)})` : `rgb(127 227 224 / ${0.2 * on * (1 - k * 0.55)})`; ctx.fillRect(x, Math.round(y0), 1, Math.round(y1 - y0)) }
                }
                if (name === 'road' && on > 0) pixelRoad(ctx, info, t, act, W, pennants, sprite('letter'), HOLO)
                if (name === 'flag' && on > 0) {
                    const x = 37, y = H - 47, image = banner(info.flag, () => smallFlag(info.flag, 33, 23)), rows = Math.round(23 * on)
                    for (let i = 0; i < rows; i++) ctx.drawImage(image, 0, i, 33, 1, x + (hash(i, Math.floor(t * 6)) > 0.96 ? 1 : 0), y + i, 33, 1)
                    holo(x, y, 33, rows)
                    if (info.ping && on > 0.95) { const text = info.ping + ' мс'; write(ctx, text, Math.round(stage - wide(text) / 2), y + 28, info.ping < 200 ? '#8df0b0' : MUSTARD) }
                }
                const waves = (y: number, quick: number) => { r(36, y, W - 36, H - y, '#2f5a64'); for (let x = 36; x < W; x++) if ((x + Math.floor(t * quick)) % 7 < 3) r(x, y + ((x >> 2) % 2), 1, 1, '#a8dcdc') }
                if (name === 'speed' && on > 0) {
                    // Paper boats run down the stream as fast as the line.
                    const force = pace(info.down), y = H - Math.round(9 * on)
                    waves(y, lerp(3, 24, force))
                    ctx.save(); ctx.beginPath(); ctx.rect(36, 0, W - 36, H); ctx.clip()
                    for (let i = 0; i < 3; i++) { const k = (t * lerp(0.08, 0.7, force) + i / 3) % 1; boat(ctx, Math.round(lerp(24, W + 4, k)), y - 1 + (Math.floor(t * 3 + i) % 2)) }
                    ctx.restore()
                    if (on > 0.95) { const text = '↓' + Math.round(info.down); write(ctx, text, Math.round(stage - wide(text) / 2), H - 34, '#8df0b0'); write(ctx, 'мбит/с', Math.round(stage - wide('мбит/с') / 2), H - 27, '#8df0b0') }
                }
                if (name === 'load' && on > 0) {
                    // Seaweed grows as high as the load: the processor, the memory, the temperature.
                    const y = H - Math.round(6 * on)
                    ;[info.cpu, info.ram, info.temp].forEach((value, i) => {
                        const tall = Math.round(lerp(1, 23, clamp(value / 100)) * ease((s - 0.5 - i * 0.3) / 1.2) * on), x = 37 + i * 10, bad = i === 2 && info.temp >= 75, green = bad ? '#e0704a' : ['#4fae94', '#7fb45a', '#5a9ad0'][i]
                        for (let j = 0; j < tall; j++) { const dx = Math.round(Math.sin(j * 0.2 + t * 1.2 + i) * 1.2); r(x + 3 + dx, y - j, 2, 1, green); if (j % 6 === 4) r(x + (j % 12 === 4 ? 1 : 5) + dx, y - j, 2, 1, green) }
                        const dx = Math.round(Math.sin(tall * 0.2 + t * 1.2 + i) * 1.2); if (tall > 0) { r(x + 1 + dx, y - tall - 4, 6, 4, green); for (const fx of [1, 3, 5]) r(x + fx + dx, y - tall - 7, 1, 3, green); r(x + 7 + dx, y - tall - 5, 1, 2, green) }
                        if (on > 0.95 && value >= 0) { const text = Math.round(value) + (i < 2 ? '%' : '°'); write(ctx, text, x + 4 - Math.floor(wide(text) / 2), H - 45 + (i % 2) * 7, bad ? '#ff8a6a' : CREAM) }
                    })
                    waves(y, 4)
                }
                if (name === 'devices' && on > 0) {
                    // Ducks in the pool, one for a device.
                    const count = Math.min(info.online, 9), y = H - Math.round(8 * on)
                    waves(y, 4)
                    for (let i = 0; i < count; i++) { const k = ease((s - 0.5 - i * 0.18) / 0.5) * on, row = Math.floor(i / 3), x = 38 + (i % 3) * 11 + (row % 2) * 2; if (k <= 0) continue; const yy = Math.round(lerp(-8, y - 4 - row * 8, k)) + (Math.floor(t * 1.6 + i) % 2); ctx.drawImage(sprite('duck'), x, yy); if (row) r(x, yy + 6, 9, 1, '#a8dcdc') }
                    if (on > 0.95) { const text = String(info.online); write(ctx, text, Math.round(stage - wide(text) / 2), H - 38, '#8df0b0') }
                }

                // The shell: a striped tower with a gallery and a lamp under a cap.
                const breath = beat % 8 < 4 ? 0 : 1, base = floor - 8
                for (let i = 0; i < 18; i++) { const half = Math.round(lerp(9, 5, i / 17)), coral = Math.floor(i / 4) % 2 === 1, y = base - i + breath; r(lampX - half, y, half * 2 + 1, 1, coral ? CORAL : CREAM); r(lampX + half - 2, y, 3, 1, coral ? '#a84434' : '#c8bca0'); r(lampX - half, y, 1, 1, coral ? '#f08a70' : '#ffffff') }
                r(lampX - 2, base - 6 + breath, 4, 5, '#4a3428'); r(lampX - 1, base - 13 + breath, 2, 3, '#ffd888')
                const ly = base - 18 + breath
                r(lampX - 7, ly, 15, 1, '#2a343a'); for (const x of [-6, -3, 3, 6]) r(lampX + x, ly - 2, 1, 2, '#4a565c')
                r(lampX - 4, ly - 6, 9, 6, lost ? '#5a201c' : on > 0 ? '#ffffff' : '#ffe8a8'); r(lampX - 2, ly - 5, 5, 4, lost ? (beat % 4 < 2 ? '#ff6a4a' : '#8a2a22') : on > 0 ? HOLO : '#ffd060'); r(lampX - 4, ly - 6, 1, 6, '#2a343a'); r(lampX + 4, ly - 6, 1, 6, '#2a343a')
                r(lampX - 5, ly - 7, 11, 1, '#2a4a5a'); r(lampX - 4, ly - 8, 9, 1, '#3a6478'); r(lampX - 2, ly - 9, 5, 1, '#3a6478'); r(lampX, ly - 11, 1, 2, '#3a6478')
                // The snail under it: a soft foot, a raised head, eyes on stalks that look where the light goes.
                const skin = lost ? '#9aa09a' : '#8fd0b8', dark = lost ? '#747a76' : '#5fa890', pale = lost ? '#b8bcb6' : '#c0ecd8'
                r(2, floor - 6, 26, 5, skin); r(0, floor - 2, 34, 3, skin); r(1, floor, 34, 1, dark); r(4, floor - 7, 20, 1, dark); for (let x = 3; x < 32; x += 4) r(x + (beat % 4), floor - 1, 2, 1, pale)
                const droop = lost ? 5 : 0, hx = 25, hy = floor - 13 + Math.round(droop * 0.5) - (on > 0.5 && !lost ? 1 : 0)
                r(hx - 2, hy + 6, 8, 7, skin); r(hx - 1, hy, 9, 8, skin); r(hx, hy - 1, 7, 1, skin); r(hx + 5, hy + 1, 3, 6, pale); r(hx - 2, hy + 9, 2, 4, dark)
                r(hx + 3, hy + 5, 4, 1, '#2c4a44'); if (lost) r(hx + 3, hy + 6, 1, 1, '#2c4a44'); else { r(hx + 2, hy + 4, 1, 1, '#2c4a44'); r(hx + 7, hy + 4, 1, 1, '#2c4a44') }
                r(hx + 1, hy + 3, 2, 1, '#f0a090')
                // Round eyes, a gap between them.
                for (const [ex, tall] of [[hx - 1, 5], [hx + 6, 7]]) {
                    const top = hy - tall + droop
                    r(ex + 1, top + 2, 1, tall - droop + 1, dark)
                    r(ex, top - 2, 3, 5, '#ffffff'); r(ex - 1, top - 1, 5, 3, '#ffffff')
                    if (beat % 19 === 0) { r(ex, top - 2, 3, 5, skin); r(ex - 1, top - 1, 5, 3, skin); r(ex - 1, top + 1, 5, 1, dark) }
                    else r(ex + 1 + (on > 0.3 ? 1 : 0), top - (name === 'road' && on > 0 ? 1 : 0), 2, 2, '#1c2a2c')
                }
                if (info.temp >= 75) r(hx + 8, hy - 2 + (beat % 6), 1, 2, '#6cc8ff')
            },
        },
    }
}
