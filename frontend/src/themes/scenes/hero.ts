import { clamp, dense, director, drawFlag, drawStop, ease, keep, laid, lerp, linear, LOAD, pace, PHONE, SCREEN, sheet, TAU, type Act, type Ctx, type Info, type Layer } from './kit'
import { burn, silk } from './solid'

// The characters at the foot of the side menu. Each stands on the left; the right
// side and the air above belong to what the character is showing at the moment.

export const HEIGHT = 186
/** The drawings are measured from here down; the road stands above this line. */
const LIFT = 18, WIDE = 216

export type Play = {
    ctx: Ctx
    info: Info
    t: number
    act: Act
    w: number
    /** Something on the way out does not answer. */
    lost: boolean
    hot: boolean
    /** Speed of the line, from 0 to 1. */
    force: number
    blink: boolean
    /** How far the road is laid, in stops; meaningful during that act. */
    far: number
    /** The height of the road. */
    air: number
    /** Where a stop of the road stands, and how much of it is there: stops behind a break stay pale. */
    stop: (index: number) => number
    shown: (index: number) => number
    /** Canvas pixels per CSS pixel. */
    k: number
}

export function hero(paint: (play: Play) => void, fps = 24): Layer & { height: number } {
    const play = director()
    return {
        fps,
        height: HEIGHT,
        draw(ctx, info, t) {
            const zoom = Math.min(1, info.w / WIDE, info.h / HEIGHT), k = dense(ctx, info) * zoom, act = play(info, t), far = laid(info, act), w = info.w / zoom
            // A small menu shows the same picture smaller, standing on the same floor.
            ctx.setTransform(k, 0, 0, k, 0, (info.h / zoom - HEIGHT + LIFT) * k)
            ctx.lineCap = ctx.lineJoin = 'round'
            ctx.textAlign = 'center'; ctx.textBaseline = 'middle'
            paint({
                ctx, info, t, act, w, k, far, air: 8,
                lost: info.gap >= 0, hot: info.temp >= 75, force: pace(info.down), blink: !info.still && t % 4.3 < 0.14,
                stop: index => 19 + (index * (w - 38)) / (info.road.length - 1),
                shown: index => (info.gap >= 0 && index >= info.gap ? 0.4 * ease((act.s - 2.2) / 0.8) : index ? ease((far - index + 0.3) / 0.3) : 1) * act.on,
            })
        },
    }
}

export const dot = (ctx: Ctx, x: number, y: number, r: number, colour: string | CanvasGradient, ry = r, turn = 0) => { ctx.fillStyle = colour; ctx.beginPath(); ctx.ellipse(x, y, r, ry, turn, 0, TAU); ctx.fill() }
export const shape = (ctx: Ctx, path: string, colour: string | CanvasGradient) => { ctx.fillStyle = colour; ctx.fill(cut(path)) }
export const line = (ctx: Ctx, path: string, colour: string | CanvasGradient, width: number) => { ctx.strokeStyle = colour; ctx.lineWidth = width; ctx.stroke(cut(path)) }
export const slab = (ctx: Ctx, x: number, y: number, w: number, h: number, r: number, colour: string | CanvasGradient) => { ctx.fillStyle = colour; ctx.beginPath(); ctx.roundRect(x, y, w, h, r); ctx.fill() }
const paths = new Map<string, Path2D>()
const cut = (path: string) => { let known = paths.get(path); if (!known) paths.set(path, (known = new Path2D(path))); return known }

/** Leads a point after another one without jerks: it starts slowly, arrives slowly and never jumps. */
export function follower(quick = 7) {
    let x = 0, y = 0, vx = 0, vy = 0, last = -1
    return (tx: number, ty: number, t: number, still: boolean): [number, number] => {
        if (still || last < 0 || t < last) { x = tx; y = ty; vx = vy = 0; last = t; return [x, y] }
        let left = Math.min(0.12, t - last); last = t
        while (left > 0) {
            const dt = Math.min(0.016, left); left -= dt
            vx += (quick * quick * (tx - x) - 2 * quick * vx) * dt; vy += (quick * quick * (ty - y) - 2 * quick * vy) * dt
            x += vx * dt; y += vy * dt
        }
        return [x, y]
    }
}

