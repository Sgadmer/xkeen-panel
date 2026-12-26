import { arrivals, clamp, type Ctx } from './kit'

// Figures with volume: meshes made by frontend/models, bones, and a small studio of light.
// One WebGL canvas serves whichever figure is on the page; the picture goes into the usual canvas.

export type Vec = [number, number, number]

/** How a surface looks. Colours are written as on the screen. */
export type Material = {
    base: string
    /** Another colour at the height y[1]; at y[0] it is still `base`. */
    to?: string
    y?: [number, number]
    metal?: number
    rough?: number
    /** Lacquer over the colour. */
    coat?: number
    /** Its own light, and how strong it is. */
    glow?: string
    power?: number
    /** Down on cloth: a light edge. */
    sheen?: string
    /** Light goes a little way in: skin, porcelain, wax. */
    soft?: number
    /** Unevenness of the colour and its size. */
    grain?: number
    scale?: number
    /** What settles in the corners of old metal. */
    dirt?: string
    dirty?: number
    /** paper: flat facets; screen: shines with the picture of the figure; paint: the picture is painted on it; glass: seen through. */
    kind?: 'paper' | 'screen' | 'paint' | 'glass' | 'brushed' | 'weave' | 'flame' | 'jelly'
    /** How dense glass is; without it only its edges and reflections are seen. */
    dense?: number
}
export type Studio = {
    /** Where the main light comes from, its colour and strength. */
    key: [Vec, string, number]
    /** Lights behind the figure, on the left and on the right. */
    rims: [Vec, string, number][]
    sky: string
    ground: string
    /** Light of the room. */
    fill: number
    exposure?: number
}
export type Shape = {
    model: string
    materials: Record<string, Material>
    studio: Studio
    /** Pixels in a unit of the model, and where its origin stands in the drawing. */
    view: { scale: number; x: number; y: number; from?: Vec }
    /** Height of the floor that catches the shadow. */
    floor?: number
    /** Middle and size of the painted picture on the front of the figure. */
    picture?: { x: number; y: number; w: number; h: number; width: number; height: number }
    /** For figures drawn as points: the colours of a material from the shadow to the light, and the line round the figure. */
    points?: { ramps: Record<string, string[]>; outline?: string }
}

/** What may change from frame to frame: the light, the materials, the time for fire. */
export type Look = Partial<Studio> & { tint?: Record<string, Partial<Material>>; time?: number; /** For points: put only these materials into the drawing. */ only?: string[] }

type Mat = { r: number[]; t: Vec }
const same = (): Mat => ({ r: [1, 0, 0, 0, 1, 0, 0, 0, 1], t: [0, 0, 0] })
const mulR = (a: number[], b: number[]) => { const o: number[] = []; for (let c = 0; c < 3; c++) for (let r = 0; r < 3; r++) o.push(a[r] * b[c * 3] + a[r + 3] * b[c * 3 + 1] + a[r + 6] * b[c * 3 + 2]); return o }
const put = (r: number[], v: Vec): Vec => [r[0] * v[0] + r[3] * v[1] + r[6] * v[2], r[1] * v[0] + r[4] * v[1] + r[7] * v[2], r[2] * v[0] + r[5] * v[1] + r[8] * v[2]]
const add = (a: Vec, b: Vec): Vec => [a[0] + b[0], a[1] + b[1], a[2] + b[2]]
const sub = (a: Vec, b: Vec): Vec => [a[0] - b[0], a[1] - b[1], a[2] - b[2]]
const dot = (a: Vec, b: Vec) => a[0] * b[0] + a[1] * b[1] + a[2] * b[2]
const cross = (a: Vec, b: Vec): Vec => [a[1] * b[2] - a[2] * b[1], a[2] * b[0] - a[0] * b[2], a[0] * b[1] - a[1] * b[0]]
const unit = (a: Vec): Vec => { const l = Math.hypot(...a) || 1; return [a[0] / l, a[1] / l, a[2] / l] }
const euler = (x: number, y: number, z: number) => {
    const a = Math.cos(x), b = Math.cos(y), c = Math.cos(z), d = Math.sin(x), e = Math.sin(y), f = Math.sin(z)
    return [b * c, b * f, -e, d * e * c - a * f, d * e * f + a * c, d * b, a * e * c + d * f, a * e * f - d * c, a * b]
}
/** A turn round any axis. */
const axial = (axis: Vec, angle: number) => {
    const [x, y, z] = unit(axis), c = Math.cos(angle), s = Math.sin(angle), k = 1 - c
    return [x * x * k + c, x * y * k + z * s, x * z * k - y * s, x * y * k - z * s, y * y * k + c, y * z * k + x * s, x * z * k + y * s, y * z * k - x * s, z * z * k + c]
}
/** The shortest turn from one direction to another. */
const between = (from: Vec, to: Vec) => {
    const a = unit(from), b = unit(to), v = cross(a, b), c = dot(a, b), k = 1 / Math.max(1e-4, 1 + c)
    return [v[0] * v[0] * k + c, v[1] * v[0] * k + v[2], v[2] * v[0] * k - v[1], v[0] * v[1] * k - v[2], v[1] * v[1] * k + c, v[2] * v[1] * k + v[0], v[0] * v[2] * k + v[1], v[1] * v[2] * k - v[0], v[2] * v[2] * k + c]
}
const linear = (hex: string): Vec => [1, 3, 5].map(i => Math.pow(parseInt(hex.slice(i, i + 2), 16) / 255, 2.2)) as Vec

