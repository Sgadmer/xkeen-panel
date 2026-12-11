import { useState } from 'react'
import { Link } from 'react-router-dom'
import { Group, Row, Switch } from '@/components/ios'
import { ProtectionWarning } from '@/components/protectionWarning'
import type { ExitProxyChange, ExitProxyControls } from '@/hooks/useExitProxy'
import { aiServiceIds, isAiService } from '@/lib/aiServiceGroup'

const aiNames = { claude: 'Claude', openai: 'ChatGPT', ai: 'AI', analytics: 'Аналитика и диагностика' }

export function CardExitProxy({ controls, id, name, direct, mode }: {
    controls: ExitProxyControls; id: string; name: string; direct: boolean; mode?: 'proxy' | 'vpn_fallback' | 'blocked'
}) {
    const [warning, setWarning] = useState(false)
    const { query, change, busy } = controls
    const policy = query.data
    if (!policy) return null
    const individual = policy.services?.[id] ?? policy.default_services
    const forced = !direct && policy.all_traffic
    function apply(patch: ExitProxyChange) {
        change.mutate(patch, { onSuccess: () => setWarning(false) })
    }
    return <div className='mt-2 border-t border-separator pt-2 text-sm'>
        <div className='flex min-h-10 items-center justify-between gap-3'>
            <span className='font-medium'>Использовать прокси</span>
            <Switch label={'Использовать прокси · ' + name} checked={forced || individual} disabled={busy || forced || !!policy.pending_id}
                onChange={on => {
                    change.reset()
                    if (!on && isAiService(id)) setWarning(true)
                    else apply({ services: { [id]: on } })
                }} />
        </div>
        {direct ? <p className='text-muted-foreground'>Применится при выборе VPN.</p>
            : forced && <p className='text-muted-foreground'>Прокси включён общей настройкой.</p>}
        {policy.pending_id && !direct && (forced || individual) && <p role='status' className='text-warning'>Ожидаем подключения выходного прокси.</p>}
        {policy.vacant && !policy.pending_id && !direct && (forced || individual) && <p role='status' className='text-warning'>
            {policy.waiting_for_proxy ? 'Kill switch блокирует соединения до выбора рабочего прокси.' : 'Выходной прокси не выбран. Соединения идут через VPN.'}
        </p>}
        {!policy.configured && !policy.pending_id && (forced || individual) && <Link to='/settings/exit-proxy' className='text-tint'>{policy.vacant ? 'Выбрать выходной прокси' : 'Настроить выходной прокси'}</Link>}
        {policy.configured && !policy.pending_id && !direct && (forced || individual) && mode && <p role='status' className={mode === 'proxy' ? 'text-muted-foreground' : 'text-warning'}>
            {mode === 'proxy' ? 'Через выходной прокси' : mode === 'vpn_fallback' ? 'Резерв через VPN' : 'Заблокировано'}
        </p>}
        {warning && <ProtectionWarning title={`Отключить прокси для ${name}?`} confirmLabel={`Отключить только для ${name}`}
            secondaryAction={{ label: 'Отключить для всей группы AI и аналитики', onConfirm: () => apply({ service_scope: 'disable_ai' }) }}
            busy={busy} error={change.error?.message} onConfirm={() => apply({ services: { [id]: false } })}
            onCancel={() => { setWarning(false); change.reset() }}>
            {policy.configured && !direct && <p>У сервиса изменится выходной IP. Новые соединения будут выходить с IP выбранного VPN.</p>}
            <p>{id === 'analytics'
                ? 'Если AI-карточки останутся на выходном прокси, запросы приложений и аналитики могут получить разные выходные IP.'
                : `Если аналитика останется на выходном прокси, запросы ${name} и аналитики могут получить разные выходные IP.`}</p>
            <p className='text-muted-foreground'>В группу входят Claude, ChatGPT, AI и «Аналитика и диагностика».</p>
        </ProtectionWarning>}
    </div>
}

