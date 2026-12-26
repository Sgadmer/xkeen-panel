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
    /** The main server: flag, country code and answer time; empty or 0 when unknown. */
    flag: string
    code: string
    ping: number
    /** Load of the router; -1 while unknown. */
    cpu: number
    ram: number
    temp: number
    /** Devices seen in the network; -1 while unknown. */
    online: number
    /** Local time as 0…24. */
    hour: number
    /** Nobody has signed in: a window stands in the middle of the page. */
    quiet: boolean
    /** Effects are off: one frame, nothing moves. */
    still: boolean
}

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
    /** A repeating picture under everything below the title. */
    tile?: (info: Info) => { image: HTMLCanvasElement; size: number }
    /** The instrument in the side menu. */
    dial?: Layer & { height: number }
    /** What follows the pointer: light on polished plates, or dust behind a wand. */
    pointer?: 'shine' | 'dust'
    /** A line under the title, in the manner of the theme. It may joke, but it must not promise
        what the status does not say: who repairs what, or where the traffic goes meanwhile. */
    voice: (info: Info, place: string) => string
}

export const TAU = Math.PI * 2
export const clamp = (v: number, a = 0, b = 1) => (v < a ? a : v > b ? b : v)
export const lerp = (a: number, b: number, t: number) => a + (b - a) * t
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

export type RGB = [number, number, number]
export const rgb = (hex: string): RGB => [parseInt(hex.slice(1, 3), 16), parseInt(hex.slice(3, 5), 16), parseInt(hex.slice(5, 7), 16)]
export const css = (c: RGB, a = 1) => `rgb(${c[0] | 0} ${c[1] | 0} ${c[2] | 0} / ${a})`
export const mix = (a: RGB, b: RGB, t: number): RGB => [lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t)]
export const mixHex = (a: string, b: string, t: number) => css(mix(rgb(a), rgb(b), t))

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
    ctx.font = `${size}px ${FLAG_FONT}, sans-serif`
    ctx.textAlign = 'center'
    ctx.textBaseline = 'middle'
    ctx.fillStyle = '#ffffff'
    ctx.fillText(flag, x, y)
    ctx.restore()
}

/** Letters travel only while the way is known to be open; without fresh checks they wait. */
export const open = (info: Info) => info.tone === 'good' || info.tone === 'warn'

/** Seconds a journey takes: a quick server makes everyone hurry. */
export const tripTime = (info: Info, slow: number, fast: number) => (info.ping > 0 ? lerp(fast, slow, clamp(info.ping / 300)) : lerp(fast, slow, 0.4))