const VERTEX = `#version 300 es
layout(location=0) in vec3 p; layout(location=1) in vec3 n; layout(location=2) in vec4 a; layout(location=3) in vec3 b;
uniform vec4 B[168]; uniform mat4 P;
out vec3 vP, vN, vL, vF; out vec2 vA; flat out int vM;
void main() {
    int i = int(b.x) * 3, j = int(b.y) * 3; float w = b.z;
    vec4 x = mix(B[i], B[j], w), y = mix(B[i + 1], B[j + 1], w), z = mix(B[i + 2], B[j + 2], w), q = vec4(p, 1.);
    vP = vec3(dot(x, q), dot(y, q), dot(z, q)); vN = vec3(dot(x.xyz, n), dot(y.xyz, n), dot(z.xyz, n));
    vL = p; vF = n; vA = a.yz; vM = int(a.x + .5);
    gl_Position = P * vec4(vP, 1.);
}`
const NOISE = `
float h1(vec3 p) { p = fract(p * .3183099 + .1); p *= 17.; return fract(p.x * p.y * p.z * (p.x + p.y + p.z)); }
float noise(vec3 x) { vec3 i = floor(x), f = fract(x); f = f * f * (3. - 2. * f);
    return mix(mix(mix(h1(i), h1(i + vec3(1,0,0)), f.x), mix(h1(i + vec3(0,1,0)), h1(i + vec3(1,1,0)), f.x), f.y), mix(mix(h1(i + vec3(0,0,1)), h1(i + vec3(1,0,1)), f.x), mix(h1(i + vec3(0,1,1)), h1(i + vec3(1,1,1)), f.x), f.y), f.z); }
`
const FRAGMENT = `#version 300 es
precision highp float; precision highp int; precision highp sampler2DShadow;
in vec3 vP, vN, vL, vF; in vec2 vA; flat in int vM;
layout(location=0) out vec4 o;
uniform vec4 M0[24], M1[24], M2[24], M3[24], M4[24], M5[24], M6[24];
uniform vec3 E, K, KC, R1, C1, R2, C2, S, G; uniform float X, T; uniform mat4 L; uniform vec4 Q; uniform int points;
uniform sampler2DShadow D; uniform sampler2D I, A;
${NOISE}
float shade(vec3 p, vec3 n) {
    vec4 q = L * vec4(p + n * .012, 1.); vec3 c = q.xyz * .5 + .5; if (c.x < 0. || c.y < 0. || c.x > 1. || c.y > 1.) return 1.;
    float s = 0.; for (int i = 0; i < 12; i++) { float a = float(i) * 2.4, r = sqrt((float(i) + .5) / 12.) * .0052; s += texture(D, vec3(c.xy + vec2(cos(a), sin(a)) * r, c.z - .0022)); }
    return s / 12.;
}
// The studio as it is seen in polished things: a dim room, a large lamp in a frame, two tall strips behind.
vec3 room(vec3 d, float r) {
    float w = .10 + r * .9; vec3 c = mix(G, S, smoothstep(-w, w, d.y + .04));
    c *= mix(1., .45 + .55 * smoothstep(-.6, .7, d.z), .8);
    c += (KC * .10 + S * .22) * smoothstep(-.95, -.35, d.y) * smoothstep(.08 + r * .3, -.12, d.y) * smoothstep(-.5, .6, d.z);
    vec3 u = normalize(cross(vec3(0., 1., 0.), K)), v = cross(K, u); vec2 q = vec2(dot(d, u), dot(d, v)); float b = .03 + r * .6, f = smoothstep(-.1, .35, dot(d, K));
    float lamp = smoothstep(.36 + b, .36 - b, abs(q.x)) * smoothstep(.44 + b, .44 - b, abs(q.y)); lamp *= mix(1. - .5 * smoothstep(.018, .0, min(abs(q.x), abs(q.y))), 1., smoothstep(.0, .3, r));
    c += KC * lamp * f * (1.5 / (1. + r * 4.5));
    for (int i = 0; i < 2; i++) { vec3 a = i == 0 ? R1 : R2, k = i == 0 ? C1 : C2, s = normalize(cross(vec3(0., 1., 0.), a)); float x = dot(d, s), g = smoothstep(.0, .5, dot(normalize(d * vec3(1., .35, 1.)), normalize(a * vec3(1., .35, 1.)))); c += k * smoothstep(.16 + b, .16 - b, abs(x)) * g * (1.3 / (1. + r * 3.)); }
    return c;
}
void main() {
    vec4 m0 = M0[vM], m1 = M1[vM], m2 = M2[vM], m3 = M3[vM], m4 = M4[vM], m5 = M5[vM], m6 = M6[vM];
    int kind = int(m5.x + .5); vec3 n = normalize(vN), v = normalize(E - vP);
    if (kind == 1) { n = normalize(cross(dFdx(vP), dFdy(vP))); if (dot(n, v) < 0.) n = -n; }
    float ao = vA.x, wear = vA.y, metal = m0.a, rough = m1.a, grain = m2.w, size = m5.w;
    float fine = noise(vL * size), rude = noise(vL * size * .23 + 7.);
    vec3 base = mix(m0.rgb, m1.rgb, m2.y > m2.x || m2.y < m2.x ? smoothstep(m2.x, m2.y, vL.y) : 0.);
    if (kind == 6) { vec2 w = vL.xy * size * 1.6; float t = sin(w.x * 6.2832) * sin(w.y * 6.2832); grain *= .5; base *= 1. + .10 * t; }
    if (kind == 5) { fine = noise(vL * vec3(size * .5, size * 14., size * .5)); rough += (fine - .5) * .16; }
    base *= 1. + (fine - .5) * grain + (rude - .5) * grain * 1.2;
    // Edges are worn bright, dirt stays in the corners.
    float edge = smoothstep(.56, .86, wear), pit = smoothstep(.46, .16, wear) * .6 + smoothstep(.75, .25, ao) * .75;
    if (metal > .5) { base = mix(base, base * 1.25 + .05, edge); rough = mix(rough, rough * .75, edge); }
    float dirt = clamp((pit + (rude - .55) * 1.2) * m6.a, 0., 1.); base = mix(base, m6.rgb, dirt); metal *= 1. - dirt; rough = mix(rough, .85, dirt);
    vec3 glow = m3.rgb;
    // Fire: tongues go up, dark between them, nearly white where it is hottest.
    if (kind == 7) { float f = noise(vec3(vL.xy * size, vL.z * size + T * .7) - vec3(0., T * 2.6, 0.)) * .65 + noise(vec3(vL.xy * size * 2.3, 3.) - vec3(0., T * 4.8, T)) * .35; f = smoothstep(.22, .78, f); glow *= mix(.10, 1.5, f); glow += vec3(.9, .55, .12) * m3.a * pow(f, 4.) * .55; }
    if (kind == 2 || kind == 3) {
        vec2 u = (vL.xy - Q.xy) / Q.zw + .5; vec4 t = vF.z > .05 && u.x > 0. && u.y > 0. && u.x < 1. && u.y < 1. ? texture(I, vec2(u.x, 1. - u.y)) : vec4(0.);
        t.rgb = pow(t.rgb / max(t.a, .001), vec3(2.2));
        if (kind == 2) glow += t.rgb * t.a * m3.a; else { base = mix(base, t.rgb, t.a); rough = mix(rough, .16, t.a * step(t.r + t.g + t.b, .25)); }
    }
    rough = clamp(rough, .045, 1.);
    float nv = clamp(dot(n, v), .001, 1.), sun = shade(vP, n), nl = dot(n, K);
    vec3 f0 = mix(vec3(.04), base, metal), F = f0 + (max(vec3(1. - rough), f0) - f0) * pow(1. - nv, 5.);
    float wrap = m4.a, d = clamp((nl + wrap * .55) / (1. + wrap * .55), 0., 1.);
    vec3 light = KC * d * mix(sun, 1., wrap * .25) + (mix(G, S, n.y * .5 + .5) + KC * .05) * ao;
    // Light that has gone under the skin comes out warm at the border of the shadow.
    light += KC * base * wrap * .5 * smoothstep(-.5, .25, nl) * smoothstep(.75, .0, nl) * ao;
    light += C1 * pow(clamp(dot(n, R1), 0., 1.), 1.5) * .5 + C2 * pow(clamp(dot(n, R2), 0., 1.), 1.5) * .5;
    float hide = mix(1., ao, .85) * mix(1., .35 + .65 * sun, .7);
    vec3 r = reflect(-v, n), spec = room(r, rough) * F * hide;
    vec3 c = base * (1. - metal) * light * (1. - .6 * F.g) + spec;
    c += m4.rgb * pow(1. - nv, 2.6) * (S * 1.5 + KC * clamp(nl + .3, 0., 1.) * .4) * ao;
    if (m2.z > 0.) c = c * (1. - m2.z * .3 * pow(1. - nv, 3.)) + room(r, .06) * (.04 + .96 * pow(1. - nv, 5.)) * m2.z * hide;
    // A bright outline from the lamps behind.
    // Thick coloured glass: deep at the edges, lit from within where one looks through all of it.
    if (kind == 8) { vec3 deep = mix(m1.rgb, m0.rgb, .25); float in1 = pow(nv, 1.6); c = mix(deep * (light * .4 + S * .2), m0.rgb * (light * .22 + .10 + 1.15 * pow(clamp(.52 - nl * .55, 0., 1.), 2.4)), in1) + spec * 1.2 + room(r, .05) * (.05 + .95 * pow(1. - nv, 4.)) * hide; }
    float rim = pow(1. - nv, 3.); c += (C1 * smoothstep(.0, .7, dot(n, R1)) + C2 * smoothstep(.0, .7, dot(n, R2))) * rim * .9 * (1. - .5 * rough);
    float a = 1.;
    if (kind == 4) { vec3 g = spec * .75, film = mix(m0.rgb, m1.rgb, smoothstep(.2, .95, nv + sin(vL.y * 14. + vL.x * 9.) * .18)); a = clamp(.05 + m5.y + pow(1. - nv, 3.) * .65 + dot(g, vec3(.4)), 0., 1.); c = g * 1.5 + mix(base * light * .10, film * (light * .55 + .25), step(.01, m5.y)); }
    c = (c + glow) * X;
    c = clamp((c * (2.51 * c + .03)) / (c * (2.43 * c + .59) + .14), 0., 1.);
    if (points == 1) {
        // How light the place is decides which colour of the ramp it gets.
        float l = dot(c, vec3(.3, .56, .14)); o = vec4(float(vM + 1) / 255., clamp(pow(l, 1. / 2.2), 0., 1.), clamp((E.z - vP.z - 3.4) / 3.4, 0., 1.), 1.); return;
    }
    o = vec4(pow(c, vec3(1. / 2.2)) * a, a);
}`
const DEPTH = `#version 300 es
precision mediump float; void main() {}`
const FLOOR_V = `#version 300 es
layout(location=0) in vec3 p; uniform mat4 P; out vec3 vP; void main() { vP = p; gl_Position = P * vec4(p, 1.); }`
const FLOOR_F = `#version 300 es
precision highp float; precision highp sampler2DShadow; in vec3 vP; layout(location=0) out vec4 o; uniform mat4 L; uniform sampler2DShadow D; uniform vec4 F;
void main() { vec4 q = L * vec4(vP, 1.); vec3 c = q.xyz * .5 + .5; float s = 0.; for (int i = 0; i < 24; i++) { float a = float(i) * 2.4, r = sqrt((float(i) + .5) / 24.) * .022; s += texture(D, vec3(c.xy + vec2(cos(a), sin(a)) * r, c.z - .001)); }
    s = 1. - s / 24.; float e = length((vP.xz - F.xy) / F.zw); o = vec4(0., 0., 0., (s * .5 + .35 * smoothstep(1., .1, e)) * smoothstep(2.4, .8, e)); }`

