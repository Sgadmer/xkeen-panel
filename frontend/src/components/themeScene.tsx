import { createContext, useContext, useEffect, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { createPortal } from 'react-dom'
import type { Overview } from '@/components/connectionRows'
import type { RouterSample } from '@/components/routerMetrics'
import { api } from '@/lib/api'
import { countryFlag, nameEmblem, NO_COUNTRY, type Tone } from '@/lib/format'
import { useLook } from '@/lib/theme'
import { cn } from '@/lib/utils'
import { arrivals, FLAG_FONT, type Burst, type Info, type Layer, type Scene, type Stop } from '@/themes/scenes/kit'
import type { DevicesResponse, Status } from '@/types'

type Stage = { scene?: Scene; info?: Omit<Info, 'w' | 'h'> }

const StageContext = createContext<Stage>({})

const WIDE = '(min-width: 64rem)'

function useWide() {
    const [wide, setWide] = useState(() => matchMedia(WIDE).matches)
    useEffect(() => {
        const query = matchMedia(WIDE)
        const update = () => setWide(query.matches)
        query.addEventListener('change', update)
        return () => query.removeEventListener('change', update)
    }, [])
    return wide
}

// The scene of a theme is a separate file, fetched only by those who chose it.
// Without it (an old page after an update, no network) the theme stays plain.
function useScene() {
    const { theme } = useLook()
    const [loaded, setLoaded] = useState<{ id: string; scene: Scene }>()
    useEffect(() => {
        if (!theme.scene) return
        let current = true
        theme.scene().then(module => current && setLoaded({ id: theme.id, scene: module.default() }), () => {})
        return () => { current = false }
    }, [theme])
    return loaded?.id === theme.id ? loaded.scene : undefined
}

function useHour() {
    const read = () => { const now = new Date(); return now.getHours() + now.getMinutes() / 60 }
    const [hour, setHour] = useState(read)
    useEffect(() => {
        const timer = setInterval(() => setHour(read()), 5 * 60_000)
        return () => clearInterval(timer)
    }, [])
    return hour
}

// Where an element ends in the layout. Its box on the screen would not do: a page slides in as it appears.
function footOf(element: HTMLElement) {
    let foot = element.offsetHeight
    for (let at: HTMLElement | null = element; at; at = at.offsetParent as HTMLElement | null) foot += at.offsetTop
    return foot
}

// Where the title ends and the column of blocks stands, in page coordinates.
function useGround(key: string, active: boolean) {
    const [ground, setGround] = useState(() => { const half = Math.min(innerWidth - 32, 960) / 2; return { left: innerWidth / 2 - half, right: innerWidth / 2 + half, base: Math.min(300, innerHeight * 0.36) } })
    useLayoutEffect(() => {
        if (!active) return
        const main = document.querySelector('main')
        if (!main) return
        let head: HTMLElement | undefined
        const measure = () => {
            if (!main.isConnected) return
            const box = main.getBoundingClientRect()
            const style = getComputedStyle(main)
            const shown = [...main.querySelectorAll<HTMLElement>('.page-head')].find(element => element.offsetHeight > 0)
            // On a short page the title can grow or shrink while the column keeps its height.
            if (shown && shown !== head) observer.observe(shown)
            head = shown
            const base = head ? footOf(head) + parseFloat(getComputedStyle(head).marginBottom) : footOf(main) - main.offsetHeight + 160
            const next = { left: Math.round(box.left + parseFloat(style.paddingLeft)), right: Math.round(box.right - parseFloat(style.paddingRight)), base: Math.round(base) }
            setGround(old => (old.left === next.left && old.right === next.right && old.base === next.base ? old : next))
        }
        const observer = new ResizeObserver(measure)
        measure()
        observer.observe(main)
        return () => observer.disconnect()
    }, [key, active])
    return ground
}

type RouterLoad = { system?: RouterSample; history?: RouterSample[] }

// The same line the diagnostics page shows first.
function speed(sample: RouterSample | undefined, line: string | undefined) {
    const interval = sample?.wan?.find(item => item.interface === line)
    return interval?.seconds ? { down: (interval.rx_bytes * 8) / interval.seconds / 1e6, up: (interval.tx_bytes * 8) / interval.seconds / 1e6 } : { down: -1, up: -1 }
}

/** Gives the scene of the chosen theme the page and the state it should show.
    On a phone it only reads what the pages have already asked the router for.
    On a wide screen the instrument in the side menu asks for its own figures:
    the load four times a minute, the server and the devices once a minute. */
export function StageProvider({ section, pathname, status, tone, quiet, children }: {
    section: number
    pathname: string
    status?: Status
    tone: Tone
    /** Nobody has signed in: ask for nothing. */
    quiet?: boolean
    children: ReactNode
}) {
    const { moves } = useLook()
    const scene = useScene()
    const wide = useWide()
    const hour = useHour()
    const ground = useGround(pathname + (scene ? 1 : 0), !!scene && !quiet)
    const asks = !!scene && wide && !quiet
    const minute = { enabled: asks, staleTime: 55_000, refetchInterval: 60_000, refetchIntervalInBackground: false, retry: false }
    // While the home page is open, its own answer is enough. The one asked for here never makes the router connect past the core.
    const home = useQuery<Overview>({ queryKey: ['overview'], enabled: false })
    const elsewhere = useQuery({ queryKey: ['overview', 'menu'], queryFn: () => api.get<Overview>('/api/overview'), ...minute, enabled: asks && pathname !== '/' })
    const overview = (elsewhere.dataUpdatedAt > home.dataUpdatedAt ? elsewhere : home).data
    const devices = useQuery({ queryKey: ['devices'], queryFn: () => api.get<DevicesResponse>('/api/devices'), ...minute }).data
    const report = useQuery({
        queryKey: ['router-load'],
        queryFn: () => api.get<RouterLoad>('/api/diagnostics?connections=0'),
        enabled: asks,
        refetchInterval: 15_000,
        refetchIntervalInBackground: false,
        retry: false,
    }).data
    const load = report?.system

    // The character and the header show the way of unrecognized traffic, as the home page tells it: through the main server,
    // or through the server for the proxy and the proxy. A proxy that only some cards use is not on this way.
    const proxy = overview?.default_proxied ? overview.proxy : undefined
    const server = (proxy && overview?.proxy_server) || overview?.main
    const code = server?.country ?? ''
    const ping = server?.check.ms || status?.latency_ms || 0
    const online = devices ? devices.devices.filter(device => device.active).length : -1
    const cpu = load?.cpu_percent ?? -1
    const ram = load?.ram_total_kib ? ((load.ram_used_kib ?? 0) * 100) / load.ram_total_kib : -1
    const temp = load?.temperature_c ?? -1
    const flag = (code !== NO_COUNTRY && code !== 'XP' && countryFlag(code)) || nameEmblem(server?.name, server?.source)
    const { road, gap } = useMemo(() => {
        const land = (code?: string) => (code && code !== NO_COUNTRY && code !== 'XP' ? countryFlag(code) : '')
        const road: Stop[] = [{ kind: 'home', flag: '' }, { kind: 'vpn', flag }, ...(proxy ? [{ kind: 'proxy' as const, flag: land(proxy.label?.country_code) }] : []), { kind: 'net', flag: '' }]
        const lost = tone === 'bad' || server?.check.state === 'bad' ? 1 : proxy?.via.state === 'bad' ? 2 : -1
        return { road, gap: lost }
    }, [proxy, server, flag, tone])
    const traffic = useMemo(() => {
        const line = report?.system?.wan?.[0]?.interface
        return { ...speed(report?.system, line), flow: (report?.history ?? []).slice(-96).map(sample => speed(sample, line).down) }
    }, [report])

    const stage = useMemo<Stage>(() => ({
        scene,
        info: scene && {
            ...ground, phone: !wide, page: Math.max(0, section), tone, road, gap, flag, code: code === NO_COUNTRY || code === 'XP' ? '' : code, ping: ping > 0 ? ping : 0,
            cpu, ram, temp, ...traffic, online, hour, quiet: !!quiet, still: !moves,
        },
    }), [scene, ground, wide, section, tone, road, gap, flag, code, ping, cpu, ram, temp, traffic, online, hour, quiet, moves])

    return <StageContext.Provider value={stage}>{children}</StageContext.Provider>
}

export const useStage = () => useContext(StageContext)

// Runs one layer: draws only what can be seen, no faster than the layer asks,
// and not at all in a hidden tab or when nothing moves.
function SceneCanvas({ layer, info, className, style }: { layer: Layer; info: Omit<Info, 'w' | 'h'>; className?: string; style?: CSSProperties }) {
    const canvas = useRef<HTMLCanvasElement>(null)
    const wake = useRef<(next: Omit<Info, 'w' | 'h'>) => void>(() => {})
    const latest = useRef(info)
    latest.current = info

    useEffect(() => {
        const element = canvas.current
        const ctx = element?.getContext('2d')
        if (!element || !ctx) return
        let frame = 0, last = 0, seen = true, moving = true, gone = false
        let page = latest.current.page
        let current: Info = { ...latest.current, w: 0, h: 0 }
        const born = performance.now()
        let turned = born - 60_000

        const paint = (now: number) => {
            frame = 0
            if (!current.w || !current.h || !seen || document.hidden) return
            // While the scene moves on to another section every frame counts.
            if (now - last >= 1000 / (now - turned < 500 ? 60 : layer.fps) - 3 || current.still) {
                last = now
                ctx.setTransform(1, 0, 0, 1, 0, 0)
                ctx.clearRect(0, 0, element.width, element.height)
                try {
                    moving = layer.draw(ctx, current, current.still ? 7.3 : (now - born) / 1000, current.still ? 60 : (now - turned) / 1000) !== false && !current.still
                } catch (error) {
                    // A picture must never get in the way of the panel: it stops, the page stays.
                    console.warn('Сцена темы остановлена', error)
                    return
                }
            }
            if (moving) frame = requestAnimationFrame(paint)
        }
        // Fonts may arrive after the canvas has left the page: nothing starts then.
        const start = () => { if (gone) return; moving = true; last = 0; if (!frame) frame = requestAnimationFrame(paint) }
        const resize = () => {
            const box = element.getBoundingClientRect()
            const sized: Info = { ...current, w: Math.round(box.width), h: Math.round(box.height) }
            const scale = layer.scale?.(sized) ?? Math.min(devicePixelRatio || 1, 2)
            const width = Math.max(1, Math.round(sized.w * scale)), height = Math.max(1, Math.round(sized.h * scale))
            const emptied = element.width !== width || element.height !== height
            if (element.width !== width) element.width = width
            if (element.height !== height) element.height = height
            current = sized
            start()
            // A canvas loses its picture with its size. The next frame would be too late: this one would show it empty.
            if (emptied) { cancelAnimationFrame(frame); paint(performance.now()) }
        }
        wake.current = next => {
            if (next.page !== page) { page = next.page; turned = performance.now() }
            const flag = next.flag !== current.flag
            current = { ...next, w: current.w, h: current.h }
            if (flag && next.flag) void document.fonts.load(`20px ${FLAG_FONT}`, next.flag).then(start, () => {})
            start()
        }

        const size = new ResizeObserver(resize)
        size.observe(element)
        const sight = new IntersectionObserver(([entry]) => { seen = entry.isIntersecting; if (seen) start() }, { rootMargin: '80px' })
        sight.observe(element)
        const visibility = () => { if (!document.hidden) start() }
        document.addEventListener('visibilitychange', visibility)
        if (current.flag) void document.fonts.load(`20px ${FLAG_FONT}`, current.flag).then(start, () => {})
        document.fonts.addEventListener('loadingdone', start)
        arrivals.add(start)
        return () => {
            gone = true
            arrivals.delete(start)
            document.fonts.removeEventListener('loadingdone', start)
            cancelAnimationFrame(frame)
            size.disconnect()
            sight.disconnect()
            document.removeEventListener('visibilitychange', visibility)
            wake.current = () => {}
        }
    }, [layer])

    useEffect(() => wake.current(info), [info])

    return <canvas ref={canvas} aria-hidden className={cn('pointer-events-none', className)} style={style} />
}

// Light follows the mouse over polished plates: the stylesheet reads --px and --py.
function Shine() {
    useEffect(() => {
        const root = document.documentElement
        let frame = 0
        const move = (event: PointerEvent) => {
            if (event.pointerType !== 'mouse' || frame) return
            frame = requestAnimationFrame(() => {
                frame = 0
                root.style.setProperty('--px', event.clientX + 'px')
                root.style.setProperty('--py', event.clientY + 'px')
            })
        }
        window.addEventListener('pointermove', move, { passive: true })
        return () => {
            cancelAnimationFrame(frame)
            window.removeEventListener('pointermove', move)
            root.style.removeProperty('--px')
            root.style.removeProperty('--py')
        }
    }, [])
    return null
}

type Speck = { x: number; y: number; vx: number; vy: number; born: number; size: number; colour: string }

// Stardust behind the pointer and a burst of it under a tap. Runs only while specks are in the air.
function Dust() {
    const canvas = useRef<HTMLCanvasElement>(null)
    useEffect(() => {
        const element = canvas.current, ctx = element?.getContext('2d')
        if (!element || !ctx) return
        const colours = ['#ff7eb0', '#ffae7e', '#ffd23c', '#7ed89a', '#6cb8ff', '#b48cff']
        let specks: Speck[] = [], frame = 0, lastX = 0, lastY = 0
        const size = () => { element.width = innerWidth; element.height = innerHeight }
        const paint = (now: number) => {
            ctx.clearRect(0, 0, element.width, element.height)
            specks = specks.filter(speck => now - speck.born < 900)
            for (const speck of specks) {
                const age = (now - speck.born) / 900, x = speck.x + speck.vx * age, y = speck.y + speck.vy * age + 46 * age * age, r = speck.size * (1 - age)
                ctx.globalAlpha = 1 - age
                ctx.fillStyle = speck.colour
                ctx.beginPath()
                for (let i = 0; i < 8; i++) { const a = (i / 8) * Math.PI * 2 + age * 3, d = i % 2 ? r * 0.3 : r; ctx.lineTo(x + Math.cos(a) * d, y + Math.sin(a) * d) }
                ctx.fill()
            }
            frame = specks.length ? requestAnimationFrame(paint) : 0
        }
        const add = (x: number, y: number, count: number, force: number) => {
            for (let i = 0; i < count && specks.length < 140; i++) {
                const a = Math.random() * Math.PI * 2, v = Math.random() * force
                specks.push({ x, y, vx: Math.cos(a) * v, vy: Math.sin(a) * v, born: performance.now(), size: 4 + Math.random() * 6, colour: colours[Math.floor(Math.random() * colours.length)] })
            }
            if (!frame) frame = requestAnimationFrame(paint)
        }
        const move = (event: PointerEvent) => {
            if (event.pointerType !== 'mouse' || Math.hypot(event.clientX - lastX, event.clientY - lastY) < 16) return
            lastX = event.clientX; lastY = event.clientY
            add(lastX, lastY, 1, 26)
        }
        const press = (event: PointerEvent) => add(event.clientX, event.clientY, 14, 90)
        size()
        window.addEventListener('resize', size)
        window.addEventListener('pointermove', move, { passive: true })
        window.addEventListener('pointerdown', press, { passive: true })
        return () => {
            cancelAnimationFrame(frame)
            window.removeEventListener('resize', size)
            window.removeEventListener('pointermove', move)
            window.removeEventListener('pointerdown', press)
        }
    }, [])
    return <canvas ref={canvas} aria-hidden className='pointer-events-none fixed inset-0 z-[60]' />
}

type Thing = { x: number; y: number; born: number; n: number }
type Put = (x: number, y: number, colour: string, size?: number) => void
const LIKE = ['....aa...', '...aaa...', '...aa....', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', 'bbaaaaaaa', 'bbaaaaaa.', '..aaaaa..']
const FLAKE = ['..#..', '#.#.#', '.###.', '#.#.#', '..#..']
const EMBERS = ['#fff4c4', '#ffcf5a', '#ff9a3c', '#e4502a']

/** What flies from a pressed button, in points of three pixels: how many, one after how much time,
    how long each lives, and where its points are at an age from 0 to 1. */
const BURSTS: Record<Burst, { count: number; gap: number; life: number; draw: (put: Put, thing: Thing, age: number) => void }> = {
    // Three thumbs go up.
    likes: { count: 3, gap: 110, life: 1000, draw: (put, { x, y, n }, age) => LIKE.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark !== '.') put(x + (n - 1) * age * 26 - 13 + dx * 3, y - 18 - age * 58 + dy * 3, mark === 'a' ? '#ffc53c' : '#8ff0d0') })) },
    // Rings run out, as if something heavy had fallen.
    waves: { count: 3, gap: 130, life: 700, draw: (put, { x, y, n }, age) => { const far = 8 + age * (64 - n * 12), points = Math.round(far * 1.5); for (let i = 0; i < points; i++) { const a = (i / points) * Math.PI * 2; put(x + Math.cos(a) * far, y + Math.sin(a) * far * 0.62, n ? '#ffb458' : '#fff4d4') } } },
    // Flakes of snow fly up and sail down.
    flakes: { count: 8, gap: 26, life: 1150, draw: (put, { x, y, n }, age) => { const a = (n / 8) * Math.PI * 2 + 0.5, far = 1 - (1 - age) ** 2, cx = x + Math.cos(a) * far * (34 + (n % 3) * 14) + Math.sin(age * 7 + n) * 4, cy = y + Math.sin(a) * far * 30 - Math.sin(age * 2.2) * 24 + age * age * 44; if (n % 2) put(cx, cy, '#ffffff'); else FLAKE.forEach((row, dy) => [...row].forEach((mark, dx) => { if (mark === '#') put(cx + (dx - 2) * 3, cy + (dy - 2) * 3, n % 4 ? '#ffffff' : '#ffd66e') })) } },
    // Sparks of a fire.
    sparks: { count: 12, gap: 18, life: 900, draw: (put, { x, y, n }, age) => put(x + Math.sin(n * 2.4) * (8 + age * 34) + Math.sin(age * 9 + n) * 4, y - 6 - age * (44 + (n % 4) * 16), EMBERS[Math.min(3, Math.floor(age * 4.6))], age < 0.4 && n % 3 === 0 ? 6 : 3) },
}