export function ExitProxyPolicySettings({ controls, disabled }: { controls: ExitProxyControls; disabled: boolean }) {
    const [warning, setWarning] = useState<'services' | 'all_traffic' | 'kill_switch' | null>(null)
    const { query, change, busy } = controls
    const policy = query.data
    if (!policy) return null
    const selections = Object.values(policy.services ?? {})
    const count = selections.filter(Boolean).length
    const partial = count > 0 && count < selections.length
    const all = selections.length > 0 ? count === selections.length : policy.default_services
    const affected = aiServiceIds.filter(id => policy.services?.[id] === false)
    const locked = disabled || busy
    const masterLocked = locked || policy.all_traffic
    function apply(patch: ExitProxyChange) {
        change.mutate(patch, { onSuccess: () => setWarning(null) })
    }
    const cancel = () => { setWarning(null); change.reset() }
    const ask = (type: typeof warning) => { change.reset(); setWarning(type) }
    return <Group title='Маршрутизация' footer='Локальная сеть, прямые исключения и устройства вне политики XKeen используют свои маршруты.'>
        <Row label='Прокси для сервисов' hint={partial ? `Включено у ${count} из ${selections.length}` : 'Выбор для встроенных и пользовательских карточек.'}
            trailing={!partial && <Switch label='Прокси для сервисов' checked={all} disabled={masterLocked}
                onChange={on => on ? apply({ service_scope: 'all' }) : ask('services')} />} />
        {partial && <div className='flex flex-wrap items-center gap-x-4'>
            <button type='button' disabled={masterLocked} className='min-h-11 text-tint disabled:opacity-40' onClick={() => apply({ service_scope: 'all' })}>Включить у всех</button>
            <button type='button' disabled={masterLocked} className='min-h-11 text-tint disabled:opacity-40' onClick={() => ask('services')}>Отключить…</button>
        </div>}
        <Row label='Для всего VPN-трафика' hint={policy.all_traffic
            ? 'Прокси включён для всех VPN-маршрутов. Выбор карточек сохранён.'
            : 'Включает прокси и для остальных сайтов, когда они идут через VPN. Иначе незнакомые адреса приложений следуют обычным правилам панели.'}
            trailing={<Switch label='Для всего VPN-трафика' checked={policy.all_traffic} disabled={locked}
                onChange={on => !on && affected.length > 0 ? ask('all_traffic') : apply({ all_traffic: on })} />} />
        <Row label='Kill switch прокси' hint={policy.kill_switch
            ? 'При недоступности прокси соединение блокируется.'
            : 'При недоступности прокси разрешён резервный выход через выбранный VPN.'}
            trailing={<Switch label='Kill switch прокси' checked={policy.kill_switch} disabled={locked}
                onChange={on => on ? apply({ kill_switch: true }) : ask('kill_switch')} />} />
        {change.error && !warning && <p role='alert' className='py-2 text-sm text-destructive'>{change.error.message}</p>}
        {warning === 'services' && <ProtectionWarning title='Отключить прокси также для AI и аналитики?'
            confirmLabel='Отключить у всех, кроме AI и аналитики' onConfirm={() => apply({ service_scope: 'except_ai' })}
            secondaryAction={{ label: 'Отключить прокси у всех сервисов', onConfirm: () => apply({ service_scope: 'none' }) }}
            busy={busy} error={change.error?.message} onCancel={cancel}>
            <p>У сервисов, для которых вы отключите прокси, изменится выходной IP. Новые соединения будут выходить с IP выбранного VPN.</p>
            <p className='text-muted-foreground'>Первый вариант сохранит текущий выбор у Claude, ChatGPT, AI и аналитики.</p>
        </ProtectionWarning>}
        {warning === 'all_traffic' && <ProtectionWarning title='Выключить прокси для всего VPN-трафика?' confirmLabel='Вернуть выбор карточек'
            onConfirm={() => apply({ all_traffic: false })} onCancel={cancel} busy={busy} error={change.error?.message}>
            <p>С IP выбранного VPN будут выходить следующие карточки группы AI и аналитики: <strong>{affected.map(id => aiNames[id]).join(', ')}</strong>.</p>
            <p className='text-muted-foreground'>В остальных карточках также вступит в силу их сохранённый выбор.</p>
        </ProtectionWarning>}
        {warning === 'kill_switch' && <ProtectionWarning title='Разрешить резерв через VPN?' confirmLabel='Разрешить резерв через VPN'
            onConfirm={() => apply({ kill_switch: false })} onCancel={cancel} busy={busy} error={change.error?.message}>
            <p>Если выходной прокси перестанет отвечать, сервисы смогут увидеть IP выбранного VPN.</p>
        </ProtectionWarning>}
    </Group>
}
