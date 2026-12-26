import { useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Group, Row, Switch } from '@/components/ios'
import { api } from '@/lib/api'

type Entry = { time: string; name: string; type: string; path: 'local' | 'vpn' | 'proxy' | 'none'; card: string; result: string; ms: number }
type Journal = { entries: Entry[]; failures?: Entry[]; listening: boolean }

const key = ['dns-journal']
const pathLabel: Record<Entry['path'], string> = {
    vpn: 'Через VPN',
    proxy: 'Через VPN и прокси',
    local: 'Роутер (напрямую)',
    none: 'Нет пути — отказ',
}
const resultLabel: Record<string, string> = {
    ok: 'ответ', cached: 'из кэша', failed: 'ошибка', no_route: 'отклонён', busy: 'перегрузка', timeout: 'нет ответа',
}
const time = new Intl.DateTimeFormat('ru-RU', { hour: '2-digit', minute: '2-digit', second: '2-digit' })

// Recent questions of the home network and the path each one took.
export function DnsJournal() {
    const client = useQueryClient()
    const [open, setOpen] = useState(false)
    const [filter, setFilter] = useState('')
    const [failed, setFailed] = useState(false)
    const query = useQuery({ queryKey: key, queryFn: () => api.get<Journal>('/api/dns/journal'), enabled: open, refetchInterval: open ? 5000 : false })
    const clear = useMutation({ mutationFn: () => api.del('/api/dns/journal'), onSuccess: () => void client.invalidateQueries({ queryKey: key }) })
    const needle = filter.trim().toLowerCase()
    const entries = ((failed ? query.data?.failures : query.data?.entries) ?? []).filter(e => !needle || e.name.includes(needle))
    return <Group title='Журнал DNS'
        footer='Последние 200 вопросов устройств из политики: имя, путь и результат. Хранится только в памяти панели, без адресов устройств, и исчезает при её перезапуске.'>
        <Row label={open ? 'Скрыть журнал' : 'Показать журнал'} tone='tint' onClick={() => setOpen(!open)} />
        {open && <>
            <div className='py-3'>
                <input aria-label='Фильтр по имени' value={filter} onChange={event => setFilter(event.target.value)} placeholder='Фильтр по имени, например claude'
                    autoCapitalize='none' spellCheck={false}
                    className='w-full rounded-xl border border-white/10 bg-fill px-3 py-2 text-[16px] outline-none focus:border-tint' />
            </div>
            <Row label='Только ошибки' hint='Последние 200 неудачных вопросов хранятся отдельно и не вытесняются обычными.'
                trailing={<Switch label='Показать только ошибки DNS' checked={failed} onChange={setFailed} />} />
            {query.isPending && <Row label='Читаем журнал…' />}
            {query.error && <Row label='Не удалось прочитать журнал' hint={query.error.message} />}
            {query.data && !query.data.listening && <Row label='Служба DNS домашней сети не запущена' />}
            {query.data && entries.length === 0 && <Row label={needle ? 'Нет совпадений' : failed ? 'Ошибок не было' : 'Пока пусто'} />}
            {entries.length > 0 && <ul className='divide-y divide-white/10'>
                {entries.map((e, i) => <li key={i} className='py-2 text-[13px]'>
                    <div className='flex items-baseline justify-between gap-2'>
                        <span className='min-w-0 break-all font-mono text-[14px]'>{e.name} <span className='text-muted-foreground'>{e.type}</span></span>
                        <span className='shrink-0 text-muted-foreground'>{time.format(new Date(e.time))}</span>
                    </div>
                    <div className={e.path === 'none' || e.result === 'failed' || e.result === 'timeout' || e.result === 'busy' ? 'text-warning' : 'text-muted-foreground'}>
                        {pathLabel[e.path]}{e.card ? ` · карточка ${e.card}` : ''} · {resultLabel[e.result] ?? e.result} · {e.ms} мс
                    </div>
                </li>)}
            </ul>}
            <Row label='Очистить журнал' disabled={clear.isPending} onClick={() => clear.mutate()} />
        </>}
    </Group>
}
