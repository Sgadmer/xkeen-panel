import type { Tone } from '@/lib/format'

export type Ctx = CanvasRenderingContext2D

/** What a scene knows about the page and the router. */
export type Info = {
    /** Canvas size, in CSS pixels. */
    w: number
    h: number
    phone: boolean
    /** The content column, and the line where the blocks under the title begin. */
    left: number
    right: number
    base: number
    /** Section of the panel, in the order of the menu. */
    page: number
    /** The state of the VPN as the status label names it. */
    tone: Tone
    /** The way out as the traffic takes it: home, the VPN, the proxy if there is one, the internet. */
    road: Stop[]
    /** The stop that does not answer; -1 while the way is whole. */
    gap: number
    /** The main server: flag, country code and answer time; empty or 0 when unknown. */
    flag: string
    code: string
    ping: number
    /** Load of the router; -1 while unknown. */
    cpu: number
    ram: number
    temp: number
    /** Speed of the internet line now, Mbit/s; -1 while unknown. */
    down: number
    up: number
    /** Received, Mbit/s, a sample every 5 seconds, the newest last; -1 for a gap. */
    flow: number[]
    /** Devices seen in the network; -1 while unknown. */
    online: number
    /** Local time as 0…24. */
    hour: number
    /** Nobody has signed in: a window stands in the middle of the page. */
    quiet: boolean
    /** Effects are off: one frame, nothing moves. */
    still: boolean
}

export type Stop = { kind: 'home' | 'vpn' | 'proxy' | 'net'; flag: string }

export type Layer = {
    fps: number
    /** Canvas pixels per CSS pixel. */
    scale?: (info: Info) => number
    /** Draws a frame. `since` counts seconds from the last change of the page.
        Returns false when nothing will move until the page or the state changes. */
    draw: (ctx: Ctx, info: Info, t: number, since: number) => boolean | void
}

export type Scene = {
    /** Behind the title; scrolls away with it. `extra` runs on below the first block. */
    top?: Layer & { extra: number }
    /** The end of the page. */
    bottom?: Layer & { height: number }
    /** The whole window, does not scroll. */
    back?: Layer
    /** A repeating picture under everything below the title; it begins `lap` pixels higher, under the edge of the header. */
    tile?: (info: Info) => { image: HTMLCanvasElement; size: number }
    lap?: number
    /** The character at the foot of the side menu. */
    dial?: Layer & { height: number }
    /** Falls or blows in front of the land and behind the blocks, over the whole window. */
    air?: Layer
    /** What answers the pointer: light on polished plates, dust behind a wand; or what flies up from a pressed button. */
    pointer?: 'shine' | 'dust' | Burst
}

/** A thumb up, rings of a wave, flakes of snow, sparks of a fire. */
export type Burst = 'likes' | 'waves' | 'flakes' | 'sparks'

export const TAU = Math.PI * 2
export const clamp = (v: number, a = 0, b = 1) => (v < a ? a : v > b ? b : v)
export const lerp = (a: number, b: number, t: number) => a + (b - a) * t
/** Speed on a scale from 0 to 1 where every step is ten times faster: 1, 10, 100, 1000 Mbit/s. */
export const pace = (mbit: number) => clamp(Math.log10(1 + Math.max(0, mbit)) / 3)
export const ease = (t: number) => { const x = clamp(t); return x * x * (3 - 2 * x) }

export function random(seed: number) {
    let a = seed | 0
    return () => {
        a = (a + 0x6d2b79f5) | 0
        let t = Math.imul(a ^ (a >>> 15), 1 | a)
        t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
        return ((t ^ (t >>> 14)) >>> 0) / 4294967296
    }
}

export function hash(x: number, y = 0, seed = 0) {
    let h = Math.imul(x | 0, 374761393) ^ Math.imul(y | 0, 668265263) ^ Math.imul(seed | 0, 2147483647 - 1000003)
    h = Math.imul(h ^ (h >>> 13), 1274126177)
    return ((h ^ (h >>> 16)) >>> 0) / 4294967296
}

/** Smooth value noise, 0…1. */
export function noise(x: number, y: number, seed = 0) {
    const xi = Math.floor(x), yi = Math.floor(y)
    const fx = x - xi, fy = y - yi
    const u = fx * fx * (3 - 2 * fx), v = fy * fy * (3 - 2 * fy)
    return lerp(lerp(hash(xi, yi, seed), hash(xi + 1, yi, seed), u), lerp(hash(xi, yi + 1, seed), hash(xi + 1, yi + 1, seed), u), v)
}

export function fbm(x: number, y: number, octaves: number, seed = 0) {
    let sum = 0, amp = 0.5, norm = 0
    for (let i = 0; i < octaves; i++) {
        sum += amp * noise(x, y, seed + i * 17)
        norm += amp
        amp *= 0.5
        x *= 2.03
        y *= 2.03
    }
    return sum / norm
}

