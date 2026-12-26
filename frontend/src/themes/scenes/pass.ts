import { clamp, css, ease, hash, keep, lerp, mix, noise, open, rgb, sheet, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'
import { bunker, city, draw as places, props, ring, RING, shelter, skyline, type Soil } from './places'
import { BAYER, light, painter, pen, smallFlag, type Pen, type Sprites } from './sprites'
import { pack } from '../heroes/pack'

// The Far Pass: a road that is being built through wild country. A messenger walks with a little one in a
// knapsack; a folding arm with a star for a hand reaches out of it and lays a thread, and planks come down
// along it. The road goes past the stops of the real way out. Every section is a land of its own, after the
// nature of the north: moss, basalt, snow, fog, painted hills, red rocks, table mountains, a volcano.

const cell = (info: Info) => (info.phone ? 3 : 4)
const MINT = '#8ff0d0'

type Land = 'round' | 'columns' | 'sharp' | 'forest' | 'painted' | 'mesa' | 'table' | 'volcano'
/** A region: its mountains, rock in the light, in half light and in the shade, how deep the snow lies, the slope in front, the soil, the haze between the ranges. */
type Region = { land: Land; rock: [string, string, string]; bands?: string[]; snow: number; near: [string, string]; moss: string; soil: string; stone: string; haze: string; sky: string; weather: 'rain' | 'snow' | 'clear' | 'dust' | 'fog' | 'ash' }
const REGIONS: Region[] = [
    { land: 'round', rock: ['#7aa870', '#567f62', '#3d5c56'], snow: 3, near: ['#4e7a58', '#38584a'], moss: '#93c86a', soil: '#28303a', stone: '#434d58', haze: '#b4d0d4', sky: '#84aac8', weather: 'rain' },
    { land: 'columns', rock: ['#7a7e98', '#565a78', '#383b56'], snow: 0, near: ['#4a4e68', '#33364c'], moss: '#8a9c62', soil: '#22222e', stone: '#3c3c50', haze: '#b8c4dc', sky: '#8ca4cc', weather: 'clear' },
    { land: 'sharp', rock: ['#9aaed0', '#6e84b0', '#4a5c88'], snow: 26, near: ['#7088b4', '#4e628e'], moss: '#e4ecfa', soil: '#28304a', stone: '#43506e', haze: '#c8d8f0', sky: '#8aa4d8', weather: 'snow' },
    { land: 'forest', rock: ['#7c8c9c', '#5c6c80', '#425064'], snow: 4, near: ['#3e5650', '#2c403e'], moss: '#6c8a5c', soil: '#222a2e', stone: '#38444a', haze: '#c0ccd0', sky: '#9cacb8', weather: 'fog' },
    { land: 'painted', rock: ['#d8a878', '#b07c68', '#7c5660'], bands: ['#d8a878', '#c87a64', '#e0c090', '#8fa898', '#b8685c'], snow: 0, near: ['#8a7a5c', '#645844'], moss: '#a8b860', soil: '#362c2c', stone: '#564844', haze: '#ecd4bc', sky: '#a4bcd0', weather: 'clear' },
    { land: 'mesa', rock: ['#d8794c', '#a8543c', '#743a38'], bands: ['#d8794c', '#c4643f', '#e89a60', '#b4583e'], snow: 0, near: ['#9c5a40', '#6e3e34'], moss: '#c8984c', soil: '#3c2622', stone: '#5e3c32', haze: '#f0c090', sky: '#d0a088', weather: 'dust' },
    { land: 'table', rock: ['#7c94b4', '#5a7294', '#3e526e'], snow: 7, near: ['#4a7078', '#345058'], moss: '#6cb08c', soil: '#1e2a34', stone: '#344654', haze: '#a8c8dc', sky: '#7098c0', weather: 'rain' },
    { land: 'volcano', rock: ['#7c5c6c', '#583e50', '#382838'], snow: 0, near: ['#4a3644', '#33252f'], moss: '#8a5648', soil: '#221a20', stone: '#3e2e36', haze: '#c88c80', sky: '#94647c', weather: 'ash' },
]

const COAT = { Y: '#ffc53c', y: '#d8901c', O: '#a8640c', R: '#f0604c', r: '#b83838', s: '#ffd0a4', S: '#d8946c', k: '#241a2c', b: '#4a5278', d: '#2e3454', B: '#6a4028', P: '#d86c48', p: '#9a4038', q: '#6a2a30', g: '#b8f4e8', G: '#7ad0c4', w: '#ffffff', m: '#6cd8b8', h: '#ffd860', t: '#4ab49c', T: '#2c7a70' }
const TOP = ['.....GggG...........', '....G.ww.G..YYYY....', '...G.whhw.GYYYYYY...', '...GhhhhhhGYYYYYYY..', '...GsksskgGYYYssSY..', '...G.ssss.GYyssksk..', '..pGmmmmmGpYysssS...', '..PPPPPPPPpRRRRRr...', '..PPPPPPPPpYRRRrYY..', '..PPyyyyPPqYYYYYYYY.', '..PPPPPPPPqYYYYYyYYs', '..PPPPPPPPqYYYYYy.s.', '..pPPPPPPpqYYYYYy...', '.TttttttTTqYYYYYy...', '.TttttttTT.yYYYyy...', '.....................']
const LEGS = [
    ['..........yyddddy...', '..........ddd.bbb...', '.........ddd...bbb..', '.........dd.....bb..', '........BBB.....BBB.'],
    ['..........yydddyy...', '...........dbbb.....', '...........dbbb.....', '..........dd.bb.....', '..........BB.BBB....'],
    ['..........yybbbby...', '..........bbb.ddd...', '.........bbb...ddd..', '.........bb.....dd..', '........BBB.....BBB.'],
    ['..........yybbbyy...', '...........bddd.....', '...........bddd.....', '..........bb.dd.....', '..........BB.BBB....'],
]
const SPRITES: Sprites = {
    ...Object.fromEntries(LEGS.map((legs, i) => ['walk' + i, { rows: [...TOP.slice(0, 15), ...legs], colours: COAT }])),
    // He sits by the fire, the knapsack stands beside him.
    sit: { rows: ['.....GggG...............', '....G.ww.G..............', '...G.whhw.G...YYYY......', '...GhhhhhhG..YYYYYY.....', '...GsksskgG.YYYYYYYY....', '...G.ssss.G.YYYYssSY....', '..pGmmmmmGp.YYysskskk...', '..PPPPPPPPp.YYysssS.....', '..PPPPPPPPp.RRRRRr......', '..PPyyyyPPq.YRRRYYYY....', '..PPPPPPPPqYYYYYYyYYss..', '..PPPPPPPPqYYYYYYyybb...', '..pPPPPPPpqYYYYYddbbbbb.', '.TttttttTT.yyyydddd..BB.', '.TttttttTT.yyyy.BBB..BB.'], colours: COAT },
    // The star at the end of the arm, two halves of a turn.
    odr0: { rows: ['.....w.....', '..w..w..w..', '...wwwww...', '..wwttuww..', '.wwtuktuww.', 'wwwuktkuwww', '.wwutktuww.', '..wwuttww..', '...wwwww...', '..w..w..w..', '.....w.....'], colours: { w: '#f0c070', t: '#6ce0bc', u: '#f078b0', k: '#3a2010' } },
    odr1: { rows: ['...w...w...', '...ww.ww...', '.w.wwwww.w.', 'wwwwuttwwww', '..wtutuuw..', '..wukktkw..', '..wutuutw..', 'wwwwttuwwww', '.w.wwwww.w.', '...ww.ww...', '...w...w...'], colours: { w: '#d8a050', t: '#6ce0bc', u: '#f078b0', k: '#3a2010' } },
    // A paver: a six-legged bearer of planks.
    bug0: { rows: ['..mmmmm..', '.mMMmmmk.', 'mMmmmmmkk', '.m.m.m...', 'm.m.m....'], colours: { m: '#5a6a9a', M: '#a8b8e8', k: '#8ff0d0' } },
    bug1: { rows: ['..mmmmm..', '.mMMmmmk.', 'mMmmmmmkk', '..m.m.m..', '.m.m.m...'], colours: { m: '#5a6a9a', M: '#a8b8e8', k: '#8ff0d0' } },
    ray0: { rows: ['............mm............', '..........mmmmmm..........', 'm......mmmmmmmmmmmm......m', '.mmmmmmmmmmMMMMmmmmmmmmmm.', '...mmmmmmmMMMMMMmmmmmmm...', '......mmmmmMMMMmmmmm......', '.........mmmmmmmm.........', '...........mmmm...........', '............mm............', '............m.............', '...........m..............'], colours: { m: '#e8e4ff', M: '#b8b0e0' } },
    ray1: { rows: ['..........................', '...........mmmm...........', '........mmmmmmmmmm........', '.....mmmmmmMMMmmmmmm.....', '...mmmmmmmMMMMMmmmmmmm...', '.mmmm.mmmmmMMMMmmmmm.mmmm.', 'm........mmmmmmmm........m', '...........mmmm...........', '............mm............', '.............m............', '..............m...........'], colours: { m: '#e8e4ff', M: '#b8b0e0' } },
    // Hands of crystal: an open one and a thumb up.
    palm: { rows: ['..L..L..L..', '..L..L..LD.', '.LL.LL.LLD.', '.LD.LD.LD.L', '.LD.LD.LDLD', '.LLLLDLLDLD', '.LLLVLLDDD.', '..LLLVDDD..', '..LLVDDDD..', '...LVDDD...', '...LVDD....', '..LLVDDD...', '.LLLVDDDD..'], colours: { L: '#d8b8ff', V: '#ffffff', D: '#8a5cd8' } },
    thumb: { rows: ['....LL.....', '....LVD....', '....LVD....', '...LLVD....', '.LLLLVDDDD.', '.LVVVVVVVD.', '.LLLLLDDDD.', '.LVVVVVVVD.', '.LLLLLDDD..', '..LLLVDDD..', '...LLVDD...', '..LLVDDD...', '.LLLVDDDD..'], colours: { L: '#d8b8ff', V: '#ffffff', D: '#8a5cd8' } },
    like: { rows: ['....aa...', '...aaa...', '...aa....', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', '..aaaaa..'], colours: { a: '#ffc53c', b: '#8ff0d0' } },
    duck: { rows: ['..YYY....', '.YYkYY...', 'ooYYYY..Y', '..YYYYYYY', '.YYYyyYYY', '.YYYYYYY.'], colours: { Y: '#ffd83c', y: '#e0a01c', k: '#241a2c', o: '#ff7a2c' } },
    letter: { rows: ['WWWWW', 'WrWrW', 'WWrWW', 'WWWWW'], colours: { W: '#ffffff', r: '#e05050' } },
}
const sprite = painter(SPRITES)

/** Signs of the sections: the knapsack throws them into the air. */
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

const HOME = ['....#....', '...###...', '..#####..', '.#######.', '#########', '.##...##.', '.##.#.##.', '.##.#.##.', '.##.#.##.']
const CROSSED = ['#########', '#.......#', '#.#...#.#', '#..#.#..#', '#...#...#', '#..#.#..#', '.##...##.', '..#...#..', '...###...']

// ---- Mountains. A range is a strip that repeats; every kind of land has its own outline and faces. ----
type Peak = { x: number; h: number; w: number }
function range(L: number, H: number, peaks: Peak[], region: Region, tone: (c: RGB) => RGB, far: number, seed: number) {
    const haze = rgb(region.haze), rock = region.rock.map(rgb), snow: RGB[] = [[250, 252, 255], [206, 214, 244], [150, 160, 212]], bands = (region.bands ?? []).map(rgb), kind = region.land
    /** How high the mountain is at a place between its middle (0) and its foot (1). */
    const outline = (u: number, x: number) => kind === 'round' || kind === 'forest' ? Math.pow(Math.cos((u * Math.PI) / 2), 0.86) : kind === 'columns' ? (u < 0.62 ? 1 - Math.floor(hash(x >> 2, seed, 5) * 4) * 0.035 - (u > 0.5 ? 0.1 : 0) : u < 0.8 ? 0.62 - Math.floor(hash(x >> 2, seed, 6) * 3) * 0.05 : (1 - u) * 1.6)
        : kind === 'mesa' ? (u < 0.44 ? 1 : u < 0.52 ? 0.82 : u < 0.68 ? 0.62 : u < 0.76 ? 0.42 : (1 - u) * 1.7) : kind === 'table' ? (u < 0.6 ? 1 - u * 0.05 : u < 0.72 ? 0.72 : (1 - u) * 2.1) : kind === 'volcano' ? (u < 0.1 ? 0.93 + u * 0.5 : Math.pow(1 - u, 1.75) + 0.02) : kind === 'painted' ? Math.pow(1 - u, 1.12) * 0.92 + 0.08 * Math.cos((u * Math.PI) / 2) : Math.pow(1 - u, 0.94)
    return sheet(L, H, ctx => {
        const image = ctx.createImageData(L, H)
        for (const peak of [...peaks].sort((a, b) => b.h - a.h)) for (let dx = -peak.w; dx <= peak.w; dx++) {
            const x = (((peak.x + dx) % L) + L) % L, u = Math.abs(dx) / peak.w, craggy = kind === 'sharp' ? 1 : kind === 'volcano' ? 0.5 : kind === 'columns' || kind === 'mesa' ? 0.12 : 0.4
            const rough = ((noise(dx * 0.31 + peak.x, seed, 3) - 0.5) * peak.h * 0.16 * Math.min(1, u * 4) + (noise(dx * 0.9, seed + 7, 5) - 0.5) * 2.2) * craggy, top = Math.round(H - peak.h * outline(u, peak.x + dx) - rough * (1 - u) * 1.6)
            const gully = noise(dx * 0.19 + peak.x, seed + 21, 2), fall = (kind === 'round' || kind === 'table') && Math.abs(dx - Math.round(peak.w * (hash(peak.x, seed, 4) - 0.5) * 0.9)) < 1
            for (let y = Math.max(0, top); y < H; y++) {
                const deep = y - (H - peak.h), under = y - top, wide = Math.max(3, (deep / peak.h) * peak.w), wander = (noise(y * 0.19, peak.x, seed) - 0.5) * 0.5, t = dx / wide + wander
                let k: number, c: RGB
                if (kind === 'sharp' || kind === 'volcano') {
                    // From left to right: a far spur in the shade, the lit face, the crest, the dark face, a spur in half light.
                    k = t < -0.62 ? 1 : t < 0.02 ? 0 : t < 0.42 + wander * 0.6 ? 2 : t < 0.68 ? 1 : 2
                    if (k === 0 && noise(dx * 0.22 + 40, y * 0.13, seed + 11) > 0.66) k = 1
                    if (k === 2 && noise(dx * 0.2 + 70, y * 0.17, seed + 13) > 0.72) k = 1
                } else if (kind === 'columns') k = (peak.x + dx) % 4 === 0 ? 2 : under < 2 ? 0 : (peak.x + dx) % 4 === 1 ? 0 : dx > peak.w * 0.2 || hash((peak.x + dx) >> 2, seed, 7) > 0.6 ? 1 : 0
                else if (kind === 'mesa' || kind === 'table') k = dx > peak.w * (0.18 + wander * 0.3) ? 2 : (peak.x + dx * 3) % 7 === 0 && noise(dx, y * 0.2, seed) > 0.4 ? 1 : dx > -peak.w * 0.12 ? 1 : 0
                else k = dx / peak.w + (gully - 0.5) * 0.5 > 0.22 ? 2 : gully > 0.6 ? 1 : dx / peak.w > -0.1 ? 1 : 0
                c = rock[k]
                if (bands.length) { const b = bands[Math.abs(Math.floor((y + (kind === 'painted' ? Math.sin(dx * 0.12 + seed) * 2.5 + gully * 5 : hash(peak.x, 3) * 3)) / (kind === 'painted' ? 4 : 3))) % bands.length]; c = mix(b, rock[k], k === 0 ? 0.1 : k === 1 ? 0.45 : 0.8) }
                if (kind === 'columns' && under < 3) c = mix(rgb(region.moss), rock[k], k * 0.35)
                if (kind === 'round' && noise(dx * 0.25, y * 0.3, seed + 5) > 0.7) c = mix(c, rgb('#8c90a4'), 0.55)
                if (kind === 'forest' && deep > peak.h * 0.34 && noise(dx * 0.7, y * 0.6, seed + 8) > 0.42) c = mix(rgb(region.near[1]), rock[2], 0.3)
                const line = region.snow * (peak.h / 34) * (k === 0 ? 1.2 : 0.95) + (noise(dx * 0.42, seed + 17, 1) - 0.5) * (region.snow > 10 ? 11 : 4) + (k === 1 ? -2 : 0), cover = kind === 'table' ? under : deep
                if (region.snow && (cover < line || (cover < line + 6 && region.snow > 10 && (dx * 7 + y * 3) % 5 === 0 && k === 0))) c = snow[k]
                c = tone(c)
                if (fall && under > 1 && hash(y, peak.x, 9) > 0.18) c = tone([226, 240, 252])
                // Glowing cracks run down from the crater.
                if (kind === 'volcano' && u < 0.5 && Math.abs(dx - Math.sin(y * 0.4 + peak.x) * 2.4 - (deep * (hash(peak.x, 5) - 0.4)) * 0.8) < 0.9 && noise(y * 0.5, peak.x, 4) > 0.34) c = deep < peak.h * 0.3 ? [255, 214, 120] : [255, 122, 60]
                const fog = far + (1 - far) * 0.75 * Math.pow(clamp((y - H * 0.35) / (H * 0.65)), 1.7), step = Math.min(1, Math.floor(fog * 7 + BAYER[(y % 4) * 4 + (x % 4)] / 16) / 7); c = mix(c, tone(haze), kind === 'volcano' && c[0] > 240 ? step * 0.4 : step)
                const i = (y * L + x) * 4; image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255
            }
        }
        ctx.putImageData(image, 0, 0)
    })
}
const peaksOf = (n: number, L: number, h0: number, h1: number, w0: number, w1: number, seed: number): Peak[] => Array.from({ length: n }, (_, i) => ({ x: Math.round(((i + 0.2 + hash(i, seed, 1) * 0.6) / n) * L), h: Math.round(lerp(h0, h1, hash(i, seed, 2))), w: Math.round(lerp(w0, w1, hash(i, seed, 3))) }))

const FAR = 560, MID = 640, NEAR = 720, HALT = 200, LAND = HALT * 6

/** An arm that folds: bars crossed on pins, from the knapsack up to the elbow and out to the star. */
type Spot = [number, number]
function tongs(r: Pen, from: Spot, over: Spot, to: Spot, half: number, folds = 6) {
    const bar = (x0: number, y0: number, x1: number, y1: number, colour: string) => { const m = Math.max(1, Math.ceil(Math.max(Math.abs(x1 - x0), Math.abs(y1 - y0)))); for (let q = 0; q <= m; q++) r(lerp(x0, x1, q / m), lerp(y0, y1, q / m), 1, 1, colour) }
    const pin = (q: number, side: number): Spot => {
        const k = q / folds, x = lerp(lerp(from[0], over[0], k), lerp(over[0], to[0], k), k), y = lerp(lerp(from[1], over[1], k), lerp(over[1], to[1], k), k), dx = lerp(over[0] - from[0], to[0] - over[0], k), dy = lerp(over[1] - from[1], to[1] - over[1], k), long = Math.hypot(dx, dy) || 1
        return [x - (dy / long) * half * side, y + (dx / long) * half * side]
    }
    for (const side of [-1, 1]) for (let q = 0; q < folds; q++) { const [x0, y0] = pin(q, side), [x1, y1] = pin(q + 1, -side); if (side > 0) bar(x0, y0 + 1, x1, y1 + 1, '#3a2230'); bar(x0, y0, x1, y1, side < 0 ? '#8a5230' : '#ffd890') }
}
const pine = (r: Pen, x: number, g: number, h: number, dark: string, pale: string, white: boolean) => { r(x, g - 2, 1, 2, '#3a2c30'); for (let y = 0; y < h; y++) { const half = Math.floor(((y % 4) + 1) * 0.5 + (y / h) * (h * 0.28)); r(x - half, g - 1 - h + y, half * 2 + 1, 1, dark); r(x - half, g - 1 - h + y, Math.max(1, half), 1, pale); if (white && y % 4 === 0) r(x - half, g - 1 - h + y, half + 1, 1, '#f0f4ff') } }

export default function pass(): Scene {
    const skyLayer = keep<HTMLCanvasElement>(), farLayer = keep<HTMLCanvasElement>(), midLayer = keep<HTMLCanvasElement>(), nearLayer = keep<HTMLCanvasElement>(), landLayer = keep<HTMLCanvasElement>(), poolLayer = keep<HTMLCanvasElement>(), houses = { home: keep<HTMLCanvasElement>(), vpn: keep<HTMLCanvasElement>(), proxy: keep<HTMLCanvasElement>(), net: keep<HTMLCanvasElement>() }, pennants = [0, 1, 2, 3].map(() => keep<HTMLCanvasElement>())
    // How far the messenger has gone, in points of the ground.
    let gone = -1, before = -1, shift = 0, lostAt = -1, stops = 0, handAt = 0

    // Everything is counted from the line where the page's blocks begin.
    const plan = (info: Info) => { const p = cell(info), base = Math.round(info.base / p), left = Math.round(info.left / p), right = Math.round(info.right / p); return { W: Math.max(1, Math.round(info.w / p)), H: Math.max(1, Math.round(info.h / p)), base, road: base - 13, left, right, tall: info.phone ? left : left + 96 } }
    const toneOf = (info: Info) => { const sky = light(info.hour); return (c: RGB): RGB => mix(c, sky.tint, sky.shade * 0.8) }

    const paintSky = (info: Info, region: Region) => {
        const { W, road } = plan(info), sky = light(info.hour), h = Math.max(1, road + 4), own = rgb(region.sky), top = mix(sky.top, own, sky.night ? 0.12 : 0.4), low = mix(sky.low, rgb(region.haze), sky.night ? 0.2 : 0.5)
        return sheet(W, h, ctx => {
            const image = ctx.createImageData(W, h)
            for (let y = 0; y < h; y++) for (let x = 0; x < W; x++) { const c = mix(top, low, Math.min(9, Math.floor((y / h) * 1.15 * 9 + BAYER[(y % 4) * 4 + (x % 4)] / 16)) / 9), i = (y * W + x) * 4; image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255 }
            ctx.putImageData(image, 0, 0)
            // The sun or the moon stands low over the ranges.
            const { tall, right } = plan(info), way = sky.night ? ((info.hour + 5) % 24) / 11.5 : (info.hour - 6.5) / 12.5, cx = Math.round(lerp(tall + 20, right - 12, clamp(way))), cy = Math.round(road * 0.5 - Math.sin(clamp(way) * Math.PI) * road * 0.3), R = sky.night ? 6 : 7
            for (let y = -R - 5; y <= R + 5; y++) for (let x = -R - 5; x <= R + 5; x++) { const q = Math.hypot(x, y); if (q > R + 5) continue; if (q > R + 0.4) { if ((x + y) & 1 && q < R + 3.4) { ctx.fillStyle = sky.night ? 'rgb(230 226 255 / 0.22)' : 'rgb(255 240 190 / 0.4)'; ctx.fillRect(cx + x, cy + y, 1, 1) } continue } ctx.fillStyle = sky.night ? (hash(x >> 1, y >> 1, 3) > 0.72 ? '#d0c8ec' : '#f6f2ff') : q > R - 1.5 ? '#ffe08a' : '#fff8d8'; ctx.fillRect(cx + x, cy + y, 1, 1) }
        })
    }
    /** Hills in front of the ranges: they roll, pines stand on them. */
    const paintNear = (info: Info, region: Region, H: number) => {
        const tone = toneOf(info), paint = (hex: string) => css(tone(rgb(hex)))
        return sheet(NEAR, H, ctx => {
            const r = pen(ctx, paint), at = (x: number) => Math.round(H * 0.62 + Math.sin((x / NEAR) * 6.283 * 3 + info.page) * H * 0.16 + Math.sin((x / NEAR) * 6.283 * 7 + 1.3) * H * 0.09 + (hash(x >> 1, 8) - 0.5) * 1.6)
            for (let x = 0; x < NEAR; x++) { const y = at(x); r(x, y, 1, H - y, region.near[0]); r(x, y, 1, 1, region.moss); r(x, y + 3 + Math.floor(hash(x, 3) * 3), 1, H, region.near[1]) }
            const pale = '#' + mix(rgb(region.near[1]), rgb(region.moss), 0.55).map(v => Math.round(v).toString(16).padStart(2, '0')).join(''), land = region.land
            if (land === 'sharp' || land === 'forest' || land === 'table' || land === 'round') for (let i = 0; i < (land === 'forest' ? 130 : land === 'round' ? 16 : 40); i++) { const x = Math.floor(hash(i, 21, info.page) * NEAR); pine(r, x, at(x) + 1, (land === 'forest' ? 9 : 5) + Math.floor(hash(i, 22) * (land === 'forest' ? 11 : 7)), region.near[1], pale, region.weather === 'snow') }
            if (land === 'columns') for (let i = 0; i < 9; i++) { const x = Math.floor(hash(i, 23) * NEAR), w = 3 + Math.floor(hash(i, 24) * 4); for (let q = 0; q < w; q++) { const h = 7 + Math.floor(hash(i, q, 25) * 13); r(x + q * 3, at(x) - h, 3, h + 3, region.rock[1]); r(x + q * 3, at(x) - h, 1, h + 3, region.rock[0]); r(x + q * 3 + 2, at(x) - h, 1, h + 3, region.rock[2]); r(x + q * 3, at(x) - h, 3, 1, region.moss) } }
            if (land === 'mesa') for (let i = 0; i < 7; i++) { const x = Math.floor(hash(i, 23) * NEAR), h = 12 + Math.floor(hash(i, 24) * 8), y = at(x + 6); for (let q = 0; q < 15; q++) { const arch = Math.round(Math.sqrt(Math.max(0, 1 - ((q - 7) / 5) ** 2)) * h * 0.62); r(x + q, y - h + (q === 0 || q === 14 ? 2 : 0), 1, h - arch + 1, q < 5 ? region.rock[0] : q < 11 ? region.rock[1] : region.rock[2]); if (arch < 1) r(x + q, y - h, 1, h + 2, q < 7 ? region.rock[0] : region.rock[2]) } }
            if (land === 'volcano') for (let i = 0; i < 26; i++) { const x = Math.floor(hash(i, 23) * NEAR), w = 3 + Math.floor(hash(i, 24) * 6); r(x, at(x) - 2, w, 4, '#2a1e28'); r(x + 1, at(x) - 3, w - 2, 1, '#54404e'); if (i % 4 === 0) r(x + 1, at(x) + 1, w - 1, 1, '#ff7a3c') }
            if (land === 'painted') for (let i = 0; i < 20; i++) { const x = Math.floor(hash(i, 23) * NEAR); r(x, at(x) - 1, 5, 2, '#e8dcb8'); r(x + 1, at(x) - 2, 3, 1, '#f8f0d4') }
        })
    }
    /** The ground with its ravines, the piers of the road, what stands beside it. */
    const paintLand = (info: Info, region: Region, H: number, road: number) => {
        const sky = light(info.hour), tone = toneOf(info), paint = (hex: string) => css(tone(rgb(hex)))
        return sheet(LAND, H, ctx => {
            // Between two places there is a ravine: the road crosses it on piers.
            const r = pen(ctx, paint), d = places(ctx, r, sky.night), ground = (x: number) => { const i = Math.floor(x / HALT), u = (x - i * HALT - 170) / 22; return Math.round(road + 3 + (Math.abs(u) < 1 ? Math.pow(1 - u * u, 0.7) * (6 + hash(i, 3) * 5) : 0) + (hash(x >> 1, 4) - 0.5) * 1.4) }
            let count = 0; const lit = () => (info.online < 0 ? hash(count++, 4) > 0.5 : count++ < info.online)
            for (let i = 0; i < LAND / HALT; i++) props(d, info.page, i * HALT + 78, road + 3, i, lit)
            for (let x = 0; x < LAND; x++) {
                const y = ground(x); r(x, y, 1, H - y, region.soil); r(x, y, 1, 2, region.moss); r(x, y + 2, 1, 1 + Math.floor(hash(x, 6) * 2), region.stone); if (hash(x, 5) > 0.86) r(x, y - 1 - Math.floor(hash(x, 7) * 2), 1, 2, region.moss)
                for (let q = y + 5; q < H; q += 3) if (hash(x >> 1, q, 9) > 0.93) r(x, q, 2, 1, region.stone)
            }
            // Piers carry the road over the ravines.
            for (let x = 2; x < LAND; x += 14) { const y = Math.max(ground(x), ground(x + 2)); if (y - road > 5) { r(x, road + 3, 3, y - road - 2, '#c9cfe6'); r(x + 2, road + 3, 1, y - road - 2, '#6c739c'); r(x - 1, road + 3, 5, 1, '#eaedf9') } }
        })
    }
    const strip = (ctx: Ctx, image: HTMLCanvasElement, from: number, y: number, W: number) => { const L = image.width, x = -((((Math.floor(from) % L) + L) % L)); for (let q = x; q < W; q += L) ctx.drawImage(image, q, y) }

    return {
        pointer: 'likes',
        tile: info => {
            const p = cell(info), n = 96, region = REGIONS[info.page] ?? REGIONS[0]
            return { size: n * p, image: sheet(n * p, n * p, ctx => {
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(sheet(n, n, inner => {
                    inner.fillStyle = region.soil; inner.fillRect(0, 0, n, n); inner.fillStyle = region.stone
                    for (let y = 0; y < n; y += 3) for (let x = 0; x < n; x += 2) if (hash(x, y, 9) > 0.95) inner.fillRect(x, y, 2, 1)
                    for (const [x, y, w] of [[12, 22, 9], [62, 58, 11], [34, 80, 7]]) { inner.fillRect(x, y, w, 3); inner.fillRect(x + 1, y - 1, w - 3, 1); inner.fillStyle = css(mix(rgb(region.stone), [255, 255, 255], 0.12)); inner.fillRect(x + 1, y, w - 4, 1); inner.fillStyle = region.stone }
                    // A vein of crystal in the rock.
                    for (const [x, y] of [[74, 16], [22, 52]]) { inner.fillStyle = css(mix(rgb('#8a5cd8'), rgb(region.soil), 0.45)); inner.fillRect(x, y, 2, 5); inner.fillRect(x + 3, y + 2, 2, 4); inner.fillRect(x - 3, y + 3, 2, 3); inner.fillStyle = css(mix(rgb('#d8b8ff'), rgb(region.soil), 0.45)); inner.fillRect(x, y, 1, 3); inner.fillRect(x + 3, y + 2, 1, 2) }
                }), 0, 0, n * p, n * p)
            }) }
        },
        top: {
            fps: 15,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t, since) {
                const { W, road, base, tall, left } = plan(info), sky = light(info.hour), region = REGIONS[info.page] ?? REGIONS[0], beat = Math.floor(t * 4), dead = info.gap >= 0, n = info.road.length
                const key = [info.w, info.h, info.base, info.left, info.right, info.page, info.phone, Math.floor(info.hour * 4)].join(), tone = toneOf(info), high = Math.max(10, road + 5)
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                const man = info.phone ? left + 18 : tall + 6, front = man + (info.phone ? 34 : 46)
                // At first the bunker of the VPN stands a little ahead of the place where the road is being built.
                if (gone < 0 || info.still) { gone = HALT * 5 - front - (info.phone ? 14 : 34); handAt = gone + man - 44 }
                if (stops !== n) { stops = n; shift = 1 - (Math.ceil((gone + front) / HALT) % n); lostAt = -1 }
                // Something does not answer: the road breaks off before the next place of that kind. He goes as far as it goes and sits down by a fire.
                if (dead && lostAt < 0) { lostAt = Math.ceil((gone + front + 14) / HALT); shift = info.gap - (lostAt % n) } else if (!dead) lostAt = -1
                const broke = lostAt * HALT - 16, halted = dead && (info.still || gone + front >= broke), walks = dead ? !halted : open(info)
                // The pace of the walk is the quickness of the server.
                if (before >= 0 && t > before && walks) { gone += Math.min(0.2, t - before) * (160 / tripTime(info, 34, 16)) * (dead ? 2.4 : 1); if (dead) gone = Math.min(gone, broke - front) } before = t
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info, region)), 0, 0)
                if (sky.night) for (let i = 0; i < W / 4; i++) { ctx.fillStyle = Math.floor(t * 2 + hash(i, 3) * 40) % 9 ? '#f4f0ff' : '#8a88c8'; ctx.fillRect(Math.floor(hash(i, 1) * W), Math.floor(hash(i, 2) * road * 0.7), 1, 1) }
                // Clouds lie on the shoulders of the ranges.
                const cloud = (x: number, y: number, k: number) => { ctx.fillStyle = sky.night ? `rgb(150 150 205 / ${0.24 * k})` : `rgb(255 255 255 / ${0.62 * k})`; for (const [dx, dy, w, h] of [[0, 4, 40, 3], [5, 2, 24, 3], [11, 0, 12, 3], [24, 3, 11, 2]]) ctx.fillRect(Math.round(x) + dx, Math.round(y) + dy, w, h) }
                for (let i = 0; i < 4; i++) cloud((((hash(i, 5) * (W + 60) + t * (0.5 + i * 0.2) - gone * 0.02) % (W + 60)) + W + 60) % (W + 60) - 45, 3 + hash(i, 6) * road * 0.35, 1)
                const farH = Math.round(high * 0.86), midH = Math.round(high * 0.58), nearH = Math.round(high * 0.36)
                strip(ctx, farLayer(key, () => range(FAR, farH, peaksOf(7, FAR, farH * 0.62, farH * 0.98, 48, 84, info.page + 3), region, tone, 0.34, info.page + 31)), gone * 0.05, high - farH, W)
                // Rays of fog sail between the ranges, a lantern in the tail of each.
                for (let i = 0; i < 2; i++) { const x = Math.round((((t * (2.4 + i) + i * W * 0.55 - gone * 0.1) % (W + 60)) + W + 60) % (W + 60) - 30), y = Math.round(road * (0.3 + i * 0.17) + Math.sin(t * 0.5 + i * 2) * 3), f = Math.floor(t * 1.1 + i) % 2; ctx.globalAlpha = sky.night ? 0.62 : 0.86; ctx.drawImage(sprite(f ? 'ray0' : 'ray1'), x, y); ctx.globalAlpha = 1; r(x + (f ? 11 : 14), y + 11, 1, 1, dead ? '#ff7a5a' : '#ffdc80') }
                strip(ctx, midLayer(key, () => {
                    const image = range(MID, midH, peaksOf(10, MID, midH * 0.5, midH * 0.96, 34, 62, info.page + 13), { ...region, snow: region.snow * 0.5 }, tone, 0.1, info.page + 57), own = image.getContext('2d')
                    // White cities stand at the foot of the mountains.
                    if (own) [[52, 0.8], [214, 1], [402, 0.9]].forEach(([x, k], i) => skyline(own, x, midH - Math.round(nearH * 0.3), midH * 0.62 * k, rgb(region.haze), tone, sky.night, info.page * 3 + i))
                    return image
                }), gone * 0.14, high - midH, W)
                for (let i = 0; i < 3; i++) cloud((((hash(i, 15) * (W + 60) + t * 1.1 - gone * 0.2) % (W + 60)) + W + 60) % (W + 60) - 45, high - midH * (0.45 - i * 0.12), region.weather === 'fog' ? 0.9 : 0.5)
                // Warm lands breathe: geysers stand among painted hills, smoke lies over the crater.
                if (region.land === 'painted') for (let i = 0; i < 4; i++) { const x = ((((i * 173 + 40 - gone * 0.42) % NEAR) + NEAR) % NEAR) - 20, puffing = (t * 0.12 + i * 0.27) % 1; for (let q = 0; q < 9; q++) { const k = (t * 0.5 + q / 9) % 1, tallness = puffing < 0.5 ? 26 : 9; r(x + Math.sin(k * 5 + i) * 2 - 1 - k * 2, high - 8 - k * tallness, 2 + k * 5, 2 + k * 2, `rgb(250 250 255 / ${0.5 * (1 - k)})`) } }
                strip(ctx, nearLayer(key, () => paintNear(info, region, nearH)), gone * 0.42, high - nearH, W)

                // ---- The ground and the stops of the way.
                const from = Math.floor(gone); strip(ctx, landLayer(key + info.online, () => paintLand(info, region, base + 1, road)), from, 0, W)
                const paint = (hex: string) => css(tone(rgb(hex))), own = pen(ctx, paint), d = places(ctx, own, sky.night), y = road + 1, soil: Soil = { ...region, white: region.weather === 'snow' }
                const house = (kind: keyof typeof houses) => houses[kind](key, () => sheet(84, 56, inner => { const it = places(inner, pen(inner, paint), sky.night); if (kind === 'home') shelter(it, 12, 56, soil); else if (kind === 'vpn') bunker(it, 12, 56, soil); else if (kind === 'proxy') city(it, 12, 56); else ring(it, 12, 56) }))
                // Under the title a flag would be in the way of the letters: it fades as the stop goes by.
                const words = left + ([96, 96, 96, 112, 96, 152][info.page] ?? 96)
                /** A flag of light over a roof; `cx` is its middle. */
                const holo = (i: number, flag: string, cx: number, roof: number, alpha: number) => {
                    const seen = info.phone ? 1 : clamp((cx - words + 4) / 22), x = cx - 9, top = roof - 17; if (!flag || seen <= 0) return
                    const image = pennants[i % 4](flag, () => smallFlag(flag, 18, 12)); ctx.globalAlpha = alpha * seen
                    for (let q = 0; q < 5; q++) { const half = Math.round(9 - q * 1.9); r(cx - half, roof - 5 + q, half * 2, 1, 'rgb(143 240 208 / 0.3)') }
                    for (let c = 0; c < 18; c++) ctx.drawImage(image, c, 0, 1, 12, x + c, top + (Math.floor(c / 5 + t * 2) % 2), 1, 12)
                    r(x, top + (Math.floor(t * 7) % 13), 18, 1, 'rgb(255 255 255 / 0.4)'); for (const [dx, dy] of [[-2, -2], [17, -2], [-2, 12], [17, 12]]) { r(x + dx, top + dy + (dy > 0 ? 2 : 0), 3, 1, MINT); r(x + dx + (dx > 0 ? 2 : 0), top + dy, 1, 3, MINT) }
                    ctx.globalAlpha = alpha
                }
                const edge = halted ? broke - from : front
                for (let i = Math.floor((from - 40) / HALT); i * HALT < from + W + 40; i++) {
                    const x = i * HALT - from, k = (((i + shift) % n) + n) % n, stop = info.road[k], cut = dead && i >= lostAt
                    const pale = cut ? 0.5 : 1; let [cx, cy] = [x + 19, y - 40]
                    ctx.globalAlpha = pale; ctx.drawImage(house(stop.kind), x - 12, y - 54)
                    if (stop.kind === 'home') {
                        for (let q = 0; q < 6; q++) { const a = (t * 0.4 + q / 6) % 1; r(x + 10 + (q % 2) * 4 + Math.sin(a * 5 + q) * 1.5 + a * 4, y - 25 - a * 12, 1 + a * 3, 1 + a * 3, `rgb(240 240 252 / ${0.6 * (1 - a)})`) }
                        HOME.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') r(x + 15 + dx, y - 42 + dy, 1, 1, (dy + beat) % 5 ? MINT : '#ecfff8') })); ctx.fillStyle = 'rgb(143 240 208 / 0.16)'; for (let q = 0; q < 12; q++) ctx.fillRect(cx - Math.round(5 - q * 0.35), y - 31 + q, Math.round(10 - q * 0.7), 1)
                    } else if (stop.kind === 'vpn') { cx = x + 22; cy = y - 42; bunker(d, x, y + 2, soil, t); holo(k, stop.flag, cx, y - 32, pale) }
                    else if (stop.kind === 'proxy') { cx = x + 21; cy = y - 48; holo(k, stop.flag, cx, y - 37, pale) }
                    else {
                        const R = 9; cx = x + RING.x; cy = y + 2 - RING.y
                        ctx.fillStyle = 'rgb(143 240 208 / 0.14)'; for (let q = 0; q < 10; q++) ctx.fillRect(cx - 2 - Math.round(q * 0.6), cy + 19 - q, 5 + Math.round(q * 1.2), 1)
                        for (let a = -R; a <= R; a++) for (let b = -R; b <= R; b++) { const far = Math.hypot(a, b); if (far > R + 0.3) continue; const lon = Math.asin(clamp(b / Math.sqrt(R * R - a * a + 1), -1, 1)) * 4.6 + t * 0.9, land = Math.sin(lon * 0.8) + Math.cos(a * 0.38 + lon * 0.34) * 0.9 + Math.sin(lon * 1.9 + a * 0.7) * 0.3 > 0.45; r(cx + b, cy + a, 1, 1, far > R - 0.7 ? '#d8fff4' : land ? ((a + beat) % 7 ? '#9af4da' : '#ffffff') : 'rgb(70 190 190 / 0.62)') }
                    }
                    ctx.globalAlpha = 1
                    if (cut && i === lostAt) { const hot = beat % 2 ? '#ff6a5a' : '#c02c3c'; for (let q = -5; q <= 5; q++) { r(cx + q - 1, cy + q, 4, 1, '#3a0a14'); r(cx + q - 1, cy - q, 4, 1, '#3a0a14') } for (let q = -5; q <= 5; q++) { r(cx + q, cy + q, 2, 1, hot); r(cx + q, cy - q, 2, 1, hot) } }
                }

                // ---- The road: finished behind, coming down plank by plank in front.
                const plank = (x: number, py: number, last = false) => { r(x, py, 7, 3, paint('#4a4870')); r(x, py, 7, 1, paint('#e4e0fc')); r(x, py + 1, 7, 1, paint('#9a96c8')); r(x + 6, py, 1, 3, paint('#3a3860')); if (last) r(x + 2, py + 1, 2, 1, MINT) }
                const first = Math.floor(from / 7)
                for (let i = first - 1; i * 7 - from < edge; i++) {
                    const x = i * 7 - from, age = (edge - x) / 9, up = age < 2.4 && !info.still && !halted ? Math.round(Math.pow(1 - clamp(age / 2.4), 2) * -13) : 0
                    if (up < -1) ctx.globalAlpha = 0.5 + 0.5 * clamp(age / 2.4)
                    plank(x, y + up, i % 4 === 0); ctx.globalAlpha = 1
                    if (up === 0 && age > 1 && age < 2.8 && walks) for (let q = 0; q < 3; q++) r(x + hash(i, q) * 8, y - 1 - hash(i, q, beat) * 3, 1, 1, '#e4e0fc')
                    if (i % 9 === 0 && age > 3) { r(x + 3, y - 12, 2, 12, paint('#c9cfe6')); r(x + 3, y - 12, 1, 12, paint('#ffffff')); const on = !dead && (info.tone !== 'warn' || (beat + i) % 5 > 0); if (on) { ctx.fillStyle = 'rgb(255 214 120 / 0.2)'; ctx.fillRect(x - 1, y - 13, 7, 8); ctx.fillRect(x, y - 14, 5, 10) } r(x + 2, y - 11, 1, 6, on ? '#fff0b8' : '#4a4660') }
                }
                // Ahead there are only pegs and a pale line of what is planned.
                for (let x = edge + 8; x < Math.min(W, edge + (halted ? 0 : 96)); x++) if ((x + from) % 6 < 3) { ctx.globalAlpha = 0.75 * (1 - (x - edge) / 100); r(x, y, 1, 1, MINT); ctx.globalAlpha = 1 }
                for (let i = Math.floor((from + edge) / 24) + 1; i * 24 - from < W; i++) { const x = i * 24 - from; if (x > edge + 10) { r(x, y - 5, 1, 7, paint('#eaedf9')); r(x + 1, y - 5, 3, 2, i % 2 ? '#ff8a4a' : MINT) } }

                // ---- Pavers carry planks from the messenger to the end of the road.
                if (!info.phone && walks) for (let i = 0; i < 2; i++) { const k = (t * 0.16 + i * 0.5) % 1, there = k < 0.55, u = there ? k / 0.55 : 1 - (k - 0.55) / 0.45, x = Math.round(lerp(man + 20, edge - 8, u)), image = sprite('bug' + (Math.floor(t * 8 + i) % 2)); ctx.save(); if (!there) { ctx.translate(x * 2 + 9, 0); ctx.scale(-1, 1) } ctx.drawImage(image, x, y - 5); ctx.restore(); if (there) { r(x + 1, y - 7, 7, 2, paint('#9a96c8')); r(x + 1, y - 7, 7, 1, paint('#e4e0fc')) } }

                // The arm folds out of the knapsack, up behind his hood and forward; the star at its end winds off the thread of the road.
                const swing = walks ? Math.sin(gone * 0.36 * 1.57) : Math.sin(t * 0.8), hx0 = man + 3, hy0 = y - (walks ? 14 : 9), starX = man + (halted ? 19 : info.phone ? 21 : 29) + swing, starY = halted ? y - 24 + Math.sin(t * 1.2) : y - 26 + swing * 0.8, topX = man + 7, topY = starY - 6
                tongs(own, [hx0, hy0], [topX, topY], [starX, starY], halted ? 2.4 : 1.8)
                ctx.drawImage(sprite(Math.floor(walks ? gone * 0.4 : t * 0.6) % 2 ? 'odr0' : 'odr1'), Math.round(starX) - 5, Math.round(starY) - 5)
                if (!halted) { const m = 40; for (let q = 0; q <= m; q++) { const k = q / m; r(lerp(starX + 3, edge + 6, k), lerp(starY + 3, y - 1, k) + Math.sin(k * 3.14) * 5, 1, 1, (q + Math.floor(t * 16)) % 6 ? MINT : '#ffffff') } for (let q = 0; q < 3; q++) { const f = t * 5 + q * 2.1; r(edge + 6 + Math.cos(f) * 2.4, y - 1 + Math.sin(f) * 1.6, 1, 1, '#ffffff') } }
                else for (let q = 0; q < 9; q++) r(starX + 2 + Math.sin(q * 0.9 + t) * 1.4, starY + 5 + q, 1, 1, MINT)

                // ---- The messenger with the little one. Without a way he sits by a fire.
                if (!walks) {
                    const x = man
                    ctx.drawImage(sprite('sit'), x - 6, y - 15)
                    r(x + 24, y - 1, 9, 1, '#6a4028'); ctx.fillStyle = 'rgb(255 160 70 / 0.16)'; ctx.fillRect(x + 16, y - 14, 25, 14); ctx.fillRect(x + 20, y - 18, 17, 18)
                    for (let i = 0; i < 14; i++) { const k = (t * 1.2 + hash(i, 3)) % 1, wide = (1 - k) * 7; r(x + 28 + (hash(i, 4) - 0.5) * wide + Math.sin(t * 6 + i) * 0.6, y - 2 - k * 11, 2, 2, k < 0.3 ? '#fff4c0' : k < 0.62 ? '#ffa83c' : '#e0482c') }
                    if (halted) for (let q = 0; q < 3; q++) r(edge + 3 + q * 8, y + 5 + ((q * 5) % 7), 5, 2, paint('#6a68a0'))
                } else {
                    const f = Math.floor(gone * 0.36) % 4; ctx.drawImage(sprite('walk' + f), man - 6, y - 20 + (f % 2 ? 0 : 1))
                    // A staff in his hand strikes the road at every other step.
                    const sx = man + 14 + (f === 1 ? 1 : f === 3 ? -1 : 0); r(sx, y - 13, 1, 13, paint('#a87848')); r(sx, y - 14, 1, 1, '#ffe49a')
                }
                // Hands of crystal come out of the ground by the road; the nearest one shows a thumb.
                for (let i = Math.floor((from - handAt) / 118) - 1; handAt + i * 118 - from < W + 20; i++) {
                    const x = Math.round(handAt + i * 118 - from), near = Math.abs(x - man - 8), up = Math.round(lerp(4, 13, ease(1 - (near - 14) / 60))), liked = near < 26 && walks
                    ctx.save(); ctx.beginPath(); ctx.rect(x - 2, 0, 16, y + 5); ctx.clip(); ctx.drawImage(sprite(liked ? 'thumb' : 'palm'), x, y + 5 - up); ctx.restore()
                    if (liked) { const k = (t * 0.5) % 1; ctx.globalAlpha = Math.min(1, (1 - k) * 2); ctx.drawImage(sprite('like'), x + 1, Math.round(y - 16 - k * 14)); ctx.globalAlpha = 1 }
                }

                // The sign of the section stands over the knapsack.
                const sign = info.page === 0 && dead ? CROSSED : SIGNS[info.page] ?? SIGNS[0], hx = man - 1, hy = y - 41, grown = info.still ? 1 : ease((since - 0.05) / 0.4)
                ctx.fillStyle = 'rgb(143 240 208 / 0.17)'; for (let q = 0; q < 8; q++) { const half = Math.round(1 + q * 0.55); ctx.fillRect(hx - half, y - 24 - q, half * 2 + 1, 1) }
                sign.forEach((row, dy) => { if (dy > 9 * grown) return; const slip = !info.still && (dy + Math.floor(t * 3)) % 23 === 0 ? 1 : 0; [...row].forEach((mark, dx) => { if (mark === '#') { r(hx - 4 + dx + slip + 1, hy + dy + 1, 1, 1, 'rgb(10 14 30 / 0.55)'); r(hx - 4 + dx + slip, hy + dy, 1, 1, (dy + beat) % 5 ? (info.page === 0 && dead ? '#ff8a7a' : MINT) : '#ecfff8') } }) })

                // ---- Weather.
                const fall = road + 14
                if (region.weather === 'rain') { ctx.fillStyle = sky.night ? 'rgb(180 190 235 / 0.4)' : 'rgb(240 244 255 / 0.55)'; for (let i = 0; i < W / 4; i++) { const v = 34 + hash(i, 3) * 18, yy = (hash(i, 2) * fall + t * v) % fall, xx = (((hash(i, 1) * W - yy * 0.26 - gone) % W) + W) % W; ctx.fillRect(Math.round(xx), Math.round(yy), 1, 2); ctx.fillRect(Math.round(xx) - 1, Math.round(yy) + 2, 1, 1) } }
                else if (region.weather === 'snow') { ctx.fillStyle = '#ffffff'; for (let i = 0; i < W / 4; i++) { const yy = (hash(i, 2) * fall + t * (5 + hash(i, 3) * 6)) % fall, xx = (((hash(i, 1) * W + Math.sin(t + i) * 3 - gone) % W) + W) % W; ctx.globalAlpha = 0.6 + hash(i, 4) * 0.4; ctx.fillRect(Math.round(xx), Math.round(yy), hash(i, 5) > 0.8 ? 2 : 1, 1) } ctx.globalAlpha = 1 }
                else if (region.weather === 'dust') for (let i = 0; i < 34; i++) { const k = (t * (0.12 + hash(i, 3) * 0.12) + hash(i, 1)) % 1, long = 2 + Math.floor(hash(i, 5) * 7); r(lerp(W + 10, -14, k), road + 6 - hash(i, 2) * fall * 0.62 + Math.sin(k * 9 + i) * 2, long, 1, `rgb(255 214 160 / ${0.24 + hash(i, 6) * 0.3})`) }
                else if (region.weather === 'ash') for (let i = 0; i < W / 6; i++) { const yy = (hash(i, 2) * fall + t * (3 + hash(i, 3) * 4)) % fall, xx = (((hash(i, 1) * W + Math.sin(t * 0.7 + i) * 4 - gone) % W) + W) % W; r(xx, i % 7 ? yy : fall - yy, 1, 1, i % 7 ? 'rgb(190 176 190 / 0.55)' : beat % 3 ? '#ffb05a' : '#ff7a3c') }
                else if (region.weather === 'fog') for (let i = 0; i < 5; i++) cloud((((hash(i, 25) * (W + 60) + t * 2.2 - gone * 0.7) % (W + 60)) + W + 60) % (W + 60) - 45, road - 9 + i * 2.4, 0.42)
            },
        },
        // The page ends at a hot spring: ducks, hands of crystal, a shelter for the night.
        bottom: {
            fps: 6,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), left = Math.round(info.left / p), right = Math.round(info.right / p), region = REGIONS[info.page] ?? REGIONS[0], water = H - (info.phone ? 37 : 15), beat = Math.floor(t * 3), camp = info.phone ? right - 24 : right - 44, shore = camp - (info.phone ? 8 : 40)
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(poolLayer([W, H, info.page, info.phone, left, right].join(), () => sheet(W, H, inner => {
                    const q = pen(inner, c => c)
                    for (let x = 0; x < W; x++) {
                        const bank = x > shore ? Math.min(3, (x - shore) * 0.5) : 0, rim = Math.round(water - 6 - bank + Math.sin(x * 0.06) * 1.6 + (hash(x >> 1, 21) - 0.5) * 2)
                        q(x, rim, 1, 2, region.moss); q(x, rim + 2, 1, H - rim, region.soil); if (hash(x, 22) > 0.8) q(x, rim + 4, 1, 1, region.stone)
                        if (x < shore + 3) { q(x, water, 1, H - water, '#2c5a78'); q(x, water + 8, 1, H - water, '#234864') }
                    }
                    for (let i = 0; i < W / 26; i++) { const x = Math.round(hash(i, 23) * (shore - 8)), w = 5 + Math.floor(hash(i, 24) * 7); q(x, water - 3, w, 5, region.stone); q(x + 1, water - 4, w - 3, 1, '#8a88a8'); q(x + 1, water - 3, w - 4, 1, '#6a6890') }
                    if (!info.phone) shelter(places(inner, q, true), camp, water - 5, { ...region, white: region.weather === 'snow' })
                })), 0, 0)
                for (let i = 0; i < W / 7; i++) { const x = Math.round((hash(i, 1) * W + t * 1.2) % W); if (x < shore - 2) r(x, water + Math.floor(hash(i, 2) * 12), 2 + ((beat + i) % 3), 1, 'rgb(190 226 248 / 0.55)') }
                // Steam.
                for (let i = 0; i < W / 16; i++) { const k = (t * 0.16 + hash(i, 6)) % 1, x = hash(i, 7) * (shore - 10) + Math.sin(k * 5 + i) * 3; r(x, water - 2 - k * 17, 2 + k * 5, 1 + k * 2, `rgb(230 232 255 / ${0.24 * (1 - k)})`) }
                const hands = info.phone ? 3 : 8
                for (let i = 0; i < hands; i++) {
                    const x = Math.round(lerp(info.phone ? left : left - 24, shore - 16, (i + 0.2 + hash(i, 31) * 0.5) / hands)), up = Math.round(Math.sin(t * 0.6 + i * 1.9) * 2 + 10), liked = i % 3 === 1
                    ctx.save(); ctx.beginPath(); ctx.rect(x - 2, 0, 16, water + 1); ctx.clip(); ctx.drawImage(sprite(liked ? 'thumb' : 'palm'), x + Math.round(Math.sin(t * 1.1 + i)), water + 1 - up); ctx.restore(); r(x - 1, water + 1, 13, 1, 'rgb(216 184 255 / 0.5)')
                    if (liked && !info.still) { const k = (t * 0.16 + i * 0.3) % 1; ctx.globalAlpha = Math.min(1, (1 - k) * 2); ctx.drawImage(sprite('like'), Math.round(x + 1 + Math.sin(k * 6 + i) * 3), Math.round(water - 20 - k * 22)); ctx.globalAlpha = 1 }
                }
                // One duck for every device in the network.
                const count = Math.min(Math.max(info.online, 0), info.phone ? 5 : 14)
                for (let i = 0; i < count; i++) { const x = Math.round(lerp(left + 4, shore - 16, (i + 0.5) / count) + Math.sin(t * 0.3 + i * 2) * 4), y = water - 2 + (i % 3) * 3 + (Math.floor(t * 1.6 + i) % 2); ctx.drawImage(sprite('duck'), x, y); r(x - 1, y + 6, 11, 1, 'rgb(190 226 248 / 0.7)') }
                // The messenger has sat down by the water; the arm of the knapsack holds a line over the ducks.
                const x = camp - (info.phone ? 0 : 30), g = water - 7, sway = Math.sin(t * 0.7) * 2, sx = x - 15 + sway, sy = g - 14 + Math.sin(t * 0.9)
                tongs(r, [x + 1, g - 8], [x - 5, g - 20], [sx, sy], 1.8, 5); ctx.drawImage(sprite('odr' + (Math.floor(t * 0.7) % 2)), Math.round(sx) - 5, Math.round(sy) - 5)
                for (let q = sy + 6; q < water; q++) r(sx - 1 + Math.sin(q * 0.2 + t) * 0.8, q, 1, 1, (Math.floor(q) + Math.floor(t * 5)) % 6 ? MINT : '#ffffff')
                ctx.drawImage(sprite('sit'), x - 3, g - 14)
            },
        },
        dial: pack(),
    }
}
