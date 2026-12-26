import { IconCheck } from '@tabler/icons-react'
import { Group, PageTitle, Row, Switch } from '@/components/ios'
import { setEffects, setTheme, THEMES, useLook } from '@/lib/theme'
import { cn } from '@/lib/utils'

export function AppearancePage() {
    const { theme: current, effects } = useLook()

    return (
        <>
            <PageTitle title='Оформление' back={{ to: '/settings', label: 'Настройки' }}
                subtitle='Тема запоминается в этом браузере. На другом устройстве можно выбрать свою.' />

            <div role='radiogroup' aria-label='Тема' className='grid grid-cols-2 gap-3 sm:grid-cols-3 lg:grid-cols-5'>
                {THEMES.map(theme => {
                    const chosen = theme.id === current.id
                    return <button key={theme.id} type='button' role='radio' aria-checked={chosen}
                        data-slot='theme-choice' onClick={() => { if (!chosen) setTheme(theme) }}
                        className={cn('flex min-w-0 cursor-pointer flex-col gap-2 rounded-card bg-card p-2 text-left ring-inset focus-visible:outline-2 focus-visible:outline-tint',
                            chosen && 'ring-2 ring-tint')}>
                        <span aria-hidden data-theme={theme.id} className={cn('theme-preview', theme.dark && 'dark')}>
                            <span className='tp-title'>Панель</span>
                            <span className='tp-card'>
                                <span className='tp-tile' />
                                <span className='tp-line' />
                                <span className='tp-switch' />
                            </span>
                            <span className='tp-button'>Кнопка</span>
                        </span>
                        <span className='min-w-0 px-1.5 pb-1.5'>
                            <span className='flex items-center gap-1 text-[15px] font-semibold'>
                                <span className='min-w-0 flex-1 [overflow-wrap:anywhere]'>{theme.name}</span>
                                {chosen && <IconCheck aria-hidden className='size-4 shrink-0 text-tint' stroke={2.6} />}
                            </span>
                            <span className='mt-0.5 block text-[13px] leading-snug text-muted-foreground'>{theme.hint}</span>
                        </span>
                    </button>
                })}
            </div>

            <Group footer='Если в системе включено уменьшение движения, анимации не показываются при любом положении переключателя.'>
                <Row label='Эффекты и анимации' hint='Движущийся фон, блики и мерцание. Выключите, если устройство греется или тормозит.'
                    trailing={<Switch checked={effects} onChange={setEffects} label='Эффекты и анимации' />} />
            </Group>
        </>
    )
}
