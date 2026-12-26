import { useEffect, useRef, useState, type ReactNode } from 'react'
import { IconEye, IconEyeOff, IconTrash } from '@tabler/icons-react'
import { type ExitProxyCard, type ExitProxyCheck, exitCardsPath } from '@/hooks/useExitProxy'
import { api } from '@/lib/api'
import { countryLabel } from '@/lib/format'
import { ProxyLabel } from '@/components/exitProxyLabel'

const udpStatus: Record<NonNullable<ExitProxyCheck['udp']>, string> = {
    verified: 'получен ответ STUN',
    refused: 'прокси отклонил UDP ASSOCIATE',
    no_reply: 'прокси принял UDP, ответ STUN не получен',
    unsupported: 'недоступен через HTTP CONNECT',
    unavailable: 'ответ не получен',
    untested: 'не проверен',
}

export function proxyAddress(card: ExitProxyCard) {
    return (card.host.includes(':') ? '[' + card.host + ']' : card.host) + ':' + card.port
}

export function proxyProtocol(card: ExitProxyCard) {
    return card.protocol === 'http' ? 'HTTP CONNECT' : 'SOCKS5'
}

function ProxyPassword({ card }: { card: ExitProxyCard }) {
    const [password, setPassword] = useState<string | null>(null)
    const [loading, setLoading] = useState(false)
    const [error, setError] = useState('')
    const request = useRef(0)
    useEffect(() => {
        function hide() {
            if (document.hidden) {
                request.current++
                setPassword(null)
                setLoading(false)
            }
        }
        document.addEventListener('visibilitychange', hide)
        return () => { request.current++; document.removeEventListener('visibilitychange', hide) }
    }, [])
    async function toggle() {
        setError('')
        if (password !== null) { setPassword(null); return }
        const ownRequest = ++request.current
        setLoading(true)
        try {
            const answer = await api.post<{ password: string }>(exitCardsPath + '/' + encodeURIComponent(card.id) + '/password', {})
            if (ownRequest === request.current) setPassword(answer.password)
        } catch (cause) {
            if (ownRequest === request.current) setError(cause instanceof Error ? cause.message : 'Не удалось показать пароль.')
        } finally {
            if (ownRequest === request.current) setLoading(false)
        }
    }
    return <div>
        <div className='flex min-w-0 flex-wrap items-center gap-x-2'>
            <span className='min-w-0 break-all font-mono'>{password ?? '••••••••'}</span>
            <button type='button' disabled={loading} aria-label={password === null ? 'Показать пароль' : 'Скрыть пароль'}
                aria-pressed={password !== null} onClick={() => void toggle()}
                className='inline-flex min-h-10 min-w-10 items-center justify-center rounded-lg text-tint hover:bg-fill disabled:opacity-40'>
                {password === null ? <IconEye className='size-5' aria-hidden /> : <IconEyeOff className='size-5' aria-hidden />}
            </button>
        </div>
        {error && <p role='alert' className='text-destructive'>{error}</p>}
    </div>
}

export function SavedExitProxyCard({ card, pending, busy, testing, error, onTest, onApply, onDelete, children }: {
    card: ExitProxyCard
    pending: boolean
    busy: boolean
    testing: boolean
    error?: string
    onTest: () => void
    onApply: () => void
    onDelete: () => void
    children?: ReactNode
}) {
    const check = card.last_check
    const location = [countryLabel(check?.country_code), check?.city].filter(Boolean).join(' · ')
    const checkedAt = check?.checked_at && new Date(check.checked_at).toLocaleString('ru-RU', { dateStyle: 'short', timeStyle: 'short' })
    return <article aria-label={'Прокси ' + proxyAddress(card)} className={'flex min-w-0 flex-col gap-3 rounded-card border bg-card p-4 text-sm ' + (pending ? 'border-warning/60' : card.active ? 'border-tint' : 'border-transparent')}>
        <header className='flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
            <h3 className='min-w-0 max-w-full font-semibold'>
                {card.label && <ProxyLabel label={card.label} />}
                <span className={'block break-all font-mono ' + (card.label ? 'font-normal text-muted-foreground' : 'text-base')}>{proxyAddress(card)}</span>
            </h3>
            {pending ? <span role='status' className='font-medium text-warning'>Ожидает подключения</span>
                : card.active && <span className='font-medium text-tint'>Выбранный прокси</span>}
        </header>
        <dl className='grid grid-cols-[minmax(0,auto)_minmax(0,1fr)] items-center gap-x-4 gap-y-1.5'>
            <dt className='text-muted-foreground'>Протокол</dt><dd>{proxyProtocol(card)}</dd>
            {card.username && <><dt className='text-muted-foreground'>Логин</dt><dd className='break-all font-mono'>{card.username}</dd></>}
            {card.has_password && <><dt className='text-muted-foreground'>Пароль</dt><dd><ProxyPassword card={card} /></dd></>}
        </dl>
        {card.trouble && <div role='status' className='rounded-xl border border-warning/50 px-3 py-2.5'>
            <p className='font-medium text-warning'>Прокси сейчас не работает</p>
            <p className='mt-1'>{card.trouble.text}</p>
        </div>}
        {check && <div role='status' className='space-y-2 rounded-xl bg-fill px-3 py-2.5'>
            <div className='flex flex-wrap items-baseline justify-between gap-x-3 gap-y-1'>
                <p className={'font-medium ' + (check.ok ? 'text-success' : 'text-warning')}>{check.ok ? 'Проверка пройдена' : 'Последняя проверка не пройдена'}</p>
                {checkedAt && <time className='text-xs text-muted-foreground' dateTime={check.checked_at}>{checkedAt}</time>}
            </div>
            {check.ok && <dl className='grid grid-cols-[minmax(0,auto)_minmax(0,1fr)] gap-x-3 gap-y-1'>
                {check.ip && <><dt className='text-muted-foreground'>Выходной IP</dt><dd className='break-all font-mono'>{check.ip}</dd></>}
                {location && <><dt className='text-muted-foreground'>Локация</dt><dd className='break-words'>{location}</dd></>}
                {check.provider && <><dt className='text-muted-foreground'>Провайдер выхода</dt><dd className='break-words'>{check.provider}</dd></>}
                {check.udp && <><dt className='text-muted-foreground'>UDP</dt><dd>{udpStatus[check.udp]}</dd></>}
            </dl>}
            {!check.ok && check.error && <p>{check.error}</p>}
        </div>}
        {children}
        <div className='mt-auto flex flex-wrap gap-2'>
            <button type='button' disabled={busy} onClick={onTest}
                className='min-h-11 rounded-xl border px-3 font-medium text-tint disabled:opacity-40'>{testing ? 'Проверяем…' : 'Проверить через VPN'}</button>
            {!card.active && <button type='button' disabled={busy} onClick={onApply} aria-haspopup='dialog'
                className='min-h-11 rounded-xl bg-primary px-4 font-semibold text-primary-foreground disabled:opacity-40'>{pending ? 'Повторить подключение' : 'Применить'}</button>}
            <button type='button' disabled={busy} onClick={onDelete} aria-haspopup='dialog'
                className='inline-flex min-h-11 items-center gap-1.5 rounded-xl px-3 font-medium text-destructive hover:bg-destructive/10 disabled:opacity-40'>
                <IconTrash className='size-4' aria-hidden />Удалить
            </button>
        </div>
        {error && <p role='alert' className='text-destructive'>{error}</p>}
    </article>
}
