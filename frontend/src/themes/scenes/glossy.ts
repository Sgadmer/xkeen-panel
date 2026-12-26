import { clamp, css, dense, ease, glow, hash, lerp, linear, mix, open, rgb, TAU, tripTime, type Ctx, type Info, type RGB, type Scene } from './kit'
import { octopus } from '../heroes/octopus'

// A black mirror with a ribbon of light in it. Each section has its colour, the
// pulses in the ribbon are the letters on their way, the plates reflect it all.

const HUES: [string, string][] = [['#2f8bff', '#7de0ff'], ['#8a4dff', '#ff8ae8'], ['#12b8c8', '#a0fff0'], ['#ffb02e', '#fff0a8'], ['#22c46a', '#d4ff9a'], ['#ff6a2c', '#ffd08a'], ['#ff2f6e', '#ffb0c4'], ['#8fa4bc', '#ffffff']]

export default function glossy(): Scene {
    let shown = 0, from = 0
    const track = (info: Info) => { if (info.page !== shown) { from = shown; shown = info.page } }
    const hue = (info: Info, since: number): [RGB, RGB] => {
        track(info)
        const go = info.still ? 1 : ease(since / 0.4), a = HUES[from] ?? HUES[0], b = HUES[shown] ?? HUES[0]
        if (info.tone === 'bad') return [rgb('#c81e2c'), rgb('#ff9a8a')]
        return [mix(rgb(a[0]), rgb(b[0]), go), mix(rgb(a[1]), rgb(b[1]), go)]
    }
    // One thread of the ribbon: `n` from 0 to 1 runs across it.
    const thread = (x: number, n: number, t: number, h: number, set: number) => {
        const u = x * 0.0021
        const twist = Math.sin(u * 1.7 + t * 0.21 + set * 2.1) * 0.5 + 0.5
        const mid = Math.sin(u * 1.05 + t * 0.16 + set) * 0.5 + Math.sin(u * 2.3 - t * 0.12 + set * 3) * 0.24
        return h * (0.5 + set * 0.05) + mid * h * 0.36 + (n - 0.5) * h * lerp(0.08, 0.62, twist) + Math.sin(u * 3.4 + n * 2.6 + t * 0.34) * h * 0.05
    }
    const ribbon = (ctx: Ctx, info: Info, t: number, h: number, colours: [RGB, RGB], threads: number, alpha: number) => {
        ctx.globalCompositeOperation = 'lighter'
        for (let set = 0; set < 2; set++) for (let i = 0; i < threads; i++) {
            const n = i / (threads - 1), edge = Math.pow(Math.abs(n - 0.5) * 2, 6)
            const c = mix(colours[0], colours[1], clamp(edge * 0.9 + (set ? 0.2 : 0)))
            ctx.strokeStyle = css(c, alpha * (0.09 + edge * 0.6) * (set ? 0.6 : 1)); ctx.lineWidth = edge > 0.5 ? 1.5 : h / threads * 0.5
            ctx.beginPath()
            for (let x = -20; x <= info.w + 20; x += 20) ctx.lineTo(x, thread(x, n, t, h, set))
            ctx.stroke()
        }
        ctx.globalCompositeOperation = 'source-over'
    }

    return {
        pointer: 'shine',
        // The far reflection: the same ribbon, wide and dim, over the whole window.
        back: {
            fps: 20,
            scale: () => 0.5,
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, h } = info, colours = hue(info, since)
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.fillStyle = '#000'; ctx.fillRect(0, 0, w, h)
                glow(ctx, w * 0.16, h * 0.02, Math.max(w, h) * 0.6, colours[0], 0.2)
                glow(ctx, w * 0.96, h * 0.9, Math.max(w, h) * 0.55, colours[0], 0.17)
                ctx.save(); ctx.translate(0, h * 0.42); ctx.scale(1, 1)
                ribbon(ctx, info, t * 0.8 + 40, h * 0.66, colours, info.phone ? 14 : 20, 0.34)
                ctx.restore()
            },
        },
        top: {
            fps: 30,
            extra: 70,
            scale: info => Math.min(devicePixelRatio || 1, info.phone ? 2 : 1.5),
            draw(ctx, info, t, since) {
                const k = dense(ctx, info)
                const { w, h, base, phone } = info, colours = hue(info, since), floor = base - 14
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.save(); ctx.beginPath(); ctx.rect(0, 0, w, floor); ctx.clip()
                ctx.translate(0, phone ? base * 0.2 : 0)
                const tall = phone ? base * 0.72 : floor
                ribbon(ctx, info, t, tall, colours, phone ? 26 : 40, 0.62)
                // Pulses run along the bright edge.
                const trip = tripTime(info, 9, 3.4)
                if (open(info)) for (let i = 0; i < 4; i++) {
                    const u = (t / trip + i / 4) % 1, x = u * (w + 160) - 80
                    ctx.globalCompositeOperation = 'lighter'
                    for (let j = 0; j < 14; j++) { const px = x - j * 9, y = thread(px, i % 2, t, tall, 0); glow(ctx, px, y, (phone ? 12 : 17) * (1 - j / 15), j ? colours[1] : [255, 255, 255], 0.6 * (1 - j / 14)) }
                    ctx.globalCompositeOperation = 'source-over'
                }
                for (let i = 0; i < (phone ? 22 : 54); i++) {
                    const x = (hash(i, 1) * w + t * lerp(3, 11, hash(i, 2))) % w, y = thread(x, hash(i, 3), t, tall, i % 2) + (hash(i, 4) - 0.5) * 34, p = Math.pow(0.5 + 0.5 * Math.sin(t * lerp(0.8, 2.4, hash(i, 5)) + i), 4)
                    ctx.fillStyle = `rgb(255 255 255 / ${0.85 * p})`; ctx.beginPath(); ctx.arc(x, y, 0.8 + p * 1.1, 0, TAU); ctx.fill()
                }
                ctx.restore()
                // The mirror: what is above, upside down, fading.
                ctx.save()
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                const part = Math.min(h - floor, floor)
                ctx.globalAlpha = 0.34; ctx.translate(0, floor * 2 * k); ctx.scale(1, -1)
                ctx.drawImage(ctx.canvas, 0, (floor - part) * k, w * k, part * k, 0, (floor - part) * k, w * k, part * k)
                ctx.restore()
                ctx.setTransform(k, 0, 0, k, 0, 0)
                ctx.globalCompositeOperation = 'destination-in'; ctx.fillStyle = linear(ctx, 0, 0, 0, h, [[0, 'rgb(0 0 0 / 0.9)'], [floor / h, 'rgb(0 0 0 / 1)'], [1, 'rgb(0 0 0 / 0)']]); ctx.fillRect(0, 0, w, h); ctx.globalCompositeOperation = 'source-over'
                ctx.fillStyle = linear(ctx, 0, 0, w, 0, [[0, css(colours[1], 0)], [0.5, css(colours[1], 0.55)], [1, css(colours[1], 0)]]); ctx.fillRect(0, floor, w, 1)
            },
        },
        dial: octopus(info => rgb((HUES[info.page] ?? HUES[0])[0])),
    }
}
