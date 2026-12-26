import { clamp, css, drawStop, ease, lerp, mix, rgb, type Ctx } from '../scenes/kit'
import { broken, cross, dot, flagImage, hero, label, line, slab, travel } from '../scenes/hero'

const FONT = "'Helvetica Neue', Helvetica, 'Segoe UI', sans-serif"
type Facet = [string, number, ('fur' | 'white' | 'dark')?]
const HUES = { fur: '#e2702a', white: '#c4ae8c', dark: '#4a3a34' }

// Paper folded into a fox: points "x,y x,y …" and the light on the facet, 0 dark … 1 bright.
const TAIL: Facet[] = [['0,0 -14,-16 -8,-36', 0.45], ['0,0 -8,-36 9,-24', 0.7], ['-14,-16 -24,-42 -8,-36', 0.6], ['-8,-36 -24,-42 -16,-62', 0.95, 'white'], ['9,-24 -8,-36 -16,-62', 0.8, 'white']]
const BODY: Facet[] = [
    ['47,104 27,122 20,164', 0.72], ['47,104 67,122 74,164', 0.42], ['47,104 20,164 40,164', 0.86], ['47,104 74,164 54,164', 0.55],
    ['47,108 38,130 47,152', 0.98, 'white'], ['47,108 56,130 47,152', 0.75, 'white'], ['40,164 47,140 54,164', 0.5], ['20,164 31,150 40,164', 0.3, 'dark'], ['74,164 63,150 54,164', 0.12, 'dark'],
]
const HEAD: Facet[] = [
    ['-25,-8 -29,-42 -7,-22', 0.6], ['25,-8 29,-42 7,-22', 0.38], ['-22,-14 -25,-33 -12,-22', 0.35, 'dark'], ['22,-14 25,-33 12,-22', 0.15, 'dark'],
    ['-7,-22 7,-22 0,4', 0.98], ['-7,-22 -25,-8 0,4', 0.84], ['7,-22 25,-8 0,4', 0.6], ['-25,-8 -31,4 -12,2', 0.7], ['25,-8 31,4 12,2', 0.45], ['-25,-8 0,4 -12,2', 0.62], ['25,-8 0,4 12,2', 0.46],
    ['-31,4 -12,2 -5,22', 0.98, 'white'], ['31,4 12,2 5,22', 0.72, 'white'], ['-12,2 0,4 0,25 -5,22', 0.78], ['12,2 0,4 0,25 5,22', 0.52],
]

function fold(ctx: Ctx, facets: Facet[], faded: number) {
    for (const [points, shade, hue] of facets) {
        ctx.beginPath(); points.split(' ').forEach((point, i) => { const [x, y] = point.split(',').map(Number); ctx[i ? 'lineTo' : 'moveTo'](x, y) }); ctx.closePath()
        const base = mix(rgb(HUES[hue ?? 'fur']), [150, 150, 150], faded)
        ctx.fillStyle = ctx.strokeStyle = css(mix(mix(base, [50, 30, 50], 0.34 * (1 - shade)), [255, 255, 255], shade * (hue === 'white' ? 0.8 : 0.3))); ctx.lineWidth = 0.8; ctx.fill(); ctx.stroke()
    }
}

function plane(ctx: Ctx, x: number, y: number, s: number, angle: number) {
    ctx.save(); ctx.translate(x, y); ctx.rotate(angle); ctx.scale(s, s)
    for (const [path, colour] of [['M1 0L-0.9-0.62L-0.5 0Z', '#5fa3dc'], ['M1 0L-0.5 0L-0.62 0.34Z', '#2b6aa6'], ['M1 0L-0.62 0.34L-0.95 0.52Z', '#3a7fc0']]) { ctx.fillStyle = colour; ctx.fill(new Path2D(path)) }
    ctx.restore()
}