export function label(ctx: Ctx, text: string, x: number, y: number, font: string, colour: string, edge?: string) {
    ctx.font = font
    if (edge) { ctx.strokeStyle = edge; ctx.lineWidth = 4; ctx.strokeText(text, x, y) }
    ctx.fillStyle = colour
    ctx.fillText(text, x, y)
}

const cloths = new Map<string, () => HTMLCanvasElement>()
/** A flag as a picture, 204 by 136. */
export function flagImage(flag: string) {
    let image = cloths.get(flag)
    if (!image) {
        const kept = keep<HTMLCanvasElement>()
        const make = () => {
            const large = sheet(216, 216, ctx => drawFlag(ctx, flag, 108, 114, 192)), data = large.getContext('2d')?.getImageData(0, 0, 216, 216).data
            // Fonts put a flag a little higher or lower: cut out just what is drawn.
            let x0 = 216, y0 = 216, x1 = 0, y1 = 0
            if (data) for (let y = 0; y < 216; y += 2) for (let x = 0; x < 216; x += 2) if (data[(y * 216 + x) * 4 + 3] > 200) { x0 = Math.min(x0, x); x1 = Math.max(x1, x + 2); y0 = Math.min(y0, y); y1 = Math.max(y1, y + 2) }
            return sheet(204, 136, ctx => { ctx.imageSmoothingQuality = 'high'; if (x1 > x0) ctx.drawImage(large, x0, y0, x1 - x0, y1 - y0, 0, 0, 204, 136) })
        }
        cloths.set(flag, (image = () => kept(flag, make)))
    }
    return image()
}

/** A flag in the wind, held at the left edge. */
export function wave(play: Play, flag: string, x: number, y: number, w: number, h: number, force = 1, torn = 0) {
    const { ctx, t, k } = play, image = flagImage(flag)
    if (silk(ctx, image, x, y, w, h, t, force, k, torn)) return
    for (let i = 0; i < w; i += 2) ctx.drawImage(image, (i / w) * 204, 0, (2 / w) * 204, 136, x + i, y + Math.sin(i * 0.09 - t * 3.6) * 2.6 * Math.min(1, i / 16) * force, 2.4, h)
}

/** Fire on the ground at `x`, `y`. */
export function flame(play: Play, x: number, y: number, wide: number, tall: number, alpha = 1) {
    const { ctx, t, k } = play
    ctx.save(); ctx.globalAlpha *= alpha
    const done = burn(ctx, x, y + 3, wide * 1.7, tall * 1.25, t, k); ctx.restore()
    if (done) return
    // Without it: three coats of tongues, the brightest inside.
    ctx.save(); ctx.globalAlpha *= alpha
    for (const [size, colour, seed] of [[1, '#c8360f', 0], [0.76, '#ff7a1c', 3], [0.5, '#ffc23c', 6], [0.26, '#fff4c4', 9]] as const) {
        ctx.fillStyle = colour; ctx.beginPath()
        for (let i = 0; i < 5; i++) {
            const side = i / 2 - 1, foot = x + side * wide * 0.36 * size, half = wide * 0.2 * size + 1, lick = 0.72 + 0.28 * Math.sin(t * (6 + i) + seed + i * 2.3)
            const high = tall * size * (1 - Math.abs(side) * 0.5) * lick, sway = Math.sin(t * 4.2 + i * 1.7 + seed) * wide * 0.08 - side * wide * 0.1
            ctx.moveTo(foot - half, y); ctx.bezierCurveTo(foot - half * 1.5, y - high * 0.42, foot + sway - half * 0.2, y - high * 0.5, foot + sway, y - high)
            ctx.bezierCurveTo(foot + sway + half * 0.5, y - high * 0.55, foot + half * 1.5, y - high * 0.36, foot + half, y); ctx.quadraticCurveTo(foot, y + half * 0.7, foot - half, y)
        }
        ctx.fill()
    }
    ctx.restore()
}

/** Travellers on the finished road: calls back with the place of each, in stops. */
export function travel(play: Play, count: number, draw: (at: number, index: number) => void) {
    const { info, act, far, lost } = play
    if (lost || far < info.road.length - 1) return
    const quick = lerp(0.4, 0.16, clamp(info.ping / 300))
    for (let i = 0; i < count; i++) draw(((act.s * quick + i / count) % 1) * (info.road.length - 1), i)
}

