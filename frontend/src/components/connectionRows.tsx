import { type ReactNode } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link } from 'react-router-dom'
import { ProxyLabel } from '@/components/exitProxyLabel'
import type { ExitProxyLabel } from '@/hooks/useExitProxy'
import { api } from '@/lib/api'
import { latencyTone, toneDot, toneText, withCountryFlag } from '@/lib/format'
import { cn } from '@/lib/utils'

type Check = { state: 'ok' | 'bad' | 'unknown'; ms?: number; checked_at: string; reason?: string }
type ServerRow = { name?: string; country?: string; source?: string; pool?: string; check: Check }
export type Overview = {
    main?: ServerRow
    proxy_server?: ServerRow
    proxy?: { label?: ExitProxyLabel; via: Check; direct: Check }
    /** Unrecognized traffic goes through the proxy; otherwise only some cards do. */
    default_proxied?: boolean
}

// The home page alone asks for the direct check of the proxy.
export function useOverview(enabled: boolean) {
    return useQuery({ queryKey: ['overview'], queryFn: () => api.get<Overview>('/api/overview?direct=1'), enabled, refetchInterval: 20000 })
}

function Result({ check, label }: { check: Check; label?: string }) {
    // The direct check is a minute old at most; the others are 20 seconds.
    const state = Math.abs(Date.now() - Date.parse(check.checked_at)) > 125_000 ? 'unknown' : check.state
    // A slow answer is still an answer: red is kept for none.
    const slow = state === 'ok' && !!check.ms && latencyTone(check.ms) !== 'good'
    const tone = state === 'ok' ? slow ? 'warn' : 'good' : state === 'bad' ? 'bad' : 'idle'
    return <span className='flex items-center gap-1.5 whitespace-nowrap text-[14px] tabular-nums'>
        {label && <span className='text-muted-foreground'>{label}</span>}
        <span aria-hidden className={cn('size-2 shrink-0 rounded-full', toneDot[state === 'ok' ? 'good' : tone])} />
        <span className={toneText[tone]}>{state === 'ok' ? check.ms ? check.ms + ' мс' : 'Отвечает' : state === 'bad' ? 'Не отвечает' : 'Проверяем'}</span>
    </span>
}

function Line({ title, to, name, hint, side, below, problem }: { title: string; to: string; name: ReactNode; hint?: string; side?: ReactNode; below?: ReactNode; problem?: string }) {
    return <div className='flex flex-wrap items-start justify-between gap-x-4 gap-y-1 py-3 first:pt-0 last:pb-0'>
        <div className='min-w-0 flex-[1_1_11rem]'>
            <h2 className='text-[13px] text-muted-foreground'>{title}</h2>
            <Link to={to} className='mt-0.5 block text-[17px] font-semibold leading-snug hover:text-tint [overflow-wrap:anywhere]'>{name}</Link>
            {below && <div className='mt-1.5 flex flex-wrap gap-x-5 gap-y-1'>{below}</div>}
            {hint && <p className='mt-0.5 text-[13px] leading-snug text-muted-foreground [overflow-wrap:anywhere]'>{hint}</p>}
            {problem && <p className='mt-0.5 text-[13px] leading-snug text-warning'>{problem}</p>}
        </div>
        {side && <div className='shrink-0 pt-5'>{side}</div>}
    </div>
}

const nameOf = (row: ServerRow) => row.name ? withCountryFlag(row.name, row.country) : row.check.state === 'bad' ? 'Нет рабочего сервера' : 'Подбираем сервер'
const bad = (check: Check) => check.state === 'bad' ? check.reason : undefined

// The way out, in the order the traffic takes it: the server of the main
// route, the server in front of the proxy, and the proxy itself.
export function ConnectionRows({ overview, route }: { overview: Overview; route: string }) {
    const { main, proxy_server: server, proxy } = overview
    return <div className='divide-y divide-ink/10'>
        {main && <Line title='Основной сервер' to='/servers' name={nameOf(main)}
            hint={[route, main.source && 'подписка ' + main.source].filter(Boolean).join(' · ')}
            side={<Result check={main.check} />} problem={bad(main.check)} />}
        {server && <Line title='Сервер для прокси' to='/servers' name={nameOf(server)}
            hint={[server.pool ? 'Пул «' + server.pool + '»' : 'Выбран вручную', server.source && 'подписка ' + server.source].filter(Boolean).join(' · ')}
            side={<Result check={server.check} />} problem={bad(server.check)} />}
        {proxy && <Line title='Прокси' to='/settings/exit-proxy' name={proxy.label ? <ProxyLabel label={proxy.label} /> : 'Выходной прокси'}
            hint='«Напрямую» — только проверка, что прокси принимает подключения. Ваш трафик так не ходит.'
            below={<><Result label='Через сервер' check={proxy.via} /><Result label='Напрямую' check={proxy.direct} /></>} problem={bad(proxy.via)} />}
    </div>
}