// A flag in the wind: a grid that bends in space, lit like silk. `torn` frays the far edge.
const CLOTH_V = `#version 300 es
layout(location=0) in vec2 p; uniform vec4 S; uniform float t, f; out vec2 u; out vec3 n; out float z;
float w(vec2 q) { float a = q.x * 6.2 + q.y * 1.7 - t * 3.4, b = q.x * 11. - q.y * 2.6 - t * 4.9 + 1.3, k = smoothstep(0., .5, q.x) * f; return (sin(a) * .062 + sin(b) * .021 + sin(q.x * 3.1 - q.y * 3.4 - t * 2.1) * .03) * k; }
void main() {
    u = p; float e = .004, h = w(p), dx = (w(p + vec2(e, 0.)) - h) / e, dy = (w(p + vec2(0., e)) - h) / e; n = normalize(vec3(-dx, dy * 1.5, 1.)); z = h;
    // The cloth is seen a little from the side: folds move the picture up and down and shorten it.
    float x = p.x - (.035 * p.x + .10 * abs(h)) * f - h * .22, y = p.y - h * .55 + p.x * p.x * .03 * f;
    gl_Position = vec4((S.x + x * S.z) * 2. - 1., 1. - (S.y + y * S.w) * 2., 0., 1.);
}`
const CLOTH_F = `#version 300 es
precision highp float; in vec2 u; in vec3 n; in float z; uniform sampler2D I; uniform float torn, t; out vec4 o;
float h(float x) { return fract(sin(x * 91.7) * 4375.5); }
void main() {
    vec4 c = texture(I, u); if (c.a < .02) discard;
    float e = 1.; if (torn > 0.) { float r = u.y * 13., i = floor(r), k = fract(r), d = mix(h(i), h(i + 1.), k) * .11 + abs(fract(u.y * 6.5) - .5) * .12; if (u.x > 1. - d * torn) discard; if (u.x > .93 - d * torn) e = .82; }
    vec3 m = normalize(n), l = normalize(vec3(-.35, .55, .8)); float d = dot(m, l), s = pow(max(dot(reflect(-l, m), vec3(0., 0., 1.)), 0.), 18.);
    float weave = 1. + .035 * sin(u.x * 520.) * sin(u.y * 350.);
    vec3 a = pow(c.rgb / max(c.a, .01), vec3(2.2)) * (.24 + 1.02 * smoothstep(-.25, 1., d)) * weave * e + vec3(1., .97, .92) * s * .16; a *= 1. - .35 * smoothstep(.05, -.09, z);
    o = vec4(pow(a, vec3(1. / 2.2)) * c.a, c.a);
}`
let cloth: { gl: WebGL2RenderingContext; program: WebGLProgram; grid: WebGLVertexArrayObject; image: WebGLTexture; of?: HTMLCanvasElement } | undefined
/** Draws a picture as a flag held at its left edge; false when there is no way to draw in space. */
export function silk(ctx: Ctx, picture: HTMLCanvasElement, x: number, y: number, w: number, h: number, t: number, force: number, k: number, torn = 0) {
    try {
        const s = open3D(); if (!s) return false
        const { gl, canvas } = s
        if (cloth?.gl !== gl) {
            const program = link(gl, CLOTH_V, CLOTH_F), grid = gl.createVertexArray()!, image = gl.createTexture()!, points: number[] = [], N = 44, M = 14
            for (let j = 0; j < M; j++) for (let i = 0; i < N; i++) for (const [a, b] of [[0, 0], [1, 0], [0, 1], [1, 0], [1, 1], [0, 1]]) points.push((i + a) / N, (j + b) / M)
            gl.bindVertexArray(grid); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array(points), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0); gl.bindVertexArray(null)
            gl.bindTexture(gl.TEXTURE_2D, image); for (const [a, v] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR_MIPMAP_LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]]) gl.texParameteri(gl.TEXTURE_2D, a, v)
            cloth = { gl, program, grid, image }
        }
        const pad = 12, W = Math.round((w + pad * 2) * k * 2), H = Math.round((h + pad * 2) * k * 2), { program: p } = cloth
        clean(s, W, H); gl.disable(gl.DEPTH_TEST); gl.disable(gl.CULL_FACE); gl.disable(gl.BLEND)
        gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, cloth.image)
        if (cloth.of !== picture) { gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, picture); gl.generateMipmap(gl.TEXTURE_2D); cloth.of = picture }
        gl.useProgram(p); const at = (name: string) => slot(gl, p, name)
        gl.uniform4f(at('S'), pad / (w + pad * 2), pad / (h + pad * 2), w / (w + pad * 2), h / (h + pad * 2)); gl.uniform1f(at('t'), t); gl.uniform1f(at('f'), force); gl.uniform1i(at('I'), 1); gl.uniform1f(at('torn'), torn)
        gl.bindVertexArray(cloth.grid); gl.drawArrays(gl.TRIANGLES, 0, 44 * 14 * 6); gl.bindVertexArray(null)
        ctx.imageSmoothingEnabled = true; ctx.imageSmoothingQuality = 'high'; ctx.drawImage(canvas, 0, 0, W, H, x - pad, y - pad, w + pad * 2, h + pad * 2)
        return true
    } catch (error) { console.warn('Флаг нарисован просто', error); return false }
}

