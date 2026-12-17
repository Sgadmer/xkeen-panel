import { useEffect, useRef, useState, type ReactNode } from 'react'
import { useMutation, useQueryClient } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import {
    IconCircleCheckFilled,
    IconCircleXFilled,
    IconAlertCircleFilled,
    IconRoute,
} from '@tabler/icons-react'
import { Group, PageTitle, Row } from '@/components/ios'
import { RouterActivity } from '@/components/routerActivity'
import { ProtectionWarning } from '@/components/protectionWarning'
import { useLogs, usePool, useStatus } from '@/hooks/usePanelData'
import { useXkeenRestart } from '@/hooks/useXkeenRestart'
import { api } from '@/lib/api'
import { RouteInspection } from '@/components/routeInspection'
import { agoLabel, isSet, staleCheck } from '@/lib/format'
import type { PoolSyncResult, SelfTestResult, Status } from '@/types'

type Verdict = 'ok' | 'bad' | 'unknown'

function Check({
    verdict,
    label,
    detail,
}: {
    verdict: Verdict
    label: string
    detail?: ReactNode
}) {
    const icon =
        verdict === 'ok' ? (
            <IconCircleCheckFilled className='size-[22px] text-success' />
        ) : verdict === 'bad' ? (
            <IconCircleXFilled className='size-[22px] text-destructive' />
        ) : (
            <IconAlertCircleFilled className='size-[22px] text-label-tertiary' />
        )
    return <Row icon={icon} label={label} detail={detail} />
}

