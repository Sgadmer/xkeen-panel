import { IconWorld } from '@tabler/icons-react'
import { Group, Row } from '@/components/ios'
import { Sheet } from '@/components/sheet'
import { ServiceLogo } from '@/components/serviceLogo'
import { countryName, withCountryFlag } from '@/lib/format'
import type { JournalEntry } from '@/lib/trafficHistory'

export type ViewEntry = JournalEntry & { pool_current?: { name?: string; country?: string; source?: string } }

const clock = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })
const stamp = new Intl.DateTimeFormat('ru-RU', { day: '2-digit', month: '2-digit', hour: '2-digit', minute: '2-digit', second: '2-digit' })
const count = new Intl.NumberFormat('ru-RU')

export function moment(value?: string) {
    const at = value ? Date.parse(value) : NaN
    return Number.isFinite(at) && at > 0 ? at : 0
}
export function timeLabel(value: string, withDate = false) {
    const at = moment(value)
    return at ? (withDate ? stamp : clock).format(at) : '—'
}
export function destination(entry: ViewEntry) {
    const host = entry.host.includes(':') && entry.port ? '[' + entry.host + ']' : entry.host
    return host ? host + (entry.port ? ':' + entry.port : '') : 'Адрес не указан'
}

export function journalRule(rule?: string) {
    return rule === 'Match/' ? 'Match' : rule ?? ''
}

const neutral = 'bg-fill text-muted-foreground'
const warning = 'bg-warning/10 text-warning'
const failure = 'bg-destructive/10 text-destructive'
type Outcome = { label: string; className: string; explanation?: string }

// Use the same verdict in the list, the detail sheet and copied or exported text.
export function outcome(entry: ViewEntry): Outcome {
    if (entry.kind === 'error') {
        switch (entry.reason) {
            case 'timeout':
                return { label: 'Нет ответа', className: failure, explanation: 'Время ожидания истекло. По этой записи нельзя определить, на каком участке возникла задержка.' }
            case 'refused':
                return { label: 'Отказ соединения', className: failure, explanation: 'На попытку подключения получен отказ. Причина отказа неизвестна.' }
            case 'vpn_error':
                return { label: 'Ошибка VPN', className: failure, explanation: 'При подключении к VPN произошла ошибка. Запись относится к этой попытке подключения.' }
            case 'proxy_error':
                return { label: 'Ошибка прокси', className: failure, explanation: 'При подключении к прокси произошла ошибка. Запись относится к этой попытке подключения.' }
            default:
                return { label: 'Ошибка подключения', className: failure, explanation: 'Соединение установить не удалось. Данных для определения причины недостаточно.' }
        }
    }
    if (entry.kind === 'kill_switch') {
        if (entry.reason === 'guard_reject') {
            return { label: 'Kill switch', className: warning, explanation: 'Правило защиты остановило эту попытку подключения.' }
        }
        return { label: 'Событие защиты', className: neutral, explanation: entry.reason
            ? 'Панель не распознала причину события.'
            : 'Прежняя версия панели не сохраняла причину события. По этой записи нельзя подтвердить срабатывание Kill switch.' }
    }
    if (entry.kind === 'quic') {
        return { label: 'QUIC', className: neutral, explanation: 'Роутер остановил QUIC по правилу протокола. Приложение может повторить запрос по TCP.' }
    }
    if (entry.exit?.kind === 'unresolved' && entry.exit.via_pool) {
        return { label: 'VPN', className: 'bg-tint/10 text-tint', explanation: 'Соединение прошло через VPN-пул. Какой сервер его обслужил, неизвестно.' }
    }
    // A pool choice or a proxy name in the chain does not identify the exit.
    if (entry.exit?.kind === 'server') {
        return { label: entry.exit.via_proxy === true ? 'VPN + Proxy' : 'VPN', className: 'bg-tint/10 text-tint' }
    }
    if (entry.exit?.kind === 'reject' || entry.route.includes('Блокировка')) return { label: 'Блокировка', className: warning }
    if (entry.exit?.kind === 'direct' || entry.route.includes('Напрямую')) return { label: 'Напрямую', className: neutral }
    return { label: 'Маршрут неизвестен', className: neutral, explanation: 'Роутер не сообщил выход для этого соединения.' }
}