/** The place where the road breaks, in stops; -1 while it is whole or not laid that far yet. */
export const broken = (play: Play) => (play.lost && play.far >= play.info.gap - 0.46 ? play.info.gap - 0.42 : -1)

export function cross(ctx: Ctx, x: number, y: number, r: number, colour: string, width = 3) {
    ctx.strokeStyle = colour; ctx.lineWidth = width
    ctx.beginPath(); ctx.moveTo(x - r, y - r); ctx.lineTo(x + r, y + r); ctx.moveTo(x + r, y - r); ctx.lineTo(x - r, y + r); ctx.stroke()
}

/** For stops that grow: one behind a break has its full size, but is pale. */
export const pale = (play: Play, index: number) => play.lost && index >= play.info.gap

/** Grows a thing out of its middle, a little further than its size and back. */
export function grow(ctx: Ctx, x: number, y: number, k: number, draw: () => void) {
    if (k <= 0) return
    const size = k < 1 ? k * (1 + Math.sin(k * Math.PI) * 0.25) : 1
    ctx.save(); ctx.translate(x, y); ctx.scale(size, size); ctx.translate(-x, -y); draw(); ctx.restore()
}

type Look = { ink: string; font: string; edge?: string; icon?: string }

/** The load of the router: three gauges of the theme side by side, each with its name and figure.
    `draw` gets the middle, the level from 0 to 1, the number of the gauge and its upper and lower end. */
export function gauges(play: Play, look: Look, draw: (x: number, level: number, index: number, top: number, foot: number) => void) {
    const { ctx, info, act } = play, top = 32, foot = 118, letters = (size: number) => look.font.replace(/\d+px/, size + 'px')
    // Fonts differ in width: the longest name keeps clear of its neighbour and of the edge.
    ctx.font = letters(11)
    const small = letters(Math.min(11, Math.floor((11 * 290) / ctx.measureText(LOAD[2]).width) / 10))
    ;[info.cpu, info.ram, info.temp].forEach((value, i) => {
        const k = ease((act.s - 0.3 - i * 0.22) / 0.6) * act.on, x = 130 + i * 35
        if (k <= 0) return
        ctx.save(); ctx.globalAlpha *= k; ctx.translate(0, (1 - k) * 14)
        label(ctx, LOAD[i], x, top - 11, small, look.icon ?? look.ink, look.edge)
        draw(x, clamp(value / 100) * ease((act.s - 0.6 - i * 0.22) / 1.3), i, top, foot)
        label(ctx, value < 0 ? '—' : Math.round(value) + (i < 2 ? '%' : '°'), x, foot + 16, look.font, look.ink, look.edge)
        ctx.restore()
    })
}

/** Everybody who is in the network now: as many things of the theme as there are devices. */
export function crowd(play: Play, look: Look, draw: (x: number, y: number, size: number, path: string, k: number, index: number) => void) {
    const { ctx, info, act } = play, count = Math.min(Math.max(info.online, 0), 12), cols = count <= 4 ? 2 : count <= 9 ? 3 : 4, rows = Math.ceil(count / cols), cell = [0, 0, 46, 35, 27][cols]
    for (let i = 0; i < count; i++) {
        const k = ease((act.s - 0.5 - i * 0.16) / 0.45) * act.on
        if (k <= 0) continue
        const row = Math.floor(i / cols), wide = Math.min(cols, count - row * cols)
        draw(159 + ((i % cols) - (wide - 1) / 2) * cell, 62 + (row - (rows - 1) / 2) * cell, cell, i % 3 === 1 ? PHONE : SCREEN, k, i)
    }
    ctx.save(); ctx.globalAlpha *= act.on; label(ctx, 'В сети ' + info.online, 159, 134, look.font, look.ink, look.edge); ctx.restore()
}

/** The speed of the line in figures, with the unit under them. */
export function rate(play: Play, x: number, y: number, size: number, family: string, ink: string, edge?: string) {
    label(play.ctx, '↓ ' + Math.round(play.info.down), x, y, `700 ${size}px ${family}`, ink, edge)
    label(play.ctx, 'Мбит/с', x, y + size * 0.86, `600 12px ${family}`, ink, edge)
}

export { drawStop, linear }