function Flying({ kind }: { kind: Burst }) {
    const canvas = useRef<HTMLCanvasElement>(null)
    useEffect(() => {
        const element = canvas.current, ctx = element?.getContext('2d')
        if (!element || !ctx) return
        const { count, gap, life, draw } = BURSTS[kind]
        let things: Thing[] = [], frame = 0
        const size = () => { element.width = innerWidth; element.height = innerHeight }
        const put: Put = (x, y, colour, wide = 3) => { ctx.fillStyle = colour; ctx.fillRect(Math.round(x / 3) * 3, Math.round(y / 3) * 3, wide, wide) }
        const paint = (now: number) => {
            ctx.clearRect(0, 0, element.width, element.height)
            things = things.filter(thing => now - thing.born < life)
            for (const thing of things) {
                const age = (now - thing.born) / life
                if (age < 0) continue
                ctx.globalAlpha = Math.min(1, (1 - age) * 2.4)
                draw(put, thing, age)
            }
            frame = things.length ? requestAnimationFrame(paint) : 0
        }
        const press = (event: PointerEvent) => {
            if (!(event.target instanceof Element) || !event.target.closest('button, a, [role=switch]')) return
            for (let n = 0; n < count; n++) things.push({ x: event.clientX, y: event.clientY, born: performance.now() + n * gap, n })
            things = things.slice(-count * 4)
            if (!frame) frame = requestAnimationFrame(paint)
        }
        size()
        window.addEventListener('resize', size)
        window.addEventListener('pointerdown', press, { passive: true })
        return () => {
            cancelAnimationFrame(frame)
            window.removeEventListener('resize', size)
            window.removeEventListener('pointerdown', press)
        }
    }, [kind])
    return <canvas ref={canvas} aria-hidden className='pointer-events-none fixed inset-0 z-[60]' />
}

