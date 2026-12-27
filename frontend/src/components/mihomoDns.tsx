import { useEffect, useState } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Group, Row } from '@/components/ios'
import { DnsJournal } from '@/components/dnsJournal'
import { ProtectionWarning } from '@/components/protectionWarning'
import { ApiError, api } from '@/lib/api'

type Preset = { id: string; name: string; servers: string[] }
type Dns = {
    lan?: { listening: boolean; encrypted: number; local: number; failed: number
        load?: { active: number; peak: number; idle_tcp: number; waiting: number; vpn: number; proxy: number; local: number }
        counts?: { cached: number; busy: number; tcp_full: number; timeout: number; invalid: number; servfail: number; other_code: number; slow: number; no_route: number; upstream: number }
    }
    fake?: { available: boolean; enabled: boolean; active: boolean }
    mode: 'router' | 'secure'
    preset?: string
    servers?: string[]
    presets: Preset[]
    foreign: boolean
    foreign_servers?: string[]
}
type Wanted = { mode: 'router' | 'secure'; preset?: string; servers?: string[] }

const key = ['mihomo-dns']
const path = '/api/dns'
const CUSTOM = 'custom'
const field = 'w-full rounded-xl border border-ink/10 bg-fill px-3 py-2 text-[16px] outline-none focus:border-tint disabled:opacity-50'