// Fire: noise that runs upwards, pulled into tongues, coloured by its heat.
const FIRE_V = `#version 300 es
layout(location=0) in vec2 p; out vec2 u; void main() { u = p; gl_Position = vec4(p.x * 2. - 1., p.y * 2. - 1., 0., 1.); }`
const FIRE_F = `#version 300 es
precision highp float; in vec2 u; uniform float t, tall, calm; out vec4 o;
float h(vec2 p) { p = fract(p * vec2(123.34, 456.21)); p += dot(p, p + 45.32); return fract(p.x * p.y); }
float n(vec2 x) { vec2 i = floor(x), f = fract(x); f = f * f * (3. - 2. * f); return mix(mix(h(i), h(i + vec2(1., 0.)), f.x), mix(h(i + vec2(0., 1.)), h(i + vec2(1., 1.)), f.x), f.y); }
float b(vec2 x) { return n(x) * .55 + n(x * 2.1 + 7.) * .28 + n(x * 4.3 + 3.) * .17; }
void main() {
    float y = u.y * tall, x = (u.x - .5) * 2.;
    // The column narrows upwards and is blown about; two layers of noise at different speeds tear it into tongues.
    x += (n(vec2(t * .9, y * 1.3)) - .5) * .5 * u.y;
    float a = b(vec2(x * 2.6, y * 2.1 - t * 2.3)), c = b(vec2(x * 5.4 + 9., y * 3.4 - t * 3.9)), w = .92 - .66 * pow(u.y, .85) - .12 * smoothstep(.12, 0., u.y);
    float f = 1. - smoothstep(w * .25, w, abs(x)); f *= 1.45 - 1.5 * u.y; f += (a - .5) * (1.0 + u.y * 1.2) + (c - .5) * .55 * (.3 + u.y);
    f *= smoothstep(0., .05, u.y) * smoothstep(1., .7, u.y) * smoothstep(1., .62, abs(u.x - .5) * 2.); f = clamp(f * calm, 0., 1.4);
    vec3 col = mix(vec3(.55, .05, .01), vec3(1., .27, .03), smoothstep(.18, .5, f)); col = mix(col, vec3(1., .66, .16), smoothstep(.48, .82, f)); col = mix(col, vec3(1., .95, .74), smoothstep(.82, 1.18, f));
    float k = smoothstep(.16, .42, f); o = vec4(col * k, k * (.35 + .65 * smoothstep(.2, .6, f)));
}`
let fire: { gl: WebGL2RenderingContext; program: WebGLProgram; quad: WebGLVertexArrayObject } | undefined
/** Draws fire that stands at `x`, `y`; false when there is no way to draw it so. */
export function burn(ctx: Ctx, x: number, y: number, w: number, h: number, t: number, k: number, calm = 1) {
    try {
        const s = open3D(); if (!s) return false
        const { gl, canvas } = s
        if (fire?.gl !== gl) {
            const quad = gl.createVertexArray()!; gl.bindVertexArray(quad); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([0, 0, 1, 0, 0, 1, 1, 1]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 2, gl.FLOAT, false, 0, 0); gl.bindVertexArray(null)
            fire = { gl, program: link(gl, FIRE_V, FIRE_F), quad }
        }
        const W = Math.max(2, Math.round(w * k * 1.5)), H = Math.max(2, Math.round(h * k * 1.5)), at = (name: string) => slot(gl, fire!.program, name)
        clean(s, W, H); gl.disable(gl.DEPTH_TEST); gl.disable(gl.CULL_FACE); gl.disable(gl.BLEND)
        gl.useProgram(fire.program); gl.uniform1f(at('t'), t); gl.uniform1f(at('tall'), h / w); gl.uniform1f(at('calm'), calm)
        gl.bindVertexArray(fire.quad); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); gl.bindVertexArray(null)
        ctx.imageSmoothingEnabled = true; ctx.drawImage(canvas, 0, 0, W, H, x - w / 2, y - h, w, h)
        return true
    } catch (error) { console.warn('Огонь нарисован просто', error); return false }
}

type Head = { n: number; t: number; lo: Vec; span: number; bones: [string, string | null, Vec][]; mats: string[]; marks?: Record<string, Vec> }
type Studio3D = { gl: WebGL2RenderingContext; canvas: HTMLCanvasElement; body: WebGLProgram; depth: WebGLProgram; floor: WebGLProgram; map: WebGLTexture; far: WebGLFramebuffer; owner?: object }

const SHADOW = 768
function link(gl: WebGL2RenderingContext, vertex: string, fragment: string) {
    const p = gl.createProgram()!
    for (const [type, text] of [[gl.VERTEX_SHADER, vertex], [gl.FRAGMENT_SHADER, fragment]] as const) { const s = gl.createShader(type)!; gl.shaderSource(s, text); gl.compileShader(s); gl.attachShader(p, s) }
    gl.linkProgram(p)
    if (!gl.getProgramParameter(p, gl.LINK_STATUS)) throw new Error('Фигура темы: ' + (gl.getProgramInfoLog(p) || gl.getAttachedShaders(p)?.map(s => gl.getShaderInfoLog(s)).join(' ')))
    return p
}
let studio: Studio3D | null | undefined

const slots = new WeakMap<WebGLProgram, Map<string, WebGLUniformLocation | null>>()
/** Where a program keeps one of its values; asked once. */
function slot(gl: WebGL2RenderingContext, p: WebGLProgram, name: string) {
    let known = slots.get(p); if (!known) slots.set(p, (known = new Map()))
    let place = known.get(name); if (place === undefined) known.set(name, (place = gl.getUniformLocation(p, name)))
    return place
}
/** Cleans the common canvas for a picture in its upper left corner. The canvas only grows: with every new size it would throw its memory away, many times a second.
    All of it is cleaned: what is left beside the picture would show as a thin line along its edge. */
