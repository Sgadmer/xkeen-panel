import { useState } from 'react'
import { Dialog } from '@base-ui/react/dialog'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { IconDevices, IconX } from '@tabler/icons-react'
import { proxyAddress } from '@/components/savedExitProxyCard'
import { type DeviceExit, type ExitProxyCard, deviceExitsKey, deviceExitsPath } from '@/hooks/useExitProxy'
import { api } from '@/lib/api'
import { plural } from '@/lib/format'
import type { Device } from '@/types'

type Props = {
    card: ExitProxyCard
    cards: ExitProxyCard[]
    exits: DeviceExit[]
    devices: Device[]
    disabled: boolean
}

const keyOf = (device: Device) => device.mac.toLowerCase()

// Every device uses the selected proxy. A device can be given another one
// here, or be returned to the selected proxy; there is no way to have none.
export function ProxyDevices({ card, cards, exits, devices, disabled }: Props) {
    const [open, setOpen] = useState(false)
    const common = cards.find(c => c.active)
    const own = exits.filter(e => e.proxy_id === card.id)
    const moved = exits.filter(e => e.proxy_id !== card.id).length
    const nameOf = (mac: string) => devices.find(d => keyOf(d) === mac)?.name ?? mac
    return <section aria-label='Устройства с этим прокси' className='space-y-2 rounded-xl border border-white/10 px-3 py-2.5'>
        <h4 className='flex items-center gap-1.5 font-medium'><IconDevices aria-hidden className='size-4 text-muted-foreground' />Устройства</h4>
        {card.active && <p>{moved ? `Все, кроме ${moved} ${plural(moved, 'устройства', 'устройств', 'устройств')} с другим прокси` : 'Все устройства, по умолчанию'}</p>}
        {!card.active && own.length === 0 && <p className='text-[13px] text-muted-foreground'>{common ? 'Не назначены: используют выбранный прокси.' : 'Не назначены.'}</p>}
        {own.length > 0 && <ul className='space-y-1'>
            {own.map(exit => {
                const device = devices.find(d => keyOf(d) === exit.mac)
                return <li key={exit.mac} className='min-w-0'>
                    <span className='block [overflow-wrap:anywhere]'>{nameOf(exit.mac)}</span>
                    {device && !device.vpn ? <span className='block text-xs text-warning'>Идёт мимо VPN: прокси не действует</span>
                        : exit.blocked && <span className='block text-xs text-warning'>Приостановлено: прокси не отвечает</span>}
                </li>
            })}
        </ul>}
        {(!card.active || moved > 0) && <button type='button' disabled={disabled} aria-haspopup='dialog' onClick={() => setOpen(true)}
            className='min-h-11 w-full rounded-xl bg-fill px-3 font-medium text-tint disabled:opacity-40'>
            {card.active ? 'Вернуть устройства сюда' : own.length ? 'Изменить устройства' : 'Назначить устройства'}
        </button>}
        {open && <DevicePicker card={card} cards={cards} exits={exits} devices={devices} disabled={disabled} onClose={() => setOpen(false)} />}
    </section>
}