/** Clouds for a tile of `n` points: the left edge meets the right one, the upper one the lower. */
export function seamless(x: number, y: number, n: number, sx: number, sy: number, octaves: number, seed = 0) {
    const u = x / n, v = y / n, at = (a: number, b: number) => fbm(a * sx + 50, b * sy + 50, octaves, seed)
    return lerp(lerp(at(x, y), at(x - n, y), u), lerp(at(x, y - n), at(x - n, y - n), u), v)
}

export type RGB = [number, number, number]
export const rgb = (hex: string): RGB => [parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16)]
export const css = (c: RGB, a = 1) => `rgb(${c[0] | 0} ${c[1] | 0} ${c[2] | 0} / ${a})`
export const mix = (a: RGB, b: RGB, t: number): RGB => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)]

/** A colour from stops [[position, colour], …] with positions growing from 0 to 1. */
export function ramp(stops: [number, string][], t: number): RGB {
    const x = clamp(t)
    for (let i = 1; i < stops.length; i++) {
        if (x <= stops[i][0]) return mix(rgb(stops[i - 1][1]), rgb(stops[i][1]), (x - stops[i - 1][0]) / (stops[i][0] - stops[i - 1][0] || 1))
    }
    return rgb(stops[stops.length - 1][1])
}

export function sheet(w: number, h: number, paint: (ctx: Ctx) => void) {
    const canvas = document.createElement('canvas')
    canvas.width = Math.max(1, Math.round(w))
    canvas.height = Math.max(1, Math.round(h))
    const ctx = canvas.getContext('2d')
    if (ctx) paint(ctx)
    return canvas
}

/** A blurred copy of a sheet: halved a few times and stretched back.
    The canvas has a filter for this, but Safari does not support it. */
export function soften(image: HTMLCanvasElement, times: number): HTMLCanvasElement {
    const scaled = (from: HTMLCanvasElement, w: number, h: number) => sheet(w, h, ctx => {
        ctx.imageSmoothingQuality = 'high'
        ctx.drawImage(from, 0, 0, ctx.canvas.width, ctx.canvas.height)
    })
    const half = scaled(image, image.width / 2, image.height / 2)
    return scaled(times > 1 ? soften(half, times - 1) : half, image.width, image.height)
}

/** Whoever draws one frame only must draw another when a figure has come from the router. */
export const arrivals = new Set<() => void>()

let fonts = 0
document.fonts.addEventListener('loadingdone', () => { fonts++ })

/** Keeps the still parts of a scene until the key changes, or until a font
    arrives: letters painted before that are in the wrong one. */
export function keep<T>() {
    let key = '', drawn = 0
    let value: T | undefined
    return (next: string, make: () => T): T => {
        if (value === undefined || key !== next || drawn !== fonts) {
            value = make()
            key = next
            drawn = fonts
        }
        return value
    }
}

/** Fits a drawing measured in CSS pixels to the canvas and its pixel density. */
export const dense = (ctx: Ctx, info: Info) => ctx.canvas.width / info.w

export function glow(ctx: Ctx, x: number, y: number, r: number, colour: RGB, alpha: number) {
    const g = ctx.createRadialGradient(x, y, 0, x, y, r)
    g.addColorStop(0, css(colour, alpha))
    g.addColorStop(0.35, css(colour, alpha * 0.45))
    g.addColorStop(1, css(colour, 0))
    ctx.fillStyle = g
    ctx.fillRect(x - r, y - r, r * 2, r * 2)
}

export function linear(ctx: Ctx, x0: number, y0: number, x1: number, y1: number, stops: [number, string][]) {
    const g = ctx.createLinearGradient(x0, y0, x1, y1)
    for (const [at, colour] of stops) g.addColorStop(at, colour)
    return g
}

export const FLAG_FONT = "'Twemoji Country Flags'"
export function drawFlag(ctx: Ctx, flag: string, x: number, y: number, size: number) {
    if (!flag) return
    ctx.save()
    // Not a country but a picture from the name of the server: it is sewn on a plain cloth.
    const country = /^[\u{1F1E6}-\u{1F1FF}]/u.test(flag)
    if (!country) {
        ctx.fillStyle = '#f4ecdc'; ctx.fillRect(x - size * 0.53, y - size * 0.44, size * 1.06, size * 0.76)
        ctx.fillStyle = 'rgb(70 50 30 / 0.22)'; ctx.fillRect(x - size * 0.53, y + size * 0.27, size * 1.06, size * 0.05)
    }
    ctx.font = `${country ? size : size * 0.58}px ${FLAG_FONT}, 'Apple Color Emoji', 'Segoe UI Emoji', 'Noto Color Emoji', sans-serif`
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = '#ffffff'
    ctx.fillText(flag, x, country ? y : y - size * 0.05)
    ctx.restore()
}

/** Letters travel only while the way is known to be open; without fresh checks they wait. */
export const open = (info: Info) => info.tone === 'good' || info.tone === 'warn'

/** Seconds a journey takes: a quick server makes everyone hurry. */
export const tripTime = (info: Info, slow: number, fast: number) => (info.ping > 0 ? lerp(fast, slow, clamp(info.ping / 300)) : lerp(fast, slow, 0.4))

// ---- What the character in the side menu does. ----

