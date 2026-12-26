import { type ReactNode } from 'react'
import { Link } from 'react-router-dom'
import {
    IconCloudDownload,
    IconDeviceDesktop,
    IconDownload,
    IconWorld,
} from '@tabler/icons-react'
import { Group, IconTile, Row, Switch } from '@/components/ios'
import { ConnectionRows, useOverview } from '@/components/connectionRows'
import { useKillSwitch } from '@/components/killSwitch'
import { useSetupState } from '@/pages/welcomePage'
import { Logo } from '@/components/logo'
import { SceneVoice } from '@/components/themeScene'
import { ProtectionSummary } from '@/components/protectionSummary'
import {
    useDevices,
    useLogs,
    useMultiPools,
    usePool,
    useServerSources,
    useServers,
    useStatus,
    useSubscription,
    useUpdate,
} from '@/hooks/usePanelData'
import { useExitProxy } from '@/hooks/useExitProxy'
import { useServerActions } from '@/hooks/useServerActions'
import { ProbeStatus, ServerPing } from '@/components/serverProbe'
import { useStreamLatency } from '@/hooks/useStreamLatency'
import {
    countryFlag,
    panelEvents,
    routesDownText,
    serverCountry,
    scopeLabel,
    statusInfo,
    timeAgo,
    toneDot,
    toneFill,
    toneText,
} from '@/lib/format'
import { usageWarnings } from '@/lib/subscription'
import { cn } from '@/lib/utils'

