import { clamp, css, drawStop, glow, hash, lerp, linear, sign, type RGB } from '../scenes/kit'
import { broken, cross, crowd, dot, flame, follower, gauges, hand, hero, label, limb, line, rate, shape, slab, travel, wave } from '../scenes/hero'

const FONT = "'XKP Fira', 'Roboto Condensed', 'Arial Narrow', sans-serif"

/** A warrior of the north in a wolfskin. He plants a banner, and with an open hand
    draws on the night sky; the fire burns as high as the line is fast. */
export const nord = () => { const lead = follower(6); return hero(play => {
    const { ctx, info, t, act, w, lost, hot, force, blink } = play
    const { name, on } = act, fx = 158, ICE: RGB = lost ? [255, 110, 80] : [150, 222, 248]
    const spell = name === 'road' || name === 'load' || name === 'devices' ? on : 0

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
    } else if (name === 'load' && on > 0) {
        // Standing stones: light rises in the rune cut into each.
        gauges(play, { ink: '#e8f4f8', font: `600 15px ${FONT}`, edge: '#0a0d11', icon: css(ICE) }, (x, level, i, top, foot) => {
            const stone = `M${x - 12} ${foot}L${x - 10} ${top + 8}L${x - 4 + i} ${top}L${x + 9} ${top + 5}L${x + 12} ${foot}Z`
            shape(ctx, stone, linear(ctx, x - 12, 0, x + 12, 0, [[0, '#59666c'], [0.5, '#39444a'], [1, '#1e262b']])); line(ctx, `M${x - 10} ${top + 8}L${x - 4 + i} ${top}L${x + 9} ${top + 5}`, 'rgb(220 236 240 / 0.5)', 1)
            const y = lerp(foot - 4, top + 12, level); line(ctx, `M${x} ${foot - 5}V${top + 12}`, '#10171b', 5); glow(ctx, x, (y + foot) / 2, 20, ICE, 0.4); line(ctx, `M${x} ${foot - 5}V${y}`, css(level > 0.75 ? [255, 130, 80] : ICE), 3)
            for (let j = 1; j < 5; j++) { const ry = lerp(foot - 5, top + 12, j / 5), on2 = ry > y; line(ctx, `M${x} ${ry}L${x + (j % 2 ? 6 : -6)} ${ry - 5}`, on2 ? css(ICE) : '#10171b', 1.6) }
        })
    } else if (name === 'devices' && on > 0) {
        crowd(play, { ink: '#e8f4f8', font: `600 15px ${FONT}`, edge: '#0a0d11' }, (x, y, size, path, k, i) => {
            const r = size * 0.45 * k; glow(ctx, x, y, r * 1.7, ICE, 0.35 + 0.1 * Math.sin(t * 2 + i))
            ctx.fillStyle = '#0c1218'; ctx.strokeStyle = css(ICE); ctx.lineWidth = 1.4; ctx.beginPath(); for (let j = 0; j < 6; j++) { const a = (j / 6) * 6.2832; ctx.lineTo(x + Math.cos(a) * r, y + Math.sin(a) * r * 0.92) } ctx.closePath(); ctx.fill(); ctx.stroke()
            ctx.strokeStyle = '#e0f4fb'; sign(ctx, path, x, y, r * 1.05, 1.6)
        })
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
    const quiet = name === 'load' || name === 'devices' ? 1 - on : 1, feed = name === 'speed' ? on : 0, tall = lerp(26, lerp(34, 122, force), feed), hue = (lost ? 0.5 : 1) * quiet
    ctx.save(); ctx.globalAlpha = quiet
    glow(ctx, fx, 148, lerp(46, 96, feed), [255, 130, 40], (0.4 + 0.06 * Math.sin(t * 7)) * hue)
    for (const [x0, y0, x1, y1] of [[-22, 162, 14, 153], [22, 162, -14, 153], [-16, 164, 18, 160]]) { line(ctx, `M${fx + x0} ${y0}L${fx + x1} ${y1}`, '#1e130c', 8); line(ctx, `M${fx + x0} ${y0 - 1.5}L${fx + x1} ${y1 - 1.5}`, '#5a3a22', 3.4) }
    flame(ctx, fx, 156, lerp(30, 52, feed), tall, t, 0.95 * hue)
    for (let i = 0; i < 7; i++) { const k = (t * lerp(0.25, 0.7, feed) + hash(i, 5)) % 1; dot(ctx, fx + Math.sin(t * 2 + i * 2) * 12 * k + (hash(i, 6) - 0.5) * 20, 146 - k * (tall + 40), 1.1, `rgb(255 190 90 / ${(1 - k) * hue})`) }
    if (feed > 0) { ctx.globalAlpha = feed; rate(play, fx, 0, 22, FONT, '#ffe0a8', '#0a0d11'); ctx.globalAlpha = 1 }
    ctx.restore()

    // Behind him: a round shield and the hilt of a sword.
    const breath = Math.sin(t * 1.3) * 0.7, glare = 0.5 + 0.12 * Math.sin(t * 7)
    dot(ctx, 15, 122, 27, '#2a2e30'); dot(ctx, 15, 122, 24.500, linear(ctx, -8, 100, 36, 146, [[0, '#3a5a72'], [1, '#16283a']])); line(ctx, 'M15 98V146M-8 122H38', 'rgb(10 16 22 / 0.7)', 1.600); dot(ctx, 15, 122, 7, linear(ctx, 8, 115, 22, 129, [[0, '#dfe8ea'], [1, '#4a5458']])); for (let i = 0; i < 9; i++) dot(ctx, 15 + Math.cos(i * 0.7) * 25.700, 122 + Math.sin(i * 0.7) * 25.700, 1.200, '#aab6ba')
    line(ctx, 'M70 112L84 72', '#5a3a22', 4.600); line(ctx, 'M71 110L83 75', '#8a6238', 1.500); line(ctx, 'M73 94L89 100', '#8b979f', 4); dot(ctx, 85, 69, 3.800, '#aab6ba')
    ctx.save(); ctx.translate(0, breath)
    // Mail, a belt over the chest, a fur on the shoulders.
    shape(ctx, 'M6 172C4 147 15 130 35 125H63C84 130 93 147 91 172Z', linear(ctx, 6, 0, 92, 0, [[0, '#23292d'], [0.55, '#4b565c'], [1, '#6f6a5e']]))
    ctx.strokeStyle = 'rgb(200 214 220 / 0.22)'; ctx.lineWidth = 0.9; for (let row = 0; row < 7; row++) for (let i = 0; i < 13; i++) { const x = 19 + i * 5 + (row % 2) * 2.500, y = 137 + row * 5; ctx.beginPath(); ctx.arc(x, y, 2.300, 0.2, 2.900); ctx.stroke() }
    line(ctx, 'M24 132L78 168', '#2a1a10', 8.500); line(ctx, 'M24 132L78 168', '#5a3c24', 6); slab(ctx, 45, 143, 10, 9, 1.500, '#b0a070'); slab(ctx, 47.500, 145.500, 5, 4, 0.500, '#3a2a18')
    for (let row = 0; row < 3; row++) for (let i = 0; i < 17; i++) { const a = Math.PI * (1.04 + (i / 16) * 0.92), r = 43 - row * 6, x = 49 + Math.cos(a) * r, y = 147 + Math.sin(a) * r * 0.56, tip = 11 - row * 1.500 + hash(i, row) * 4; ctx.fillStyle = [['#343b3f', '#3d454a'], ['#565f65', '#616b71'], ['#7d878c', '#8d979c']][row][i % 2]; ctx.beginPath(); ctx.moveTo(x - 4.400, y - 4); ctx.lineTo(x + 4.400, y - 4); ctx.lineTo(x + Math.cos(a) * 4 + Math.sin(t * 1.2 + i) * 0.500, y + tip); ctx.fill() }
    // Long hair falls out of the hood.
    shape(ctx, 'M29 76C24 92 26 110 20 128C26 132 32 130 35 124L33 92Z', '#2a1e18'); shape(ctx, 'M69 76C74 92 72 110 79 127C73 132 66 130 63 124L65 92Z', '#3a2a20')
    ctx.restore()
    ctx.save(); ctx.translate(0, breath * 0.8); ctx.translate(49, 112); ctx.rotate(-0.045 * spell); ctx.translate(-49, -112)
    // The face: hard shadows, blue paint over the eyes, a dark beard with grey in it.
    shape(ctx, 'M31 68H67.500V92C67.500 105 60 115 49 116C38 115 31 105 31 92Z', linear(ctx, 31, 0, 68, 0, [[0, '#7a5446'], [0.55, '#bb8a72'], [1, '#e2b498']]))
    shape(ctx, 'M31 90L39 94L43 104L36 110C32 104 31 98 31 90Z', 'rgb(40 16 14 / 0.35)'); shape(ctx, 'M67.500 90L60 94L57 104L63 109C66 104 67.500 98 67.500 90Z', 'rgb(60 24 18 / 0.25)')
    shape(ctx, 'M31 80C40 77 58 77 67.500 80V89.500C60 87.500 55 88 52 91H47C44 88 38 88 31 90Z', 'rgb(26 66 104 / 0.86)'); line(ctx, 'M37 90V99M62 90V98', 'rgb(26 66 104 / 0.86)', 2)
    shape(ctx, 'M47.500 80L45 95L49 98L54 95L51.500 80Z', '#a87862'); shape(ctx, 'M49.500 80L50 97.500L54 95L51.500 80Z', '#d8a88c')
    for (const x of [40.500, 58.500]) {
        if (blink) line(ctx, `M${x - 3.500} 84.500H${x + 3.500}`, '#0c1c2c', 1.700)
        else { dot(ctx, x, 84.500, 3.700, '#eef4f4', 2.100); dot(ctx, x + 0.500 + on * 0.500, 84.300 - spell * 0.400, 1.800, spell > 0.3 ? css(ICE) : '#7ea2b2'); dot(ctx, x + 0.500 + on * 0.500, 84.300 - spell * 0.400, 0.800, '#0a1218'); if (spell > 0.3) glow(ctx, x + 0.500, 84.500, 8, ICE, 0.75 * spell) }
    }
    line(ctx, lost ? 'M34 77L46 82M64 77L53 82' : 'M34 79.500C38 77 43 78 46.500 81M64.500 79.500C61 77 56 78 52.500 81', '#1e1612', 3)
    shape(ctx, 'M31 91C33 98 38 100 43 98.500C46 96.500 52 96.500 56 98.500C60 100 65 98 67.500 91C70 108 63 121 57 126L49 131L42 126C35 121 29 108 31 91Z', linear(ctx, 0, 92, 0, 131, [[0, '#4a352a'], [1, '#1c1410']]))
    shape(ctx, 'M49.500 97.500C44 95.500 39 98.500 36 105C41 104.500 46 105 49.500 102.500C53 105 58 104.500 63 105C60 98.500 55 95.500 49.500 97.500Z', '#5a4234')
    line(ctx, lost ? 'M46 107.500C48 106 51 106 53 107.500' : 'M46 106.500H53', '#8a5648', 1.600)
    line(ctx, 'M38 106C39 113 42 120 46 125M61 106C60 113 57 120 53 125M49.500 112V127', 'rgb(150 146 142 / 0.5)', 1.200)
    // The wolf looks out over his brow.
    shape(ctx, 'M28 56L22 30L42 44ZM70 56L76 30L57 44Z', '#525b61'); shape(ctx, 'M29.500 51L26 36L38 45ZM68.500 51L72 36L60.500 45Z', '#241f20')
    shape(ctx, 'M25 90C18 62 27 41 49 40C71 41 80 62 73 90C71 82 68 77 62 75L56 71H42L36 75C30 77 27 82 25 90Z', linear(ctx, 24, 40, 74, 88, [[0, '#4a5358'], [0.5, '#9aa4a9'], [1, '#5a6368']]))
    shape(ctx, 'M38 54C42 49 56 49 60 54L56.500 71C54 77 45 77 42.500 71Z', linear(ctx, 0, 50, 0, 76, [[0, '#7d878c'], [1, '#c4ccd0']])); dot(ctx, 49.500, 73.500, 3.700, '#15181a', 2.700); line(ctx, 'M49.500 52V69', 'rgb(40 48 54 / 0.4)', 1.300)
    line(ctx, 'M33 57L41 60.500M66 57L58 60.500', '#1a1e20', 2.300); for (const x of [38, 42, 57, 61]) shape(ctx, `M${x - 1.700} ${x > 40 && x < 58 ? 73 : 75}H${x + 1.700}L${x} ${x > 40 && x < 58 ? 79 : 80}Z`, '#f0ece0')
    for (let i = 0; i < 12; i++) { const a = Math.PI * (1.06 + (i / 11) * 0.88), x = 49 + Math.cos(a) * 21, y = 67 + Math.sin(a) * 23; line(ctx, `M${x} ${y}L${x + Math.cos(a) * 4} ${y + Math.sin(a) * 4 + 1.500}`, 'rgb(220 228 230 / 0.45)', 1.200) }
    if (hot) { const k = (t * 0.7) % 1; dot(ctx, 34, 92 + k * 12, 1.700, `rgb(150 215 245 / ${1 - k})`, 2.600) }
    ctx.restore()
    // Light of the fire on his side.
    ctx.globalCompositeOperation = 'lighter'; glow(ctx, 88, 134, 46, [255, 120, 40], 0.14 * glare * lerp(1, 2.4, feed) * quiet); ctx.globalCompositeOperation = 'source-over'
    // The arm: warms at the fire, holds the banner, or lifts the light in its palm.
    const [ax, ay] = lead(name === 'flag' ? lerp(106, 110, on) : name === 'speed' ? 108 : lerp(106, 101, spell), name === 'flag' ? lerp(146, 122, on) : name === 'speed' ? 142 - on * 6 + Math.sin(t * 2.4) * 1.500 * on : lerp(146, 101, spell) + Math.sin(t * 1.5) * 1.200 * spell, t, info.still)
    const right = limb(ctx, 80, 138 + breath, ax, ay, { upper: 23, fore: 25, side: 1, wide: [9.500, 7.400, 5.200], colour: '#4a555b', fold: 'rgb(0 0 0 / 0.35)' })
    // A bracer of leather with iron bands.
    const bx = (k: number) => lerp(right.ex, right.x, k), by = (k: number) => lerp(right.ey, right.y, k), nx = -Math.sin(right.angle), ny = Math.cos(right.angle)
    line(ctx, `M${bx(0.34)} ${by(0.34)}L${bx(0.9)} ${by(0.9)}`, '#3a2616', 12); line(ctx, `M${bx(0.36)} ${by(0.36)}L${bx(0.88)} ${by(0.88)}`, '#6a4a2c', 9); for (const k of [0.4, 0.62, 0.84]) line(ctx, `M${bx(k) + nx * 5} ${by(k) + ny * 5}L${bx(k) - nx * 5} ${by(k) - ny * 5}`, '#aab6ba', 1.700)
    for (let i = 0; i < 6; i++) { const x = 72 + i * 4, y = 127 + i * i * 0.6 + breath; ctx.fillStyle = i % 2 ? '#8d979c' : '#616b71'; ctx.beginPath(); ctx.moveTo(x - 4, y); ctx.lineTo(x + 5, y + 2); ctx.lineTo(x + 2, y + 14); ctx.fill() }
    hand(ctx, right.x, right.y, name === 'flag' ? right.angle * 0.4 : right.angle, 5.600, '#d09a7c', name === 'flag' && on > 0.3 ? 'fist' : 'palm')
    if (spell > 0.2) { const gx = right.x + Math.cos(right.angle) * 9, gy = right.y + Math.sin(right.angle) * 9 - 4; glow(ctx, gx, gy, 24, ICE, 0.95 * spell); for (let i = 0; i < 3; i++) { ctx.strokeStyle = css(ICE, 0.8 * spell); ctx.lineWidth = 1.3; ctx.beginPath(); ctx.arc(gx, gy, 4 + i * 3.2, t * (2 + i) + i, t * (2 + i) + i + 2); ctx.stroke() } }
}) }