// Whom the core itself asks for addresses. The devices of the home network
// keep asking the router either way.
export function MihomoDns() {
    const client = useQueryClient()
    const query = useQuery({ queryKey: key, queryFn: () => api.get<Dns>(path) })
    const data = query.data
    const [secure, setSecure] = useState(false)
    const [preset, setPreset] = useState('cloudflare')
    const [own, setOwn] = useState('')
    const [confirming, setConfirming] = useState<Wanted | null>(null)
    const [notice, setNotice] = useState('')
    useEffect(() => {
        if (!data) return
        setSecure(data.mode === 'secure')
        setPreset(data.preset || 'cloudflare')
        setOwn((data.servers ?? []).join('\n'))
    }, [data])
    const save = useMutation({
        mutationFn: (wanted: Wanted) => api.put<Dns>(path, wanted),
        onSuccess: (next, wanted) => {
            client.setQueryData(key, next)
            setConfirming(null)
            setNotice(wanted.mode === 'secure' ? 'Ядро проверило новый DNS и перешло на него.' : 'Ядро снова спрашивает адреса у роутера.')
        },
        onError: error => {
            // The panel has already put the previous settings back.
            if (error instanceof ApiError) void client.invalidateQueries({ queryKey: key })
        },
    })
    const addresses = useMutation({
        mutationFn: (enabled: boolean) => api.put<Dns>(`${path}/service-addresses`, { enabled }),
        onSuccess: next => client.setQueryData(key, next),
    })
    if (!data) return <Group title='DNS ядра Mihomo'><Row label={query.isPending ? 'Читаем настройки…' : 'Не удалось прочитать настройки DNS'} hint={query.error?.message} /></Group>
    const lan = data.lan && <Group title='DNS домашней сети'
        footer='Показаны запросы, полученные службой с запуска панели. Приложения со своим зашифрованным DNS могут обращаться к другим серверам.'>
        <Row label='Служба DNS' detail={data.lan.listening ? 'Слушает сеть' : 'Недоступна'}
            hint='Для внешних имён используется DNS через HTTPS по маршруту VPN. Локальные имена и прямые доменные исключения обрабатывает роутер.' />
        <Row label='Ответы через VPN' detail={String(data.lan.encrypted)} />
        <Row label='Ответы роутера' detail={String(data.lan.local)} />
        {data.lan.load && <>
            <Row label='Активные запросы' detail={String(data.lan.load.active)}
                hint={`VPN ${data.lan.load.vpn} · С прокси ${data.lan.load.proxy} · вместе до 28 · Роутер ${data.lan.load.local} из 48 · В очереди ${data.lan.load.waiting} · Больше всего сразу ${data.lan.load.peak}`} />
            <Row label='Ожидающие TCP-соединения' detail={String(data.lan.load.idle_tcp)} />
        </>}
        {data.lan.counts && <>
            <Row label='Ответы из кэша' detail={String(data.lan.counts.cached)} hint='До 10 секунд в пределах одного маршрута и срока действия записи.' />
            <Row label='Отказы при перегрузке' detail={String(data.lan.counts.busy + data.lan.counts.tcp_full)} />
            <Row label='Дольше секунды' detail={String(data.lan.counts.slow)} />
            <Row label='Истекло время ожидания' detail={String(data.lan.counts.timeout)} />
            <Row label='Ошибки пересылки' detail={String(data.lan.counts.upstream)} />
            <Row label='Нет доступного маршрута' detail={String(data.lan.counts.no_route)} />
            <Row label='Ошибки ответа' detail={String(data.lan.counts.servfail + data.lan.counts.other_code + data.lan.counts.invalid)}
                hint={`SERVFAIL ${data.lan.counts.servfail} · Другие коды ${data.lan.counts.other_code} · Некорректный пакет ${data.lan.counts.invalid}`} />
        </>}
        <Row label='Всего ошибок' detail={String(data.lan.failed)} hint='Если защищённый маршрут недоступен, запрос не повторяется напрямую.' />
        <Row label='Обновить счётчики' disabled={query.isFetching} onClick={() => void query.refetch()} tone='tint' />
    </Group>
    const fast = data.fake && <Group title='Быстрое открытие сайтов'
        footer='Устройство сразу получает служебный адрес 198.18.x.x, а настоящий ищет другой конец VPN или прокси. Без этого перед открытием сайта вопрос DNS сначала идёт через весь маршрут. Если служебный адрес недоступен, используется настоящий по тому же маршруту.'>
        <Row label={addresses.isPending ? 'Применяем…' : data.fake.enabled ? 'Выключить' : 'Включить'} disabled={addresses.isPending} tone='tint'
            detail={!data.fake.enabled ? 'Выключено' : data.fake.active ? 'Работает' : 'Ждёт ядро'}
            onClick={() => addresses.mutate(!data.fake?.enabled)} />
        {addresses.error && <p role='alert' className='py-3 text-sm text-destructive'>{addresses.error.message}</p>}
    </Group>
    const journal = data.lan && <DnsJournal />
    if (data.foreign) {
        return <>{lan}{fast}{journal}<Group title='DNS ядра Mihomo' footer='Эти настройки пришли вместе с профилем Mihomo. Панель их показывает, но не меняет.'>
            <Row label='Свои настройки профиля' hint={(data.foreign_servers ?? []).join(', ') || 'Серверы DNS заданы в профиле.'} />
        </Group></>
    }

    const wanted: Wanted = !secure ? { mode: 'router' }
        : preset === CUSTOM ? { mode: 'secure', preset: CUSTOM, servers: own.split(/\r?\n/).map(line => line.trim()).filter(Boolean) }
            : { mode: 'secure', preset }
    const same = wanted.mode === data.mode && (wanted.mode === 'router' || wanted.preset === data.preset && (wanted.preset !== CUSTOM || (wanted.servers ?? []).join('\n') === (data.servers ?? []).join('\n')))
    const ready = !same && !save.isPending && (wanted.preset !== CUSTOM || (wanted.servers?.length ?? 0) > 0)
    const chosen = data.presets.find(item => item.id === preset)
    const apply = () => {
        save.reset()
        setNotice('')
        if (wanted.mode === 'secure') setConfirming(wanted)
        else save.mutate(wanted)
    }

    return <>{lan}{fast}{journal}<Group title='DNS ядра Mihomo' footer='Эта настройка определяет, как само ядро находит серверы профиля и сайты. DNS устройств домашней сети настраивается отдельно.'>
        <fieldset disabled={save.isPending} className='divide-y divide-ink/10' aria-label='DNS ядра'>
            <label className='flex min-h-16 cursor-pointer items-center gap-3 py-3'>
                <input type='radio' name='core-dns' checked={!secure} onChange={() => setSecure(false)} className='size-5 shrink-0 accent-check' />
                <span className='min-w-0 flex-1'>
                    <span className='flex flex-wrap items-center gap-x-2 gap-y-1 text-[17px]'>Как у роутера <span className='rounded-full bg-tint/10 px-2 py-0.5 text-xs font-medium text-tint'>Рекомендуется</span></span>
                    <span className='mt-1 block text-[13px] text-muted-foreground'>Ядро спрашивает адреса у роутера, как любая программа на нём.</span>
                </span>
            </label>
            <label className='flex min-h-16 cursor-pointer items-center gap-3 py-3'>
                <input type='radio' name='core-dns' checked={secure} onChange={() => setSecure(true)} className='size-5 shrink-0 accent-check' />
                <span className='min-w-0 flex-1'>
                    <span className='block text-[17px]'>Зашифрованный DNS</span>
                    <span className='mt-1 block text-[13px] text-muted-foreground'>Ядро спрашивает выбранную службу по зашифрованному каналу, минуя DNS провайдера.</span>
                </span>
            </label>
        </fieldset>
        {secure && <div className='space-y-3 py-3'>
            <label className='block text-[13px] text-muted-foreground'>Служба
                <select aria-label='Служба DNS' value={preset} disabled={save.isPending} onChange={event => setPreset(event.target.value)} className={field + ' mt-1 min-h-11'}>
                    {data.presets.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
                    <option value={CUSTOM}>Свои адреса</option>
                </select>
            </label>
            {preset === CUSTOM
                ? <label className='block text-[13px] text-muted-foreground'>Адреса, по одному в строке — до четырёх
                    <textarea aria-label='Адреса DNS' value={own} rows={3} disabled={save.isPending} spellCheck={false} autoCapitalize='none' onChange={event => setOwn(event.target.value)}
                        placeholder={'https://dns.example.org/dns-query\ntls://dns.example.org'} className={field + ' mt-1 min-h-24 resize-y font-mono text-[15px]'} />
                    <span className='mt-1 block'>Подойдут адреса https:// и tls://. Хотя бы один должен быть зашифрованным.</span>
                </label>
                : chosen && <p className='break-all text-[13px] text-muted-foreground'>{chosen.servers.join(' · ')}</p>}
        </div>}
        <Row label={save.isPending ? 'Применяем и проверяем…' : 'Применить'} tone='tint' disabled={!ready} onClick={apply} />
        {notice && <p role='status' className='py-3 text-sm text-tint'>{notice}</p>}
        {!confirming && save.error && <p role='alert' className='py-3 text-sm text-destructive'>{save.error.message}</p>}
        {confirming && <ProtectionWarning title='Перевести ядро на зашифрованный DNS?' confirmLabel='Перевести' busy={save.isPending} error={save.error?.message}
            onCancel={() => { if (!save.isPending) { setConfirming(null); save.reset() } }} onConfirm={() => save.mutate(confirming)}>
            <p>Ядро начнёт искать адреса серверов через выбранную службу. Сразу после применения панель проверит, что ядро получает ответы.</p>
            <p className='rounded-xl bg-warning/10 p-3 text-warning'>Если служба с вашего роутера недоступна, панель сама вернёт прежние настройки. Открытые соединения при этом не рвутся.</p>
        </ProtectionWarning>}
    </Group></>
}
