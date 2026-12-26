import { IconCheck } from '@tabler/icons-react'
import { Group, PageTitle, Row, Switch } from '@/components/ios'
import { SECTIONS, setEffects, setMenuEffects, setTheme, useLook, type Theme } from '@/lib/theme'
import { cn } from '@/lib/utils'

// Photographs of the themes, taken from the demo.
const PREVIEWS = import.meta.glob<string>('../themes/previews/*.webp', { eager: true, query: '?url', import: 'default' })

function Choice({ theme, chosen }: { theme: Theme; chosen: boolean }) {
    return <button type='button' role='radio' aria-checked={chosen}
        data-slot='theme-choice' onClick={() => { if (!chosen) setTheme(theme) }}
        className={cn('flex min-w-0 cursor-pointer flex-col gap-2 rounded-card bg-card p-2 text-left ring-inset focus-visible:outline-2 focus-visible:outline-tint',
            chosen && 'ring-2 ring-tint')}>
        <img alt='' src={PREVIEWS[`../themes/previews/${theme.id}.webp`]} width={409} height={230} loading='lazy'
            className='aspect-[16/9] w-full rounded-xl object-cover object-top' />
        <span className='min-w-0 px-1.5 pb-1.5'>
            <span className='flex items-center gap-1 text-[15px] font-semibold'>
                <span className='min-w-0 flex-1 [overflow-wrap:anywhere]'>{theme.name}</span>
                {chosen && <IconCheck aria-hidden className='size-4 shrink-0 text-tint' stroke={2.6} />}
            </span>
            <span className='mt-0.5 block text-[13px] leading-snug text-muted-foreground'>{theme.hint}</span>
        </span>
    </button>
}

export function AppearancePage() {
    const { theme: current, effects, menu } = useLook()

    return (
        <>
            <PageTitle title='Оформление' back={{ to: '/settings', label: 'Настройки' }}
                subtitle='Тема запоминается в этом браузере. На другом устройстве можно выбрать свою.' />

            <div role='radiogroup' aria-label='Тема' className='flex flex-col gap-5'>
                {SECTIONS.map(section => <section key={section.title} className='flex min-w-0 flex-col gap-1.5'>
                    <h2 className='px-4 text-[13px] uppercase tracking-[-0.08px] text-muted-foreground'>{section.title}</h2>
                    <div className='grid grid-cols-2 gap-3 sm:grid-cols-3'>
                        {section.themes.map(theme => <Choice key={theme.id} theme={theme} chosen={theme.id === current.id} />)}
                    </div>
                </section>)}
            </div>

            <Group footer='Если в системе включено уменьшение движения, анимации не показываются при любом положении переключателя.'>
                <Row label='Эффекты и анимации' hint='Живые картины, блики и мерцание. Выключите, если устройство греется или тормозит.'
                    trailing={<Switch checked={effects} onChange={setEffects} label='Эффекты и анимации' />} />
                <Row label='Анимации в боковом меню' hint='На широком экране. Если выключить, персонаж замрёт и будет показывать только путь до интернета.'
                    trailing={<Switch checked={effects && menu} disabled={!effects} onChange={setMenuEffects} label='Анимации в боковом меню' />} />
            </Group>
        </>
    )
}
