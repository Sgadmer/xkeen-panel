import { useSyncExternalStore } from 'react'
import { flushSync } from 'react-dom'
import type { Scene } from '@/themes/scenes/kit'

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
    /** The living picture behind the pages, a file of its own. */
    scene?: () => Promise<{ default: () => Scene }>
}

export const THEMES: Theme[] = [
    { id: 'classic', name: 'Обычная', hint: 'Тёмно-фиолетовая, со стеклянным меню', dark: true, bar: '#07061a', lens: true },
    { id: 'cyberpunk', name: 'Киберпанк', hint: 'Дождливая улица и голограммы', dark: true, bar: '#07060f', scene: () => import('@/themes/scenes/cyberpunk') },
    { id: 'steampunk', name: 'Стимпанк', hint: 'Мастерская дирижабля с приборами', dark: true, bar: '#2c1710', scene: () => import('@/themes/scenes/steampunk') },
    { id: 'steel', name: 'Сталь', hint: 'Литейный цех, всё ещё горячий', dark: true, bar: '#0a0d10', scene: () => import('@/themes/scenes/steel') },
    { id: 'princess', name: 'Принцесса', hint: 'Единорог скачет по радуге в замок', dark: false, bar: '#ffd9ef', scene: () => import('@/themes/scenes/princess') },
    { id: 'matte', name: 'Тёмная матовая', hint: 'Прибор с ручкой, лампами и гнёздами', dark: true, bar: '#1c1c1b', scene: () => import('@/themes/scenes/matte') },
    { id: 'glossy', name: 'Тёмная глянцевая', hint: 'Чёрное зеркало с лентой света', dark: true, bar: '#000000', scene: () => import('@/themes/scenes/glossy') },
    { id: 'light', name: 'Светлая', hint: 'Утреннее солнце и тени листьев', dark: false, bar: '#f7f5f0', scene: () => import('@/themes/scenes/light') },
    { id: 'skyrim', name: 'Skyrim', hint: 'Разделы стали созвездиями', dark: true, bar: '#05080c', scene: () => import('@/themes/scenes/skyrim') },
    { id: 'pixel', name: 'Пиксельная', hint: 'Крот возит письма по тоннелю', dark: true, bar: '#000000', scene: () => import('@/themes/scenes/pixel') },
]

const THEME_KEY = 'xkeen-theme'
const EFFECTS_KEY = 'xkeen-theme-effects'
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')

type Look = {
    theme: Theme
    /** The switch on the settings page. */
    effects: boolean
    /** Whether anything moves: the switch, unless the system asks for less motion. */
    moves: boolean
}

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
    return { theme: THEMES.find(theme => theme.id === id) ?? THEMES[0], effects, moves: effects && !reducedMotion.matches }
}

function paint() {
    const root = document.documentElement
    root.dataset.theme = look.theme.id
    root.dataset.effects = look.moves ? 'on' : 'off'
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
    if (next.moves && document.startViewTransition) document.startViewTransition(apply)
    else apply()
}

export const setTheme = (theme: Theme) => change({ ...look, theme }, THEME_KEY, theme.id)
export const setEffects = (effects: boolean) => change({ ...look, effects, moves: effects && !reducedMotion.matches }, EFFECTS_KEY, effects ? 'on' : 'off')

/** Called once, before the first render. */
export function startTheme() {
    const refresh = () => {
        look = read()
        paint()
        listeners.forEach(notify => notify())
    }
    paint()
    reducedMotion.addEventListener('change', refresh)
    window.addEventListener('storage', event => {
        if (event.key === null || event.key === THEME_KEY || event.key === EFFECTS_KEY) refresh()
    })
}

function subscribe(notify: () => void) {
    listeners.add(notify)
    return () => void listeners.delete(notify)
}

export const useLook = () => useSyncExternalStore(subscribe, () => look)
