import { useRef, type ReactNode } from 'react'
import { Dialog } from '@base-ui/react/dialog'
import { IconAlertTriangle, IconX } from '@tabler/icons-react'

export function ProtectionWarning({ title, children, confirmLabel, cancelLabel = 'Отмена', secondaryAction, busy = false, destructive = false, preferCancel = false, error, onConfirm, onCancel }: {
    title: string
    children: ReactNode
    confirmLabel: string
    cancelLabel?: string
    secondaryAction?: { label: string; onConfirm: () => void }
    busy?: boolean
    destructive?: boolean
    preferCancel?: boolean
    error?: string
    onConfirm: () => void
    onCancel: () => void
}) {
    const cancelButton = useRef<HTMLButtonElement>(null)
    const cancel = () => {
        if (!busy) onCancel()
    }
    const confirm = (action: () => void) => {
        if (!busy) action()
    }
    return <Dialog.Root open onOpenChange={next => { if (!next) cancel() }}>
        <Dialog.Portal>
            <Dialog.Backdrop className='fixed inset-0 z-50 bg-black/60 backdrop-blur-[2px]' />
            <Dialog.Popup initialFocus={destructive || preferCancel ? cancelButton : undefined} className='fixed inset-x-3 top-1/2 z-50 flex max-h-[90dvh] -translate-y-1/2 flex-col overflow-hidden rounded-[26px] border bg-popover text-popover-foreground shadow-2xl outline-none sm:inset-x-auto sm:left-1/2 sm:w-[min(34rem,calc(100vw-2rem))] sm:-translate-x-1/2'>
                <header className='flex shrink-0 items-center gap-3 border-b px-4 py-3'>
                    <IconAlertTriangle aria-hidden className='size-6 shrink-0 text-warning' />
                    <Dialog.Title className='min-w-0 flex-1 font-semibold'>{title}</Dialog.Title>
                    <button type='button' aria-label='Закрыть предупреждение' disabled={busy} onClick={cancel} className='grid size-11 shrink-0 place-items-center rounded-full text-muted-foreground hover:bg-muted disabled:opacity-30'><IconX aria-hidden className='size-5' /></button>
                </header>
                <Dialog.Description render={<div />} className='min-h-0 space-y-3 overflow-y-auto px-5 py-4 text-sm'>
                    {children}
                    {error && <p role='alert' className='text-destructive'>{error}</p>}
                </Dialog.Description>
                <footer className='shrink-0 space-y-2 border-t p-4 pb-[max(1rem,env(safe-area-inset-bottom))]'>
                    {busy && <p role='status' className='text-center text-sm text-muted-foreground'>{destructive ? 'Удаляем…' : 'Применяем…'}</p>}
                    <button type='button' disabled={busy} onClick={() => confirm(onConfirm)} className={'min-h-11 w-full rounded-xl px-3 py-2 font-semibold disabled:opacity-40 ' + (destructive ? 'bg-destructive text-white' : 'bg-primary text-primary-foreground')}>{confirmLabel}</button>
                    {secondaryAction && <button type='button' disabled={busy} onClick={() => confirm(secondaryAction.onConfirm)} className='min-h-11 w-full rounded-xl border px-3 py-2 text-muted-foreground disabled:opacity-40'>{secondaryAction.label}</button>}
                    <button ref={cancelButton} type='button' disabled={busy} onClick={cancel} className='min-h-11 w-full text-muted-foreground disabled:opacity-40'>{cancelLabel}</button>
                </footer>
            </Dialog.Popup>
        </Dialog.Portal>
    </Dialog.Root>
}