function clean({ gl, canvas }: Studio3D, w: number, h: number, frame: WebGLFramebuffer | null = null) {
    if (!frame && canvas.width < w) canvas.width = w
    if (!frame && canvas.height < h) canvas.height = h
    gl.bindFramebuffer(gl.FRAMEBUFFER, frame); gl.viewport(0, frame ? 0 : canvas.height - h, w, h); gl.clearColor(0, 0, 0, 0); gl.clear(gl.COLOR_BUFFER_BIT | gl.DEPTH_BUFFER_BIT)
}
/** The common canvas for everything with volume; null when this device cannot draw it: the stage stays without the figure. */
function open3D(): Studio3D | null {
    if (studio === undefined) try { studio = furnish() } catch (error) { studio = null; console.warn('Объёмные фигуры здесь не рисуются', error) }
    return studio
}
let losses = 0
function furnish(): Studio3D | null {
    const canvas = document.createElement('canvas'), gl = canvas.getContext('webgl2', { alpha: true, antialias: true, premultipliedAlpha: true, powerPreference: 'low-power' })
    if (!gl) return null
    const program = (vertex: string, fragment: string) => link(gl, vertex, fragment)
    const map = gl.createTexture()!, far = gl.createFramebuffer()!
    gl.bindTexture(gl.TEXTURE_2D, map); gl.texStorage2D(gl.TEXTURE_2D, 1, gl.DEPTH_COMPONENT24, SHADOW, SHADOW)
    for (const [k, v] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE], [gl.TEXTURE_COMPARE_MODE, gl.COMPARE_REF_TO_TEXTURE], [gl.TEXTURE_COMPARE_FUNC, gl.LEQUAL]]) gl.texParameteri(gl.TEXTURE_2D, k, v)
    gl.bindFramebuffer(gl.FRAMEBUFFER, far); gl.framebufferTexture2D(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.TEXTURE_2D, map, 0); gl.drawBuffers([gl.NONE]); gl.readBuffer(gl.NONE)
    // The system may take the graphics away, then it is asked for anew. When that goes on, the figures stay away.
    canvas.addEventListener('webglcontextlost', () => { studio = ++losses > 3 ? null : undefined }, { once: true })
    return { gl, canvas, body: program(VERTEX, FRAGMENT), depth: program(VERTEX, DEPTH), floor: program(FLOOR_V, FLOOR_F), map, far }
}

async function load(url: string) {
    const packed = await fetch(url), bytes = new Uint8Array(await new Response(packed.body!.pipeThrough(new DecompressionStream('gzip'))).arrayBuffer())
    const size = new DataView(bytes.buffer).getUint32(0, true), head = JSON.parse(new TextDecoder().decode(bytes.subarray(4, 4 + size))) as Head, data = bytes.subarray(4 + size), count = data.length / 2, { n, t, lo, span } = head
    const read = (i: number) => { const z = data[i] | (data[count + i] << 8); return (z >>> 1) ^ -(z & 1) }
    const column = (c: number) => { const out = new Float32Array(n); let last = 0; for (let i = 0; i < n; i++) out[i] = last += read(c * n + i); return out }
    const c = Array.from({ length: 11 }, (_, i) => column(i)), points = new Float32Array(n * 13), index = new Uint16Array(t)
    for (let i = 0; i < n; i++) {
        let x = c[3][i] / 511, y = c[4][i] / 511; const z = 1 - Math.abs(x) - Math.abs(y)
        if (z < 0) [x, y] = [(1 - Math.abs(y)) * (x >= 0 ? 1 : -1), (1 - Math.abs(x)) * (y >= 0 ? 1 : -1)]
        const l = Math.hypot(x, y, z)
        points.set([lo[0] + (c[0][i] / 8191) * span, lo[1] + (c[1][i] / 8191) * span, lo[2] + (c[2][i] / 8191) * span, x / l, y / l, z / l, c[5][i], c[6][i] / 63, c[7][i] / 31, c[8][i], c[9][i], c[10][i] / 63, 0], i * 13)
    }
    let top = 0; for (let i = 0; i < t; i++) { const v = top - read(11 * n + i); index[i] = v; if (v === top) top++ }
    return { head, points, index }
}

const KINDS = { plain: 0, paper: 1, screen: 2, paint: 3, glass: 4, brushed: 5, weave: 6, flame: 7, jelly: 8 }

