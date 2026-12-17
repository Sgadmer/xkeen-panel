import { IconAlertTriangle, IconGauge } from '@tabler/icons-react'
import { Hint } from '@/components/hint'
import { LatencySkeleton, SignalBars } from '@/components/probeIndicators'
import type { useStreamLatency } from '@/hooks/useStreamLatency'
import type { ProbeGroup } from '@/lib/probeGroups'
import { agoLabel, isSet, latencyTone, timeAgo, toneText } from '@/lib/format'
import { cn } from '@/lib/utils'
import type { Server } from '@/types'

export type ServerProbes = ReturnType<typeof useStreamLatency>

export function ProbeStatus({ probes, className, showError = true }: {
    probes: ServerProbes
    className?: string
    showError?: boolean
}) {
    return <>
        {showError && probes.error && <p role='alert' className={cn('text-sm text-destructive', className)}>{probes.error}</p>}
        {probes.poolUpdatePending && <p role='status' className={cn('text-sm text-muted-foreground', className)}>
            Обновление пула ожидает завершения активных соединений
        </p>}
    </>
}

// While a server is measured its old number gives way to a grey bar until
// the new one arrives.
function Latency({ measuring, ms }: { measuring: boolean; ms: number }) {
    return <span aria-busy={measuring || undefined}
        className={cn('inline-flex w-[4.25rem] shrink-0 justify-end text-[15px] tabular-nums', toneText[latencyTone(ms)])}>
        {measuring ? <LatencySkeleton />
            : ms > 0 ? `${ms} мс`
            : ms < 0 ? <span aria-label='Нет ответа' title='Нет ответа'>—</span>
            : <span className='text-muted-foreground' aria-label='Не проверен' title='Не проверен'>—</span>}
    </span>
}

// While its servers are measured the gauge gives way to signal bars; they stay
// on the button until the check ends.
export function ProbeButton({ label, disabled, measuring, onClick }: {
    label: string
    disabled: boolean
    measuring: boolean
    onClick: () => void
}) {
    return <button type='button' aria-label={label} title={label} aria-busy={measuring}
        disabled={disabled} onClick={onClick}
        className={cn('pointer-events-auto relative z-10 flex size-10 shrink-0 cursor-pointer items-center justify-center rounded-full text-tint hover:bg-white/8 focus-visible:outline-2 focus-visible:outline-tint disabled:cursor-default',
            !measuring && 'disabled:opacity-45')}>
        {measuring ? <SignalBars /> : <IconGauge aria-hidden className='size-[23px]' />}
    </button>
}

// What a row says about the server's one number: the router's last checks,
// as a running check has just updated them or as stored.
export type CheckInfo = { latency: number; error?: string; failed: boolean; at?: string; answers: number[] }

export function checkInfo(server: Server | undefined, live?: number, nodeMs = 0): CheckInfo {
    const answers = (server?.ping_samples ?? []).filter(sample => sample.ms > 0).map(sample => sample.ms)
    if (live !== undefined) return { latency: live, failed: live < 0, at: new Date().toISOString(), answers }
    if (server?.probe_kind === 'https') {
        return {
            latency: server.check_error ? 0 : server.latency_ms,
            error: server.check_error || undefined,
            failed: !!server.check_error || server.latency_ms < 0,
            at: isSet(server.last_checked) ? server.last_checked : undefined,
            answers,
        }
    }
    return { latency: server ? 0 : nodeMs, failed: false, answers }
}

function checkHint(check: CheckInfo) {
    if (!check.at) return 'Роутер ещё не проверял этот сервер'
    const clock = new Date(check.at).toLocaleTimeString('ru', { hour: '2-digit', minute: '2-digit' })
    const what = check.failed ? 'Роутер не получил ответа' : 'Роутер проверил'
    const recent = check.answers.length > 1 && !check.failed
        ? `. Последние замеры: ${check.answers.join(', ')} мс — показан средний из них`
        : ''
    return `${what} ${agoLabel(check.at)}, в ${clock}${recent}`
}

