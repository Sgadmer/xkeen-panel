import { SECTIONS, setTheme, THEMES, useLook } from '@/lib/theme'
import { cn } from '@/lib/utils'

/** Changes the look without leaving the page: at the foot of the side menu and, on a phone, under «Ещё». */
export function ThemeSelect({ className }: { className?: string }) {
    const { theme } = useLook()
    return <select aria-label='Тема оформления' data-slot='theme-select' value={theme.id}
        onChange={event => { const next = THEMES.find(item => item.id === event.target.value); if (next) setTheme(next) }}
        className={cn('min-h-10 shrink-0 cursor-pointer rounded-xl border border-ink/10 bg-fill px-3', className)}>
        {SECTIONS.map(section => <optgroup key={section.title} label={section.title}>
            {section.themes.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
        </optgroup>)}
    </select>
}
