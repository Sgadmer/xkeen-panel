import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Group, Row } from '@/components/ios'
import { ApiError, api } from '@/lib/api'

type Mode = 'off' | 'policy' | 'all'
type View = { mode: Mode; router_active: boolean; router_error?: string }

const key = ['ipv6-block']
const path = '/api/ipv6-block'
const field = 'w-full rounded-xl border border-white/10 bg-fill px-3 py-2 text-[16px] outline-none focus:border-tint disabled:opacity-50'

const options: { value: Mode; label: string; hint: string }[] = [
    { value: 'policy', label: 'Для устройств через VPN и прокси',
        hint: 'Устройства через VPN и прокси не ходят в интернет по IPv6 даже через туннель — сайты сразу открываются по IPv4. Устройства «Напрямую» пользуются IPv6, если он есть у провайдера.' },
    { value: 'all', label: 'Для всех устройств',
        hint: 'IPv6 в интернет закрыт и для устройств «Напрямую». Правило ставится на роутере.' },
    { value: 'off', label: 'Выключено',
        hint: 'Устройства через VPN и прокси ходят по IPv6 через туннель по обычным правилам. Напрямую, мимо туннеля, IPv6 у них не выпускается и в этом режиме.' },
]

// Whether IPv6 to the internet is refused. Local IPv6 always keeps working.
export function IPv6Block() {
    const client = useQueryClient()
    const query = useQuery({ queryKey: key, queryFn: () => api.get<View>(path) })
    const save = useMutation({
        mutationFn: (mode: Mode) => api.put<View>(path, { mode }),
        onSuccess: next => client.setQueryData(key, next),
        onError: error => {
            // The panel keeps the previous mode on failure.
            if (error instanceof ApiError) void client.invalidateQueries({ queryKey: key })
        },
    })
    const data = query.data
    if (!data) return <Group title='IPv6'><Row label={query.isPending ? 'Читаем настройку…' : 'Не удалось прочитать настройку IPv6'} hint={query.error?.message} /></Group>
    const chosen = options.find(option => option.value === data.mode) ?? options[0]
    return <Group title='IPv6'
        footer='Локальные адреса IPv6 (fe80::, fd00:: и другие адреса внутри домашней сети) продолжают работать в любом режиме: блокируется только выход в интернет.'>
        <div className='space-y-2 py-3'>
            <label className='block text-[13px] text-muted-foreground'>Блокировать IPv6
                <select aria-label='Блокировать IPv6' value={data.mode} disabled={save.isPending}
                    onChange={event => { save.reset(); save.mutate(event.target.value as Mode) }} className={field + ' mt-1 min-h-11'}>
                    {options.map(option => <option key={option.value} value={option.value}>
                        {option.label}{option.value === 'policy' ? ' (рекомендуется)' : ''}
                    </option>)}
                </select>
            </label>
            <p className='text-[13px] text-muted-foreground'>{chosen.hint}</p>
            {save.isPending && <p role='status' className='text-sm text-muted-foreground'>Применяем…</p>}
            {save.error && <p role='alert' className='text-sm text-destructive'>{save.error.message}</p>}
            {data.router_error && <p role='alert' className='text-sm text-warning'>{data.router_error}</p>}
        </div>
    </Group>
}
