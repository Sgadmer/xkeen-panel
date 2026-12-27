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
    /** The refracting glass of the menu; themes with a scene draw the menu themselves. */
    lens?: boolean
    /** The living picture behind the pages, a file of its own. */
    scene?: () => Promise<{ default: () => Scene }>
    /** Everything is made of points, as in old games: src/themes/points.css. */
    points?: boolean
    /** A theme for a part of the year. */
    season?: boolean
}

export const THEMES: Theme[] = [
    { id: 'classic', name: 'Обычная', hint: 'Тёмно-фиолетовая, со стеклянным меню', dark: true, bar: '#07061a', lens: true },
    // The usual look in the colours of editor themes: src/themes/plain.css.
    { id: 'twitch', name: 'Twitch Dark', hint: 'Почти чёрная с фирменным фиолетовым', dark: true, bar: '#0e0e10', lens: true },
    { id: 'darcula', name: 'Darcula', hint: 'Классическая серая тема WebStorm', dark: true, bar: '#3c3f41', lens: true },
    { id: 'onedark', name: 'One Dark', hint: 'Серо-синяя с голубым', dark: true, bar: '#1a1d22', lens: true },
    { id: 'dracula', name: 'Dracula', hint: 'Сине-серая с сиреневым', dark: true, bar: '#1e1f29', lens: true },
    { id: 'material', name: 'Material Oceanic', hint: 'Тёмно-бирюзовая', dark: true, bar: '#1a2327', lens: true },
    { id: 'monokai', name: 'Monokai Pro', hint: 'Тёплая тёмная с жёлтым', dark: true, bar: '#19181a', lens: true },
    { id: 'solarized', name: 'Solarized Light', hint: 'Светлая, цвета старой бумаги', dark: false, bar: '#e5dcc2', lens: true },
    { id: 'catppuccin', name: 'Catppuccin', hint: 'Тёмная с мягкой пастелью', dark: true, bar: '#11111b', lens: true },
    { id: 'nord', name: 'Nord', hint: 'Холодная северная синева', dark: true, bar: '#242933', lens: true },
    { id: 'gruvbox', name: 'Gruvbox', hint: 'Тёплая ретро, охра и оранжевый', dark: true, bar: '#1a1c1d', lens: true },
    // The mood of some comes from games: cyberpunk from Cyberpunk 2077, skyrim from the night menus of Skyrim,
    // pixel from Undertale, pass from Death Stranding, space from Interstellar and Outer Wilds, blizzard from
    // Frostpunk and The Long Dark. Every picture and character is drawn for this panel.
    { id: 'cyberpunk', name: 'Киберпанк', hint: 'Дождливая улица и голограммы', dark: true, bar: '#07060f', scene: () => import('@/themes/scenes/cyberpunk') },
    { id: 'steampunk', name: 'Стимпанк', hint: 'Мастерская, приборы и шестерни', dark: true, bar: '#2c1710', scene: () => import('@/themes/scenes/steampunk') },
    { id: 'steel', name: 'Сталь', hint: 'Литейный цех и расплавленный металл', dark: true, bar: '#0a0d10', scene: () => import('@/themes/scenes/steel') },
    { id: 'princess', name: 'Принцесса', hint: 'Единорог, радуга и замок', dark: false, bar: '#ffd9ef', scene: () => import('@/themes/scenes/princess') },
    { id: 'matte', name: 'Тёмная матовая', hint: 'Прибор с ручкой, лампами и гнёздами', dark: true, bar: '#1c1c1b', scene: () => import('@/themes/scenes/matte') },
    { id: 'glossy', name: 'Тёмная глянцевая', hint: 'Чёрное зеркало с лентой света', dark: true, bar: '#000000', scene: () => import('@/themes/scenes/glossy') },
    { id: 'light', name: 'Светлая', hint: 'Утреннее солнце и тени листьев', dark: false, bar: '#f7f5f0', scene: () => import('@/themes/scenes/light') },
    { id: 'skyrim', name: 'Север', hint: 'Ночное небо и созвездия', dark: true, bar: '#05080c', scene: () => import('@/themes/scenes/skyrim') },
    { id: 'pixel', name: 'Магическая', hint: 'Волшебник и подземный мир из пикселей', dark: true, bar: '#000000', points: true, scene: () => import('@/themes/scenes/pixel') },
    { id: 'pass', name: 'Дальний перевал', hint: 'Горы, дождь и дорога, которую строят', dark: true, bar: '#1a1830', points: true, scene: () => import('@/themes/scenes/pass') },
    { id: 'space', name: 'Космос', hint: 'Чёрная дыра, звёзды и маленькие планеты', dark: true, bar: '#05060f', points: true, scene: () => import('@/themes/scenes/space') },
    { id: 'blizzard', name: 'Метель', hint: 'Снежная буря, фонарь и путь к теплу', dark: true, bar: '#101a28', points: true, scene: () => import('@/themes/scenes/blizzard') },
    { id: 'holiday', name: 'Зимний праздник', hint: 'Снеговик, гирлянды и сани над городком', dark: true, bar: '#141c50', points: true, season: true, scene: () => import('@/themes/scenes/holiday') },
]

export const SECTIONS = [
    { title: 'Цветовые', themes: THEMES.filter(theme => !theme.scene) },
    { title: 'Анимированные', themes: THEMES.filter(theme => theme.scene && !theme.season) },
    { title: 'Сезонные', themes: THEMES.filter(theme => theme.season) },
].filter(section => section.themes.length)

const THEME_KEY = 'xkeen-theme'
const EFFECTS_KEY = 'xkeen-theme-effects'
const MENU_KEY = 'xkeen-theme-menu'
const reducedMotion = window.matchMedia('(prefers-reduced-motion: reduce)')

type Look = {
    theme: Theme
    /** The switch on the settings page. */
    effects: boolean
    /** The switch for the side menu alone. */
    menu: boolean
    /** Whether anything moves: the switch, unless the system asks for less motion. */
    moves: boolean
}

const listeners = new Set<() => void>()
let look = read()

// The choice belongs to the device: it needs no sign-in, so the login page
// looks the same, and a phone can differ from a computer.
function read(): Look {
    let id: string | null = null
    let effects = true, menu = true
    try {
        id = localStorage.getItem(THEME_KEY)
        effects = localStorage.getItem(EFFECTS_KEY) !== 'off'
        menu = localStorage.getItem(MENU_KEY) !== 'off'
    } catch {
        // Storage is closed in some private windows: the usual look stays.
    }
    return { theme: THEMES.find(theme => theme.id === id) ?? THEMES[0], effects, menu, moves: effects && !reducedMotion.matches }
}

function paint() {
    const root = document.documentElement
    root.dataset.theme = look.theme.id
    root.toggleAttribute('data-world', !!look.theme.scene)
    root.toggleAttribute('data-points', !!look.theme.points)
    root.dataset.effects = look.moves ? 'on' : 'off'
    root.dataset.menu = look.moves && look.menu ? 'on' : 'off'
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
export const setMenuEffects = (menu: boolean) => change({ ...look, menu }, MENU_KEY, menu ? 'on' : 'off')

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
        if (event.key === null || event.key === THEME_KEY || event.key === EFFECTS_KEY || event.key === MENU_KEY) refresh()
    })
}

function subscribe(notify: () => void) {
    listeners.add(notify)
    return () => void listeners.delete(notify)
}

export const useLook = () => useSyncExternalStore(subscribe, () => look)
