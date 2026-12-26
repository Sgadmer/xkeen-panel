import { clamp, css, drawStop, glow, hash, lerp, linear, type RGB } from '../scenes/kit'
import { arm, broken, cross, dot, flame, hero, label, line, shape, travel, wave } from '../scenes/hero'

const FONT = "'XKP Fira', 'Roboto Condensed', 'Arial Narrow', sans-serif"
export type Stars = { stars: [number, number][]; lines: [number, number][]; hue: [string, string, string] }

/** A northerner by the fire. He raises a banner, and draws on the night sky with an open hand. */
export const nord = (signs: Stars[]) => hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on, s } = act, fx = 158, ICE: RGB = lost ? [255, 110, 80] : [150, 222, 248]
    const spell = name === 'road' || name === 'trick' ? on : 0

    // The sky of the north over everything he draws.
    if (spell > 0) for (let i = 0; i < 22; i++) dot(ctx, hash(i, 1) * w, hash(i, 2) * (name === 'road' ? 60 : 122), 0.8, `rgb(200 230 245 / ${spell * (0.25 + 0.35 * Math.abs(Math.sin(t * 0.8 + i)))})`)
    if (name === 'flag' && on > 0) {
        const px = 112, y = 20 + (1 - on) * 40
        ctx.globalAlpha = clamp(on * 2)
        line(ctx, `M${px} ${12 + (1 - on) * 40}V163`, '#3a2a1c', 5); line(ctx, `M${px - 0.8} ${12 + (1 - on) * 40}V163`, '#8a6a44', 2)
        shape(ctx, `M${px} ${y - 22}L${px + 5} ${y - 8}L${px} ${y - 2}L${px - 5} ${y - 8}Z`, '#c8d4d8')
        ctx.save(); ctx.beginPath(); ctx.moveTo(px, 0); ctx.lineTo(w + 4, 0)
        // The far edge of the cloth is torn by the wind.
        const edge = px + 94; for (let i = 0; i <= 12; i++) ctx.lineTo(edge - (i % 2 ? 7 + hash(i, 4) * 7 : 0) + Math.sin(t * 3 + i) * 0.8, y - 6 + i * 6.4)
        ctx.lineTo(px, 110); ctx.closePath(); ctx.clip()
        wave(ctx, info.flag, px + 2, y, 94, 62, t * 1.2, 1.1); ctx.fillStyle = 'rgb(20 26 34 / 0.16)'; ctx.fillRect(px, 0, 110, 110)
        ctx.restore()
        if (info.ping) label(ctx, info.ping + ' мс', fx + 4, 106, `600 19px ${FONT}`, '#e8f4f8', '#0a0d11')
        ctx.globalAlpha = 1
    } else if (name === 'trick' && on > 0) {
        // The constellation of the section, star after star.
        const sign = signs[info.page] ?? signs[0], size = 0.5, y = 66, at = ([x, z]: [number, number]) => [fx + 2 + x * size, y + z * size] as const, drawn = (s - 0.6) * 4.2
        glow(ctx, fx, y, 78, [60, 130, 160], 0.35 * on)
        ctx.globalAlpha = on
        sign.lines.forEach(([a, b], i) => { const k = clamp(drawn - i); if (k <= 0) return; const [x0, y0] = at(sign.stars[a]), [x1, y1] = at(sign.stars[b]); ctx.strokeStyle = css(ICE, 0.75); ctx.lineWidth = 1.5; ctx.beginPath(); ctx.moveTo(x0, y0); ctx.lineTo(lerp(x0, x1, k), lerp(y0, y1, k)); ctx.stroke() })
        sign.stars.forEach((star, i) => { const k = clamp(drawn * 1.3 - i * 0.9); if (k <= 0) return; const [x, yy] = at(star); glow(ctx, x, yy, 9, ICE, 0.8 * k * (0.8 + 0.2 * Math.sin(t * 2.4 + i))); dot(ctx, x, yy, 2.2 * k, '#ffffff') })
        ctx.globalAlpha = 1
    } else if (name === 'road' && on > 0) {
        const y = (i: number) => play.air + (i % 2 ? -3 : 3), first = play.stop(0), step = play.stop(1) - first
        const at = (u: number) => { const i = Math.min(info.road.length - 2, Math.floor(u)); return [first + u * step, lerp(y(i), y(i + 1), u - i)] as const }
        ctx.globalAlpha = on
        for (const [wide, alpha] of [[7, 0.16], [1.8, 0.95]]) { ctx.strokeStyle = css(ICE, alpha); ctx.lineWidth = wide; ctx.beginPath(); for (let u = 0; u <= play.far + 0.001; u += 0.1) { const [x, yy] = at(Math.min(u, play.far)); ctx[u ? 'lineTo' : 'moveTo'](x, yy) } const [ex, ey] = at(play.far); ctx.lineTo(ex, ey); ctx.stroke() }
        const [ex, ey] = at(play.far); if (play.far < info.road.length - 1) glow(ctx, ex, ey, 14, ICE, 0.9)
        travel(play, 3, u => { const [x, yy] = at(u); glow(ctx, x, yy, 10, [255, 255, 255], 0.9); dot(ctx, x, yy, 2.2, '#ffffff') })
        info.road.forEach((stop, i) => {
            const k = play.shown(i), x = play.stop(i), yy = y(i)
            if (k <= 0) return
            ctx.globalAlpha = k; glow(ctx, x, yy, 32, i === info.gap ? [255, 90, 60] : ICE, 0.45)
            ctx.fillStyle = '#0c1218'; ctx.strokeStyle = i === info.gap ? '#ff7a5a' : css(ICE); ctx.lineWidth = 1.6
            ctx.beginPath(); ctx.moveTo(x - 19, yy); ctx.lineTo(x - 12, yy - 14); ctx.lineTo(x + 12, yy - 14); ctx.lineTo(x + 19, yy); ctx.lineTo(x + 12, yy + 14); ctx.lineTo(x - 12, yy + 14); ctx.closePath(); ctx.fill(); ctx.stroke()
            ctx.strokeStyle = '#e0f4fb'; drawStop(ctx, stop, x, yy, stop.flag ? 24 : 18, 1.8)
        })
        const gap = broken(play)
        if (gap >= 0) { ctx.globalAlpha = on; const [x, yy] = at(gap); cross(ctx, x, yy, 6, '#ff7a5a', 3) }
        ctx.globalAlpha = 1
    }

    // The fire: always there, and as tall as the line is fast when he feeds it.
    const feed = name === 'speed' ? on : 0, tall = lerp(26, lerp(34, 122, force), feed), hue = lost ? 0.5 : 1
    glow(ctx, fx, 148, lerp(46, 96, feed), [255, 130, 40], (0.4 + 0.06 * Math.sin(t * 7)) * hue)
    for (const [x0, y0, x1, y1] of [[-22, 162, 14, 153], [22, 162, -14, 153], [-16, 164, 18, 160]]) { line(ctx, `M${fx + x0} ${y0}L${fx + x1} ${y1}`, '#1e130c', 8); line(ctx, `M${fx + x0} ${y0 - 1.5}L${fx + x1} ${y1 - 1.5}`, '#5a3a22', 3.4) }
    flame(ctx, fx, 156, lerp(30, 52, feed), tall, t, 0.95 * hue)
    for (let i = 0; i < 7; i++) { const k = (t * lerp(0.25, 0.7, feed) + hash(i, 5)) % 1; dot(ctx, fx + Math.sin(t * 2 + i * 2) * 12 * k + (hash(i, 6) - 0.5) * 20, 146 - k * (tall + 40), 1.1, `rgb(255 190 90 / ${(1 - k) * hue})`) }
    if (feed > 0) { ctx.globalAlpha = feed; label(ctx, '↓ ' + Math.round(info.down), fx, 14, `600 22px ${FONT}`, '#ffe0a8', '#0a0d11'); ctx.globalAlpha = 1 }

    // The northerner: a fur on the shoulders, a horned helmet, a braided beard.
    const breath = Math.sin(t * 1.4) * 0.7, glare = 0.5 + 0.12 * Math.sin(t * 7)
    line(ctx, 'M14 164L24 74', '#4a3420', 4.4); shape(ctx, 'M17 84C4 78 2 64 10 56C16 64 24 68 30 68L27 86C24 82 21 82 17 84Z', linear(ctx, 4, 56, 28, 86, [[0, '#dfe8ea'], [0.5, '#7d8a8f'], [1, '#3a4448']]))
    ctx.save(); ctx.translate(0, breath)
    shape(ctx, 'M14 170C10 138 22 118 48 117C74 118 86 138 82 170Z', linear(ctx, 14, 0, 82, 0, [[0, '#1e2a34'], [0.7, '#3a4e5c'], [1, '#6a6a5a']]))
    line(ctx, 'M26 146H72', '#5a3c22', 6); dot(ctx, 49, 146, 5.600, '#c8a050'); dot(ctx, 49, 146, 2.600, '#4a3010')
    // Fur.
    for (let row = 0; row < 3; row++) for (let i = 0; i < 15; i++) { const a = Math.PI + (i / 14) * Math.PI, r = 38 - row * 5.500, x = 48 + Math.cos(a) * r, y = 138 + Math.sin(a) * r * 0.52; ctx.fillStyle = ['#4a3c30', '#6a5644', '#8a7460'][row]; ctx.beginPath(); ctx.moveTo(x - 4, y - 3); ctx.lineTo(x + 4, y - 3); ctx.lineTo(x + Math.cos(a) * 3 + Math.sin(t * 1.4 + i) * 0.7, y + 9); ctx.fill() }
    ctx.restore()
    ctx.save(); ctx.translate(0, breath * 0.8)
    // The lift of the head: he looks up when he draws on the sky.
    ctx.translate(48, 108); ctx.rotate(-0.07 * spell); ctx.translate(-48, -108)
    shape(ctx, 'M29 82H69V100C69 112 60 118 49 118C38 118 29 112 29 100Z', linear(ctx, 29, 0, 69, 0, [[0, '#8a5a44'], [0.6, '#d09a78'], [1, '#f0bc90']]))
    shape(ctx, 'M28 92C31 101 40 99 49 99C58 99 67 101 70 92C73 112 66 126 58 130L54 146L49 150L44 146L40 130C32 126 25 112 28 92Z', linear(ctx, 0, 92, 0, 150, [[0, '#e8b45c'], [1, '#a86a28']]))
    line(ctx, 'M36 104C38 114 42 122 45 128M49 106V130M62 104C60 114 56 122 53 128M44 134L54 137M44 140L54 143', 'rgb(90 50 14 / 0.6)', 1.5)
    shape(ctx, 'M49 98C43 95 35 97 31 103C38 105 45 104 49 101C53 104 60 105 67 103C63 97 55 95 49 98Z', '#f4c878')
    dot(ctx, 50, 94, 3.600, '#c88a68', 4.600)
    for (const x of [40, 59]) { if (blink) line(ctx, `M${x - 3} 90H${x + 3}`, '#5a3626', 1.8); else { dot(ctx, x, 90, 3.200, '#f4f4ee', 2.600); dot(ctx, x + 0.8 + (name === 'trick' ? 0.8 : 0.4) * on, 90 - spell * 0.8, 1.800, spell > 0.4 ? css(ICE) : '#2c5a74'); if (spell > 0.4) glow(ctx, x + 1, 90, 7, ICE, 0.7) } }
    if (lost) line(ctx, 'M34 83L44 87M66 83L55 87', '#a86a28', 3); else line(ctx, 'M34 86C37 83.500 41 83.500 44 85M55 85C58 83.500 62 83.500 65 86', '#c8883c', 2.6)
    // The helmet: iron with a band and a nose guard, horns out to both sides.
    for (const side of [-1, 1]) { ctx.save(); ctx.translate(49, 0); ctx.scale(side, 1); shape(ctx, 'M20 70C32 72 39 62 37 42C47 58 42 82 22 82Z', linear(ctx, 20, 80, 40, 42, [[0, '#6a5a44'], [0.5, '#cdbb98'], [1, '#fff6e0']])); line(ctx, 'M25 72C27 75 27 79 26 81M30 70C33 73 33 77 32 79', 'rgb(70 50 30 / 0.55)', 1.3); ctx.restore() }
    shape(ctx, 'M26 84C24 60 36 50 49 50C62 50 74 60 72 84C62 79 36 79 26 84Z', linear(ctx, 26, 50, 72, 84, [[0, '#3c464c'], [0.45, '#7f8c92'], [0.7, '#c8d2d4'], [1, '#6a5c4c']]))
    line(ctx, 'M49 50V80M36 54C33 62 32 70 32 79M62 54C65 62 66 70 66 79', 'rgb(16 22 26 / 0.55)', 1.7)
    shape(ctx, 'M25 85C24 82 24 79 25 76C36 71 62 71 73 76C74 79 74 82 73 85C62 80 36 80 25 85Z', '#4a545a'); line(ctx, 'M26 76.500C37 72 61 72 72 76.500', 'rgb(230 240 242 / 0.6)', 1)
    for (const x of [31, 40, 58, 67]) dot(ctx, x, 79.500 - (Math.abs(x - 49) < 12 ? 1.4 : 0), 1.500, '#d8c48a')
    shape(ctx, 'M46.500 76H51.500L51 95L49 97L47 95Z', linear(ctx, 46, 0, 52, 0, [[0, '#5c686e'], [1, '#b8c4c8']]))
    if (hot) { const k = (t * 0.7) % 1; dot(ctx, 34, 86 + k * 12, 1.700, `rgb(150 215 245 / ${1 - k})`, 2.600) }
    ctx.restore()
    // Light of the fire on his side.
    ctx.globalCompositeOperation = 'lighter'; glow(ctx, 86, 128, 46, [255, 120, 40], 0.13 * glare * lerp(1, 2.4, feed)); ctx.globalCompositeOperation = 'source-over'
    // The arm: warms at the fire, takes the banner, or goes up with the light in the palm.
    const hx = name === 'flag' ? lerp(96, 111, on) : lerp(98, 96, spell), hy = name === 'flag' ? lerp(138, 116, on) : name === 'speed' ? 138 - on * 5 + Math.sin(t * 5) * 2 * on : lerp(138, 92, spell)
    const [ex2, ey2] = arm(ctx, 74, 130 + breath, hx, hy, 22, name === 'flag' || spell > 0.3 ? -1 : -1, 12, '#33434f'); line(ctx, `M${ex2} ${ey2}L${hx} ${hy}`, '#6a4a2c', 10); line(ctx, `M${lerp(ex2, hx, 0.35)} ${lerp(ey2, hy, 0.35)}L${lerp(ex2, hx, 0.4)} ${lerp(ey2, hy, 0.4)}`, '#c8a050', 10)
    dot(ctx, hx, hy, 5.800, '#d8a07c'); if (spell > 0.2) { glow(ctx, hx + 3, hy - 7, 24, ICE, 0.95 * spell); for (let i = 0; i < 3; i++) { ctx.strokeStyle = css(ICE, 0.8 * spell); ctx.lineWidth = 1.3; ctx.beginPath(); ctx.arc(hx + 3, hy - 7, 5 + i * 3.4, t * (2 + i) + i, t * (2 + i) + i + 2); ctx.stroke() } }
})