function routeParts(flow: ViewEntry, service?: string) {
    const connection = flow.kind === 'connection'
    const location = flow.exit?.kind === 'server' ? flow.exit : connection && flow.exit?.kind !== 'direct' && flow.exit?.kind !== 'reject' ? flow.pool_current : undefined
    const pool = !!location && location === flow.pool_current
    const country = countryName(location?.country)
    const node = location && withCountryFlag(location.name || country, location.country)
    // Older protection events could contain a synthetic REJECT even for a dial error.
    const hops = flow.route.filter(hop => connection || !['Блокировка', 'REJECT', 'REJECT-DROP', 'Kill switch'].includes(hop))
    if (node && (hops.at(-1) === location?.name || hops.at(-1) === node)) hops.pop()
    if (service) {
        if ((hops[0] === 'Остальные сайты' || hops[0] === 'Общий маршрут') && (hops.length > 1 || node)) hops.shift()
        const head = hops[0]?.replace(/ \((по правилам|прокси устройства)\)$/, '')
        if (!head || service !== head && !service.split(' / ').includes(head)) hops.unshift(service)
    }
    if (connection) {
        const label = flow.exit?.kind === 'direct' ? 'Напрямую' : flow.exit?.kind === 'reject' ? 'Блокировка' : ''
        if (label && hops.at(-1) !== label) hops.push(label)
    }
    return { hops, location, pool, node: pool && node ? 'Сейчас в пуле · ' + node : node }
}

export function routeText(flow: ViewEntry, service?: string) {
    const { hops, node } = routeParts(flow, service)
    return [...hops, node].filter(Boolean).join(' → ')
}

export function FlowRoute({ flow, service, compact = false }: { flow: ViewEntry; service?: string; compact?: boolean }) {
    const { hops, node, location, pool } = routeParts(flow, service)
    const hint = [pool && 'Текущий выбор пула', countryName(location?.country)].filter(Boolean).join(' · ')
    return <>
        {(node || hops.length > 0 || !compact) && <p className={compact ? 'truncate text-[13px] leading-[18px]' : 'mt-1 whitespace-pre-wrap text-sm [overflow-wrap:anywhere]'} title={[...hops, node].filter(Boolean).join(' → ')}>
            {hops.join(' → ')}{node && <>{hops.length > 0 && ' → '}<span title={hint || undefined}
                className={pool ? 'underline decoration-dotted underline-offset-4' : undefined}>{node}</span></>}
            {!node && !hops.length && 'Маршрут не указан'}
        </p>}
        {(flow.rule || location?.source) && <p className={compact ? 'truncate text-xs leading-4 text-muted-foreground' : 'whitespace-pre-wrap text-xs text-muted-foreground [overflow-wrap:anywhere]'}>
            {flow.rule && 'Правило · ' + journalRule(flow.rule)}{flow.rule && location?.source && ' · '}{location?.source}
        </p>}
    </>
}

const chip = 'max-w-full cursor-pointer truncate rounded text-left hover:text-tint focus-visible:outline-2 focus-visible:outline-tint'

