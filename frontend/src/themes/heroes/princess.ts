import { clamp, ease, hash, lerp, linear, sign, TAU, type Ctx } from '../scenes/kit'
import { drawStop } from '../scenes/kit'
import { broken, crowd, dot, follower, gauges, grow, hand, hero, label, limb, line, pale, rate, shape, slab, travel, wave } from '../scenes/hero'

const BOW = ['#ff7eb0', '#ffae7e', '#ffe07e', '#98e2a4', '#86c8ff', '#bf9bff']
const FONT = "'XKP Comfortaa', system-ui, sans-serif"
export type Toys = {
    cloud: (ctx: Ctx, x: number, y: number, s: number, colour?: string, shade?: string) => void
    star: (ctx: Ctx, x: number, y: number, r: number, turn?: number) => void
    heart: (ctx: Ctx, x: number, y: number, s: number) => void
    unicorn: (ctx: Ctx, x: number, y: number, s: number, beat: number, tilt: number, asleep?: boolean) => void
}

/** A princess with a wand: she waves it, and things come out of the stardust. */
export const princess = ({ cloud, star, heart, unicorn }: Toys) => { const lead = follower(9); return hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, px = 158
    // The wand writes a circle while the spell begins, then points at the thing.
    const swing = s < 2 && on > 0 ? Math.sin(s * 6) * 9 * (1 - s / 2) : Math.sin(t * 1.4) * 1.2
    const [hx, hy] = lead(lerp(74, 87, on) + swing * 0.7, lerp(150, 106, on) + swing, t, info.still), lean = lerp(0.35, 0.62, on) + swing * 0.02, tipX = hx + Math.sin(lean) * 25, tipY = hy - Math.cos(lean) * 25

    if (name === 'flag' && on > 0) grow(ctx, px, 70, on, () => {
        // The flag rides on a cloud, on a pole of candy.
        ctx.save(); ctx.translate(0, Math.sin(t * 1.3) * 2)
        for (let i = 0; i < 17; i++) { ctx.fillStyle = i % 2 ? '#ff6fae' : '#ffc4e0'; ctx.fillRect(113, 16 + i * 6, 4.6, 6) }
        ctx.fillStyle = '#ffc83c'; star(ctx, 115, 13, 9, t * 0.5)
        wave(ctx, info.flag, 118, 22, 88, 59, t)
        cloud(ctx, 134, 119, 21); cloud(ctx, 176, 122, 17)
        if (info.ping) label(ctx, info.ping + ' мс', px - 4, 117, `700 15px ${FONT}`, '#98106c')
        ctx.restore()
    })
    if (name === 'speed' && on > 0) {
        // The unicorn runs as fast as the line.
        ctx.save(); ctx.globalAlpha = on
        const x = 158 + (1 - on) * (s < 4 ? -50 : 60), y = 88
        ctx.beginPath(); ctx.rect(96, 0, w - 96, 168); ctx.clip()
        BOW.forEach((colour, i) => { ctx.strokeStyle = colour; ctx.globalAlpha = on * 0.75; ctx.lineWidth = 4; ctx.beginPath(); for (let j = 0; j <= 14; j++) { const lx = x - 14 - j * 5, ly = y - 9 + i * 4 + Math.sin(j * 0.55 + t * lerp(3, 12, force)) * 4 * (j / 14); ctx[j ? 'lineTo' : 'moveTo'](lx, ly) } ctx.stroke() })
        ctx.globalAlpha = on
        for (let i = 0; i < 9; i++) { const k = (t * lerp(0.25, 1.4, force) * lerp(0.7, 1.2, hash(i, 1)) + hash(i, 2)) % 1; ctx.fillStyle = BOW[i % 6]; star(ctx, lerp(w + 6, 92, k), 34 + hash(i, 3) * 92, 3 + hash(i, 4) * 4, t + i) }
        for (let i = 0; i < 3; i++) { const k = (t * lerp(0.1, 0.6, force) + i / 3) % 1; cloud(ctx, lerp(w + 30, 60, k), 128, 11) }
        unicorn(ctx, x - 5, y, 52, t * lerp(3, 15, force), 0)
        rate(play, px, 142, 19, FONT, '#98106c', '#fffafd')
        ctx.restore()
    }
    if (name === 'load' && on > 0) gauges(play, { ink: '#98106c', font: `700 14px ${FONT}` }, (x, level, i, top, foot) => {
        // Jars of rainbow juice with hearts for lids.
        slab(ctx, x - 9, top, 18, foot - top, 9, '#ffffff'); const y = lerp(foot - 8, top + 4, level)
        slab(ctx, x - 7, y, 14, foot - 2 - y, 7, linear(ctx, 0, top, 0, foot, [[0, ['#ff4f96', '#8a4dff', '#ff7a4a'][i]], [1, ['#ffb3d6', '#d6c2ff', '#ffe07e'][i]]]))
        ctx.strokeStyle = '#f7a8cf'; ctx.lineWidth = 2; ctx.beginPath(); ctx.roundRect(x - 9, top, 18, foot - top, 9); ctx.stroke(); slab(ctx, x - 5, top + 8, 2.6, foot - top - 26, 1.3, 'rgb(255 255 255 / 0.8)')
        ctx.fillStyle = '#ff4f96'; heart(ctx, x, foot - 1, 5)
    })
    if (name === 'devices' && on > 0) crowd(play, { ink: '#98106c', font: `700 14px ${FONT}` }, (x, y, size, path, k, i) => {
        const lift = Math.sin(t * 1.6 + i) * 1.6
        ctx.fillStyle = '#ffffff'; heart(ctx, x, y + lift, size * 0.5 * k); ctx.fillStyle = ['#ff8ebc', '#b48cff', '#7cc4ff', '#ffb46a'][i % 4]; heart(ctx, x, y + lift, size * 0.44 * k)
        ctx.strokeStyle = '#ffffff'; sign(ctx, path, x, y + lift - size * 0.03, size * 0.4 * k, 1.8)
    })
    if (name === 'road' && on > 0) {
        // A rainbow from cloud to cloud.
        const base = 34, first = play.stop(0), step = play.stop(1) - first
        ctx.save(); ctx.globalAlpha = on
        for (let i = 0; i < info.road.length - 1; i++) {
            const k = clamp(play.far - i); if (k <= 0) continue
            const mid = first + (i + 0.5) * step, r = step / 2
            BOW.forEach((colour, j) => { ctx.strokeStyle = lost && i + 1 === info.gap ? ['#c9b9c9', '#d6c9d6'][j % 2] : colour; ctx.lineWidth = 2.6; ctx.beginPath(); ctx.ellipse(mid, base, r - 5 + (5 - j) * 2.2 - 3, 24 + (5 - j) * 2.2, 0, Math.PI, Math.PI * (1 + k)); ctx.stroke() })
        }
        travel(play, 2, at => { const i = Math.floor(at), k = at - i; heartAt(first + (at) * step, base - Math.sin(k * Math.PI) * 32) })
        info.road.forEach((stop, i) => grow(ctx, play.stop(i), base, pale(play, i) ? Math.min(1, play.shown(i) * 2.5) : play.shown(i), () => {
            if (pale(play, i)) ctx.globalAlpha *= 0.45
            const x = play.stop(i), sad = i === info.gap
            cloud(ctx, x, base + 9, 11, sad ? '#d8d2de' : '#ffffff', sad ? '#b9b0c4' : '#ffc4e0')
            ctx.strokeStyle = '#c2408c'; drawStop(ctx, stop, x, base - 1, stop.flag ? 25 : 20, 2.2)
        }))
        const gap = broken(play)
        if (gap >= 0) { const x = first + gap * step, y = base - 30; ctx.fillStyle = '#8f7aa6'; for (let i = 0; i < 3; i++) { const k = (t * 0.7 + i / 3) % 1; ctx.globalAlpha = on * (1 - k); dot(ctx, x + (i - 1) * 8, y + 12 + k * 26, 2, '#6cb8ff', 3) } ctx.globalAlpha = on; cloud(ctx, x, y, 9, '#b9b0c4', '#8f87a6') }
        ctx.restore()
    }
    function heartAt(x: number, y: number) { ctx.fillStyle = '#ffffff'; heart(ctx, x, y, 7.6); ctx.fillStyle = '#ff4f96'; heart(ctx, x, y, 5.6) }

    // The princess: hair behind, the dress, the face, the crown.
    const bob = Math.sin(t * 1.5) * 0.8
    ctx.save(); ctx.translate(0, bob)
    shape(ctx, 'M22 84C14 112 14 134 22 146C30 150 34 140 36 128H56C58 140 64 150 71 145C79 132 78 110 70 84Z', linear(ctx, 0, 84, 0, 148, [[0, '#ffcf5c'], [1, '#f29a3c']]))
    ctx.restore()
    shape(ctx, 'M37 116H55L60 130C74 138 82 152 86 168H6C10 152 18 138 32 130Z', linear(ctx, 0, 116, 0, 168, [[0, '#ff6fae'], [1, '#ffb3d6']]))
    for (let i = 0; i < 6; i++) dot(ctx, 13 + i * 13.2, 167, 7.4, '#ffffff')
    line(ctx, 'M32 131C40 136 52 136 60 131', '#ffffff', 2.6)
    for (let i = 0; i < 5; i++) { ctx.fillStyle = `rgb(255 255 255 / ${0.55 + 0.45 * Math.sin(t * 2 + i * 1.9)})`; star(ctx, 22 + ((i * 19) % 52), 146 + ((i * 7) % 11), 3.6) }
    ctx.save(); ctx.translate(0, bob)
    ctx.fillStyle = '#ffd6c0'; ctx.fillRect(41, 106, 10, 13)
    dot(ctx, 46, 89, 23, linear(ctx, 24, 0, 68, 0, [[0, '#ffd0ba'], [1, '#ffe6d8']]), 21.5)
    shape(ctx, 'M22 90C18 62 34 60 47 60C62 60 74 66 70 91C67 82 60 76 50 73C44 79 32 80 26 84C24 86 23 88 22 90Z', linear(ctx, 0, 60, 0, 90, [[0, '#ffe08a'], [1, '#f7b04a']]))
    line(ctx, 'M30 74C36 68 44 66 50 66M56 68C61 70 65 74 67 79', 'rgb(255 255 255 / 0.65)', 2)
    for (const x of [37, 57]) {
        if (blink) line(ctx, `M${x - 4} 91C${x - 2} 93.500 ${x + 2} 93.500 ${x + 4} 91`, '#6a3358', 2)
        else { dot(ctx, x, 91, 4.2, '#5a2a6a', 5.4); dot(ctx, x + 1.4, 88.6, 1.7, '#ffffff'); dot(ctx, x - 1.2, 93, 0.9, '#ffffff'); line(ctx, `M${x - 5} 87C${x - 3} 84.500 ${x + 3} 84.500 ${x + 5} 87`, '#6a3358', 1.6) }
        dot(ctx, x + (x < 46 ? -5 : 5), 98.500, 4, 'rgb(255 110 160 / 0.5)', 2.6)
    }
    line(ctx, lost ? 'M43 102.500C45 100 49 100 51 102.500' : 'M42.500 99.500C45 103 49 103 51.500 99.500', '#b8386a', 1.9)
    if (hot) { const k = (t * 0.7) % 1; dot(ctx, 28, 82 + k * 9, 1.8, `rgb(110 190 255 / ${1 - k})`, 2.8) }
    shape(ctx, 'M29 65L25 44L36 54L46 38L56 54L67 44L63 65C52 60 40 60 29 65Z', linear(ctx, 0, 40, 0, 66, [[0, '#fff0a8'], [0.5, '#ffc83c'], [1, '#e89a1c']]))
    for (const [x, y, c] of [[25, 43, '#ff7eb0'], [46, 37, '#86c8ff'], [67, 43, '#ff7eb0']] as const) dot(ctx, x, y, 3, c)
    ctx.fillStyle = '#ff4f96'; heart(ctx, 46, 54, 4.6)
    ctx.restore()

    // The left hand holds the dress, the right one leads the wand; puffed sleeves over both shoulders.
    const SKIN = '#ffd6c0', slim = { upper: 17, fore: 19, wide: [3.8, 3.2, 2.7] as [number, number, number], colour: SKIN }
    const rest = limb(ctx, 34, 123 + bob * 0.5, 24, 147 + bob * 0.5, { ...slim, side: -1 }); hand(ctx, rest.x, rest.y, rest.angle, 3.4, SKIN, 'palm', undefined, -1)
    const lead2 = limb(ctx, 58, 123 + bob * 0.5, hx, hy, { ...slim, side: 1 })
    line(ctx, `M${lead2.x - Math.sin(lean) * 5} ${lead2.y + Math.cos(lean) * 5}L${tipX} ${tipY}`, '#c78bff', 3)
    hand(ctx, lead2.x, lead2.y, lead2.angle, 3.7, SKIN, 'fist')
    for (const x of [33, 59]) { dot(ctx, x, 121.500 + bob * 0.5, 7.600, '#ff8fc0'); line(ctx, `M${x - 4} ${126 + bob * 0.5}C${x - 1} ${128 + bob * 0.5} ${x + 2} ${128 + bob * 0.5} ${x + 4} ${126 + bob * 0.5}`, '#ffffff', 1.600) }
    ctx.fillStyle = '#ffffff'; star5(ctx, tipX, tipY, 11 + on, t * 0.6); ctx.fillStyle = '#ffc020'; star5(ctx, tipX, tipY, 8.6 + on, t * 0.6)
    if (on > 0 && s < 4.5) for (let i = 0; i < 14; i++) {
        const k = (s * 0.55 + i / 14) % 1, x = lerp(tipX, name === 'road' ? lerp(20, 190, hash(i, 5)) : px + (hash(i, 6) - 0.5) * 70, ease(k)), y = lerp(tipY, name === 'road' ? 30 : 70 + (hash(i, 7) - 0.5) * 70, k) - Math.sin(k * Math.PI) * 16
        ctx.globalAlpha = 1 - k; ctx.fillStyle = BOW[i % 6]; star(ctx, x, y, 6 * (1 - k) + 1.5, t * 3 + i)
    }
    ctx.globalAlpha = 1
}) }
function star5(ctx: Ctx, x: number, y: number, r: number, turn: number) { ctx.beginPath(); for (let i = 0; i < 10; i++) { const a = turn - Math.PI / 2 + (i / 10) * TAU, d = i % 2 ? r * 0.5 : r; ctx.lineTo(x + Math.cos(a) * d, y + Math.sin(a) * d) } ctx.closePath(); ctx.lineJoin = 'round'; ctx.fill() }
