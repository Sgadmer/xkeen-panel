import { useRef, useState } from 'react'
import { Dialog } from '@base-ui/react/dialog'
import { useQuery } from '@tanstack/react-query'
import { IconServer, IconTrash, IconX } from '@tabler/icons-react'
import { proxyAddress, proxyProtocol } from '@/components/savedExitProxyCard'
import { exitCardsPath, type ExitProxyCard } from '@/hooks/useExitProxy'
import { api } from '@/lib/api'
import { plural } from '@/lib/format'

export type ProxyDecision = { action: 'vpn' | 'wait' } | { action: 'swap'; replacement: ExitProxyCard }

const options = [
    { value: 'vpn', title: 'Перейти на VPN без прокси', hint: 'Сайты, которые открывались через прокси, увидят IP вашего VPN-сервера.' },
    { value: 'wait', title: 'Приостановить подключения через прокси', hint: 'Позже можно выбрать новый прокси или продолжить через VPN без него.' },
    { value: 'swap', title: 'Выбрать другой прокси', hint: 'Настройки сервисов сохранятся.' },
] as const

// The same picker is used when replacing a proxy and when ending a pause.
// A single alternative is still shown in the select so the choice is explicit.
export function ExitProxyDecisionDialog({ removal, affected = [], alternatives, busy, error, onConfirm, onChange, onCancel }: {
    removal?: { card: ExitProxyCard; state: 'active' | 'pending' }
    // Names of the cards whose traffic uses the proxy now.
    affected?: string[]
    alternatives: ExitProxyCard[]
    busy: boolean
    error?: string
    onConfirm: (decision: ProxyDecision) => void
    onChange: () => void
    onCancel: () => void
}) {
    const [action, setAction] = useState<ProxyDecision['action']>(alternatives.length ? 'swap' : 'wait')
    const [picked, setPicked] = useState('')
    const replacement = alternatives.length === 1 ? alternatives[0] : alternatives.find(card => card.id === picked)
    const swapping = action === 'swap'
    // A proxy can be replaced only by one that some VPN server reaches.
    const search = useQuery({
        queryKey: ['exit-proxy-servers', replacement?.id],
        queryFn: () => api.post<{ found: number; checked: number; total: number }>(exitCardsPath + '/' + encodeURIComponent(replacement!.id) + '/servers', {}),
        enabled: !!removal && swapping && !!replacement && !busy,
        retry: false, staleTime: 60000, refetchOnWindowFocus: false,
    })
    const found = search.data?.found ?? 0
    const ready = !swapping || !!replacement && (!removal || found > 0 && !search.isFetching)
    const cancelButton = useRef<HTMLButtonElement>(null)
    const cancel = () => { if (!busy) onCancel() }
    const confirm = () => {
        if (busy || !ready) return
        if (action === 'swap') {
            if (replacement) onConfirm({ action, replacement })
        } else if (removal) onConfirm({ action })
    }
    const title = !removal ? 'Выберите прокси' : removal.state === 'active' ? 'Удалить активный прокси?' : 'Удалить выбранный прокси?'
    const confirmLabel = !removal ? 'Проверить и подключить' : swapping ? 'Проверить и заменить'
        : action === 'wait' ? 'Удалить и приостановить' : 'Удалить и перейти на VPN'
    const effect = !removal ? 'Панель проверит соединение перед подключением. Настройки сервисов сохранятся.'
        : swapping ? 'Пул «Совместимые с прокси» соберётся заново под новый прокси. Прежний удалится только после успешного переключения.'
        : action === 'wait' ? 'Эти карточки не будут открываться, пока вы не выберете прокси. Пул «Совместимые с прокси» исчезнет до выбора нового. Прямые подключения не изменятся.'
        : 'Карточки перейдут из пула «Совместимые с прокси» в свои обычные пулы. Настройки прокси для сервисов можно будет вернуть. Напрямую ничего не пойдёт.'
    return <Dialog.Root open onOpenChange={open => { if (!open) cancel() }}>
        <Dialog.Portal>
            <Dialog.Backdrop className='fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px]' />
            <Dialog.Popup initialFocus={cancelButton}
                className='fixed inset-x-3 top-1/2 z-50 flex max-h-[92dvh] -translate-y-1/2 flex-col overflow-hidden rounded-[22px] border bg-popover text-popover-foreground shadow-2xl outline-none sm:inset-x-auto sm:left-1/2 sm:w-[30rem] sm:-translate-x-1/2'>
                <header className='flex shrink-0 items-center gap-2.5 px-4 pt-3'>
                    {removal ? <IconTrash aria-hidden className='size-8 shrink-0 rounded-xl bg-destructive/10 p-1.5 text-destructive' />
                        : <IconServer aria-hidden className='size-8 shrink-0 rounded-xl bg-tint/10 p-1.5 text-tint' />}
                    <Dialog.Title className='min-w-0 flex-1 text-lg font-semibold leading-tight'>{title}</Dialog.Title>
                    <button type='button' aria-label='Закрыть' disabled={busy} onClick={cancel} className='-mr-2 grid size-11 shrink-0 place-items-center rounded-full text-muted-foreground hover:bg-fill disabled:opacity-40'>
                        <IconX aria-hidden className='size-5' />
                    </button>
                </header>
                <div className='min-h-0 space-y-3 overflow-y-auto px-4 pt-2 pb-3 text-sm'>
                    <Dialog.Description className='text-muted-foreground'>
                        {removal ? <>
                            <strong className='break-all font-mono text-foreground'>{proxyAddress(removal.card)}</strong>
                            {alternatives.length === 0 && ' — единственный сохранённый прокси.'}
                            {' '}{removal.state === 'pending' ? 'Панель прекратит попытки подключения.' : 'При удалении открытые соединения через него закроются.'}
                        </> : 'Какой сохранённый прокси использовать для приостановленных подключений?'}
                    </Dialog.Description>
                    {removal && affected.length > 0 && <div>
                        <p className='font-medium'>Затронет {affected.length} {plural(affected.length, 'карточку', 'карточки', 'карточек')}</p>
                        <p className='mt-1 max-h-24 overflow-y-auto text-[13px] leading-snug text-muted-foreground'>{affected.join(', ')}</p>
                    </div>}
                    {removal && <fieldset disabled={busy} className='grid min-w-0 gap-2'>
                        <legend className='sr-only'>Как подключаться после удаления</legend>
                        {options.map(option => option.value === 'swap' && !alternatives.length ? null :
                            <label key={option.value} className={'flex cursor-pointer items-start gap-2.5 rounded-xl border p-3 ' +
                                (option.value === action ? 'border-tint bg-tint/10' : 'hover:bg-fill')}>
                                <input type='radio' name='proxy-removal' value={option.value} checked={option.value === action}
                                    onChange={() => { setAction(option.value); onChange() }} className='mt-0.5 size-4 shrink-0 accent-tint' />
                                <span className='min-w-0'>
                                    <span className='block font-semibold'>{option.title}</span>
                                    <span className='mt-1 block text-[13px] leading-snug text-muted-foreground'>{option.hint}</span>
                                </span>
                            </label>)}
                    </fieldset>}
                    {swapping && <label className='block min-w-0 font-medium'>
                        {removal ? 'Прокси на замену' : 'Сохранённый прокси'}
                        <select disabled={busy} required value={replacement?.id ?? ''} onChange={event => { setPicked(event.target.value); onChange() }}
                            className='mt-1.5 block min-h-11 w-full min-w-0 max-w-full truncate rounded-xl border bg-fill px-3 text-[16px] focus:border-tint focus:outline-none'>
                            {alternatives.length !== 1 && <option value='' disabled>Выберите прокси</option>}
                            {alternatives.map(card => <option key={card.id} value={card.id}>{proxyAddress(card)} · {proxyProtocol(card)}</option>)}
                        </select>
                    </label>}
                    {removal && swapping && replacement && <div aria-live='polite' className='rounded-xl bg-fill px-3 py-2 text-[13px] leading-snug'>
                        {search.isFetching ? 'Подбираем совместимые серверы…'
                            : search.error ? <span className='text-destructive'>{search.error.message}</span>
                            : search.data && <span className={found ? undefined : 'text-warning'}>
                                Подбираем совместимые серверы: найдено {found} · проверено {search.data.checked} из {search.data.total}
                                {!found && '. С этим прокси не работает ни один VPN-сервер, заменить на него нельзя.'}
                            </span>}
                        {!search.isFetching && !found && <button type='button' disabled={busy} onClick={() => void search.refetch()} className='block min-h-9 text-tint'>Проверить ещё раз</button>}
                    </div>}
                    <p aria-live='polite' className='text-[13px] leading-snug'>{busy && swapping ? 'Проверяем подключение…' : effect}</p>
                    {error && <p role='alert' className='text-destructive'>{error}</p>}
                </div>
                <footer className='shrink-0 border-t p-4 pb-[max(1rem,env(safe-area-inset-bottom))]'>
                    <div className='flex flex-col-reverse gap-2 text-sm sm:flex-row sm:justify-end'>
                        <button type='button' ref={cancelButton} disabled={busy} onClick={cancel}
                            className='min-h-11 rounded-xl bg-fill px-4 font-medium disabled:opacity-40'>Отмена</button>
                        <button type='button' disabled={busy || !ready} onClick={confirm}
                            className={'min-h-11 rounded-xl px-4 font-semibold disabled:opacity-40 ' + (swapping ? 'bg-primary text-primary-foreground' : 'bg-destructive text-white')}>
                            {busy ? (swapping ? 'Проверяем…' : 'Удаляем…') : confirmLabel}
                        </button>
                    </div>
                </footer>
            </Dialog.Popup>
        </Dialog.Portal>
    </Dialog.Root>
}
