import { clamp, drawStop, ease, hash, lerp, linear, sheet, sign, SIGNS, type Ctx } from '../scenes/kit'
import { arm, broken, dot, flagImage, hero, label, line, slab, travel } from '../scenes/hero'

const ORANGE = '#ff6226', CREAM = '#e8e4da', RED = '#ff3a24'
const FONT = 'ui-monospace, Consolas, monospace'
const lamp = (ctx: Ctx, x: number, y: number, r: number, colour?: string) => { if (colour) dot(ctx, x, y, r * 2.4, colour + '30'); dot(ctx, x, y, r, colour ?? '#3a3936') }

/** Pictures of the sections as lamps, 17 by 17. */
const rasters = new Map<number, boolean[]>()
function raster(page: number) {
    let lamps = rasters.get(page)
    if (!lamps) {
        const n = 17, image = sheet(n * 4, n * 4, ctx => { ctx.strokeStyle = '#000'; sign(ctx, SIGNS[page] ?? SIGNS[0], n * 2, n * 2, n * 4.4, 4.2) }).getContext('2d')?.getImageData(0, 0, n * 4, n * 4)
        lamps = Array.from({ length: n * n }, (_, i) => { let sum = 0; for (let y = 0; y < 4; y++) for (let x = 0; x < 4; x++) sum += image?.data[(((Math.floor(i / n) * 4 + y) * n * 4) + (i % n) * 4 + x) * 4 + 3] ?? 0; return sum > 16 * 255 * 0.42 })
        rasters.set(page, lamps)
    }
    return lamps
}