// One journal row. The address opens the details; the device and the service
// are shortcuts that narrow the journal to themselves.
export function LogCard({ entry, service, withDate, onOpen, onDevice, onService }: {
    entry: ViewEntry; service?: string; withDate: boolean
    onOpen: () => void; onDevice?: () => void; onService?: () => void
}) {
    const status = outcome(entry)
    const target = destination(entry)
    const device = (entry.device_name && entry.device_name !== entry.device ? entry.device_name + ' · ' : '') + (entry.device || 'Устройство')
    return <article className='@container/log min-w-0 border-b border-white/10 py-2 last:border-b-0' data-log-kind={entry.kind}>
        <div className='grid min-w-0 grid-cols-[minmax(0,1fr)_auto_auto] items-center gap-x-2 leading-5'>
            <div className='col-span-2 row-start-1 flex min-w-0 items-center gap-2 @md/log:col-span-1'>
                {entry.service_id && onService
                    ? <button type='button' onClick={onService} aria-label={`Только сервис ${service ?? entry.service_id}`} title={`Только ${service ?? entry.service_id}`} className='shrink-0 cursor-pointer rounded focus-visible:outline-2 focus-visible:outline-tint'><ServiceLogo id={entry.service_id} className='size-4' /></button>
                    : entry.service_id ? <ServiceLogo id={entry.service_id} className='size-4 shrink-0' /> : <IconWorld aria-hidden className='size-4 shrink-0 text-muted-foreground' />}
                <button type='button' onClick={onOpen} aria-label={`Подробнее · ${target}`} title={target}
                    className='min-w-0 flex-1 cursor-pointer truncate text-left text-[14px] font-semibold focus-visible:rounded focus-visible:outline-2 focus-visible:outline-tint'>
                    {target}
                </button>
            </div>
            <span className='col-start-2 col-end-4 row-start-2 flex items-center justify-end gap-1.5 @md/log:col-end-3 @md/log:row-start-1'>
                <span className={'rounded-full px-1.5 py-0.5 text-[11px] font-medium leading-4 ' + status.className}>{status.label}</span>
                {(entry.count ?? 1) > 1 && <span className='text-xs tabular-nums text-muted-foreground'>×{count.format(entry.count!)}</span>}
            </span>
            <time dateTime={entry.at} className='col-start-3 row-start-1 justify-self-end whitespace-nowrap text-[11px] tabular-nums text-muted-foreground'>{timeLabel(entry.at, withDate)}</time>
            <p className='col-start-1 row-start-2 flex min-w-0 text-xs leading-4 text-muted-foreground @md/log:col-end-4'>
                {onDevice ? <button type='button' onClick={onDevice} title={`Только ${device}`} className={chip}>{device}</button> : <span className='truncate'>{device}</span>}
                {entry.network && <span className='shrink-0'>&nbsp;· {entry.network.toUpperCase()}</span>}
            </p>
        </div>
        <FlowRoute flow={entry} service={service} compact />
    </article>
}

export function LogDetails({ entry, service, onClose, actions }: {
    entry: ViewEntry | null; service?: string; onClose: () => void
    actions?: { label: string; onClick: () => void; tone?: 'tint' | 'destructive' }[]
}) {
    const status = entry && outcome(entry)
    return <Sheet open={entry !== null} onClose={onClose} title='Запись журнала' closeLabel='Закрыть'>
        {entry && status && <>
            <Group>
                <Row label='Адрес' hint={<span className='break-all'>{destination(entry)}</span>} />
                <Row label='Время' detail={timeLabel(entry.at, true)} />
                <Row label='Устройство' hint={[entry.device_name, entry.device].filter(Boolean).join(' · ')} />
                {service && <Row label='Сервис' detail={service} />}
                <Row label='Событие' detail={<span className={'inline-block rounded-xl px-2 py-1 text-sm font-medium ' + status.className}>{status.label}</span>} />
                {entry.network && <Row label='Протокол' detail={entry.network.toUpperCase()} />}
                {(entry.count ?? 1) > 1 && <Row label='Всего попыток' detail={count.format(entry.count!)} />}
            </Group>
            {status.explanation && <p className='px-3 text-sm text-muted-foreground'>{status.explanation}</p>}
            <Group title={entry.kind === 'error' ? 'Маршрут попытки' : 'Маршрут'}>
                <div className='py-3'><FlowRoute flow={entry} service={service} /></div>
            </Group>
            {actions && actions.length > 0 && <Group>
                {actions.map(action => <Row key={action.label} label={action.label} tone={action.tone ?? 'tint'} onClick={action.onClick} />)}
            </Group>}
        </>}
    </Sheet>
}