function DevicePicker({ card, cards, exits, devices, disabled, onClose }: Props & { onClose: () => void }) {
    const client = useQueryClient()
    const exitOf = (mac: string) => exits.find(e => e.mac === mac)?.proxy_id
    // On the selected proxy's card everything without another proxy is here already.
    const here = (mac: string) => exitOf(mac) === card.id || card.active && !exitOf(mac)
    const [picked, setPicked] = useState(() => new Set(devices.map(keyOf).filter(here)))
    const common = cards.find(c => c.active)
    const rows = [...devices].filter(d => d.mac)
        .sort((a, b) => Number(b.active) - Number(a.active) || a.name.localeCompare(b.name, 'ru'))
    const changes: Record<string, string> = {}
    for (const device of rows) {
        const mac = keyOf(device)
        if (picked.has(mac) !== here(mac)) changes[mac] = picked.has(mac) && !card.active ? card.id : ''
    }
    const count = Object.keys(changes).length
    const save = useMutation({
        mutationFn: () => api.put<{ devices: DeviceExit[] }>(deviceExitsPath, { changes }),
        onSuccess: next => { client.setQueryData(deviceExitsKey, next); onClose() },
        onError: () => { void client.invalidateQueries({ queryKey: deviceExitsKey }) },
    })
    const busy = save.isPending
    const toggle = (mac: string) => setPicked(old => {
        const next = new Set(old)
        if (!next.delete(mac)) next.add(mac)
        return next
    })
    const hint = (device: Device) => {
        if (!device.vpn) return 'мимо VPN, прокси не действует'
        const id = exitOf(keyOf(device))
        const other = id && id !== card.id && cards.find(c => c.id === id)
        return other ? 'сейчас ' + proxyAddress(other) : card.active ? '' : id ? '' : common ? 'сейчас выбранный прокси' : ''
    }
    return <Dialog.Root open onOpenChange={next => { if (!next && !busy) onClose() }}>
        <Dialog.Portal>
            <Dialog.Backdrop className='fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px]' />
            <Dialog.Popup className='fixed inset-x-3 top-1/2 z-50 flex max-h-[90dvh] -translate-y-1/2 flex-col overflow-hidden rounded-[26px] border bg-popover text-popover-foreground shadow-2xl outline-none sm:inset-x-auto sm:left-1/2 sm:w-[min(30rem,calc(100vw-2rem))] sm:-translate-x-1/2'>
                <header className='flex shrink-0 items-start gap-3 border-b px-4 py-3'>
                    <div className='min-w-0 flex-1'>
                        <Dialog.Title className='font-semibold'>Устройства с этим прокси</Dialog.Title>
                        <Dialog.Description className='break-all font-mono text-sm text-muted-foreground'>{proxyAddress(card)}</Dialog.Description>
                    </div>
                    <Dialog.Close aria-label='Закрыть' disabled={busy} className='grid size-11 shrink-0 place-items-center rounded-full text-muted-foreground hover:bg-muted disabled:opacity-30'><IconX aria-hidden className='size-5' /></Dialog.Close>
                </header>
                <fieldset disabled={busy || disabled} className='min-h-0 flex-1 overflow-y-auto px-2 py-2'>
                    <legend className='sr-only'>Устройства</legend>
                    {rows.map(device => {
                        const mac = keyOf(device)
                        const fixed = card.active && here(mac)
                        const off = !device.vpn && !picked.has(mac) || fixed
                        const note = hint(device)
                        return <label key={mac} className={'flex min-h-11 items-center gap-3 rounded-xl px-2 py-1.5 ' + (off ? 'opacity-50' : 'cursor-pointer hover:bg-fill')}>
                            <input type='checkbox' checked={picked.has(mac)} disabled={off} onChange={() => toggle(mac)} className='size-5 shrink-0 accent-indigo-500' />
                            <span className='min-w-0 flex-1'>
                                <span className='block [overflow-wrap:anywhere]'>{device.name}</span>
                                {(note || !device.active) && <span className='block text-xs text-muted-foreground'>{[note, !device.active && 'не в сети'].filter(Boolean).join(' · ')}</span>}
                            </span>
                        </label>
                    })}
                </fieldset>
                <footer className='shrink-0 space-y-2 border-t p-4 pb-[max(1rem,env(safe-area-inset-bottom))]'>
                    <p className='text-[13px] text-muted-foreground'>{card.active
                        ? 'Отмеченные устройства вернутся на выбранный прокси.'
                        : <>Весь VPN-трафик отмеченных устройств пойдёт через этот прокси, а если он не ответит, остановится. {common ? 'Без галочки устройство использует выбранный прокси.' : 'Без галочки действуют общие настройки VPN.'}</>}
                        {' '}Открытые соединения изменённых устройств закроются.</p>
                    {save.error && <p role='alert' className='text-sm text-destructive'>{save.error.message}</p>}
                    <button type='button' disabled={!count || busy || disabled} onClick={() => save.mutate()}
                        className='min-h-11 w-full rounded-xl bg-primary px-3 font-semibold text-primary-foreground disabled:opacity-40'>
                        {busy ? 'Применяем…' : count ? `Применить · ${count} ${plural(count, 'изменение', 'изменения', 'изменений')}` : 'Применить'}
                    </button>
                </footer>
            </Dialog.Popup>
        </Dialog.Portal>
    </Dialog.Root>
}
