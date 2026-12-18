import { useEffect, useId, useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { IconInfoCircle } from '@tabler/icons-react'
import { Link } from 'react-router-dom'
import { Hint } from '@/components/hint'
import { Group, Row, Switch } from '@/components/ios'
import { ProtectionWarning } from '@/components/protectionWarning'
import type { ExitProxyChange, ExitProxyControls, ExitProxyMode, ExitProxyPolicy } from '@/hooks/useExitProxy'
import { aiServiceIds, isAiService } from '@/lib/aiServiceGroup'
import { api } from '@/lib/api'
import { plural } from '@/lib/format'
import { cn } from '@/lib/utils'

const modes = ['auto', 'vpn', 'proxy'] as const
const labels = { auto: 'По умолчанию', vpn: 'Только VPN', proxy: 'VPN + Proxy' }
const hints = {
    auto: 'Следует переключателю «Для всего VPN-трафика».',
    vpn: 'Сервис использует VPN без прокси, даже если общий переключатель включён.',
    proxy: 'Сервис использует VPN с прокси, даже если общий переключатель выключен.',
}

type Route = { id: string; target: string; inherited_route?: { kind: string } }
export function isDirectRoute(route: Route) {
    return route.target === 'direct' || (!route.target && route.inherited_route?.kind === 'direct')
}

function usesProxy(mode: ExitProxyMode, all: boolean) {
    return mode === 'proxy' || (mode === 'auto' && all)
}

function lockedPolicy(policy: ExitProxyPolicy) {
    return !policy.service_modes || !!policy.pending_id || !!policy.waiting_for_proxy || (!policy.configured && !policy.vacant)
}

function ModeHelp() {
    return <Hint label='Как работают режимы прокси' className='size-8 bg-transparent text-muted-foreground'
        content={<span className='grid gap-2'>
            {modes.map(key => <span key={key}><strong>{labels[key]}</strong> · {hints[key]}</span>)}
        </span>}>
        <IconInfoCircle aria-hidden className='size-[18px]' />
    </Hint>
}

function ModeButtons({ label, current, disabled, hasProxy, showTooltips = true, onChoose }: {
    label: string
    current?: ExitProxyMode
    disabled: boolean
    hasProxy: boolean
    showTooltips?: boolean
    onChoose: (mode: ExitProxyMode) => void
}) {
    const base = useId()
    return <div role='group' aria-label={label} className='relative grid grid-cols-[1.18fr_1fr_1fr] gap-0.5 rounded-xl bg-fill p-0.5'>
        {modes.map(key => {
            const unavailable = key === 'proxy' && !hasProxy
            const description = base + '-' + key
            return <div key={key} className='group/mode min-w-0'>
                <button type='button' disabled={disabled || unavailable}
                    aria-pressed={current === undefined ? undefined : current === key} aria-describedby={description}
                    className={cn('h-full min-h-11 w-full cursor-pointer rounded-[10px] px-1 py-1 text-center text-[13px] leading-tight text-balance [overflow-wrap:anywhere] focus-visible:outline-2 focus-visible:outline-tint disabled:cursor-default disabled:opacity-50',
                        current === key ? 'bg-primary font-semibold text-primary-foreground shadow-sm' : 'font-medium enabled:hover:bg-card/60')}
                    onClick={() => { if (key !== current) onChoose(key) }}>
                    {labels[key]}
                </button>
                <span id={description} role={showTooltips ? 'tooltip' : undefined}
                    className={showTooltips ? 'pointer-events-none absolute inset-x-0 bottom-full z-20 mb-1.5 hidden rounded-lg border bg-popover px-3 py-2 text-[13px] leading-snug text-popover-foreground shadow-lg group-hover/mode:block group-has-[:focus-visible]/mode:block' : 'sr-only'}>
                    {unavailable ? 'Сначала выберите выходной прокси.' : hints[key]}
                </span>
            </div>
        })}
    </div>
}

export function CardExitProxy({ controls, service, disabled, fresh, group }: {
    controls: ExitProxyControls
    service: Route & {
        name: string
        blocked: boolean
        current_route?: { kind: string }
        exit_proxy_mode?: 'proxy' | 'vpn_fallback' | 'blocked'
    }
    disabled: boolean
    fresh: boolean
    group: string[]
}) {
    const [warning, setWarning] = useState<ExitProxyMode | null>(null)
    const { query, change, busy } = controls
    const policy = query.data
    if (!policy) return null
    if (isDirectRoute(service)) return <div className='mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-separator pt-3 text-sm'>
        <span className='font-medium'>Напрямую</span>
        <span className='text-muted-foreground'>Без VPN и прокси</span>
    </div>

    const { id, name } = service
    const mode = fresh ? service.exit_proxy_mode : undefined
    const blocked = fresh && (service.blocked || service.current_route?.kind === 'reject' || mode === 'blocked')
    const directFallback = fresh && service.current_route?.kind === 'direct'
    const connected = fresh && service.current_route?.kind === 'server'
    const selected = policy.service_modes?.[id]
    const hasProxy = policy.configured && !policy.vacant
    const locked = disabled || !fresh || busy || query.isError || lockedPolicy(policy) || !selected
    const withProxy = usesProxy(selected, policy.all_traffic)
    const saved = policy.can_restore && policy.saved_service_modes?.[id] === 'proxy'
    const fallback = mode === 'vpn_fallback' && hasProxy
    const waiting = withProxy && (policy.waiting_for_proxy || !!policy.pending_id)
    const stale = query.isError || !fresh
    function apply(next: ExitProxyMode, ids = [id]) {
        if (locked) return
        change.mutate({ service_modes: Object.fromEntries(ids.map(key => [key, next])) }, { onSuccess: () => setWarning(null) })
    }
    const choose = (next: ExitProxyMode) => {
        change.reset()
        if (isAiService(id) && withProxy && !usesProxy(next, policy.all_traffic)) setWarning(next)
        else apply(next)
    }

    let status = 'Маршрут уточняется'
    if (blocked) status = 'Подключение заблокировано'
    else if (directFallback) status = 'Сейчас напрямую, без VPN и прокси'
    else if (fallback) status = 'Резервный маршрут через VPN без прокси'
    else if (mode === 'proxy') status = 'Сейчас через VPN с прокси'
    else if (mode === 'vpn_fallback' || (connected && (!hasProxy || !withProxy))) status = 'Сейчас только через VPN'
    if (policy.pending_id && withProxy) status = 'Ожидаем подключения нового прокси.'
    if (policy.waiting_for_proxy && withProxy) status = 'Подключение приостановлено до выбора прокси.'
    if (stale) status = 'Не удалось подтвердить текущий маршрут.'

    return <div className='mt-2 space-y-1 border-t border-separator pt-1 text-sm'>
        <div className='flex items-center justify-between'>
            <span className='font-medium'>Выходной прокси</span>
            <ModeHelp />
        </div>
        <ModeButtons label={'Выходной прокси · ' + name} current={selected} showTooltips={false}
            disabled={locked} hasProxy={hasProxy} onChoose={choose} />
        <p role='status' className={cn('pt-1 text-[13px] leading-snug',
            blocked || directFallback || fallback || stale || waiting ? 'text-warning' : 'text-muted-foreground')}>
            {status}
        </p>
        {selected === 'auto' && hasProxy && !policy.pending_id && <p className='text-[13px] text-muted-foreground'>
            Общая настройка {policy.all_traffic ? 'включена' : 'выключена'}.
        </p>}
        {saved && <p className='text-[13px] leading-snug text-muted-foreground'>
            Прежний режим «VPN + Proxy» сохранён. Вернём его только с вашего согласия при выборе нового прокси.
        </p>}
        {!hasProxy && !policy.pending_id && <Link to='/settings/exit-proxy' className='inline-flex min-h-9 items-center text-tint'>
            {policy.vacant ? 'Выбрать прокси' : 'Настроить прокси'}
        </Link>}
        {warning && <ProtectionWarning title={'Изменить режим для ' + name + '?'}
            confirmLabel={'Выбрать «' + labels[warning] + '» для ' + name}
            secondaryAction={group.length > 1
                ? { label: 'Тот же режим для AI и аналитики', onConfirm: () => apply(warning, group) }
                : undefined}
            busy={busy} error={change.error?.message} onConfirm={() => apply(warning)}
            onCancel={() => { setWarning(null); change.reset() }}>
            <p>После смены режима сервис увидит IP выбранного VPN. Открытые соединения могут прерваться.</p>
            {warning === 'auto' && <p>Общая настройка сейчас выключена. Если её включить, сервис снова будет использовать прокси.</p>}
            <p>Если у приложения и аналитики разные режимы, их запросы могут приходить с разных IP.</p>
            <p className='text-muted-foreground'>В группу входят Claude, ChatGPT, AI и «Аналитика и диагностика». Прямые маршруты сохранятся.</p>
        </ProtectionWarning>}
    </div>
}

// A service set to Direct keeps its stored VPN preference, even during a bulk edit.
export function ExitProxyPolicySettings({ controls, disabled }: { controls: ExitProxyControls; disabled: boolean }) {
    const [expanded, setExpanded] = useState(false)
    const [request, setRequest] = useState<{
        action: ExitProxyMode | 'global'
        policy: ExitProxyPolicy
        recipients: string
    } | null>(null)
    const [notice, setNotice] = useState('')
    const batchId = useId()
    const { query, change, busy } = controls
    const policy = query.data
    const routes = useQuery({
        queryKey: ['service-routes'],
        queryFn: () => api.get<{ services: Route[] }>('/api/service-routes'),
        enabled: expanded,
    })
    const hasProxy = !!policy?.configured && !policy.vacant
    const locked = disabled || busy || query.isError || !policy || lockedPolicy(policy)
    const eligible = (routes.data?.services ?? []).filter(route => !isDirectRoute(route) && policy?.service_modes?.[route.id])
    // Don't retarget a confirmation if another session changed the policy or the set of VPN cards.
    const recipients = eligible.map(route => route.id).sort().join(',')
    const stale = !!request && (request.policy !== policy || (locked && !busy) || (request.action === 'global'
        ? !hasProxy || !policy?.all_traffic
        : routes.isError || !eligible.length || request.recipients !== recipients))
    const warning = stale ? null : request?.action
    useEffect(() => {
        if (stale) setRequest(null)
    }, [stale])
    if (!policy) return null
    const bulkLocked = locked || routes.isFetching || routes.isError || !eligible.length
    const changed = eligible.filter(route => policy.service_modes[route.id] !== warning)
    const otherCards = changed.filter(route => !isAiService(route.id))
    const touchesAi = otherCards.length !== changed.length
    function apply(patch: ExitProxyChange) {
        if (locked || stale || (patch.all_traffic !== undefined && !hasProxy)) return
        if (patch.service_modes && (bulkLocked || !Object.keys(patch.service_modes).length)) return
        change.mutate(patch, { onSuccess: result => {
            setRequest(null)
            setExpanded(false)
            setNotice(result.active_connections_pending ? 'Сохранено. Проверяем прежние соединения.' : 'Настройки сохранены.')
        } })
    }
    const ask = (next: ExitProxyMode | 'global') => {
        change.reset()
        setNotice('')
        if (next !== 'global' && eligible.every(route => policy.service_modes[route.id] === next)) {
            setNotice('У всех сервисов с VPN уже выбран режим «' + labels[next] + '».')
            return
        }
        setRequest({ action: next, policy, recipients })
    }
    const cancel = () => { setRequest(null); change.reset() }
    return <Group title='Маршрутизация' footer='Устройства вне политики XKeen сохраняют свои маршруты.'>
        <Row label='Для всего VPN-трафика' hint={policy.waiting_for_proxy ? 'Выбор сохранён. Подключения через удалённый прокси приостановлены.'
            : !hasProxy ? 'Чтобы включить эту настройку, выберите выходной прокси.'
            : policy.all_traffic ? 'Основной VPN и сервисы с режимом «По умолчанию» используют прокси.'
            : 'Основной VPN и сервисы с режимом «По умолчанию» работают без прокси.'}
            trailing={<Switch label='Для всего VPN-трафика' checked={policy.all_traffic} disabled={locked || !hasProxy}
                onChange={on => {
                    if (!on) ask('global')
                    else { change.reset(); setNotice(''); apply({ all_traffic: true }) }
                }} />} />
        <div className='py-3 text-sm'>
            <div className='flex flex-wrap items-center justify-between gap-x-2'>
                <div className='flex items-center gap-1 font-medium'>Карточки сервисов <ModeHelp /></div>
                <button type='button' aria-expanded={expanded} aria-controls={batchId}
                    disabled={locked} className='min-h-11 text-tint disabled:opacity-40'
                    onClick={() => { setExpanded(!expanded); setNotice(''); change.reset() }}>
                    {expanded ? 'Свернуть' : 'Задать для всех'}
                </button>
            </div>
            <p className='text-[13px] leading-snug text-muted-foreground'>
                Чтобы отключить прокси для сервиса, выберите «Только VPN» в его карточке. Чтобы задать маршрут для отдельного адреса, добавьте его в раздел <Link to='/exclusions' className='text-tint'>«Исключения»</Link>. «Напрямую» обходит VPN и прокси, «Только VPN» отключает выходной прокси.
            </p>
            <div id={batchId} hidden={!expanded} className='mt-3 space-y-2'>
                <p>Выберите режим для всех сервисов с VPN. Карточки «Напрямую» сохранят свои настройки.</p>
                <ModeButtons label='Задать режим для всех сервисов с VPN' disabled={bulkLocked} hasProxy={hasProxy} onChoose={ask} />
                {routes.isError ? <p role='alert' className='text-destructive'>{routes.error.message}</p>
                    : routes.isFetching ? <p role='status'>Проверяем маршруты…</p>
                    : eligible.length === 0 && <p role='status'>Нет карточек с VPN.</p>}
            </div>
        </div>
        {notice && <p role='status' className='py-2 text-sm text-success'>{notice}</p>}
        {change.error && !warning && <p role='alert' className='py-2 text-sm text-destructive'>{change.error.message}</p>}
        {warning === 'global' && <ProtectionWarning title='Выключить прокси по умолчанию?' confirmLabel='Выключить прокси по умолчанию'
            onConfirm={() => apply({ all_traffic: false })} onCancel={cancel} busy={busy} error={change.error?.message}>
            <p>Основной VPN и сервисы с режимом «По умолчанию» перейдут на VPN без прокси. Сайты увидят IP выбранного VPN.</p>
            <p>Настройки «Только VPN» и «VPN + Proxy» в карточках сохранятся.</p>
            {aiServiceIds.some(id => policy.service_modes[id] === 'auto') && <p>Это затронет и карточки AI и аналитики с режимом «По умолчанию». У приложения и аналитики могут оказаться разные IP.</p>}
        </ProtectionWarning>}
        {warning && warning !== 'global' && <ProtectionWarning
            title={'Задать режим «' + labels[warning] + '»?'}
            confirmLabel={'Применить к ' + changed.length + ' ' + plural(changed.length, 'карточке', 'карточкам', 'карточкам')}
            onConfirm={() => apply({ service_modes: Object.fromEntries(changed.map(route => [route.id, warning])) })}
            secondaryAction={touchesAi && otherCards.length > 0 && !usesProxy(warning, policy.all_traffic)
                ? { label: 'Применить ко всем, кроме AI и аналитики',
                    onConfirm: () => apply({ service_modes: Object.fromEntries(otherCards.map(route => [route.id, warning])) }) }
                : undefined}
            onCancel={cancel} busy={busy || routes.isFetching} error={change.error?.message}>
            <p>Индивидуальные настройки будут заменены. Вы выбрали режим «{labels[warning]}» для всех сервисов с VPN.</p>
            <p>{usesProxy(warning, policy.all_traffic)
                ? 'Сервисы будут использовать VPN с прокси.'
                : 'Сервисы будут использовать VPN без прокси. Сайты увидят IP выбранного VPN.'}</p>
            {touchesAi && <p>Если применить режим ко всем, он изменится и в группе AI и аналитики.</p>}
            <p className='text-muted-foreground'>Общий переключатель и прямые маршруты останутся без изменений. Открытые соединения могут прерваться.</p>
        </ProtectionWarning>}
    </Group>
}