/** flag: takes out the flag of the server with its answer time. road: lays the way out, stop by stop.
    speed: how fast the line is. load: the processor, the memory, the temperature. devices: who is in the network. */
export type Act = {
    name: 'flag' | 'road' | 'speed' | 'load' | 'devices'
    /** Seconds since the act began. */
    s: number
    /** How far the thing is out: grows from 0 to 1, holds, and goes back at the end. */
    on: number
    /** Counts acts: a new one may be drawn a little differently. */
    turn: number
}

const LENGTH = { flag: 9, road: 13, speed: 8, load: 8, devices: 8 }
const REST = 1.6
/** Sections that have something of their own to show, in the order of the menu. */
const ANSWER: Record<number, Act['name']> = { 0: 'road', 2: 'flag', 4: 'devices', 6: 'load' }

/** Keeps the order of acts. A new server, or a section with figures of its own, interrupts it:
    the character answers at once and then goes on. Without the VPN it only tries the road again. */
export function director() {
    const order = ['flag', 'road', 'speed', 'load', 'devices'] as const
    let at = 0, began = 0, last = -1, turn = 0
    let page = -1, flag = '', gap = -1
    return (info: Info, t: number): Act => {
        if (info.still) return { name: 'road', s: 8, on: 1, turn: 0 }
        const known = (name: Act['name']) => (name === 'flag' ? !!info.flag : name === 'speed' ? info.down >= 0 : name === 'load' ? info.cpu >= 0 : name === 'devices' ? info.online > 0 : true)
        const play = (name: Act['name']) => { at = order.indexOf(name); began = t; turn++ }
        // A canvas that was put back on the page counts its time anew.
        if (t < last) began = t
        last = t
        const asked = page >= 0 && page !== info.page && info.gap < 0 ? ANSWER[info.page] : undefined
        if (gap !== info.gap) play('road')
        else if (asked && known(asked)) play(asked)
        else if (info.gap < 0 && info.flag && flag !== info.flag) play('flag')
        page = info.page; flag = info.flag; gap = info.gap
        if (t - began > LENGTH[order[at]] + REST) {
            let next = at
            do next = (next + 1) % order.length; while (!known(order[next]))
            play(info.gap >= 0 ? 'road' : order[next])
        }
        const name = order[at], s = t - began
        return { name, s, on: ease(s / 0.9) * ease((LENGTH[name] - s) / 0.9), turn }
    }
}

/** How far the road is laid, in stops: 0 at home, 1 at the VPN and so on. It ends before a stop that does not answer. */
export const laid = (info: Info, act: Act) => Math.min(Math.max(0, (act.s - 0.8) / 1.1), info.gap >= 0 ? info.gap - 0.45 : info.road.length - 1)

/** What stands for a stop: its flag, or a sign of its own. */
export const HOME = 'M4 11 12 4 20 11M6 10V20H18V10M10 20V14H14V20'
export const GLOBE = 'M12 3A9 9 0 1 0 12 21A9 9 0 1 0 12 3M3.500 9H20.500M3.500 15H20.500M12 3C8 8 8 16 12 21M12 3C16 8 16 16 12 21'
export const SHIELD = 'M12 3 20 6V11C20 16 16.500 19.500 12 21C7.500 19.500 4 16 4 11V6Z'
export const GATE = 'M5 21V11A7 7 0 0 1 19 11V21M9 21V12A3 3 0 0 1 15 12V21M3 21H21'
/** The processor, the memory, the temperature. */
export const CHIPS = [
    'M7 7H17V17H7ZM10 3V7M14 3V7M10 17V21M14 17V21M3 10H7M3 14H7M17 10H21M17 14H21',
    'M3 7H21V17H3ZM7 10V14M12 10V14M17 10V14M6 17V20M18 17V20',
    'M10 5A2 2 0 0 1 14 5V13A4.500 4.500 0 1 1 10 13ZM12 9V16',
]
export const SCREEN = 'M3 5H21V16H3ZM8 20H16M12 16V20'
export const PHONE = 'M7 3H17V21H7ZM11 18H13'
const lines = new Map<string, Path2D>()
/** Strokes a picture from a square of 24 around a point. */
export function sign(ctx: Ctx, path: string, x: number, y: number, size: number, width = 2) {
    let shape = lines.get(path)
    if (!shape) lines.set(path, (shape = new Path2D(path)))
    ctx.save()
    ctx.translate(x - size / 2, y - size / 2)
    ctx.scale(size / 24, size / 24)
    ctx.lineWidth = (width * 24) / size
    ctx.lineCap = ctx.lineJoin = 'round'
    ctx.stroke(shape)
    ctx.restore()
}
export const signOf = (stop: Stop) => (stop.kind === 'home' ? HOME : stop.kind === 'net' ? GLOBE : stop.kind === 'vpn' ? SHIELD : GATE)
/** A stop of the road: a flag where there is one, otherwise a sign in the current stroke colour. */
export function drawStop(ctx: Ctx, stop: Stop, x: number, y: number, size: number, width = 1.6) {
    if (stop.flag) drawFlag(ctx, stop.flag, x, y + size * 0.04, size)
    else sign(ctx, signOf(stop), x, y, size, width)
}