// The same hint with each measurement coloured like the number it makes.
function CheckHintContent({ check }: { check: CheckInfo }) {
    const text = checkHint(check)
    const at = text.indexOf('. Последние замеры:')
    if (at < 0) return <>{text}</>
    return <>
        {text.slice(0, at)}. Последние замеры:{' '}
        {check.answers.map((ms, i) => <span key={i}>
            {i > 0 && ', '}
            <span className={toneText[latencyTone(ms)]}>{ms}</span>
        </span>)}
        {' '}мс — показан средний из них
    </>
}

export function ServerProbe({ check, measuring, probe }: {
    check: CheckInfo
    measuring: boolean
    probe?: { label: string; disabled: boolean; onCheck: () => void }
}) {
    return <div className='flex shrink-0 items-center gap-1.5'>
        <div className='flex min-w-[4.25rem] flex-col items-end justify-center gap-0.5'>
            {check.error && !measuring
                ? <Hint label={check.error} round={false} className='text-destructive'>
                    <IconAlertTriangle aria-hidden className='size-[18px]' stroke={2.2} />
                </Hint>
                : <Latency measuring={measuring} ms={check.latency} />}
            {!measuring && <Hint round={false} label={checkHint(check)} content={<CheckHintContent check={check} />}
                className={cn('whitespace-nowrap text-[13px] tabular-nums', check.failed ? 'text-destructive' : 'text-muted-foreground')}>
                {check.at ? timeAgo(check.at) : 'не проверен'}
            </Hint>}
        </div>
        {probe && <ProbeButton label={probe.label} disabled={probe.disabled} measuring={measuring} onClick={probe.onCheck} />}
    </div>
}

export function ServerPing({ server, probes, disabled }: {
    server: Server
    probes: ServerProbes
    disabled?: boolean
}) {
    const { id } = server
    if (!Number.isInteger(id) || id < 0) return null
    return <ServerProbe check={checkInfo(server, probes.latencyFor(id))}
        measuring={probes.isPendingServer(id)}
        probe={{ label: `Обновить пинг сервера ${server.name}`, disabled: probes.checking || !!disabled, onCheck: () => probes.check([id]) }} />
}

export function GroupPing({ group, name, probes, disabled }: {
    group?: ProbeGroup
    name: string
    probes: ServerProbes
    disabled?: boolean
}) {
    if (!group?.ids.length) return null
    const measuring = probes.checkingGroup(group)
    const what = group.kind === 'source' ? 'подписки' : group.kind === 'pool' ? 'пула' : 'группы'
    const label = `Проверить пинг ${what} «${name}» · серверов: ${group.ids.length}`
    let best = 0, failed = 0
    for (const id of group.ids) {
        const server = probes.byId.get(id)
        const ms = probes.latencyFor(id) ?? (server?.probe_kind === 'https' ? server.check_error ? -1 : server.latency_ms : 0)
        if (ms < 0) failed++
        if (ms > 0 && (!best || ms < best)) best = ms
    }
    const none = failed === group.ids.length
    return <div className='flex shrink-0 items-center gap-1.5'>
        <div className='flex min-w-[4.25rem] flex-col items-end text-[13px] font-normal leading-5 tabular-nums text-muted-foreground'>
            {measuring ? <>
                <span role='status' className='text-[15px] text-tint'>{probes.progress.completed} / {probes.progress.total}</span>
                <span>проверка</span>
            </> : <>
                <Latency measuring={false} ms={best || (none ? -1 : 0)} />
                <span>{best ? 'лучший' : none ? 'нет ответа' : 'нет замеров'}</span>
            </>}
        </div>
        <ProbeButton label={label} measuring={measuring} disabled={probes.checking || !!disabled}
            onClick={() => probes.check(group)} />
    </div>
}
