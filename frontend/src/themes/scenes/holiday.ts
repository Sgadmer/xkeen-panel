import { snowman } from '../heroes/snowman'
import { journey } from './journey'
import { clamp, css, hash, keep, lerp, mix, noise, ramp, rgb, sheet, TAU, type Ctx, type Info, type Scene } from './kit'
import { draw as places } from './places'
import { BAYER, blaze, halo, light, painter, pen, remember, smallFlag, twinkle, type Sprites } from './sprites'
import { BALL, BULBS, calendar, clockTower, crossing, fir, fortress, hills, home, house, HOUSES, lantern, pillars, post, stall, stand, workshop } from './village'

// The winter holiday: a sleigh flies over a town in the snow and drops presents into the chimneys along the
// real way out. A string of lamps hangs over it, under it lies a knitted cloth, and the page ends by the fire.

const cell = (info: Info) => (info.phone ? 3 : 4)
const SNOW = '#f6f9ff', COOL = '#c4d2f2'

const FUR = { b: '#b87444', B: '#8c5030', d: '#5c3428', w: '#f4e0c4', a: '#ecd09c', k: '#241820', n: '#4c2c2c', r: '#e04440', y: '#ffd860' }
const DEER = ['............a...a.a.', '............aa..aaa.', '.............aaaa...', '..............bb....', '.............bbbb...', '.............bbkbb..', '.w..........bbbbbnn.', '.wbbbbbbbrbbbbB.....', '..bbbbbbbrbbbB......', '..bbBBBBBrbbB.......', '..bBwwwwByBB........']
const GALLOP = [['.bb.......bbb.......', 'dB..........bb......', 'd.............dd....', '....................'], ['..bb......bb........', '..Bd.......bd.......', '...d........d.......', '....................'], ['...bb...bb..........', '....bdd.bd..........', '.....d.dd...........', '....................'], ['..bbb....bbb........', '.Bd........bd.......', '.d..........d.......', '....................']]
const COAT = { R: '#e8483c', r: '#a82c34', q: '#74202c', W: '#ffffff', w: '#c8d0ec', s: '#ffc8a0', S: '#e08c70', k: '#241820', g: '#b08048', G: '#8c5c34', y: '#ffd860', Y: '#c8902c', m: '#d8e0f4', M: '#8c98c0', l: '#fff4b8', b: '#4a90e0', e: '#58b85c' }
const SPRITES: Sprites = {
    ...Object.fromEntries(GALLOP.map((legs, i) => ['deer' + i, { rows: [...DEER, ...legs], colours: FUR }])),
    stand: { rows: [...DEER, '..bb.B....bb.B......', '..bd.B....bd.B......', '..b..d....b..d......', '..d..d....d..d......'], colours: FUR },
    sleigh: { rows: [
        '.............RR.............', '............RRRRW...........', '...........RRRRr............', '...........WWWWWw...........', '....bb.....sskss............', '...ybbe....sSsssS...........', '..ggyeegg..WWWWWW...........', '.gggggggGG.WWWWWw.....yyy...', '.ggggggGGG.RWWWwRR...y..ly..',
        '.gggggGGGG.RRWWRRRRss....ly.', '..gggGGGG.RRRRRRrrWs....yy..', '.yyyyyyyyyyyyyyyyyyyyyyyy...', '.RRRRRRRRRRRRRRRRRRRRRRr....', '..RRyRRRRyRRRRyRRRRyRRr.....', '...rrrrrrrrrrrrrrrrrr.......', '....M....M.....M...M...m....', 'mmmmmmmmmmmmmmmmmmmmmmmm....'], colours: COAT },
    gift0: { rows: ['..www..', '.wWWWw.', 'wWWWWWw', 'M.....M', '.M...M.', '..rrr..', '.RRyRR.', '.yyyyy.', '.RRyRR.', '.RRyRR.'], colours: { ...COAT, r: '#ffd860' } },
    gift1: { rows: ['..yyy..', '.yYYYy.', 'yYYYYYy', 'M.....M', '.M...M.', '..WWW..', '.bbWbb.', '.WWWWW.', '.bbWbb.', '.bbWbb.'], colours: COAT },
    // People of the town, two steps of each.
    ...Object.fromEntries([['R', 'b', 'y'], ['b', 'R', 'W'], ['e', 'y', 'R']].flatMap(([coat, hat, scarf], i) => [0, 1].map(step => ['walker' + i + step, { rows: ['...h..', '..hhh.', '..WWW.', '..ssk.', '..sss.', '.fffff', '.CCCC.', 'fCCCCs', '.CCCC.', '.CCCC.', step ? '.G..G.' : '..GG..', step ? 'GG..GG' : '..GGG.'], colours: { W: '#ffffff', s: COAT.s, k: COAT.k, G: '#4c3838', C: COAT[coat as 'R'], h: COAT[hat as 'R'], f: COAT[scarf as 'R'] } }]))),
    mistletoe: { rows: ['......R......', '....RR.RR....', '...R.RRR.R...', '....RrRrR....', '...R..e..R...', '..ee..e..ee..', '.eEEe.e.eEEe.', 'eEEeEeeeEeEEe', '.ee.eWeWe.ee.', '..eeeEWEeee..', '.eEEeWeWeEEe.', '..ee.eEe.ee..', '.....eWe.....', '......e......'], colours: { R: '#ff5a4c', r: '#a82c34', e: '#3c8c4c', E: '#7ccc74', W: '#ffffff' } },
    // A bullfinch: a red breast, a black cap.
    finch: { rows: ['..kkk...', '.kkWkk..', 'okRRkkk.', '.RRRkkkk', '.RRRRkWk', '..RRRwkk', '...o.o.k'], colours: { k: '#28283c', W: '#ffffff', w: '#c8d0ec', R: '#f0503c', o: '#e8a040' } },
    horse: { rows: ['.....bb..', '....bbkb.', '.m.mbbbbb', 'mbbbbbb..', '.bbrrbb..', '.bbrrbb..', '.b.b..bb.', 'b..b...b.'], colours: { b: '#fff4e4', m: '#e8a860', k: '#3c2434', r: '#e8483c' } },
    cat: { rows: ['..........k...k.', '.........kkk.kkk', '..kkkkkkkkkkkkkk', '.kkkkKkkKkkekkek', 'kkkkKkkKkkkkkpkk', 'kkkkkkkkkkkkkkk.', 'kkKkkkkkkkkwwk..', '.kkkkkkwwwkkk...'], colours: { k: '#f09c50', K: '#c46c30', e: '#a8501c', p: '#ff8c8c', w: '#fff4e4' } },
}
const sprite = painter(SPRITES)

const FAR = 560, MID = 640, ROW = 760, HALT = 200, LAND = HALT * 6, HANG = 44

