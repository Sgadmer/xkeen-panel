import { useState } from 'react'
import { Link } from 'react-router-dom'
import { cn } from '@/lib/utils'

export type BlockReason = 'switching' | 'choose_proxy' | 'proxy' | 'no_compatible' | 'vpn'

type Card = {
    blocked: boolean
    block_reason?: BlockReason
    block_detail?: string
    exit_proxy_mode?: 'proxy' | 'vpn_fallback' | 'blocked'
    inherited_route?: { kind: string }
    current_route?: { kind: string; pool?: string; name?: string }
}

const causes: Record<BlockReason, string> = {
    switching: 'идёт замена прокси',
    choose_proxy: 'ждёт выбора прокси',
    proxy: 'прокси не отвечает',
    no_compatible: 'нет серверов, совместимых с прокси',
    vpn: 'VPN не отвечает',
}

// The one line that tells how a card goes out right now. Every text a card can
// show is here, so the cards never describe one state in different words.
export function cardStatus(card: Card, { direct, fresh, down }: { direct: boolean; fresh: boolean; down: boolean }) {
    if (direct) return { text: 'Напрямую · без VPN и прокси', warn: false }
    if (!fresh) return { text: 'Не удалось подтвердить текущий маршрут', warn: true }
    const route = card.current_route
    const reason = card.block_reason ?? (card.blocked || route?.kind === 'reject' || card.exit_proxy_mode === 'blocked' ? 'vpn' : undefined)
    if (reason) return { text: 'Заблокировано · ' + causes[reason], warn: true, reason, detail: card.block_detail }
    if (down) return { text: 'Заблокировано · ' + (card.exit_proxy_mode === 'proxy' ? 'нет связи через VPN и прокси' : causes.vpn), warn: true }
    const place = route?.pool || route?.name
    const where = place ? ' · ' + place : ''
    if (card.exit_proxy_mode === 'proxy') return { text: 'Сейчас через VPN с прокси' + where, warn: false }
    if (card.inherited_route?.kind === 'conditional') return { text: 'Через VPN только адреса из списка блокировок', warn: false }
    if (route?.kind === 'server') return { text: 'Сейчас только через VPN' + where, warn: false }
    return { text: 'Маршрут уточняется', warn: false }
}

export function CardStatus({ status, busy, onVpnOnly }: {
    status: ReturnType<typeof cardStatus>
    busy: boolean
    onVpnOnly?: () => void
}) {
    const [open, setOpen] = useState(false)
    return <div className='mt-2 text-sm'>
        <p role='status' className={cn('leading-snug [overflow-wrap:anywhere]', status.warn ? 'text-warning' : 'text-muted-foreground')}>
            {status.text}
            {status.detail && <>{' '}<button type='button' aria-expanded={open} onClick={() => setOpen(!open)} className='py-1 text-tint'>{open ? 'Скрыть' : 'Почему'}</button></>}
        </p>
        {open && status.detail && <p className='mt-1 text-[13px] leading-snug text-muted-foreground'>{status.detail}</p>}
        {status.reason === 'choose_proxy' && <div className='mt-2 flex flex-wrap gap-2'>
            <Link to='/settings/exit-proxy' className='flex min-h-11 flex-auto items-center justify-center rounded-xl bg-primary px-3 font-semibold text-primary-foreground'>Выбрать прокси</Link>
            {onVpnOnly && <button type='button' disabled={busy} onClick={onVpnOnly}
                className='min-h-11 flex-auto rounded-xl bg-fill px-3 font-medium text-tint disabled:opacity-50'>Перевести на «Только VPN»</button>}
        </div>}
    </div>
}