export function DiagnosticsPage() {
    const qc = useQueryClient()
    const s = useStatus().data
    const pool = usePool().data
    const logs = useLogs().data ?? []
    const [confirming, setConfirming] = useState<
        'restart' | 'stop' | 'pool' | null
    >(null)
    const [stopping, setStopping] = useState(false)
    const logRef = useRef<HTMLDivElement>(null)

    useEffect(() => {
        if (logRef.current)
            logRef.current.scrollTop = logRef.current.scrollHeight
    }, [logs.length])

    const markRestarting = () =>
        qc.setQueryData<Status>(['status'], old =>
            old ? { ...old, restarting: true } : old,
        )
    const settle = () => {
        qc.invalidateQueries({ queryKey: ['status'] })
        qc.invalidateQueries({ queryKey: ['pool'] })
    }

    const recheck = useMutation({
        mutationFn: () => api.post('/api/paths/recheck'),
        onSuccess: () => { void qc.invalidateQueries({ queryKey: ['status'] }) },
    })
    const restart = useXkeenRestart()
    const start = useMutation({
        mutationFn: () => api.post('/api/xkeen/start'),
        onSettled: settle,
    })
    const stop = useMutation({
        mutationFn: () => api.post('/api/xkeen/stop'),
        onSettled: settle,
    })
    const selftest = useMutation({
        mutationFn: () => api.post<SelfTestResult>('/api/xkeen/selftest'),
    })
    const poolAction = useMutation({
        mutationFn: (action: 'enable' | 'sync') =>
            api.post<PoolSyncResult>(`/api/pool/${action}`),
        onMutate: markRestarting,
        onSettled: settle,
    })
    const mihomo = useMutation({
        mutationFn: () => api.post('/api/mihomo/sync'),
        onMutate: markRestarting,
        onSettled: settle,
    })

    const confirm = (action: 'restart' | 'stop' | 'pool', run: () => void) => {
        if (confirming === action) {
            run()
            setConfirming(null)
            return
        }
        setConfirming(action)
        setTimeout(() => setConfirming(c => (c === action ? null : c)), 4000)
    }

    const checked = isSet(s?.last_check) && (s?.core !== 'mihomo' || !staleCheck(s.last_check))
    const proxyVerdict: Verdict =
        !checked || !s?.proxy_checked ? 'unknown' : s.connected ? 'ok' : 'bad'
    const busy =
        s?.restarting || restart.pending || start.isPending || stop.isPending
    const isPool = pool?.mode === 'pool'
    const sync = poolAction.data

    return (
        <>
            <PageTitle
                title='Диагностика'
                subtitle={
                    checked
                        ? `Последняя проверка ${agoLabel(s?.last_check)}`
                        : undefined
                }
            />

            {stopping && <ProtectionWarning title='Остановить прокси?' confirmLabel='Остановить прокси'
                busy={stop.isPending} error={stop.error?.message}
                onCancel={() => { setStopping(false); stop.reset() }}
                onConfirm={() => { stop.mutateAsync().then(() => setStopping(false), () => {}) }}>
                <p>VPN перестанет работать для всех устройств. Пока прокси остановлен, роутер не направляет трафик в VPN: сайты и приложения будут открываться <strong className='text-foreground'>напрямую</strong>, с домашнего адреса.</p>
                <p className='text-muted-foreground'>Если защита сервисов не позволяет остановку, панель откажет и ничего не изменит.</p>
            </ProtectionWarning>}
            <div className='grid grid-cols-1 gap-5 lg:grid-cols-2 lg:items-start'>
                <div className='flex flex-col gap-5'>
                    {s?.core === 'mihomo' && <Group title='Проверка соединения'
                        footer='Основные маршруты проверяются каждые 20 секунд, остальные сервисы раз в 2 минуты. Если первый адрес недоступен, панель проверяет второй через тот же маршрут.'>
                        {s.paths?.map(p => {
                            const state = staleCheck(p.checked) ? 'unknown' : p.state
                            const stamp = (time: string) => new Date(time).toLocaleTimeString('ru-RU')
                            return <Check key={p.id} verdict={state}
                                label={{ vpn: 'VPN', proxy_vpn: 'VPN до прокси', proxy: 'VPN + Proxy', dns: 'Защищённый DNS', rules: 'Правила Mihomo' }[p.id]}
                                detail={<span className='block text-right'>
                                    {state === 'unknown' ? 'Нет данных' : state === 'bad' ? 'Сбой' : p.latency_ms ? p.latency_ms + ' мс' : 'Проверено'}
                                    <span className='block text-xs text-muted-foreground'>
                                        Проверка в {stamp(p.checked)}
                                        {state !== 'ok' && p.last_ok && <span className='block'>Последний успех в {stamp(p.last_ok)}</span>}
                                        {state === 'bad' && p.since && <span className='block'>Сбой с {stamp(p.since)}</span>}
                                        {state === 'ok' && p.recovered && <span className='block'>Восстановлено в {stamp(p.recovered)}</span>}
                                        {!staleCheck(p.checked) && p.reason && <span className='block max-w-52 whitespace-normal'>{p.reason}</span>}
                                    </span>
                                </span>} />
                        })}
                        {!!s.routes_down?.length && <p className='py-2 text-sm text-warning'>Затронуты сервисы · {s.routes_down.join(', ')}</p>}
                        <Row label={recheck.isPending ? 'Запрашиваем проверку…' : 'Проверить снова'} tone='tint'
                            disabled={recheck.isPending} onClick={() => recheck.mutate()} />
                        {recheck.error && <p role='alert' className='py-2 text-sm text-destructive'>{recheck.error.message}</p>}
                        {recheck.isSuccess && <p role='status' className='pb-2 text-xs text-muted-foreground'>Проверка запрошена. Результаты обновятся автоматически.</p>}
                    </Group>}
                    {s?.core === 'mihomo' && <RouteInspection />}
                    <Group
                        title='Проверки'
                        footer={
                            s && !s.proxy_checked && checked
                                ? s.core === 'mihomo'
                                    ? 'У Mihomo нет результата проверки через VPN. Подробности последней попытки есть в журнале панели.'
                                    : 'У ядра нет проверочного входа. Панель смогла проверить только связь с самого роутера.'
                                : undefined
                        }
                    >
                        <Check
                            verdict={proxyVerdict}
                            label={s?.selective ? 'VPN для адресов из Re:filter' : 'VPN для остальных сайтов'}
                            detail={
                                s?.current_server === 'DIRECT' && !s.proxy_checked ? 'Прямое подключение' :
                                s?.connected && s.latency_ms > 0
                                    ? `${s.latency_ms} мс`
                                    : undefined
                            }
                        />
                        {s?.selective && (
                            <Row
                                icon={<IconRoute className='size-[22px] shrink-0 text-muted-foreground' aria-hidden='true' />}
                                label='Остальной трафик'
                                detail='Напрямую'
                            />
                        )}
                        <Check
                            verdict={
                                !checked
                                    ? 'unknown'
                                    : s?.internet
                                      ? 'ok'
                                      : 'bad'
                            }
                            label='Внешняя связь'
                        />
                        <Check
                            verdict={
                                !s || s.process_unknown || s.restarting ? 'unknown' : s.xray_running ? 'ok' : 'bad'
                            }
                            label={`Ядро ${s?.core ?? ''}`}
                            detail={s?.mode}
                        />
                        <Check
                            verdict={
                                !s
                                    ? 'unknown'
                                    : s.watchdog_active
                                      ? 'ok'
                                      : 'bad'
                            }
                            label={s?.core === 'mihomo' ? 'Фоновый контроль' : 'Смена упавшего сервера'}
                            detail={s?.watchdog_active ? 'вкл.' : 'выкл.'}
                        />
                    </Group>

                    <Group
                        footer={
                            restart.result ?? (start.error ? (
                                <span role='alert' className='text-destructive'>{start.error.message}</span>
                            ) : s?.held && !busy ? (
                                <span role='alert' className='text-destructive'>
                                    Интернет на устройствах приостановлен: XKeen не запустился, а kill switch включён. Перезапустите XKeen.
                                </span>
                            ) : selftest.data ? (
                                <span
                                    className={
                                        selftest.data.success
                                            ? 'text-success'
                                            : 'text-destructive'
                                    }
                                >
                                    {selftest.data.success
                                        ? `Конфигурация ${selftest.data.core} корректна`
                                        : selftest.data.output ||
                                          selftest.data.error}
                                </span>
                            ) : undefined)
                        }
                    >
                        <Row
                            label={restart.label}
                            tone='tint'
                            onClick={restart.click}
                            disabled={busy}
                        />
                        <Row
                            label={
                                selftest.isPending
                                    ? 'Проверяю…'
                                    : 'Проверить конфигурацию'
                            }
                            tone='tint'
                            onClick={() => selftest.mutate()}
                            disabled={selftest.isPending}
                        />
                        {s && !s.process_unknown && !s.restarting && (s.xray_running === false ? (
                            <Row
                                label='Запустить прокси'
                                tone='tint'
                                onClick={() => start.mutate()}
                                disabled={busy}
                            />
                        ) : (
                            <Row
                                label='Остановить прокси'
                                tone='destructive'
                                onClick={() => { stop.reset(); setStopping(true) }}
                                disabled={busy}
                            />
                        ))}
                    </Group>

                    <Group
                        title='Дополнительно'
                        footer={
                            (poolAction.error ?? mihomo.error)?.message ??
                            (sync
                                ? sync.changed
                                    ? `Пул обновлён: +${sync.added?.length ?? 0}, −${sync.removed?.length ?? 0}${sync.live ? ', без перезапуска' : ''}`
                                    : 'Пул уже совпадает с подпиской'
                                : s?.core === 'mihomo'
                                  ? 'Панель обновляет источник Mihomo, если его адрес совпадает с адресом подписки, и проверяет назначенные маршруты сервисов.'
                                  : isPool
                                    ? 'Панель синхронизирует пул сама при каждом обновлении подписки.'
                                    : 'Пул из лучших серверов подписки: Xray уходит с упавшего сервера без перезапуска. Конфиги перезаписываются, рядом остаются копии .bak.')
                        }
                    >
                        {s?.core === 'mihomo' ? (
                            <Row
                                label='Синхронизировать серверы Mihomo'
                                tone='tint'
                                onClick={() => mihomo.mutate()}
                                disabled={busy || mihomo.isPending}
                            />
                        ) : isPool ? (
                            <Row
                                label='Синхронизировать пул с подпиской'
                                tone='tint'
                                onClick={() => poolAction.mutate('sync')}
                                disabled={busy || poolAction.isPending}
                            />
                        ) : (
                            <Row
                                label={
                                    confirming === 'pool'
                                        ? 'Нажмите ещё раз — маршрутизация перепишется'
                                        : 'Собрать пул из подписки'
                                }
                                tone='tint'
                                onClick={() =>
                                    confirm('pool', () =>
                                        poolAction.mutate('enable'),
                                    )
                                }
                                disabled={
                                    busy ||
                                    poolAction.isPending ||
                                    s?.core !== 'xray'
                                }
                            />
                        )}
                    </Group>
                </div>

                <Group title='События панели' footer={<>Что делала сама панель. Куда обращаются устройства — во вкладке <Link to='/journal' className='text-tint'>«Журнал»</Link>.</>}>
                    <div
                        ref={logRef}
                        className='max-h-[60dvh] overflow-y-auto py-3 lg:max-h-[calc(100dvh-14rem)]'
                    >
                        {logs.map((line, i) => (
                            <div
                                key={i}
                                className='break-words font-mono text-[12px] leading-relaxed text-white/85'
                            >
                                {line}
                            </div>
                        ))}
                    </div>
                </Group>
            </div>
            {/* Checks and controls come first; the load charts are looked at less often. */}
            <RouterActivity />
        </>
    )
}