/** A small desk robot at a switchboard: plugs the cords of the way out, prints the flag, lights the lamps. */
export const operator = () => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, x0 = 100, wide = w - x0 - 2
    let hx = 92, hy = 142, lookX = 0, lookY = 0

    // The board itself.
    if (name !== 'road' && on > 0) {
        ctx.globalAlpha = on
        slab(ctx, x0, 14, wide, 148, 9, linear(ctx, 0, 14, 0, 162, [[0, '#161615'], [1, '#1d1d1b']])); ctx.strokeStyle = 'rgb(255 255 255 / 0.07)'; ctx.lineWidth = 1; ctx.stroke()
        for (const [x, y] of [[x0 + 8, 22], [x0 + wide - 8, 22], [x0 + 8, 154], [x0 + wide - 8, 154]]) { dot(ctx, x, y, 2.6, '#33322f'); line(ctx, `M${x - 1.6} ${y - 1.6}L${x + 1.6} ${y + 1.6}`, '#0d0d0c', 1) }
        ctx.globalAlpha = 1
    }
    const mid = x0 + wide / 2
    if (name === 'flag' && on > 0) {
        // Paper comes out of a slot, line by line, with the flag on it.
        const steps = 26, out = Math.floor(clamp((s - 0.6) / 2.6) * steps) / steps, long = 104 * out * (s > 4 ? on : 1), px = mid - 42
        ctx.save(); ctx.beginPath(); ctx.rect(x0, 34, wide, 134); ctx.clip()
        if (long > 1) {
            const y = 34 + long - 104
            ctx.fillStyle = 'rgb(0 0 0 / 0.4)'; ctx.fillRect(px + 4, y + 4, 84, 104)
            ctx.fillStyle = '#f2eee4'; ctx.beginPath(); ctx.moveTo(px, y); ctx.lineTo(px + 84, y); ctx.lineTo(px + 84, y + 101); for (let i = 0; i <= 14; i++) ctx.lineTo(px + 84 - i * 6, y + (i % 2 ? 104 : 100)); ctx.closePath(); ctx.fill()
            ctx.drawImage(flagImage(info.flag), px + 8, y + 40, 68, 45)
            if (info.ping) label(ctx, info.ping + ' мс', mid, y + 24, `700 16px ${FONT}`, '#1c1b19')
            for (let i = 0; i < 3; i++) { ctx.fillStyle = '#d8d3c6'; ctx.fillRect(px + 8, y + 6 + i * 3, 68 - i * 12, 1.2) }
        }
        ctx.restore()
        ctx.globalAlpha = on; slab(ctx, px - 6, 28, 96, 8, 4, '#0a0a09'); slab(ctx, px - 6, 27, 96, 3, 1.5, '#3a3936'); lamp(ctx, px + 86, 21, 2.2, long > 0 && out < 1 ? ORANGE : undefined); ctx.globalAlpha = 1
        hx = 97; hy = 104 - on * 8 + (out < 1 && out > 0 ? Math.sin(t * 20) * 1.2 : 0); lookX = 3; lookY = -1
    } else if (name === 'speed' && on > 0) {
        // Two columns of lamps, as in a mixing desk.
        ctx.globalAlpha = on
        const rows = 15, level = force * ease((s - 0.5) / 1.2)
        for (let i = 0; i < rows; i++) for (let col = 0; col < 5; col++) { const jump = level * rows - Math.abs(col - 2) * 0.9 + Math.sin(t * lerp(3, 9, force) + col * 1.7) * 0.9, lit = rows - i <= jump; slab(ctx, mid - 38 + col * 16, 60 + i * 6.2, 12, 4, 1.4, lit ? (lost ? RED : i < 3 ? ORANGE : CREAM) : '#33322f') }
        label(ctx, '↓ ' + Math.round(info.down), mid, 41, `700 21px ${FONT}`, CREAM)
        ctx.globalAlpha = 1
        hx = 97; hy = lerp(140, 70, level); lookX = 3; lookY = lerp(2, -2, level)
    } else if (name === 'trick' && on > 0) {
        const n = 17, lamps = raster(info.page), sweep = clamp((s - 0.3) / 1.3) * n * 2 * (s > 4 ? on : 1)
        ctx.globalAlpha = clamp(on * 2)
        for (let i = 0; i < n * n; i++) { const x = i % n, y = Math.floor(i / n), edge = sweep - x - y, on2 = lamps[i] && edge > 0; dot(ctx, mid - 48 + x * 6, 40 + y * 6, on2 ? 2.5 : 1.7, on2 ? (edge < 3 ? '#ffffff' : (x + y + Math.floor(t * 5)) % 34 < 2 ? ORANGE : CREAM) : '#33322f') }
        ctx.globalAlpha = 1
        hx = 96; hy = 108 + Math.sin(Math.min(s, 1.6) * 8) * 3; lookX = 3
    } else if (name === 'road' && on > 0) {
        // Every stop is a socket under its card; the cord goes from one to the next.
        const y = 4, jack = 35, first = play.stop(0), step = play.stop(1) - first
        ctx.globalAlpha = on
        slab(ctx, 0, -16, w, 66, 8, linear(ctx, 0, -16, 0, 50, [[0, '#161615'], [1, '#1d1d1b']]))
        info.road.forEach((stop, i) => {
            const x = play.stop(i), k = play.shown(i)
            slab(ctx, x - 17, y - 14, 34, 28, 4, k > 0.5 ? '#f2eee4' : '#33322f')
            ctx.globalAlpha = on * (k > 0.5 ? 1 : 0.35)
            ctx.strokeStyle = k > 0.5 ? '#1c1b19' : '#8f8c85'; drawStop(ctx, stop, x, y, stop.flag ? 26 : 20, 2.2)
            ctx.globalAlpha = on
            dot(ctx, x, jack, 8.4, '#4a4844'); dot(ctx, x, jack, 6.6, '#0a0a09')
            lamp(ctx, x + 13, jack - 6, 2.4, i === info.gap ? RED : k > 0.5 ? '#7fe08a' : undefined)
        })
        const cord = (a: number, b: number, sag: number, colour: string) => { for (const [wide2, c, dy] of [[5.4, 'rgb(0 0 0 / 0.45)', 2], [4.4, colour, 0], [1.2, 'rgb(255 255 255 / 0.35)', -1]] as const) { ctx.strokeStyle = c; ctx.lineWidth = wide2; ctx.beginPath(); ctx.moveTo(a, jack + dy); ctx.quadraticCurveTo((a + b) / 2, jack + sag + dy, b, jack + dy); ctx.stroke() } }
        const colours = [ORANGE, CREAM, ORANGE]
        for (let i = 0; i < info.road.length - 1; i++) { const k = clamp(play.far - i); if (k > 0) cord(first + i * step, first + (i + k) * step, lerp(8, 44, k), lost && i + 1 === info.gap ? '#6a3a30' : colours[i % 3]) }
        travel(play, 3, at => { const i = Math.min(info.road.length - 2, Math.floor(at)), k = at - i; dot(ctx, first + at * step, jack + 2 * k * (1 - k) * 44, 3, '#ffffff') })
        for (let i = 0; i <= Math.floor(play.far); i++) { dot(ctx, first + i * step, jack, 5, CREAM); dot(ctx, first + i * step, jack, 2.4, '#8f8c85') }
        const gap = broken(play), end = first + play.far * step
        if (gap >= 0) { const x = first + gap * step; dot(ctx, x, jack + 6, 5, CREAM); for (let i = 0; i < 7; i++) { const a = hash(i, Math.floor(t * 9)) * 6.3; line(ctx, `M${(x + Math.cos(a) * 7).toFixed(1)} ${(jack + 6 + Math.sin(a) * 7).toFixed(1)}L${(x + Math.cos(a) * 13).toFixed(1)} ${(jack + 6 + Math.sin(a) * 13).toFixed(1)}`, '#ffcf6a', 1.4) } }
        const done = play.far >= info.road.length - 1
        hx = done ? 92 : clamp(end, 84, 178); hy = done ? 128 : jack + 9; lookX = clamp((hx - 47) / 18, -3, 4); lookY = -2.4
        ctx.globalAlpha = 1
    }

    // The robot: a soft body on a round foot, a dark face with two lamps for eyes.
    const bob = Math.sin(t * 1.7) * 0.9
    dot(ctx, 48, 163, 40, 'rgb(0 0 0 / 0.4)', 5)
    slab(ctx, 26, 151, 42, 11, 5.5, linear(ctx, 0, 151, 0, 162, [[0, '#4a4844'], [1, '#232220']])); slab(ctx, 40, 142, 14, 12, 2, '#1a1a19')
    ctx.save(); ctx.translate(0, bob)
    slab(ctx, 17, 104, 60, 42, 13, linear(ctx, 17, 104, 77, 146, [[0, '#f4f0e6'], [0.55, '#dcd7ca'], [1, '#a8a294']]))
    slab(ctx, 27, 114, 24, 14, 3, '#1c1b19'); for (let i = 0; i < 5; i++) slab(ctx, 30 + i * 4, 125 - 9 * clamp(Math.max(0.12, (info.cpu < 0 ? 0 : info.cpu / 100) + 0.25 * Math.sin(t * 3 + i * 1.4) * 0.5)), 2.6, 9 * clamp(Math.max(0.12, (info.cpu < 0 ? 0 : info.cpu / 100) + 0.25 * Math.sin(t * 3 + i * 1.4) * 0.5)), 0.6, ORANGE)
    dot(ctx, 63, 121, 6.4, '#8f8a7c'); dot(ctx, 63, 120.500, 5.600, ORANGE); line(ctx, 'M63 120.500V116', '#7a2408', 1.8)
    for (let i = 0; i < 4; i++) slab(ctx, 28 + i * 5, 134, 2.6, 5, 1.3, 'rgb(28 27 25 / 0.55)')
    slab(ctx, 41, 97, 12, 9, 2, '#3a3936')
    const tilt = clamp(lookX, -2, 3) * 0.02 + (lost ? 0.07 : 0)
    ctx.translate(47, 98); ctx.rotate(tilt); ctx.translate(-47, -98)
    line(ctx, 'M47 58V47', '#8f8a7c', 2.6); lamp(ctx, 47, 45, 4, lost ? (Math.sin(t * 7) > 0 ? RED : undefined) : info.tone === 'warn' ? '#ffb83a' : '#7fe08a')
    slab(ctx, 10, 57, 74, 43, 15, linear(ctx, 10, 57, 84, 100, [[0, '#f8f4ea'], [0.6, '#dfdacd'], [1, '#aea899']]))
    slab(ctx, 6, 70, 7, 17, 3, '#8f8a7c'); slab(ctx, 81, 70, 7, 17, 3, '#8f8a7c')
    slab(ctx, 17, 63, 60, 31, 10, '#141413')
    const gaze = info.still ? 0 : (hash(Math.floor(t / 2.6), 9) - 0.5) * 3 * (1 - on)
    for (const x of [35, 59]) {
        const ex = x + lookX * on + gaze, ey = 78 + lookY * on
        if (lost) { ctx.strokeStyle = RED; ctx.lineWidth = 3.4; ctx.beginPath(); ctx.moveTo(ex - 5, ey - (x < 47 ? 3 : -1)); ctx.lineTo(ex + 5, ey - (x < 47 ? -1 : 3)); ctx.stroke() }
        else if (blink) slab(ctx, ex - 6, ey - 1, 12, 2.4, 1.2, CREAM)
        else { dot(ctx, ex, ey, 12, 'rgb(255 240 214 / 0.09)'); slab(ctx, ex - 5.500, ey - 7, 11, 14, 5, '#fff0d6') }
    }
    if (!lost) line(ctx, `M${43 + lookX * on + gaze} 88C${45 + lookX * on + gaze} 90 ${49 + lookX * on + gaze} 90 ${51 + lookX * on + gaze} 88`, '#fff0d6', 1.8)
    line(ctx, 'M22 66C30 63.500 44 63.500 52 64.500', 'rgb(255 255 255 / 0.13)', 2)
    if (hot) for (let i = 0; i < 3; i++) { const k = (t * 0.6 + i / 3) % 1; dot(ctx, 30 + i * 16 + Math.sin(k * 7) * 2, 54 - k * 20, 2 + k * 3, `rgb(230 226 216 / ${0.4 * (1 - k)})`) }
    ctx.restore()
    // Ribbed arms with orange hands.
    const limb = (ax: number, ay: number, bx: number, by: number, bone: number, bend: number) => { arm(ctx, ax, ay, bx, by, bone, bend, 8.6, '#141413'); arm(ctx, ax, ay, bx, by, bone, bend, 6, '#6a6760'); dot(ctx, bx, by, 6.6, '#141413'); dot(ctx, bx, by, 5.400, ORANGE); dot(ctx, bx - 1.6, by - 1.8, 1.7, 'rgb(255 255 255 / 0.5)') }
    limb(17, 116 + bob, 11, 142 + bob, 15, 1)
    reachX = info.still ? hx : lerp(reachX, hx, 0.24); reachY = info.still ? hy : lerp(reachY, hy, 0.24)
    limb(77, 116 + bob, reachX, reachY, Math.max(20, Math.hypot(reachX - 77, reachY - 116) / 2 + 3), -1)
})
let reachX = 92, reachY = 142