/** The world behind the pages. */
export function SceneBackdrop() {
    const { scene, info } = useStage()
    const tileKey = info ? [info.page, info.phone, info.tone, Math.floor(info.hour)].join() : ''
    const [tile, setTile] = useState<{ image: string; size: number }>()
    useEffect(() => {
        if (!scene?.tile || !info) return setTile(undefined)
        const { image, size } = scene.tile({ ...info, w: innerWidth, h: innerHeight })
        setTile({ image: `url(${image.toDataURL()})`, size })
        // The key names everything a tile depends on.
    }, [scene, tileKey])

    if (!scene || !info) return null
    return <>
        {/* As tall as the screen with the address bar hidden: the picture stays put when a phone hides it. */}
        {scene.back && <SceneCanvas layer={scene.back} info={info} className='fixed inset-x-0 top-0 -z-10 h-lvh w-full' />}
        <div aria-hidden data-slot='world' className='pointer-events-none absolute inset-0 -z-10 overflow-hidden'>
            {tile && <div data-slot='world-tile' className='absolute inset-x-0 bottom-0' style={{ top: info.base - (scene.lap ?? 0), backgroundImage: tile.image, backgroundSize: tile.size }} />}
            {scene.bottom && <SceneCanvas layer={scene.bottom} info={info} className='absolute inset-x-0 bottom-0 w-full' style={{ height: scene.bottom.height }} />}
            {scene.top && <SceneCanvas layer={scene.top} info={info} className='absolute inset-x-0 top-0 w-full' style={{ height: info.base + scene.top.extra }} />}
        </div>
        {scene.air && <SceneCanvas layer={scene.air} info={info} className='fixed inset-x-0 top-0 -z-10 h-lvh w-full' />}
        {!info.still && scene.pointer === 'shine' && <Shine />}
        {!info.still && scene.pointer === 'dust' && createPortal(<Dust />, document.body)}
        {!info.still && scene.pointer && scene.pointer in BURSTS && createPortal(<Flying kind={scene.pointer as Burst} />, document.body)}
    </>
}