/** A paper fox. It folds and unfolds paper: the flag, the garland of the way out, a windmill, a figure. */
export const fox = (figure: (ctx: Ctx, index: number, x: number, y: number, size: number) => void) => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, px = 160
    let lookX = 0, lookY = 0
    const peg = (x: number, y: number) => { slab(ctx, x - 2, y - 5, 4, 11, 1.4, '#d9a86a'); ctx.fillStyle = '#a87838'; ctx.fillRect(x - 2, y - 1, 4, 1.4) }
    const shadow = (x: number, y: number, wide: number) => dot(ctx, x, y, wide, 'rgb(80 66 54 / 0.13)', wide * 0.12)

    if (name === 'flag' && on > 0) {
        // The sheet opens in four folds and hangs on a string.
        const y = 24, wide = 92, tall = 61, x = 113, image = flagImage(info.flag)
        ctx.save(); ctx.globalAlpha = clamp(on * 2)
        line(ctx, `M92 6C130 ${y - 2} 180 ${y - 2} ${w + 4} 8`, '#b9a88e', 1.4)
        const n = 4, open = clamp(on), part = wide / n, lean = Math.sin(t * 1.2) * 0.9
        ctx.fillStyle = 'rgb(80 66 54 / 0.14)'; ctx.fillRect(x + 4, y + 5, wide * lerp(0.2, 1, open), tall)
        for (let i = 0; i < n; i++) {
            const k = lerp(0.18, 1, open), x0 = x + i * part * k, up = (1 - open) * 9 * (i % 2 ? 1 : -1)
            ctx.save(); ctx.transform(k, (i % 2 ? -1 : 1) * (1 - open) * 0.36, 0, 1, x0, y + up * 0.5 + lean * (i % 2 ? 0.3 : -0.3))
            ctx.drawImage(image, (i * 204) / n, 0, 204 / n, 136, 0, 0, part + 0.5, tall)
            ctx.fillStyle = i % 2 ? `rgb(40 30 50 / ${0.08 + (1 - open) * 0.3})` : `rgb(255 255 255 / ${0.14 + (1 - open) * 0.2})`; ctx.fillRect(0, 0, part + 0.5, tall)
            ctx.restore()
        }
        if (open > 0.8) { peg(x + 6, y); peg(x + wide - 6, y) }
        if (info.ping) { ctx.globalAlpha = on * ease(s - 1.2); label(ctx, info.ping + ' мс', px, 106, `600 17px ${FONT}`, '#1d6643') }
        ctx.restore(); lookX = 3; lookY = -3
    } else if (name === 'speed' && on > 0) {
        // A windmill on a stick: the line blows on it.
        const y = 74, r = 40 * on, turn = (spin += clamp(t - before, 0, 0.1) * lerp(0.6, 13, force))
        shadow(px, 163, 22); line(ctx, `M${px} ${y}L${px + 3} 162`, '#c9a06a', 4.4)
        for (let i = 0; i < 4; i++) {
            ctx.save(); ctx.translate(px, y); ctx.rotate(turn + (i * Math.PI) / 2)
            const hue = rgb(['#e2702a', '#3f8f63', '#3a7fc0', '#d8b03c'][i])
            ctx.fillStyle = css(mix(hue, [255, 255, 255], 0.34)); ctx.beginPath(); ctx.moveTo(0, 0); ctx.lineTo(r, -r * 0.1); ctx.lineTo(r * 0.72, -r * 0.72); ctx.closePath(); ctx.fill()
            ctx.fillStyle = css(hue); ctx.beginPath(); ctx.moveTo(0, 0); ctx.lineTo(r * 0.72, -r * 0.72); ctx.quadraticCurveTo(r * 0.2, -r * 0.74, 0, 0); ctx.fill()
            ctx.restore()
        }
        dot(ctx, px, y, 4, '#ffffff'); dot(ctx, px, y, 2.2, '#8a7a66')
        for (let i = 0; i < 5; i++) { const k = (t * lerp(0.2, 1.1, force) + i / 5) % 1, yy = 34 + i * 19; ctx.strokeStyle = `rgb(120 150 140 / ${0.5 * Math.sin(k * Math.PI) * on})`; ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(lerp(92, w, k), yy); ctx.lineTo(lerp(92, w, k) - lerp(6, 26, force), yy); ctx.stroke() }
        ctx.globalAlpha = on; label(ctx, '↓ ' + Math.round(info.down), px, 17, `600 20px ${FONT}`, '#1d6643'); ctx.globalAlpha = 1
        lookX = 3; lookY = -1
    } else if (name === 'trick' && on > 0) {
        // The figure of the section folds itself out of a square.
        const y = 88, k = ease((s - 0.9) / 1.1) * (s > 4 ? on : 1), flat = clamp(s / 0.8) * (1 - k)
        shadow(px, 152, 40 * on)
        if (flat > 0.02) { ctx.save(); ctx.translate(px, y); ctx.rotate(Math.PI / 4 + k * 2); const r = 34 * flat; ctx.fillStyle = '#ffffff'; ctx.strokeStyle = '#d8cfc0'; ctx.lineWidth = 1; ctx.fillRect(-r, -r, r * 2, r * 2); ctx.strokeRect(-r, -r, r * 2, r * 2); ctx.beginPath(); ctx.moveTo(-r, -r); ctx.lineTo(r, r); ctx.moveTo(r, -r); ctx.lineTo(-r, r); ctx.stroke(); ctx.restore() }
        if (k > 0) { ctx.save(); ctx.translate(px, y + Math.sin(t * 1.4) * 2.4); ctx.rotate((1 - k) * -1.6 + Math.sin(t * 0.9) * 0.03); ctx.scale(k, lerp(0.3, 1, k)); figure(ctx, info.page, 0, 0, 72); ctx.restore() }
        lookX = 3
    } else if (name === 'road' && on > 0) {
        // Cards on a string from one wall to the other; a paper plane carries the end of it.
        const sag = (x: number) => -11 + Math.sin((x / w) * Math.PI) * 5, first = play.stop(0), step = play.stop(1) - first, end = first + play.far * step
        ctx.globalAlpha = on
        ctx.strokeStyle = '#b9a88e'; ctx.lineWidth = 1.4; ctx.beginPath(); for (let x = 0; x <= Math.min(end, w); x += 6) ctx[x ? 'lineTo' : 'moveTo'](x, sag(x)); ctx.stroke()
        if (play.far >= info.road.length - 1) { ctx.beginPath(); ctx.moveTo(end - 4, sag(end)); ctx.lineTo(w, sag(w)); ctx.stroke() }
        info.road.forEach((stop, i) => {
            const k = play.shown(i), x = play.stop(i), y = sag(x)
            if (k <= 0) return
            ctx.save(); ctx.globalAlpha = k; ctx.translate(x, y); ctx.rotate(Math.sin(t * 1.3 + i * 1.7) * 0.05 + (1 - k) * 0.6)
            ctx.fillStyle = 'rgb(80 66 54 / 0.15)'; ctx.fillRect(-15, 3, 36, 34); ctx.fillStyle = '#ffffff'; ctx.fillRect(-18, 0, 36, 34); ctx.strokeStyle = i === info.gap ? '#c8483a' : '#e0d8ca'; ctx.lineWidth = i === info.gap ? 2 : 1; ctx.strokeRect(-18, 0, 36, 34)
            ctx.strokeStyle = '#2f7d4c'; drawStop(ctx, stop, 0, 17, stop.flag ? 27 : 22, 2); peg(0, 0); ctx.restore()
        })
        const gap = broken(play)
        if (gap >= 0) { const x = first + gap * step; cross(ctx, x, sag(x) + 12, 6, '#c8483a', 3.2) }
        else if (play.far < info.road.length - 1) { plane(ctx, end + 9, sag(end) + 2, 13, -0.1); lookX = clamp((end - 50) / 26, -3, 4) }
        travel(play, 1, at => { const x = first + at * step; plane(ctx, x, 38 + Math.sin(at * 3) * 4, 13, Math.cos(at * 3) * 0.16); lookX = clamp((x - 50) / 30, -3, 4) })
        ctx.globalAlpha = 1; lookY = -3.6
    }
    before = t

    // The fox sits on the floor; the tail says how it feels.
    shadow(50, 164, 44)
    const wag = lost ? 0.3 : Math.sin(t * (on > 0 ? 3 : 1.4)) * (on > 0 ? 0.2 : 0.1), pale = lost ? 0.35 : 0
    ctx.save(); ctx.translate(26, 164); ctx.rotate(-0.42 + wag); ctx.scale(1.05, 1.05); fold(ctx, TAIL, pale); ctx.restore()
    fold(ctx, BODY, pale)
    // A paw goes up while it shows something.
    ctx.save(); ctx.translate(64, 126); ctx.rotate(lerp(0.5, -0.85, on) + Math.sin(t * 4) * 0.06 * on); fold(ctx, [['-5,-6 7,-5 5,24', 0.72], ['-5,-6 5,24 -3,22', 0.9], ['-3,22 5,24 7,33 -3,32', 0.2, 'dark']], pale); ctx.restore()
    lx = info.still ? lookX : lerp(lx, lookX, 0.12); ly = info.still ? lookY : lerp(ly, lookY, 0.12)
    ctx.save(); ctx.translate(47 + lx, 94 + ly + Math.sin(t * 1.5) * 0.7 + (lost ? 6 : 0)); ctx.rotate(lx * 0.03 + (lost ? 0.12 : 0)); ctx.scale(1.12, 1.12); fold(ctx, HEAD, pale)
    for (const side of [-1, 1]) {
        if (blink || lost) line(ctx, side < 0 ? 'M-16 1C-14 3 -11 3 -9 1' : 'M16 1C14 3 11 3 9 1', '#2c2024', 1.8)
        else { ctx.fillStyle = '#2c2024'; ctx.beginPath(); ctx.ellipse(side * 12.5 + lx * 0.4, 0.4 + ly * 0.2, 3.3, 4.2, 0, 0, 7); ctx.fill(); dot(ctx, side * 12.5 + lx * 0.4 + 1.2, -1.2, 1.3, '#ffffff') }
    }
    ctx.fillStyle = '#2c2024'; ctx.beginPath(); ctx.moveTo(-4, 20.5); ctx.lineTo(4, 20.5); ctx.lineTo(0, 26); ctx.closePath(); ctx.fill()
    if (hot) { const k = (t * 0.7) % 1; dot(ctx, 24, -8 + k * 12, 1.8, `rgb(80 160 210 / ${1 - k})`, 2.8) }
    ctx.restore()
})
let spin = 0, before = 0, lx = 0, ly = 0