export function HomePage() {
    const status = useStatus().data
    const servers = useServers().data ?? []
    const pool = usePool().data
    const subscription = useSubscription().data
    const sources = useServerSources().data ?? []
    const devices = useDevices().data
    const update = useUpdate().data
    const logs = useLogs().data ?? []
    const { auto, pin } = useServerActions()
    const setup = useSetupState().data
    const killSwitch = useKillSwitch(status?.core === 'mihomo').data?.enabled

    const overview = useOverview(status?.core === 'mihomo').data
    const proxied = useExitProxy(status?.core === 'mihomo').query.data?.all_traffic

    const info = statusInfo(status, killSwitch)
    const routesDown = routesDownText(status)
    const usage = usageWarnings(sources)
    const isPool = pool?.mode === 'pool'
    const isAuto = pool?.selection_kind ? pool.selection_kind === 'auto' : isPool && !pool?.pin_manual
    const catalog = useMultiPools(status?.core === 'mihomo').data
    const scope = catalog?.scopes?.find(item => item.id === pool?.auto_scope_id)
    const node = pool?.nodes?.find(item => item.tag === pool.current_tag)
    const current = node ? servers.find(s => s.id === node.server_id)
        : pool?.selection_kind ? servers.find(s => s.target_id === pool.current_tag && (!pool.source_name || s.source_name === pool.source_name))
        : servers.find(s => s.active)
    const selective = pool?.selective ?? status?.selective
    const actualName = pool?.current_name ?? status?.current_server
    const direct = actualName === 'DIRECT'
    const blocked = actualName === 'REJECT'
    const code = direct || blocked ? '' : node?.country || serverCountry(current)
    const source = pool?.source_name || ((!pool?.selection_kind || !['native', 'auto'].includes(pool.selection_kind)) ? current?.source_name : undefined)
    const awaitingMember = pool?.selection_kind === 'auto' && !pool.current_tag
    const endpoint = direct ? 'сейчас напрямую, без VPN' : blocked ? 'сейчас заблокировано' : awaitingMember ? 'ищем рабочий сервер' : current?.name || node?.name || actualName
    const mode = pool?.selection_kind ?? (isAuto ? 'auto' : 'manual')
    const route = mode === 'auto'
        ? 'Автовыбор · пул «' + (scope ? scopeLabel(scope) : pool?.selection_name || 'Общий пул') + '»'
        : mode === 'replacement' ? 'Автоматическая замена · сервер той же страны'
        : mode === 'native' ? 'Группа провайдера · ' + (pool?.selection_name || 'По правилам подписки')
        : mode === 'profile' || !pool?.selection_kind && current?.protocol === 'xray-profile' ? 'Режим провайдера · ' +(pool?.selection_name || current?.name || '')
        : 'Сервер выбран вручную'
    const events = panelEvents(logs, 5)
    const server = direct || blocked || awaitingMember ? '' : current?.name || node?.name || actualName
    const probes = useStreamLatency(servers)
    const probeServer = !direct && !blocked && !awaitingMember ? current : undefined

    const inVpn = devices?.devices.filter(d => d.vpn).length ?? 0
    const online = devices?.devices.filter(d => d.active).length ?? 0

    const toggleAuto = (next: boolean) => {
        if (next) auto.mutate()
        else if (pool?.current_tag) pin.mutate(pool.current_tag)
    }

    return (
        <>
            {/* No box of its own in the usual theme; the others put their scene under it. */}
            <div className='page-head contents'>
            <header className='flex items-center justify-between gap-3 px-1 lg:hidden'>
                <div className='flex items-center gap-2.5'>
                    <Logo size={32} />
                    <h1 className='text-[34px] font-bold tracking-[0.37px]'>
                        XKeen
                    </h1>
                </div>
                <StatusPill label={info.label} tone={info.tone} />
            </header>
            <h1 className='hidden px-1 text-[34px] font-bold tracking-[0.37px] lg:block'>
                Главная
            </h1>
            <SceneVoice />
            </div>

            {setup && !setup.complete && (
                <Group>
                    <Row
                        label='Завершите настройку'
                        hint='Осталось несколько шагов, чтобы VPN заработал'
                        tone='tint'
                        to='/welcome'
                    />
                </Group>
            )}

            {usage.length > 0 && (
                <Group>
                    {usage.map(text => <Row key={text} label={<span className='text-warning'>{text}</span>} hint='Продлите подписку у провайдера' to='/servers' />)}
                </Group>
            )}

            <div className='grid grid-cols-1 gap-4 lg:grid-cols-2 lg:items-start'>
                <div className='flex flex-col gap-4'>
                    <section className='flex flex-col gap-3.5 rounded-card bg-card p-[18px]'>
                        {overview?.main ? <ConnectionRows overview={overview} route={route} /> : <div className='flex items-start gap-x-3.5'>
                            <div aria-hidden className='flex size-12 shrink-0 items-center justify-center rounded-2xl bg-ink/8 text-[20px] font-bold'>
                                {countryFlag(code) || code || <IconWorld className='size-6 text-muted-foreground' />}
                            </div>
                            <div className='min-w-0 flex-1'>
                                <h2 className='text-[20px] font-bold tracking-[-0.26px]'>{selective ? 'Заблокированные сайты' : 'Неопознанный трафик'}</h2>
                                <p className='mt-1 text-[15px] leading-snug [overflow-wrap:anywhere]'>{pool ? route + ' · ' : ''}{server
                                    ? <>сейчас сервер <strong className='font-semibold'>«{server}»</strong></> : endpoint || 'сервер не выбран'}</p>
                                {(source || probeServer) && <div className='mt-1 flex flex-wrap items-center justify-between gap-x-3 gap-y-1'>
                                    <span className='min-w-0 text-[13px] text-muted-foreground [overflow-wrap:anywhere]'>{source && 'Подписка · ' + source}</span>
                                    {probeServer && <ServerPing server={probeServer} probes={probes} disabled={pin.isPending || auto.isPending} />}
                                </div>}
                            </div>
                        </div>}
                        {!overview?.main && <ProbeStatus probes={probes} showError={!!probeServer} />}
                        {(info.detail || routesDown) && <div className='grid gap-1 border-t border-ink/10 pt-2.5 text-[14px]'>
                            {info.detail && <p className={toneText[info.tone]}>{info.label}. {info.detail}</p>}
                            {routesDown && <p className='text-destructive'>{routesDown}</p>}
                        </div>}
                        <p className='border-t border-ink/10 pt-2.5 text-[13px] text-muted-foreground'>{selective
                            ? 'Через VPN идут адреса, заблокированные в России. Остальное, чего нет в карточках сервисов, открывается напрямую.'
                            : overview?.main ? <>Неопознанный трафик идёт через {proxied ? 'сервер для прокси и прокси' : 'основной сервер'}. Маршруты сервисов выбираются в <Link to='/services' className='text-tint'>карточках</Link>.</>
                            : 'Всё, чего нет в карточках сервисов и в исключениях.'}</p>
                        {isPool && (
                            <div className='flex min-h-11 items-center gap-3 border-t border-ink/10 pt-2.5'>
                                <div className='min-w-0 flex-1'>
                                    <div className='text-[17px] tracking-[-0.43px]'>
                                        Автоматически выбирать сервер
                                    </div>
                                    <div className='mt-0.5 text-[13px] text-muted-foreground'>
                                        {pool?.pin_note || (isAuto ? `Кандидатов в пуле: ${pool?.nodes?.length ?? 0}` : 'При включении панель выберет сервер из пула')}
                                    </div>
                                </div>
                                <Switch
                                    checked={isAuto}
                                    onChange={toggleAuto}
                                    label='Автоматически выбирать сервер'
                                    disabled={
                                        auto.isPending ||
                                        pin.isPending ||
                                        !pool?.api_available || (isAuto && !pool?.current_tag)
                                    }
                                />
                            </div>
                        )}
                    </section>

                    <div className='grid grid-cols-2 gap-3.5'>
                        <Widget
                            to='/servers'
                            icon={
                                <IconTile color='#0a84ff'>
                                    <IconWorld
                                        className='size-[17px]'
                                        stroke={2.2}
                                    />
                                </IconTile>
                            }
                            value={subscription?.server_count ?? 0}
                            caption={
                                isPool
                                    ? `серверов · ${pool?.pool_tags?.length ?? 0} в пуле`
                                    : 'серверов'
                            }
                        />
                        <Widget
                            to='/devices'
                            icon={
                                <IconTile color='#30d158'>
                                    <IconDeviceDesktop
                                        className='size-[17px]'
                                        stroke={2.2}
                                    />
                                </IconTile>
                            }
                            value={
                                <>
                                    {inVpn}{' '}
                                    <span className='text-[15px] font-normal text-muted-foreground'>
                                        из {devices?.devices.length ?? 0}
                                    </span>
                                </>
                            }
                            caption={
                                devices
                                    ? `по правилам · ${online} в сети`
                                    : 'устройств'
                            }
                        />
                        <Widget
                            to='/servers'
                            icon={
                                <IconTile color='#ff9f0a'>
                                    <IconCloudDownload
                                        className='size-[17px]'
                                        stroke={2.2}
                                    />
                                </IconTile>
                            }
                            value={timeAgo(subscription?.last_updated) || '—'}
                            caption='с обновления подписки'
                        />
                        <Widget
                            to='/settings/update'
                            icon={
                                <IconTile color='#6366f1'>
                                    <IconDownload
                                        className='size-[17px]'
                                        stroke={2.2}
                                    />
                                </IconTile>
                            }
                            value={status?.panel_version ?? '—'}
                            wrap
                            caption={
                                update?.available && update.latest
                                    ? `доступна ${update.latest.tag}`
                                    : update?.auto
                                      ? `последняя · автообновление в ${String(update.auto_hour).padStart(2, '0')}:00`
                                      : 'версия панели'
                            }
                        />
                    </div>
                </div>

                <div className='flex min-w-0 flex-col gap-4'>
                <ProtectionSummary />
                <section className='flex flex-col gap-1.5'>
                    <div className='flex items-baseline justify-between gap-3 px-4'>
                        <h2 className='text-[13px] uppercase tracking-[-0.08px] text-muted-foreground'>
                            События панели
                        </h2>
                        {status?.core === 'mihomo' && <Link to='/journal' className='text-[13px] text-tint'>Журнал соединений</Link>}
                    </div>
                    <div className='divide-y divide-ink/10 rounded-card bg-card px-4'>
                        {events.length === 0 && (
                            <p className='py-3 text-[15px] text-muted-foreground'>
                                Пока ничего не происходило
                            </p>
                        )}
                        {events.map((e, i) => (
                            <div
                                key={i}
                                className='flex gap-3 py-3 text-[15px] leading-snug tracking-[-0.24px]'
                            >
                                <span className='shrink-0 tabular-nums text-muted-foreground'>
                                    {e.time}
                                </span>
                                <span className='min-w-0'>
                                    {e.text}
                                    {e.count > 1 && <span className='ml-1.5 whitespace-nowrap text-muted-foreground'>×{e.count}</span>}
                                </span>
                            </div>
                        ))}
                    </div>
                </section>
                </div>
            </div>
        </>
    )
}

function StatusPill({
    label,
    tone,
}: {
    label: string
    tone: keyof typeof toneText
}) {
    return (
        <div
            className={cn(
                'flex min-h-9 items-center gap-1.5 rounded-full px-3.5 text-[15px] font-semibold tracking-[-0.24px]',
                toneFill[tone],
                toneText[tone],
            )}
        >
            <span className={cn('size-2 rounded-full', toneDot[tone])} />
            {label}
        </div>
    )
}

function Widget({
    to,
    icon,
    value,
    caption,
    wrap,
}: {
    to: string
    icon: ReactNode
    value: ReactNode
    caption: string
    // A long value (a version) is shown whole on two lines instead of cut.
    wrap?: boolean
}) {
    return (
        <Link
            to={to}
            className='flex min-h-28 flex-col gap-2 rounded-card bg-card p-4'
        >
            {icon}
            <span className={wrap ? 'break-all text-[17px] font-bold leading-tight tracking-[-0.26px]' : 'truncate text-[22px] font-bold tracking-[-0.26px]'}>
                {value}
            </span>
            <span className='text-[13px] leading-snug text-muted-foreground'>
                {caption}
            </span>
        </Link>
    )
}
