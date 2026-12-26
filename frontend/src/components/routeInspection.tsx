import { useState } from 'react'
import { useMutation } from '@tanstack/react-query'
import { Group } from '@/components/ios'
import { api } from '@/lib/api'

type Inspection = {
    domain: string
    service: string
    rule: string
    route: string
    dns: string
    protection: string
    udp: string
    observed?: string
    started?: string
}

export function RouteInspection() {
    const [domain, setDomain] = useState('')
    const check = useMutation({
        mutationFn: (name: string) => api.post<Inspection>('/api/route-check', { domain: name }),
    })
    const data = check.data
    return (
        <Group title='Проверить маршрут' footer='Расчёт по домену. Адрес, страна и порт назначения могут изменить маршрут. Панель не открывает сайт и не измеряет внешний IP.'>
            <form className='flex flex-wrap items-center gap-2 py-3' onSubmit={event => {
                event.preventDefault()
                if (domain.trim() && !check.isPending) check.mutate(domain.trim())
            }}>
                <input type='text' inputMode='url' autoCapitalize='none' autoComplete='off' spellCheck={false}
                    aria-label='Домен сайта' placeholder='example.com' required maxLength={254}
                    value={domain} disabled={check.isPending} onChange={event => { setDomain(event.target.value); check.reset() }}
                    className='min-w-0 flex-1 rounded-xl bg-fill px-3 py-2 text-base text-foreground outline-none focus-visible:ring-2 focus-visible:ring-tint' />
                <button type='submit' className='rounded-xl bg-tint px-4 py-2 font-semibold text-background disabled:opacity-50'
                    disabled={check.isPending || !domain.trim()}>{check.isPending ? 'Проверяем…' : 'Проверить'}</button>
            </form>
            {check.error && <p role='alert' className='pb-3 text-sm text-destructive'>{check.error.message}</p>}
            {data && <div aria-live='polite' className='pb-3'>
                <p className='mb-2 font-semibold [overflow-wrap:anywhere]'>{data.domain}</p>
                <dl className='grid grid-cols-[auto_minmax(0,1fr)] gap-x-3 gap-y-2 text-sm'>
                    {Object.entries({
                        'Сервис': data.service, 'Правило': data.rule, 'Маршрут': data.route,
                        DNS: data.dns, 'Защита при сбое': data.protection, 'UDP 443 и 8443': data.udp,
                    }).map(([label, value]) => <div key={label} className='contents'>
                        <dt className='text-muted-foreground'>{label}</dt><dd className='text-right [overflow-wrap:anywhere]'>{value}</dd>
                    </div>)}
                </dl>
                <div className='mt-3 border-t pt-3 text-sm'>
                    <p className='font-semibold'>Активное соединение в Mihomo</p>
                    <p className='mt-1 text-muted-foreground'>{data.observed && data.started
                        ? data.observed + ' · с ' + new Date(data.started).toLocaleString('ru-RU')
                        : 'Не проверено. Откройте сайт на устройстве в домашней сети и повторите проверку.'}</p>
                </div>
            </div>}
        </Group>
    )
}