/** A figure with bones. Pose it, then draw it into a canvas whose unit is a pixel of the drawing. */
export function figure(shape: Shape) {
    let model: Awaited<ReturnType<typeof load>> | undefined, asked = false, broken = false
    let made: { studio: Studio3D; body: WebGLVertexArrayObject; floor: WebGLVertexArrayObject; image: WebGLTexture; clear: number } | undefined
    const world = new Map<string, Mat>(), local = new Map<string, Mat>()
    const picture = shape.picture && document.createElement('canvas')
    if (picture && shape.picture) { picture.width = shape.picture.width; picture.height = shape.picture.height }
    const pen = picture?.getContext('2d')
    const bone = (name: string) => model!.head.bones.find(b => b[0] === name)!
    const { scale, x: ox, y: oy, from = [0.15, 1.15, 5.2] as Vec } = shape.view

    const settle = () => {
        for (const [name, parent, pivot] of model!.head.bones) {
            if (world.has(name) && fixed.has(name)) continue
            const up = parent ? world.get(parent)! : same(), own = local.get(name) ?? same()
            const r = mulR(up.r, own.r), p = add(put(up.r, add(pivot, own.t)), up.t)
            world.set(name, { r, t: sub(p, put(r, pivot)) })
        }
    }
    const fixed = new Set<string>()
    const rig = {
        /** Turns a bone round its joint: nodding, looking aside, leaning; in radians. */
        turn(name: string, x: number, y = 0, z = 0) { const own = local.get(name) ?? same(); local.set(name, { r: mulR(own.r, euler(x, y, z)), t: own.t }) },
        /** Turns a bone round an axis given as in the model at rest. */
        bend(name: string, axis: Vec, angle: number) { const own = local.get(name) ?? same(); local.set(name, { r: mulR(own.r, axial(axis, angle)), t: own.t }) },
        shift(name: string, x: number, y = 0, z = 0) { const own = local.get(name) ?? same(); local.set(name, { r: own.r, t: add(own.t, [x, y, z]) }) },
        grow(name: string, k: number, ky = k) { const own = local.get(name) ?? same(); local.set(name, { r: own.r.map((v, i) => v * (i < 3 || i > 5 ? k : ky)), t: own.t }) },
        /** Where a point of a bone is now. */
        spot(name: string, point: Vec): Vec { settle(); const m = world.get(name)!; return add(put(m.r, point), m.t) },
        /**
         * Two bones reach for a place, the elbow goes towards `pole`. The hand goes on from the forearm, rolled round it
         * and bent at the wrist; with `hold` it closes round a handle that points there, with `palm` its palm looks there.
         */
        reach(upper: string, fore: string, hand: string, target: Vec, pole: Vec, { roll = 0, flex = 0, hold, palm }: { roll?: number; flex?: number; hold?: Vec; palm?: Vec } = {}) {
            fixed.delete(upper); fixed.delete(fore); fixed.delete(hand); settle()
            const [, parent, s0] = bone(upper), e0 = bone(fore)[2], w0 = bone(hand)[2], up = parent ? world.get(parent)! : same(), s = add(put(up.r, s0), up.t)
            const a = Math.hypot(...sub(e0, s0)), b = Math.hypot(...sub(w0, e0)), rest = unit(sub(w0, e0)), inner: Vec = [e0[0] > 0 ? -1 : 1, 0, 0]
            // A handle is held in the palm, not in the wrist: the wrist is led so that the palm comes to the place.
            const held = hold && model!.head.marks?.['palm' + hand.slice(-1)]
            let place = target, e = s, w = s, r1 = up.r, r2 = up.r, r3 = up.r
            for (let pass = 0; pass < (held ? 4 : 1); pass++) {
                const way = sub(place, s), far = clamp(Math.hypot(...way), Math.abs(a - b) + 0.01, (a + b) * 0.995), u = unit(way)
                const side = unit(sub(pole, u.map(v => v * dot(pole, u)) as Vec)), along = (a * a - b * b + far * far) / (2 * far), out = Math.sqrt(Math.max(0, a * a - along * along))
                e = add(s, [u[0] * along + side[0] * out, u[1] * along + side[1] * out, u[2] * along + side[2] * out]); w = add(s, u.map(v => v * far) as Vec)
                r1 = mulR(between(put(up.r, sub(e0, s0)), sub(e, s)), up.r); r2 = mulR(between(put(r1, sub(w0, e0)), sub(w, e)), r1)
                r3 = mulR(mulR(axial(sub(w, e), roll), r2), axial(cross(rest, inner), flex))
                if (hold || palm) {
                    // The hand at rest: along the fingers, out of the palm, across both; and where these should look.
                    const c0 = unit(cross(rest, inner)), b0 = cross(c0, rest), u2 = unit(sub(w, e))
                    let x: Vec, y: Vec, z: Vec
                    if (hold) { z = unit(hold.map(v => -v) as Vec); x = unit(sub(u2, z.map(v => v * dot(u2, z)) as Vec)); y = cross(z, x) } else { y = unit(palm!); x = unit(sub(u2, y.map(v => v * dot(u2, y)) as Vec)); z = cross(x, y) }
                    r3 = [0, 1, 2].flatMap(i => [0, 1, 2].map(j => x[j] * rest[i] + y[j] * b0[i] + z[j] * c0[i]))
                }
                if (held) place = sub(target, put(r3, sub(held, w0)))
            }
            for (const [name, r, p, p0] of [[upper, r1, s, s0], [fore, r2, e, e0], [hand, r3, w, w0]] as [string, number[], Vec, Vec][]) { world.set(name, { r, t: sub(p, put(r, p0)) }); fixed.add(name) }
            return w
        },
        /** Lays a chain of bones along a curve: u goes from 0 to 1. */
        lay(names: string[], path: (u: number) => Vec) {
            const n = names.length
            names.forEach((name, i) => {
                const p0 = bone(name)[2], next = i < n - 1 ? bone(names[i + 1])[2] : model!.head.marks?.[name] ?? add(p0, sub(p0, bone(names[i - 1])[2])), from = path(i / n), to = path((i + 1) / n)
                const r = between(sub(next, p0), sub(to, from)); world.set(name, { r, t: sub(from, put(r, p0)) }); fixed.add(name)
            })
        },
        /** Puts a bone at a place in the world, as it stands in the model but turned. */
        place(name: string, at: Vec, x = 0, y = 0, z = 0, k = 1) { const r = euler(x, y, z).map(v => v * k), p = bone(name)[2]; world.set(name, { r, t: sub(at, put(r, p)) }); fixed.add(name) },
    }
    // A camera far away, a little above. Its window is shifted, not turned: upright things stay upright.
    const lens = (w: number, h: number, top: number) => {
        const x0 = -ox / scale, x1 = (w - ox) / scale, y0 = (oy - top - h) / scale, y1 = (oy - top) / scale, d = from[2], near = 1, far = d + 4, k = near / d, l = (x0 - from[0]) * k, r = (x1 - from[0]) * k, b = (y0 - from[1]) * k, t = (y1 - from[1]) * k
        const p = [(2 * near) / (r - l), 0, 0, 0, 0, (2 * near) / (t - b), 0, 0, (r + l) / (r - l), (t + b) / (t - b), -(far + near) / (far - near), -1, 0, 0, (-2 * far * near) / (far - near), 0]
        for (let i = 0; i < 4; i++) p[12 + i] += -(p[i] * from[0] + p[4 + i] * from[1] + p[8 + i] * from[2])
        return p
    }
    /** Where a point of the world is in the drawing. */
    const project = (p: Vec): [number, number] => { const k = from[2] / (from[2] - p[2]); return [ox + (from[0] + (p[0] - from[0]) * k) * scale, oy - (from[1] + (p[1] - from[1]) * k) * scale] }

    const prepare = () => {
        const s = open3D()
        if (!s || !model) return
        if (made?.studio === s) return made
        const { gl } = s, body = gl.createVertexArray()!, floor = gl.createVertexArray()!, image = gl.createTexture()!
        gl.bindVertexArray(body); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, model.points, gl.STATIC_DRAW); gl.bindBuffer(gl.ELEMENT_ARRAY_BUFFER, gl.createBuffer())
        // Glass is drawn last: its triangles go to the end.
        const glass = model.head.mats.map(m => shape.materials[m]?.kind === 'glass'), solid: number[] = [], clear: number[] = []
        for (let i = 0; i < model.index.length; i += 3) { const to = glass[model.points[model.index[i] * 13 + 6]] ? clear : solid; to.push(model.index[i], model.index[i + 1], model.index[i + 2]) }
        gl.bufferData(gl.ELEMENT_ARRAY_BUFFER, new Uint16Array([...solid, ...clear]), gl.STATIC_DRAW)
        for (const [i, size, at] of [[0, 3, 0], [1, 3, 3], [2, 4, 6], [3, 3, 9]]) { gl.enableVertexAttribArray(i); gl.vertexAttribPointer(i, size, gl.FLOAT, false, 52, at * 4) }
        const y = shape.floor ?? 0
        gl.bindVertexArray(floor); gl.bindBuffer(gl.ARRAY_BUFFER, gl.createBuffer()); gl.bufferData(gl.ARRAY_BUFFER, new Float32Array([-3, y, -2, 3, y, -2, -3, y, 2, 3, y, 2]), gl.STATIC_DRAW); gl.enableVertexAttribArray(0); gl.vertexAttribPointer(0, 3, gl.FLOAT, false, 0, 0)
        gl.bindVertexArray(null); gl.bindTexture(gl.TEXTURE_2D, image); for (const [k, v] of [[gl.TEXTURE_MIN_FILTER, gl.LINEAR], [gl.TEXTURE_MAG_FILTER, gl.LINEAR], [gl.TEXTURE_WRAP_S, gl.CLAMP_TO_EDGE], [gl.TEXTURE_WRAP_T, gl.CLAMP_TO_EDGE]]) gl.texParameteri(gl.TEXTURE_2D, k, v)
        gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, 1, 1, 0, gl.RGBA, gl.UNSIGNED_BYTE, new Uint8Array(4))
        return (made = { studio: s, body, floor, image, clear: clear.length })
    }

    const render = (width: number, height: number, w: number, h: number, top: number, look: Look, frame?: WebGLFramebuffer) => {
        const ready = prepare()
        if (!ready || !model) return
        const { studio: s, body, floor, image, clear } = ready, { gl } = s, mats = model.head.mats, view = { ...shape.studio, ...look }
        settle()
        const matrices = new Float32Array(168 * 4)
        model.head.bones.forEach(([name], i) => { const { r, t } = world.get(name)!; matrices.set([r[0], r[3], r[6], t[0], r[1], r[4], r[7], t[1], r[2], r[5], r[8], t[2]], i * 12) })
        const key = unit(view.key[0]), side = unit(cross([0, 1, 0], key)), up = cross(key, side), c: Vec = [(w * 0.4 - ox) / scale, 0.55, 0], k = 1 / 1.35
        const sun = [side[0] * k, up[0] * k, -key[0] / 3, 0, side[1] * k, up[1] * k, -key[1] / 3, 0, side[2] * k, up[2] * k, -key[2] / 3, 0, -dot(side, c) * k, -dot(up, c) * k, dot(key, c) / 3, 1]
        const use = (p: WebGLProgram, matrix: number[]) => { gl.useProgram(p); gl.uniformMatrix4fv(slot(gl, p, 'P'), false, matrix) }
        const total = model.index.length
        gl.enable(gl.DEPTH_TEST); gl.enable(gl.CULL_FACE); gl.disable(gl.BLEND); gl.depthMask(true)
        // First how the main lamp sees the figure.
        gl.bindFramebuffer(gl.FRAMEBUFFER, s.far); gl.viewport(0, 0, SHADOW, SHADOW); gl.clear(gl.DEPTH_BUFFER_BIT)
        use(s.depth, sun); gl.uniform4fv(slot(gl, s.depth, 'B'), matrices); gl.bindVertexArray(body); gl.drawElements(gl.TRIANGLES, total - clear, gl.UNSIGNED_SHORT, 0)
        clean(s, width, height, frame)
        const lensed = lens(w, h, top), p = s.body, at = (name: string) => slot(gl, p, name)
        gl.activeTexture(gl.TEXTURE0); gl.bindTexture(gl.TEXTURE_2D, s.map); gl.activeTexture(gl.TEXTURE1); gl.bindTexture(gl.TEXTURE_2D, image)
        if (picture) { gl.pixelStorei(gl.UNPACK_PREMULTIPLY_ALPHA_WEBGL, true); gl.texImage2D(gl.TEXTURE_2D, 0, gl.RGBA, gl.RGBA, gl.UNSIGNED_BYTE, picture) }
        if (shape.floor !== undefined && !frame) {
            use(s.floor, lensed); gl.uniformMatrix4fv(slot(gl, s.floor, 'L'), false, sun); gl.uniform1i(slot(gl, s.floor, 'D'), 0); gl.uniform4f(slot(gl, s.floor, 'F'), 0, 0.02, 0.5, 0.34)
            gl.bindVertexArray(floor); gl.disable(gl.CULL_FACE); gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false); gl.drawArrays(gl.TRIANGLE_STRIP, 0, 4); gl.depthMask(true); gl.disable(gl.BLEND); gl.enable(gl.CULL_FACE)
        }
        use(p, lensed); gl.uniform4fv(at('B'), matrices); gl.uniformMatrix4fv(at('L'), false, sun); gl.uniform1i(at('D'), 0); gl.uniform1i(at('I'), 1); gl.uniform1i(at('A'), 1); gl.uniform1i(at('points'), frame ? 1 : 0)
        const rows: number[][] = [[], [], [], [], [], [], []]
        for (const name of mats) {
            const m: Material = { ...(shape.materials[name] ?? { base: '#ff00ff' }), ...look.tint?.[name] }, base = linear(m.base), glow = m.glow ? linear(m.glow) : ([0, 0, 0] as Vec), power = m.power ?? 1
            rows[0].push(...base, m.metal ?? 0); rows[1].push(...(m.to ? linear(m.to) : base), m.rough ?? 0.6); rows[2].push(...(m.y ?? [0, 0]), m.coat ?? 0, m.grain ?? 0.12)
            rows[3].push(glow[0] * power, glow[1] * power, glow[2] * power, power); rows[4].push(...(m.sheen ? linear(m.sheen) : [0, 0, 0]), m.soft ?? 0); rows[5].push(KINDS[m.kind ?? 'plain'], m.dense ?? 0, 0, m.scale ?? 30); rows[6].push(...linear(m.dirt ?? '#1a120c'), m.dirty ?? 0)
        }
        rows.forEach((row, i) => gl.uniform4fv(at('M' + i), row))
        const tone = (name: string, colour: string, power: number) => gl.uniform3fv(at(name), linear(colour).map(v => v * power))
        gl.uniform3fv(at('E'), from); gl.uniform3fv(at('K'), key); tone('KC', view.key[1], view.key[2]); view.rims.forEach(([dir, colour, power], i) => { gl.uniform3fv(at('R' + (i + 1)), unit(dir)); tone('C' + (i + 1), colour, power) })
        tone('S', view.sky, view.fill); tone('G', view.ground, view.fill); gl.uniform1f(at('X'), view.exposure ?? 1); gl.uniform1f(at('T'), look.time ?? 0)
        const q = shape.picture; gl.uniform4f(at('Q'), q?.x ?? 0, q?.y ?? 0, q?.w ?? 1, q?.h ?? 1)
        gl.bindVertexArray(body); gl.drawElements(gl.TRIANGLES, total - clear, gl.UNSIGNED_SHORT, 0)
        if (clear) { gl.enable(gl.BLEND); gl.blendFunc(gl.ONE, gl.ONE_MINUS_SRC_ALPHA); gl.depthMask(false); gl.drawElements(gl.TRIANGLES, clear, gl.UNSIGNED_SHORT, (total - clear) * 2); gl.depthMask(true); gl.disable(gl.BLEND) }
        gl.bindVertexArray(null)
        return s
    }

    // The figure as points: it is drawn three times finer, every point takes the material most of it belongs to and one
    // of the few colours of that material. Lonely points are smoothed out; where one thing hides another a dark line stays.
    const FINE = 3
    type Points = { w: number; h: number; gl: WebGL2RenderingContext; frame: WebGLFramebuffer; raw: Uint8Array; image: ImageData; canvas: HTMLCanvasElement; ctx: Ctx; mat: Int8Array; tone: Int8Array; deep: Uint8Array; ramps: number[][] }
    let small: Points | undefined, taken = false
    const number = (hex: string) => { const v = parseInt(hex.slice(1), 16); return ((255 << 24) | ((v & 255) << 16) | (v & 0xff00) | (v >> 16)) >>> 0 }
    const dotted = (w: number, h: number, look: Look) => {
        const s = open3D(); if (!s || !shape.points || !model) return
        const { gl } = s, W = w * FINE, H = h * FINE, n = w * h
        if (!small || small.w !== w || small.h !== h || small.gl !== gl) {
            const frame = gl.createFramebuffer()!, colour = gl.createRenderbuffer()!, depth = gl.createRenderbuffer()!, canvas = document.createElement('canvas'); canvas.width = w; canvas.height = h
            const ctx = canvas.getContext('2d'); if (!ctx) return
            gl.bindRenderbuffer(gl.RENDERBUFFER, colour); gl.renderbufferStorage(gl.RENDERBUFFER, gl.RGBA8, W, H); gl.bindRenderbuffer(gl.RENDERBUFFER, depth); gl.renderbufferStorage(gl.RENDERBUFFER, gl.DEPTH_COMPONENT24, W, H)
            gl.bindFramebuffer(gl.FRAMEBUFFER, frame); gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.COLOR_ATTACHMENT0, gl.RENDERBUFFER, colour); gl.framebufferRenderbuffer(gl.FRAMEBUFFER, gl.DEPTH_ATTACHMENT, gl.RENDERBUFFER, depth)
            small = { w, h, gl, frame, raw: new Uint8Array(W * H * 4), image: new ImageData(w, h), canvas, ctx, mat: new Int8Array(n), tone: new Int8Array(n), deep: new Uint8Array(n), ramps: model.head.mats.map(name => (shape.points!.ramps[name] ?? ['#ff00ff']).map(number)) }
            taken = false
        }
        const { raw, image, mat, tone, deep, ramps } = small
        // Only some of a pose that has just been drawn: its points are here already.
        if (!look.only || !taken) {
            if (!render(W, H, w, h, 0, look, small.frame)) return
            gl.readPixels(0, 0, W, H, gl.RGBA, gl.UNSIGNED_BYTE, raw); gl.bindFramebuffer(gl.FRAMEBUFFER, null); taken = true
            mat.fill(-1)
            const count = new Uint8Array(ramps.length + 1), light = new Uint16Array(ramps.length + 1), far = new Uint16Array(ramps.length + 1)
            for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
                const at = ((H - 1 - y * FINE) * W + x * FINE) * 4
                // Nearly all of the picture is empty: the middle of a point tells.
                if (!raw[at + 3 + (1 - W) * 4] && !raw[at + 3] && !raw[at + 3 + (2 - 2 * W) * 4]) continue
                let seen = 0, best = 0
                for (let j = 0; j < FINE; j++) for (let i = 0; i < FINE; i++) { const q = at + (i - j * W) * 4; if (!raw[q + 3]) continue; const id = raw[q]; seen++; count[id]++; light[id] += raw[q + 1]; far[id] += raw[q + 2]; if (count[id] > count[best]) best = id }
                if (seen > 4) { const p = y * w + x, steps = ramps[best - 1].length; mat[p] = best - 1; deep[p] = far[best] / count[best]; tone[p] = Math.max(0, Math.min(steps - 1, Math.floor((light[best] / count[best] / 255) * steps * 1.06 + ((x + y) & 1 ? 0.07 : -0.07)))) }
                for (let j = 0; j < FINE; j++) for (let i = 0; i < FINE; i++) { const id = raw[at + (i - j * W) * 4]; count[id] = 0; light[id] = 0; far[id] = 0 }
            }
        }
        const only = look.only && model.head.mats.map(name => look.only!.includes(name)), line = shape.points.outline ? number(shape.points.outline) : 0, out = new Uint32Array(image.data.buffer)
        const kind = (p: number) => (mat[p] >= 0 && (!only || only[mat[p]]) ? mat[p] : -1), near = [0, 0, 0, 0]
        out.fill(0)
        for (let y = 0; y < h; y++) for (let x = 0; x < w; x++) {
            const p = y * w + x, m = kind(p)
            near[0] = x ? p - 1 : p; near[1] = x < w - 1 ? p + 1 : p; near[2] = y ? p - w : p; near[3] = y < h - 1 ? p + w : p
            if (m < 0) { if (line && (kind(near[0]) >= 0 || kind(near[1]) >= 0 || kind(near[2]) >= 0 || kind(near[3]) >= 0)) out[p] = line; continue }
            let k = tone[p], alike = 0, lonely = true, first = -1, hidden = false
            for (const q of near) {
                const other = kind(q)
                if (other === m) { alike++; if (first < 0) first = q; if (tone[q] === k) lonely = false; if (deep[p] - deep[q] > 9) hidden = true }
                // Something else stands in front of this point: its edge throws a line of shadow.
                else if (other >= 0 && deep[p] - deep[q] > 2) hidden = true
            }
            if (alike > 2 && lonely) k = tone[first]
            out[p] = ramps[m][hidden ? Math.max(0, k - 2) : k]
        }
        small.ctx.putImageData(image, 0, 0)
        return small.canvas
    }

    return {
        rig,
        project,
        /** Draws the figure as points; `w` and `h` are counted in points, as is the scale of the view. */
        dots(ctx: Ctx, w: number, h: number, x = 0, y = 0, look: Look = {}) {
            if (broken) return
            try { const image = dotted(w, h, look); if (image) ctx.drawImage(image, x, y) } catch (error) { broken = true; console.warn('Фигура темы не нарисована', error) }
        },
        /** A place or an axis that the maker of the figure has named. */
        mark: (name: string): Vec => model?.head.marks?.[name] ?? [0, 0, 0],
        /** What the figure shows on its face or screen; clean it before drawing. */
        pen,
        /** False until the figure has come; asks for it at the first call. */
        ready() {
            if (!asked) { asked = true; load(shape.model).then(m => { model = m; arrivals.forEach(call => call()) }, () => {}) }
            return !!model && !broken && !!open3D()
        },
        /** Starts a pose from the rest. */
        rest() { local.clear(); world.clear(); fixed.clear(); taken = false },
        /** Draws the figure; `w` and `h` are the size of the drawing, `k` is how many real pixels are in one of its own. */
        draw(ctx: Ctx, w: number, h: number, k: number, top: number, look: Look = {}) {
            if (broken) return
            try {
                const dense = k < 1.6 ? 2 : 1.25, W = Math.round(w * k * dense), H = Math.round(h * k * dense), s = render(W, H, w, h, top, look)
                if (!s) return
                ctx.imageSmoothingEnabled = true; ctx.imageSmoothingQuality = 'high'
                ctx.drawImage(s.canvas, 0, 0, W, H, 0, top, w, h)
            } catch (error) { broken = true; console.warn('Фигура темы не нарисована', error) }
        },
    }
}