export default function holiday(): Scene {
    const skyLayer = keep<HTMLCanvasElement>(), farLayer = keep<HTMLCanvasElement>(), midLayer = keep<HTMLCanvasElement>(), rowLayer = keep<HTMLCanvasElement>(), landLayer = keep<HTMLCanvasElement>(), roomLayer = keep<HTMLCanvasElement>(), houses = { home: keep<HTMLCanvasElement>(), vpn: keep<HTMLCanvasElement>(), proxy: keep<HTMLCanvasElement>(), net: keep<HTMLCanvasElement>() }, flags = [0, 1].map(() => keep<HTMLCanvasElement>())
    const walk = journey(HALT)

    // Everything is counted from the line where the page's blocks begin.
    const plan = (info: Info) => { const p = cell(info), base = Math.round(info.base / p), left = Math.round(info.left / p), right = Math.round(info.right / p); return { W: Math.max(1, Math.round(info.w / p)), base, road: base - 14, left, right, tall: info.phone ? left : left + 78, small: info.phone } }
    /** The light of a winter day: a pale one, and long blue evenings. */
    const dayOf = (info: Info) => {
        const own = light(info.hour), at = info.hour / 24, top = ramp([[0, '#0c1240'], [0.27, '#161c58'], [0.34, '#5c6cb8'], [0.42, '#7cb0e8'], [0.6, '#74a4e4'], [0.67, '#5c62b4'], [0.74, '#2a2468'], [0.82, '#10164a'], [1, '#0c1240']], at), low = ramp([[0, '#2c3c8c'], [0.27, '#54489c'], [0.34, '#f4a890'], [0.42, '#dcecff'], [0.6, '#f4e0f0'], [0.67, '#ffb48c'], [0.74, '#b05c94'], [0.82, '#3c3c90'], [1, '#2c3c8c']], at)
        const dark = clamp(Math.max((9.2 - info.hour) / 1.8, (info.hour - 15.4) / 1.8)); return { ...own, top, low, night: info.hour < 8.6 || info.hour > 15.9, tint: mix(rgb('#b07cb8'), rgb('#2a3a90'), dark), shade: dark * 0.42 }
    }
    type Day = ReturnType<typeof dayOf>
    const toneOf = (day: Day) => remember(hex => css(mix(rgb(hex), day.tint, day.shade)))

    const paintSky = (info: Info, day: Day) => {
        const { W, road, small, tall, right } = plan(info), h = Math.max(1, road + 6)
        return sheet(W, h, ctx => {
            const image = ctx.createImageData(W, h)
            for (let y = 0; y < h; y++) for (let x = 0; x < W; x++) { const c = mix(day.top, day.low, Math.min(11, Math.floor((y / h) * 1.1 * 11 + BAYER[(y & 3) * 4 + (x & 3)] / 16)) / 11), i = (y * W + x) * 4; image.data[i] = c[0]; image.data[i + 1] = c[1]; image.data[i + 2] = c[2]; image.data[i + 3] = 255 }
            ctx.putImageData(image, 0, 0)
            // By night a great moon stands behind the sleigh, by day a low pale sun.
            const cx = small ? tall + 62 : Math.min(tall + 92, right - 30), cy = road - (small ? 38 : 43), R = day.night ? (small ? 11 : 15) : 8
            halo(ctx, cx, cy, R * 2.2, day.night ? 'rgb(255 244 206 / 0.22)' : 'rgb(255 240 200 / 0.4)', 1.5)
            for (let b = -R; b <= R; b++) for (let a = -R; a <= R; a++) { const q = Math.hypot(a, b); if (q > R + 0.3) continue; const sea = noise(a * 0.2 + 9, b * 0.24 + 4, 6), shade = q > R - 1.2 ? 1 : sea > 0.62 ? 2 : sea > 0.52 && BAYER[(b & 3) * 4 + (a & 3)] > 7 ? 2 : 0; ctx.fillStyle = day.night ? ['#fffbe4', '#f4e4b4', '#ecdcb8'][shade] : ['#fffdf0', '#ffe8a8', '#fff8dc'][shade]; ctx.fillRect(cx + a, cy + b, 1, 1) }
        })
    }

    /** The second row of the town: roofs and lights behind the street. */
    const paintRow = (info: Info, day: Day, H: number) => {
        const haze = mix(day.low, day.tint, 0.25), put = remember(hex => css(mix(mix(rgb(hex), day.tint, day.shade), haze, 0.34)))
        return sheet(ROW, H, ctx => {
            const r = pen(ctx, put), d = { ...places(ctx, r, day.night), lamp: (x: number, y: number, w: number, h: number, night: string, own = night) => { ctx.fillStyle = day.night ? css(mix(rgb(night), haze, 0.16)) : put(own); ctx.fillRect(Math.round(x), Math.round(y), w, h) } }, ground = (x: number) => Math.round(H - 7 + Math.sin((x / ROW) * TAU * 4) * 2)
            for (let i = 0; i < 26; i++) { const x = Math.floor(hash(i, 61, info.page) * ROW); fir(d, x, ground(x) + 1, 13 + Math.floor(hash(i, 62) * 11)) }
            for (let i = 0; i < 15; i++) { const x = Math.round((i + hash(i, 63) * 0.4) * (ROW / 15)); if (hash(i, 64, info.page) > 0.72) fir(d, x + 9, ground(x) + 1, 22); else { ctx.save(); ctx.translate(x, ground(x)); ctx.scale(0.78, 0.78); house(d, 0, 0, { ...HOUSES[(i * 2 + info.page) % 5] }, i + 70); ctx.restore() } }
            // The spire of a church rises over the roofs.
            { const x = 330, g = ground(x); r(x, g - 27, 11, 27, '#e4d4c0'); r(x + 7, g - 27, 4, 27, '#b0a0a0'); d.lamp(x + 4, g - 21, 3, 7, '#ffd36a', '#a8bcd8'); for (let k = 0; k < 19; k++) { const half = 6.5 * (1 - k / 19); r(x + 5.5 - half, g - 28 - k, half * 2, 1, '#5c74ac'); r(x + 5.5 - half, g - 28 - k, Math.min(half * 2, 2), 1, SNOW) } d.lamp(x + 5, g - 50, 1, 3, '#ffe08a') }
            for (let x = 0; x < ROW; x++) { const y = ground(x); r(x, y, 1, H - y, SNOW); r(x, y + 2, 1, H - y, COOL) }
        })
    }

    /** The street: snow with its shadows, what every section has of its own, lanterns; the snow hangs over the edge of the cloth. */
    const paintLand = (info: Info, day: Day, H: number, road: number) => {
        const tone = toneOf(day)
        return sheet(LAND, H, ctx => {
            const r = pen(ctx, tone), d = places(ctx, r, day.night), ground = (x: number) => Math.round(road + 2 + Math.sin((x / LAND) * TAU * 9) * 1.2 + (noise(x * 0.13, 4, 8) - 0.5) * 2.4), page = info.page, date = new Date().getDate()
            let count = 0; const lit = () => (info.online < 0 ? hash(count++, 4) > 0.4 : count++ < info.online)
            for (let i = 0; i < LAND / HALT; i++) {
                // Every stretch of the street has a light for each device anew.
                const x = i * HALT + 74, g = road + 3, k = i % 3; count = 0
                if (page === 0) { if (k === 1) { house(d, x, g, HOUSES[0], i); house(d, x + 28, g, HOUSES[1], i + 9); fir(d, x + 58, g, 20) } else if (k === 2) { house(d, x + 2, g, HOUSES[4], i + 3); fir(d, x + 32, g, 17); house(d, x + 42, g, HOUSES[3], i + 5) } else { fir(d, x + 30, g, 44, 1); for (const q of [4, 56]) { r(x + q, g - 4, 9, 1, '#8c5c3c'); r(x + q, g - 6, 9, 1, '#8c5c3c'); r(x + q, g - 7, 9, 1, SNOW); r(x + q + 1, g - 3, 1, 3, '#4c3434'); r(x + q + 7, g - 3, 1, 3, '#4c3434') } } }
                else if (page === 1) { if (k === 0) { stall(d, x, g, '#e04c44', ['#ffb03c', '#ffe08a', '#ff8a5c', '#ffd060']); stall(d, x + 62, g, '#3c9c6c', ['#ff6a8a', '#8ad4ff', '#ffe08a', '#c89cff']) } else { stall(d, x + 3, g, k === 1 ? '#4a84d8' : '#c86cc0', ['#ff5a4c', '#58d878', '#ffd84c', '#5ab4ff']); stall(d, x + 32, g, k === 1 ? '#e8a030' : '#e04c44', ['#e8c890', '#ffb03c', '#c87848', '#ffe08a']); fir(d, x + 62, g, 24, 0.7) } }
                else if (page === 2) { pillars(d, x + 2, g, i); fir(d, x + 68, g, 19) }
                else if (page === 3) { if (k === 1) { house(d, x + 4, g, HOUSES[2], i); fir(d, x + 36, g, 24); house(d, x + 46, g, HOUSES[0], i + 4) } else { calendar(d, x + 6, g, date); fir(d, x + 62, g, 22, k ? 0 : 0.8) } }
                else if (page === 4) { house(d, x, g, HOUSES[(i * 3) % 5], i, lit); house(d, x + 27, g, HOUSES[(i * 3 + 1) % 5], i + 1, lit); house(d, x + 52, g, HOUSES[(i * 3 + 4) % 5], i + 2, lit) }
                else if (page === 5) { crossing(d, x + 4, g); fir(d, x + 74, g, 25) }
                else if (page === 6) { clockTower(d, x + 14, g, info.hour); house(d, x + 38, g, HOUSES[(i + 2) % 5], i); fir(d, x + 4, g, 20); fir(d, x + 68, g, 16) }
                else { workshop(d, x, g); fir(d, x + 74, g, 21, 0.6) }
                lantern(d, x - 9, g, ctx); lantern(d, x + 92, g, ctx); if (page !== 5) fir(d, x + 106, g, 15 + (i % 3) * 5)
            }
            const edge = (x: number) => H - 6 + Math.round(Math.abs(Math.sin(x * 0.105)) * 3 + noise(x * 0.3, 7, 3) * 2)
            for (let x = 0; x < LAND; x++) {
                const y = ground(x), end = edge(x); r(x, y, 1, end - y, SNOW)
                // Hollows are blue; the snow glitters.
                for (let q = y + 1; q < end; q++) { const v = noise(x * 0.07, q * 0.26, 12) * 0.75 + ((q - y) / (end - y)) * 0.62, k = v + BAYER[(q & 3) * 4 + (x & 3)] / 40; if (k > 0.86) r(x, q, 1, 1, '#9cb0e0'); else if (k > 0.62) r(x, q, 1, 1, COOL); else if (hash(x, q, 3) > 0.985) r(x, q, 1, 1, '#ffffff') } r(x, end - 1, 1, 1, '#7c90cc')
            }
            if (day.night) for (let i = 0; i < LAND / HALT; i++) for (const q of [65, 166]) halo(ctx, i * HALT + q, road + 5, 13, 'rgb(255 208 120 / 0.34)', 1.1, 0.3)
        })
    }
    const strip = (ctx: Ctx, image: HTMLCanvasElement, from: number, y: number, W: number) => { const L = image.width, x = -((((Math.floor(from) % L) + L) % L)); for (let q = x; q < W; q += L) ctx.drawImage(image, q, y) }
    const pennant = (ctx: Ctx, i: number, flag: string, x: number, y: number, t: number, alpha = 1) => {
        x = Math.round(x); y = Math.round(y); ctx.fillStyle = '#e8eefc'; ctx.fillRect(x, y - 16, 1, 16); ctx.fillStyle = '#ffd060'; ctx.fillRect(x - 1, y - 18, 3, 2); if (!flag) return
        const image = flags[i](flag, () => smallFlag(flag, 16, 11)); ctx.globalAlpha = alpha; for (let c = 0; c < 16; c++) ctx.drawImage(image, c, 0, 1, 11, x + 1 + c, y - 16 + Math.round(Math.sin(c * 0.5 - t * 4) * Math.min(1, c / 4) * 0.9), 1, 11); ctx.globalAlpha = 1
    }

    return {
        pointer: 'flakes',
        lap: 28,
        // Knitted: every stitch is a small V; deer, firs and flakes go round in rows.
        tile: info => {
            const p = info.phone ? 2 : 3, N = 44, M = 48, S = 3, FLAKE = ['...#...', '.#.#.#.', '..###..', '#######', '..###..', '.#.#.#.', '...#...'], STAG = ['#.#.........', '###......#.#', '.##......###', '.#.......##.', '.##########.', '..########..', '..########..', '..#.#..#.#..', '..#.#..#.#..'], TREE = ['...#...', '..###..', '...#...', '..###..', '.#####.', '..###..', '.#####.', '#######', '...#...']
            const grid = Array.from({ length: M }, () => Array<number>(N).fill(0)), stamp = (rows: string[], x: number, y: number, k = 1) => rows.forEach((row, b) => [...row].forEach((mark, a) => { if (mark === '#') grid[(y + b) % M][(x + a + N) % N] = k }))
            for (let x = 0; x < N; x++) { const zig = x % 4; for (const y of [0, 22, 24, 46]) if (y % 22 === 0 || x % 2) grid[y][x] = 1; grid[2 + (zig < 2 ? zig : 4 - zig)][x] = 2; grid[42 + (zig < 2 ? zig : 4 - zig)][x] = 2 }
            stamp(STAG, 3, 10); stamp(STAG, 25, 10); stamp(TREE, 17, 10, 2); stamp(TREE, 38, 10, 2); for (const x of [2, 13, 24, 35]) stamp(FLAKE, x, 29, x % 2 ? 2 : 1); for (const x of [10, 21, 32, 43]) grid[32][x] = 1
            const tones = [['#561527', '#481021', '#350a18'], ['#7e3c48', '#6a2e39', '#451824'], ['#644038', '#52332c', '#38181e']]
            return { size: N * S * p, image: sheet(N * S * p, M * S * p, ctx => { for (let y = 0; y < M; y++) for (let x = 0; x < N; x++) { const [pale, mid, dark] = tones[grid[y][x]]; ;[[pale, dark, mid], [mid, pale, mid], [dark, mid, dark]].forEach((row, b) => row.forEach((colour, a) => { ctx.fillStyle = colour; ctx.fillRect((x * S + a) * p, (y * S + b) * p, p, p) })) } }) }
        },
        top: {
            fps: 15,
            extra: 0,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const d0 = plan(info), { W, road, base, left, right, tall, small } = d0, day = dayOf(info), dead = info.gap >= 0, beat = Math.floor(t * 4), high = Math.max(10, road + 5)
                const key = [info.w, info.h, info.base, info.left, info.right, info.page, info.phone, Math.floor(info.hour * 4)].join(), tone = toneOf(day), fog = remember((hex, k) => css(mix(mix(rgb(hex), day.tint, day.shade), mix(day.low, day.tint, 0.2), k)))
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                // The sleigh is where it is, the town goes by below.
                const man = small ? left + 4 : tall + 8, front = man + (small ? 46 : 74), { gone, walks, halted, broke, lostAt, kind } = walk(info, t, front, small ? 4 : 26), from = Math.floor(gone)
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(skyLayer(key, () => paintSky(info, day)), 0, 0)
                if (day.night) for (let i = 0; i < W / 5; i++) { const on = Math.floor(t * 2 + hash(i, 3) * 40) % 9; twinkle(ctx, Math.floor(hash(i, 1) * W), Math.floor(hash(i, 2) * road * 0.62), i % 11 === 0 && on > 2 ? 1 : 0, on ? ['#ffffff', '#ffe8c4', '#c4d8ff'][i % 3] : '#7c84c0') }
                const lofty = Math.min(high, small ? 76 : 92), farH = Math.round(lofty * 0.8), midH = Math.round(lofty * 0.5), rowH = 52
                strip(ctx, farLayer(key, () => sheet(FAR, farH, c => hills(c, FAR, farH, info.page, fog, day.night, false))), gone * 0.04, high - farH, W)
                strip(ctx, midLayer(key, () => sheet(MID, midH, c => hills(c, MID, midH, info.page + 5, fog, day.night, true))), gone * 0.13, high - midH, W)
                strip(ctx, rowLayer(key, () => paintRow(info, day, rowH)), gone * 0.42, road + 3 - rowH, W)

                // ---- The street and the stops of the way.
                strip(ctx, landLayer(key + info.online, () => paintLand(info, day, base, road)), from, 0, W)
                const g = road + 3
                const place = (what: keyof typeof houses) => houses[what](key + (what === 'vpn' ? dead : ''), () => sheet(72, 66, inner => { const it = places(inner, pen(inner, tone), day.night); if (what === 'home') home(it, 8, 65); else if (what === 'vpn') fortress(it, 8, 65, !dead); else if (what === 'proxy') post(it, 8, 65); else stand(it, 8, 65) }))
                const smoke = (x: number, y: number) => { for (let q = 0; q < 6; q++) { const f = (t * 0.32 + q / 6) % 1; r(x + Math.sin(f * 5 + q) * 1.5 - f * 5, y - f * 14, 2 + f * 3, 2 + f * 2, `rgb(${day.night ? '196 200 236' : '240 240 252'} / ${0.5 * (1 - f)})`) } }
                /** Whatever has a chimney gets a present as the sleigh goes over it. */
                const chimneys: [number, number][] = []
                for (let i = Math.floor((from - 60) / HALT); i * HALT < from + W + 60; i++) {
                    const x = i * HALT - from, stop = info.road[kind(i)], cut = dead && i >= lostAt; let cx = x + 25, cy = g - 24
                    ctx.globalAlpha = cut ? 0.55 : 1; ctx.drawImage(place(stop.kind), x - 8, g - 65)
                    if (stop.kind === 'home') { smoke(x + 29, g - 35); chimneys.push([x + 30, g - 34]); cx = x + 19 }
                    else if (stop.kind === 'vpn') { pennant(ctx, 0, stop.flag, x + 25, g - 37, t, cut ? 0.5 : 1); chimneys.push([x + 6, g - 32]); cy = g - 20 }
                    else if (stop.kind === 'proxy') { pennant(ctx, 1, stop.flag, x + 20, g - 33, t, cut ? 0.5 : 1); chimneys.push([x + 47, g - 10]); cx = x + 20 }
                    else {
                        // The ball: the world turns in it, it snows all the time.
                        const { R } = BALL, bx = x + BALL.x, by = g - BALL.y; cy = by
                        for (let b = -R; b <= R; b++) for (let a = -R; a <= R; a++) {
                            const q = Math.hypot(a, b); if (q > R + 0.3) continue
                            let colour: string | undefined
                            if (q > R - 1) colour = a + b < 0 ? '#ffffff' : '#9cc4f0'
                            else {
                                const w = Math.hypot(a, b + 1), E = 10
                                if (w <= E) { const lon = Math.asin(clamp(a / Math.sqrt(E * E - (b + 1) ** 2 + 0.5), -1, 1)) * 4.4 + t * 0.8, ground = Math.sin(lon * 0.8) + Math.cos((b + 1) * 0.36 + lon * 0.34) * 0.9 + Math.sin(lon * 1.9 + b * 0.6) * 0.35 > 0.5, dark = a + b > 6; colour = Math.abs(b + 1) > 8 ? '#ffffff' : ground ? (dark ? '#2f8a50' : '#5cd078') : dark ? '#2c6cc0' : '#4ca8f4' }
                                else if (b > 11 - Math.abs(a) * 0.12) colour = SNOW
                                else colour = `rgb(176 220 255 / ${a - b * 0.4 < -R * 0.62 ? 0.62 : 0.22})`
                            }
                            r(bx + a, by + b, 1, 1, colour)
                        }
                        for (let q = 0; q < 26; q++) { const f = (t * 0.16 + hash(q, 1)) % 1, a = (hash(q, 2) - 0.5) * R * 1.7 + Math.sin(t * 1.4 + q) * 2, b = lerp(-R + 2, R - 4, f); if (Math.hypot(a, b) < R - 2) r(bx + a, by + b, 1, 1, '#ffffff') } r(bx - 9, by - 10, 2, 3, '#ffffff'); r(bx - 7, by - 12, 2, 1, '#ffffff'); chimneys.push([bx, by - R])
                    }
                    ctx.globalAlpha = 1
                    if (cut && i === lostAt) { const hot = beat % 2 ? '#ff5a4c' : '#c02c3c'; for (const [wide, colour] of [[1, '#3a0a14'], [0, hot]] as const) for (let q = -6; q <= 6; q++) { r(cx + q - wide, cy + q - wide, 2 + wide * 2, 1 + wide * 2, colour); r(cx + q - wide, cy - q - wide, 2 + wide * 2, 1 + wide * 2, colour) } }
                    // The merry-go-round of the fair turns.
                    if (info.page === 1 && ((i % 3) + 3) % 3 === 0) {
                        const mx = x + 74 + 41, roofAt = g - 24; r(mx - 14, g - 3, 29, 3, tone('#c8443c')); r(mx - 14, g - 3, 29, 1, '#ffd060'); r(mx - 1, roofAt, 3, 22, tone('#ffd890'))
                        const riders = Array.from({ length: 6 }, (_, q) => { const a = (q / 6) * TAU + t * 0.5; return [Math.cos(a) * 11, Math.sin(a), q] as const }).sort((a, b) => a[1] - b[1]); for (const [a, deep, q] of riders) { const px = Math.round(mx + a), hop = Math.round(Math.sin(t * 2 + q * 1.4) * 2); if (deep < 0) ctx.globalAlpha = 0.6; r(px, roofAt, 1, 21, '#ffe8b0'); ctx.save(); if (deep < 0) { ctx.translate(px * 2 + 1, 0); ctx.scale(-1, 1) } ctx.drawImage(sprite('horse'), px - 4, g - 13 + hop); ctx.restore(); ctx.globalAlpha = 1 }
                        for (let k = 0; k < 9; k++) { const half = 16 - k * 1.6; for (let q = -half; q < half; q += 1) r(mx + q, roofAt - k, 1, 1, Math.floor(((q / half) * 3.5 + 9 + (k % 2) * 0.1)) % 2 ? tone('#fff4e4') : tone('#e8483c')) } r(mx - 16, roofAt + 1, 33, 2, tone('#ffd060')); for (let q = -15; q <= 15; q += 3) r(mx + q, roofAt + 2, 1, 1, (Math.floor(q / 3) + beat + 90) % 3 ? '#fff4b8' : '#c8863c'); r(mx - 1, roofAt - 12, 3, 3, '#ffe08a'); if (day.night) halo(ctx, mx, g - 14, 20, 'rgb(255 214 120 / 0.16)', 1)
                    }
                }
                // People stroll along the street.
                for (let i = Math.floor((from - 60) / HALT); i * HALT < from + W + 60; i++) for (let q = 0; q < 2; q++) {
                    const w = t * 0.09 + hash(i, q, 5), at = Math.abs((w % 2) - 1), back = w % 2 < 1, px = Math.round(i * HALT + 62 + q * 34 + at * 66 - from), image = sprite('walker' + ((((i + q * 2) % 3) + 3) % 3) + (Math.floor(t * 4 + q) % 2)); ctx.save(); if (back) { ctx.translate(px * 2 + 6, 0); ctx.scale(-1, 1) } ctx.drawImage(image, px, g - 11 + q); ctx.restore(); r(px, g + 1 + q, 6, 1, 'rgb(90 104 170 / 0.4)')
                }

                // ---- Presents come down on small parachutes; the chimney answers with sparks.
                const flying = !halted && (walks || !dead), sky = road - 44, y0 = Math.round(flying && walks ? sky + Math.sin(t * 1.1) * 2 : g - 16)
                if (walks) chimneys.forEach(([cx, cy], i) => { const past = man + 6 - cx; if (past < 0 || past > 58) return; const k = past / 30; if (k < 1) ctx.drawImage(sprite(i % 2 ? 'gift1' : 'gift0'), Math.round(cx - 3 + Math.sin(k * 7) * 1.5), Math.round(lerp(y0 + 14, cy - 9, k))); else for (let q = 0; q < 9; q++) { const f = (past - 30) / 28, a = q * 0.7 - 2.8; twinkle(ctx, Math.round(cx + Math.cos(a) * f * 13), Math.round(cy - 2 + Math.sin(a) * f * 12 + f * f * 5), f < 0.35 && q % 3 === 0 ? 1 : 0, q % 2 ? '#ffe08a' : '#ffffff') } })
                // The sleigh, the reins, the deer.
                const pairs = small ? 2 : 3, deerAt = (q: number) => man + 28 + q * (small ? 15 : 18)
                if (walks) for (let q = 0; q < 34; q++) { const f = (t * 0.5 + q / 34) % 1; r(man - f * (small ? 14 : 62) + 3, y0 + 13 + Math.sin(f * 9 + q * 1.7) * 3 + f * 4, 1, 1, (q + beat) % 4 ? `rgb(255 232 160 / ${1 - f})` : `rgb(255 255 255 / ${1 - f})`) }
                for (let q = pairs - 1; q >= 0; q--) { const lift = walks ? Math.round(Math.sin(t * 1.1 + q * 0.5 + 0.4) * 1.4) : 0, f = walks ? 'deer' + (Math.floor(t * 9 + q * 1.5) % 4) : 'stand', x = deerAt(q), y = walks ? y0 + lift - 1 : g - 14; ctx.drawImage(sprite(f), x + 2, y - 1); ctx.drawImage(sprite(f), x, y); for (let s = 0; s < (q ? 18 : 20); s++) r(x + 9 - s, y + 8 + Math.sin((s / 18) * Math.PI) * 1.2, 1, 1, s % 5 ? '#c83c3c' : '#ffd860') }
                ctx.drawImage(sprite('sleigh'), man, y0); halo(ctx, man + 25, y0 + 9, 8, 'rgb(255 240 170 / 0.4)', 1)
                if (!walks) {
                    // It has landed: a fire in the snow, and a wait for news.
                    const fx = Math.min(front + 12, W - 10); halo(ctx, fx, g - 5, 20, 'rgb(255 170 80 / 0.2)', 1.1); blaze(ctx, fx, g + 1, 4, 11, t); r(fx - 4, g, 9, 1, '#6c3c2c')
                    if (halted) for (let q = 0; q < 5; q++) r(broke - from + q * 7, g + 1 + ((q * 5) % 4), 4, 1, tone('#7c90cc'))
                }

                // ---- The string of lamps over it all. Behind a break it is dark.
                const hooks = Math.ceil(W / HANG) + 1, off = small ? -14 : -8, cutAt = dead ? (info.gap / info.road.length) * W * 0.9 + (small ? 20 : 60) : 1e9
                for (let i = 0; i < hooks; i++) {
                    const x0 = off + i * HANG, line = (q: number) => Math.round(1 + Math.sin((q / HANG) * Math.PI) * (small ? 4 : 6) + Math.sin(t * 0.8 + i) * 0.3 * Math.sin((q / HANG) * Math.PI)); for (let q = 0; q < HANG; q++) r(x0 + q, line(q), 1, 1, '#1f3c30')
                    for (let q = 3; q < HANG; q += 7) { const x = x0 + q, y = line(q) + 1, n = i * 7 + Math.floor(q / 7), alive = x < cutAt, last = !alive && x < cutAt + 7, on = alive ? (n + Math.floor(t * 1.5)) % 5 !== 0 && (info.tone !== 'warn' || (beat + n) % 7 > 1) : last && hash(beat, 9) > 0.6, c = BULBS[((n % 5) + 5) % 5]; r(x, y, 1, 1, '#c8b070'); if (on) halo(ctx, x, y + 2, 5, css(rgb(c), 0.4), 1.3); r(x - 1, y + 1, 3, 2, on ? c : css(mix(rgb(c), [20, 24, 50], 0.72))); r(x, y + 3, 1, 1, on ? c : css(mix(rgb(c), [20, 24, 50], 0.72))); if (on) r(x - 1, y + 1, 1, 1, '#ffffff') }
                    r(x0 - 1, 0, 3, 2, '#e8c060')
                }
                // Mistletoe hangs from a hook, two bullfinches have come to it.
                const mx = off + HANG * (small ? 2 : Math.round((right - 14 - off) / HANG)) - 6, sway = Math.round(Math.sin(t * 0.9) * 0.8); r(mx + 6, 1, 1, 2, '#ff5a4c'); ctx.drawImage(sprite('mistletoe'), mx + sway, 2)
                for (const [dx, back] of [[-13, 0], [19, 1]] as const) { const hop = (beat + dx) % 23 === 0 ? 1 : 0, fx = mx + dx, fy = 1 + Math.round(Math.sin((((fx + 3 - off) % HANG) / HANG) * Math.PI) * (small ? 4 : 6)) - 6 - hop; ctx.save(); if (!back) { ctx.translate(fx * 2 + 8, 0); ctx.scale(-1, 1) } ctx.drawImage(sprite('finch'), fx, Math.max(0, fy)); ctx.restore() }
            },
        },
        // Light snow over the whole window.
        air: {
            fps: 12,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), n = Math.round((W * H) / 760)
                for (let i = 0; i < n; i++) {
                    const near = i % 6 === 0, y = (hash(i, 2) * (H + 8) + t * (near ? 9 : 4 + hash(i, 3) * 3)) % (H + 8) - 4, x = (((hash(i, 1) * W + Math.sin(t * 0.6 + i) * 4 + t * 1.2) % W) + W) % W; ctx.fillStyle = `rgb(255 255 255 / ${near ? 0.95 : 0.5 + hash(i, 4) * 0.35})`
                    if (near && i % 18 === 0) { for (const [a, b] of [[0, -2], [-1, -1], [1, -1], [-2, 0], [0, 0], [2, 0], [-1, 1], [1, 1], [0, 2]]) ctx.fillRect(Math.round(x) + a, Math.round(y) + b, 1, 1) } else ctx.fillRect(Math.round(x), Math.round(y), near ? 2 : 1, near ? 2 : 1)
                }
            },
        },
        dial: snowman(),
        // The page ends at home: a room under a snowy roof, a tree with a present for every device, a cat by the fire.
        bottom: {
            fps: 10,
            height: 236,
            scale: info => 1 / cell(info),
            draw(ctx, info, t) {
                const p = cell(info), W = Math.round(info.w / p), H = Math.round(info.h / p), left = Math.round(info.left / p), right = Math.round(info.right / p), floor = H - (info.phone ? 34 : 6), top = floor - 41, day = dayOf(info), beat = Math.floor(t * 4)
                const hearth = info.phone ? Math.round(W * 0.46) : Math.round((left + right) / 2), tree = info.phone ? right - 20 : right - 44, windows = info.phone ? [left + 2] : [left + 42, hearth + 34, left - 60, right + 22]
                const r = (x: number, y: number, w: number, h: number, colour: string) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                ctx.imageSmoothingEnabled = false
                ctx.drawImage(roomLayer([W, H, left, right, info.phone, day.night].join(), () => sheet(W, H, inner => {
                    const q = (x: number, y: number, w: number, h: number, colour: string) => { inner.fillStyle = colour; inner.fillRect(Math.round(x), Math.round(y), Math.round(w), Math.round(h)) }
                    // The roof with its snow, a beam, papered walls over panels of wood, the floor.
                    for (let x = 0; x < W; x++) { const y = top - 9 + Math.round(noise(x * 0.07, 3, 5) * 3 + noise(x * 0.3, 5, 5)); q(x, y, 1, top - y, SNOW); q(x, y + 3, 1, top - y, COOL); if (hash(x, 9) > 0.6) q(x, top - 1, 1, 2 + Math.floor(hash(x, 8) * 4), '#d8ecff') }
                    q(0, top - 1, W, 5, '#6c3c2c'); q(0, top - 1, W, 1, '#a8683c'); q(0, top + 3, W, 1, '#3c2024')
                    for (let x = 0; x < W; x++) for (let y = top + 4; y < floor - 13; y++) { const warm = clamp(1 - Math.hypot((x - hearth) / 66, (y - floor + 12) / 40)), stripe = Math.floor(x / 5) % 2, k = warm * 6 + BAYER[(y & 3) * 4 + (x & 3)] / 16; q(x, y, 1, 1, k > 4.4 ? (stripe ? '#c8764c' : '#b8683f') : k > 2.6 ? (stripe ? '#9c4c40' : '#8c4038') : k > 1.2 ? (stripe ? '#7c3438' : '#6c2c34') : stripe ? '#5c2430' : '#501e2c') }
                    for (let x = 4; x < W; x += 10) for (let y = top + 8; y < floor - 16; y += 8) { q(x + (y % 16 ? 5 : 0), y, 1, 1, '#d8a060'); q(x + (y % 16 ? 5 : 0) - 1, y + 1, 3, 1, '#a86c48') }
                    q(0, floor - 13, W, 13, '#7c4a34'); q(0, floor - 13, W, 1, '#c8885c'); q(0, floor - 12, W, 1, '#5c3228'); for (let x = 0; x < W; x += 9) { q(x, floor - 10, 7, 8, '#8c5840'); q(x, floor - 10, 7, 1, '#a87050'); q(x + 6, floor - 10, 1, 8, '#603628') }
                    q(0, floor, W, H - floor, '#8c5438'); q(0, floor, W, 1, '#c08458'); for (let y = floor + 2; y < H; y += 3) { q(0, y, W, 1, '#6c3c2c'); for (let x = (y * 7) % 23; x < W; x += 23) q(x, y - 2, 1, 2, '#6c3c2c') }
                    // The fireplace.
                    const f = hearth; q(f - 17, floor - 30, 34, 30, '#a85c4c'); for (let y = 0; y < 30; y += 3) { q(f - 17, floor - y, 34, 1, '#7c3c3c'); for (let x = (y / 3) % 2 ? 0 : 4; x < 34; x += 8) q(f - 17 + x, floor - y - 2, 1, 2, '#7c3c3c') } q(f - 11, floor - 19, 22, 19, '#24121c'); for (let x = -11; x < 11; x++) q(f + x, floor - 19 - Math.round(Math.sqrt(1 - (x / 11.5) ** 2) * 3), 1, 3, '#24121c')
                    q(f - 21, floor - 33, 42, 4, '#c8885c'); q(f - 21, floor - 33, 42, 1, '#f0bc88'); q(f - 19, floor - 29, 38, 1, '#6c3c2c'); q(f - 14, top + 4, 28, floor - 37 - top, '#94504a'); q(f - 14, top + 4, 1, floor - 37 - top, '#b86c5c')
                    // On the shelf: candles and a clock; under it a chain of fir and stockings.
                    for (const x of [-18, -14, 14, 18]) { q(f + x, floor - 38, 2, 5, '#fff4dc'); q(f + x, floor - 34, 2, 1, '#d8b088') } q(f - 5, floor - 42, 10, 9, '#8c5434'); q(f - 4, floor - 41, 8, 7, '#fff4d4'); q(f, floor - 40, 1, 3, '#3c2024'); q(f, floor - 38, 3, 1, '#3c2024')
                    for (let x = -20; x <= 20; x++) { const y = floor - 28 + Math.round(Math.abs(Math.sin(x * 0.157)) * 2.4); q(f + x, y, 1, 2, x % 2 ? '#2f7a48' : '#4ca864'); if (x % 5 === 0) q(f + x, y + 1, 1, 1, '#ff5a4c') }
                    ;[-15, -5, 5].forEach((x, i) => { const c = ['#e04840', '#3c8c5c', '#4a80d0'][i], y = floor - 25; q(f + x + 1, y, 5, 2, '#ffffff'); q(f + x + 1, y + 2, 4, 5, c); q(f + x + 1, y + 7, 7, 3, c); q(f + x + 7, y + 7, 1, 2, '#ffffff'); q(f + x + 1, y + 2, 1, 7, ['#ff7c6c', '#58b87c', '#7cacf0'][i]) })
                    for (const x of windows) { q(x, top + 7, 22, 21, '#c8885c'); q(x, top + 7, 22, 1, '#f0bc88'); q(x + 1, top + 27, 22, 2, '#a86c48'); q(x - 3, top + 5, 28, 2, '#d8a060'); for (let y = 0; y < 21; y++) { q(x - 3, top + 7 + y, 4 - (y > 11 ? 1 : 0), 1, y % 5 === 4 ? '#94303c' : '#c84448'); q(x + 21 + (y > 11 ? 1 : 0), top + 7 + y, 4, 1, y % 5 === 4 ? '#7c2834' : '#a8383f') } }
                    // An armchair with a rug on it, a rug on the floor.
                    if (!info.phone) { const x = f - 66, g = floor; q(x, g - 22, 20, 18, '#3c7c6c'); q(x + 2, g - 24, 16, 3, '#4c9480'); q(x - 3, g - 13, 5, 11, '#4c9480'); q(x + 18, g - 13, 5, 11, '#2c5c54'); q(x + 2, g - 9, 16, 5, '#58a890'); q(x + 11, g - 22, 6, 17, '#ffd890'); for (let y = 0; y < 17; y += 4) q(x + 11, g - 22 + y, 6, 2, '#e04840'); q(x - 1, g - 2, 2, 2, '#3c2024'); q(x + 19, g - 2, 2, 2, '#3c2024'); q(x + 24, g - 12, 9, 1, '#c8885c'); q(x + 28, g - 11, 1, 11, '#8c5438'); q(x + 26, g - 16, 4, 4, '#ffffff'); q(x + 30, g - 15, 1, 2, '#ffffff'); q(x + 27, g - 16, 2, 1, '#6c3c2c') }
                    if (!info.phone) {
                        // Books, a soldier who cracks nuts, a table with milk for the guest.
                        const x = left + 16, g = floor; q(x, g - 34, 23, 34, '#6c3c2c'); q(x, g - 35, 23, 2, '#c8885c'); for (let row = 0; row < 4; row++) { const y = g - 31 + row * 8; q(x + 2, y, 19, 7, '#2c1820'); for (let a = 0; a < 18; ) { const w = 1 + Math.floor(hash(a, row, 7) * 2.4), h = 4 + Math.floor(hash(a, row, 8) * 3); if (hash(a, row, 9) > 0.12) { q(x + 2 + a, y + 7 - h, w, h, ['#c84840', '#4a80c8', '#e0a848', '#58a070', '#94589c', '#e8d4b0'][Math.floor(hash(a, row, 6) * 6)]); if (w > 1) q(x + 2 + a, y + 8 - h, w, 1, '#ffe4a0') } a += w } } q(x + 2, g - 39, 6, 4, '#c8885c'); q(x + 3, g - 43, 4, 4, '#4ca864'); q(x + 4, g - 45, 2, 2, '#6cc884'); q(x + 14, g - 40, 5, 5, '#ffd878'); q(x + 15, g - 39, 3, 3, '#4a80c8')
                        const n = left + 4; q(n, g - 2, 9, 2, '#a86c44'); q(n + 1, g - 8, 3, 6, '#28304c'); q(n + 5, g - 8, 3, 6, '#28304c'); q(n + 1, g - 16, 7, 8, '#d8443c'); q(n - 1, g - 16, 2, 7, '#b83438'); q(n + 8, g - 16, 2, 7, '#b83438'); q(n + 1, g - 12, 7, 1, '#ffd860'); for (const a of [2, 4, 6]) q(n + a, g - 15, 1, 2, '#ffd860'); q(n + 1, g - 22, 7, 6, '#ffd0a8'); q(n + 2, g - 21, 1, 1, '#241820'); q(n + 6, g - 21, 1, 1, '#241820'); q(n + 2, g - 19, 5, 1, '#ffffff'); q(n + 3, g - 18, 3, 2, '#ffffff'); q(n + 1, g - 28, 7, 6, '#28304c'); q(n + 1, g - 23, 7, 1, '#ffd860'); q(n + 4, g - 30, 1, 3, '#ff5a4c')
                        const c = right - 4; if (c + 26 < W) { q(c, g - 11, 22, 2, '#c8885c'); q(c + 2, g - 9, 2, 9, '#8c5438'); q(c + 18, g - 9, 2, 9, '#8c5438'); q(c + 3, g - 17, 4, 6, '#ffffff'); q(c + 6, g - 17, 1, 6, '#c8d0ec'); q(c + 10, g - 12, 9, 1, '#e8eefc'); for (const [a, b] of [[10, 0], [13, 0], [16, 0], [12, 1], [15, 1]]) { q(c + a, g - 14 - b * 2, 3, 2, '#c8844c'); q(c + a, g - 14 - b * 2, 1, 1, '#6c3c2c') } }
                    }
                    for (let x = -26; x <= 26; x++) { q(f + x, floor + 1, 1, 2, (x + 30) % 6 < 3 ? '#e8d4b0' : '#c84448'); if (x === -26 || x === 26) q(f + x, floor + 1, 1, 2, '#fff4dc') }
                    { const d = places(inner, (x, y, w, h, colour) => q(x, y, w, h, colour), true); q(tree - 4, floor - 5, 10, 5, '#a83440'); q(tree - 4, floor - 5, 10, 1, '#ffd060'); fir({ ...d, r: (x, y, w, h, colour) => q(x, y, w, h, colour === SNOW ? '#58b078' : colour === COOL ? '#2f8460' : colour) }, tree, floor - 4, 33, 0, '#1c5a40', '#2f8454') }
                })), 0, 0)

                // Behind the panes it snows, and now and then the sleigh goes by.
                for (const x of windows) { const top0 = top + 8; for (let y = 0; y < 19; y++) r(x + 1, top0 + y, 20, 1, css(mix(day.top, day.low, Math.floor((y / 19) * 6) / 6))); ctx.save(); ctx.beginPath(); ctx.rect(x + 1, top0, 20, 19); ctx.clip(); r(x + 13, top0 + 3, 5, 5, day.night ? '#fff6d0' : '#fffbe8'); const pass = ((t * 7 + 40) % 520) - 60; ctx.globalAlpha = 0.8; for (let q = 0; q < 3; q++) r(x + pass * 0.5 + 9 + q * 3, top0 + 6 + (Math.floor(t * 8 + q) % 2), 2, 2, '#1c1c3c'); r(x + pass * 0.5, top0 + 6, 6, 3, '#1c1c3c'); ctx.globalAlpha = 1; r(x + 1, top0 + 15, 20, 4, SNOW); for (let q = 0; q < 11; q++) r(x + 1 + ((hash(q, 1) * 20 + t * 0.7) % 20), top0 + ((hash(q, 2) * 19 + t * (3 + (q % 3))) % 19), 1, 1, '#ffffff'); ctx.restore(); r(x + 10, top0, 2, 19, '#c8885c'); r(x + 1, top0 + 9, 20, 1, '#c8885c') }
                // The fire, its light on the floor, the candles.
                const glow = 0.5 + 0.5 * Math.sin(t * 6) * Math.sin(t * 3.7); blaze(ctx, hearth, floor - 1, 7, 13, t); r(hearth - 9, floor - 2, 18, 2, '#5c3024'); r(hearth - 7, floor - 3, 6, 1, '#a8583c'); r(hearth + 2, floor - 3, 5, 1, '#ff9a3c'); halo(ctx, hearth, floor + 1, 34 + glow * 3, 'rgb(255 170 80 / 0.3)', 1.1, 0.16)
                for (const x of [-18, -14, 14, 18]) { r(hearth + x, floor - 40 - ((beat + x) & 1 ? 1 : 0), 1, 2, '#ffd45c'); r(hearth + x, floor - 39, 1, 1, '#ffffff'); halo(ctx, hearth + x, floor - 39, 6, 'rgb(255 220 130 / 0.3)', 1) }
                // A wooden horse rocks to and fro.
                if (!info.phone) { const x = hearth - 31, a = Math.sin(t * 1.3) * 0.12, spin = (dx: number, dy: number): [number, number] => [x + dx * Math.cos(a) - dy * Math.sin(a), floor - 8 + dx * Math.sin(a) + dy * Math.cos(a) - Math.abs(a) * 6]; for (const [rows, ox, oy] of [[['.............bb....', '............bbbb...', '.......R.m..bkbbb..', '...m...RR.mbbbbbbb.', '..mm.RRRRRmbbbb.bb.', '.mmbbbRRRbbbbb.....', '.m.bbbRRRbbbb......', '.m.bbbbbbbbbb......', '...bb.bb.bb.bb.....', '...bb.b...b.bb.....', '..bb..b...b..bb....', 'yy.b..bb..bb..b..yy', '.yyyyyyyyyyyyyyyyy.', '...yyyyyyyyyyyyy...'], -9, -8]] as const) rows.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '.') return; const [px, py] = spin(ox + dx, oy + dy); r(px, py, 1, 1, ({ b: '#f4e4cc', k: '#3c2024', m: '#c87848', R: '#e04840', y: '#c8885c' } as Record<string, string>)[mark]) })) }
                // Lamps on the tree, a star; a present for everybody who is in the network.
                for (let i = 0; i < 26; i++) { const k = (i + 0.7) / 26, y = floor - 35 + k * 28, half = 2 + k * 9, x = tree + 1 + Math.sin(i * 2.4) * half; r(x, y, 1, 1, (i + Math.floor(t * 1.6)) % 4 ? BULBS[i % 5] : '#fff8e0'); if (i % 4 === 0) halo(ctx, x, y, 3, css(rgb(BULBS[i % 5]), 0.4), 1.2) } twinkle(ctx, tree + 1, floor - 39, 2, '#ffe27a'); r(tree, floor - 40, 3, 3, '#fff6c0'); halo(ctx, tree + 1, floor - 39, 9, 'rgb(255 236 150 / 0.4)', 1.1)
                const count = Math.min(Math.max(info.online, 0), info.phone ? 5 : 12)
                for (let i = 0; i < count; i++) { const w = 6 + (i % 3) * 2, h = 5 + ((i * 2) % 3) * 2, side = i % 2 ? 1 : -1, x = Math.round(tree + side * (8 + Math.floor(i / 2) * (info.phone ? 7 : 9.5)) - (side < 0 ? w : 0)), [c, ribbon] = [['#e04840', '#ffd860'], ['#4a90e0', '#ffffff'], ['#58b85c', '#ff6a5a'], ['#a868d8', '#ffe08a'], ['#f0a030', '#ffffff']][i % 5]; if (x < 1 || x + w > W) continue; r(x, floor - h + 1, w, h, c); r(x + w - 2, floor - h + 1, 2, h, 'rgb(20 10 40 / 0.25)'); r(x + (w >> 1), floor - h + 1, 1, h, ribbon); r(x, floor - (h >> 1), w, 1, ribbon); r(x + (w >> 1) - 1, floor - h, 3, 1, ribbon) }
                // The cat sleeps by the fire.
                const breath = Math.floor(t * 0.7) % 2, cx = hearth + 20; ctx.drawImage(sprite('cat'), cx, floor - 6 - breath, 16, 8 + breath); ctx.fillStyle = '#ffffff'; const z = Math.floor(t * 1.1) % 4; if (z < 3) { const x = cx + 16 + z * 2, y = floor - 12 - z * 3; for (const [a, b, w] of [[0, 0, 3], [1, 1, 1], [0, 2, 3]]) ctx.fillRect(x + a, y + b, w, 1) }
            },
        },
    }
}

