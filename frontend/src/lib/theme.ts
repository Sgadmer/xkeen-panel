import { useSyncExternalStore } from 'react'
import { flushSync } from 'react-dom'

export type Theme = {
    id: string
    name: string
    hint: string
    /** False only for themes with dark text on a light page. */
    dark: boolean
    /** Colour of the browser's own bar around the page. */
    bar: string
    /** The refracting glass of the menu; other themes draw the menu themselves. */
    lens?: boolean
    /** How many small moving pieces the page background has. */
    pieces?: number
}

export const THEMES: Theme[] = [
    { id: 'classic', name: 'Обычная', hint: 'Тёмно-фиолетовая, со стеклянным меню', dark: true, bar: '#07061a', lens: true },
    { id: 'cyberpunk', name: 'Киберпанк', hint: 'Неон, срезанные углы, ночной город', dark: true, bar: '#07080f', pieces: 14 },
    { id: 'steampunk', name: 'Стимпанк', hint: 'Латунь, заклёпки и шестерёнки', dark: true, bar: '#17100a', pieces: 6 },
    { id: 'steel', name: 'Сталь', hint: 'Шлифованный металл, болты и искры', dark: true, bar: '#14171a', pieces: 12 },
    { id: 'princess', name: 'Принцесса', hint: 'Единорог, радуга и блёстки', dark: false, bar: '#ffd9ef', pieces: 18 },
    { id: 'matte', name: 'Тёмная матовая', hint: 'Спокойный графит без бликов', dark: true, bar: '#141414' },
    { id: 'glossy', name: 'Тёмная глянцевая', hint: 'Чёрный лак, блики и свечение', dark: true, bar: '#000000', pieces: 3 },
    { id: 'light', name: 'Светлая', hint: 'Белые карточки, мягкие тени', dark: false, bar: '#f2f2f7' },
    { id: 'skyrim', name: 'Skyrim', hint: 'Северное сияние, снег и руны', dark: true, bar: '#0b0e12', pieces: 26 },
    { id: 'pixel', name: 'Пиксельная', hint: 'Как в старых играх, с сердечком', dark: true, bar: '#000000', pieces: 16 },
]

const THEME_KEY = 'xkeen-theme'
const EFFECTS_KEY = 'xkeen-theme-effects'
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')

type Look = { theme: Theme; effects: boolean }

const listeners = new Set<() => void>()
let look = read()

// The choice belongs to the device: it needs no sign-in, so the login page
// looks the same, and a phone can differ from a computer.
function read(): Look {
    let id: string | null = null
    let effects = true
    try {
        id = localStorage.getItem(THEME_KEY)
        effects = localStorage.getItem(EFFECTS_KEY) !== 'off'
    } catch {
        // Storage is closed in some private windows: the usual look stays.
    }
    return { theme: THEMES.find(theme => theme.id === id) ?? THEMES[0], effects }
}

function paint() {
    const root = document.documentElement
    root.dataset.theme = look.theme.id
    root.dataset.effects = look.effects && !reducedMotion.matches ? 'on' : 'off'
    root.classList.toggle('dark', look.theme.dark)
    document.querySelector('meta[name="theme-color"]')?.setAttribute('content', look.theme.bar)
}

function change(next: Look, key: string, value: string) {
    try {
        localStorage.setItem(key, value)
    } catch {
        // The look still changes until the page is closed.
    }
    const apply = () => {
        look = next
        paint()
        flushSync(() => listeners.forEach(notify => notify()))
    }
    if (next.effects && !reducedMotion.matches && document.startViewTransition) document.startViewTransition(apply)
    else apply()
}

export const setTheme = (theme: Theme) => change({ ...look, theme }, THEME_KEY, theme.id)
export const setEffects = (effects: boolean) => change({ ...look, effects }, EFFECTS_KEY, effects ? 'on' : 'off')

/** Called once, before the first render. */
export function startTheme() {
    paint()
    reducedMotion.addEventListener('change', paint)
    window.addEventListener('storage', event => {
        if (event.key !== null && event.key !== THEME_KEY && event.key !== EFFECTS_KEY) return
        look = read()
        paint()
        listeners.forEach(notify => notify())
    })
}

function subscribe(notify: () => void) {
    listeners.add(notify)
    return () => void listeners.delete(notify)
}

export const useLook = () => useSyncExternalStore(subscribe, () => look)