const tenths = new Intl.NumberFormat('ru', { maximumFractionDigits: 1 })
const figure = { format: (value: number) => tenths.format(value < 10 ? value : Math.round(value)) }

/** Fills the empty foot of the side menu: a character of the theme shows the server,
    the way out and the speed one after another, and answers when a section opens. */
export function SceneInstrument() {
    const { scene, info: stage } = useStage()
    const { menu } = useLook()
    const info = useMemo(() => stage && { ...stage, still: stage.still || !menu }, [stage, menu])
    if (!scene || !info) return <div className='flex-1' />
    const load: [string, number, string][] = [['Процессор', info.cpu, '%'], ['Память', info.ram, '%'], ['Температура', info.temp, '°']]
    const speeds = info.down < 0 ? '—' : `↓ ${figure.format(info.down)} ↑ ${figure.format(info.up)} Мбит/с`
    return <div data-slot='instrument' className='flex min-h-0 flex-1 flex-col justify-end overflow-hidden pt-4'>
        {scene.dial && <SceneCanvas layer={scene.dial} info={info} className='min-h-0 w-full' style={{ height: scene.dial.height }} />}
        <dl className='shrink-0'>
            {load.map(([name, value, unit]) => <div key={name} style={{ '--v': Math.max(0, Math.min(100, value)) / 100 } as CSSProperties}>
                <dt>{name}</dt>
                <dd>{value < 0 ? '—' : Math.round(value) + unit}</dd>
                <i aria-hidden />
            </div>)}
            <div><dt>Интернет</dt><dd className='whitespace-nowrap'>{speeds}</dd></div>
            <div><dt>В сети</dt><dd>{info.online < 0 ? '—' : info.online}</dd></div>
        </dl>
    </div>
}
