import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { Group, PageTitle } from '@/components/ios'
import { AddExitProxyForm } from '@/components/addExitProxyForm'
import { proxyAddress, SavedExitProxyCard } from '@/components/savedExitProxyCard'
import { ExitProxyPolicySettings } from '@/components/exitProxyControls'
import { ProtectionWarning } from '@/components/protectionWarning'
import { exitCardsKey, exitCardsPath, exitProxyKey, useExitProxy, type ExitProxyCard, type ExitProxyLibrary, type ExitProxyScope } from '@/hooks/useExitProxy'
import { useStatus } from '@/hooks/usePanelData'
import { aiServiceIds } from '@/lib/aiServiceGroup'
import { api } from '@/lib/api'

type Choice = { card: ExitProxyCard; added: boolean }
type Removal = { card: ExitProxyCard; state: 'saved' | 'active' | 'pending'; killSwitch: boolean; allTraffic: boolean }

export function ExitProxyPage() {
    const status = useStatus()
    const supported = status.data?.core === 'mihomo'
    const controls = useExitProxy(supported)
    const client = useQueryClient()
    const library = useQuery({
        queryKey: exitCardsKey,
        queryFn: () => api.get<ExitProxyLibrary>(exitCardsPath),
        enabled: supported,
        refetchInterval: query => query.state.data?.pending_id ? 5000 : false,
    })
    const policy = controls.query.data
    const [choice, setChoice] = useState<Choice | null>(null)
    const [removal, setRemoval] = useState<Removal | null>(null)
    const [saving, setSaving] = useState(false)
    const [testing, setTesting] = useState('')
    const [applying, setApplying] = useState(false)
    const [deleting, setDeleting] = useState(false)
    const [error, setError] = useState<{ id: string; text: string } | null>(null)
    const [notice, setNotice] = useState('')
    const busy = saving || !!testing || applying || deleting || controls.busy
    const cards = library.data?.cards ?? []
    const active = library.data?.active_id
    const pending = library.data?.pending_id
    const vacant = library.data?.vacant
    const previousPending = useRef<string | undefined>(undefined)

    useEffect(() => {
        if (previousPending.current && !pending) {
            const previous = previousPending.current
            setError(current => current?.id === previous ? null : current)
            void client.invalidateQueries({ queryKey: exitProxyKey })
            void client.invalidateQueries({ queryKey: ['service-routes'] })
        }
        previousPending.current = pending
    }, [pending, client])

    function storeCard(card: ExitProxyCard) {
        client.setQueryData<ExitProxyLibrary>(exitCardsKey, old => {
            if (!old) return old
            const entries = old.cards ?? []
            const exists = entries.some(item => item.id === card.id)
            return { ...old, cards: exists ? entries.map(item => item.id === card.id ? card : item) : [...entries, card] }
        })
    }

    function onAdded(card: ExitProxyCard) {
        storeCard(card)
        void client.invalidateQueries({ queryKey: exitCardsKey })
        setError(null)
        if (card.active) { setNotice('Этот прокси уже выбран.'); return }
        setNotice('')
        setChoice({ card, added: true })
    }

    async function check(card: ExitProxyCard) {
        if (busy) return
        setTesting(card.id)
        setError(null)
        setNotice('')
        try {
            const result = await api.post<ExitProxyCard>(exitCardsPath + '/' + encodeURIComponent(card.id) + '/test', {})
            storeCard(result)
            void client.invalidateQueries({ queryKey: exitCardsKey })
        } catch (cause) {
            setError({ id: card.id, text: cause instanceof Error ? cause.message : 'Не удалось проверить прокси.' })
        } finally { setTesting('') }
    }

    async function activate(scope: ExitProxyScope) {
        if (!choice || busy) return
        const card = choice.card
        setApplying(true)
        setError(null)
        setNotice('')
        try {
            const next = await api.post<ExitProxyLibrary>(exitCardsPath + '/' + encodeURIComponent(card.id) + '/apply', { scope })
            client.setQueryData(exitCardsKey, next)
            if (next.active_id === card.id) {
                const failedProbe = next.cards.find(item => item.id === card.id)?.last_check?.ok === false
                setNotice(failedProbe && !policy?.kill_switch
                    ? 'Прокси выбран. До восстановления связи разрешён резерв через VPN.'
                    : 'Выбран прокси ' + proxyAddress(card) + '.')
            }
            setChoice(null)
        } catch (cause) {
            setError({ id: card.id, text: cause instanceof Error ? cause.message : 'Не удалось применить прокси.' })
        } finally {
            await Promise.all([
                client.invalidateQueries({ queryKey: exitCardsKey }),
                client.invalidateQueries({ queryKey: exitProxyKey }),
                client.invalidateQueries({ queryKey: ['service-routes'] }),
            ])
            if (client.getQueryData<ExitProxyLibrary>(exitCardsKey)?.pending_id === card.id) setChoice(null)
            setApplying(false)
        }
    }

    function askDelete(card: ExitProxyCard) {
        if (!policy || busy) return
        const state = card.id === pending ? 'pending' : card.id === active ? 'active' : 'saved'
        setError(null)
        setNotice('')
        setRemoval({ card, state, killSwitch: policy.kill_switch, allTraffic: policy.all_traffic })
    }

    async function remove() {
        if (!removal || busy) return
        setDeleting(true)
        const { card, state, killSwitch, allTraffic } = removal
        try {
            const next = await api.del<ExitProxyLibrary>(exitCardsPath + '/' + encodeURIComponent(card.id), { state, kill_switch: killSwitch, all_traffic: allTraffic })
            client.setQueryData(exitCardsKey, next)
            setNotice('Прокси ' + proxyAddress(card) + ' удалён.')
        } catch (cause) {
            setError({ id: card.id, text: cause instanceof Error ? cause.message : 'Не удалось удалить прокси.' })
        } finally {
            await Promise.all([
                client.invalidateQueries({ queryKey: exitCardsKey }),
                client.invalidateQueries({ queryKey: exitProxyKey }),
                client.invalidateQueries({ queryKey: ['service-routes'] }),
            ])
            setRemoval(null)
            setDeleting(false)
        }
    }

    const loadError = status.error ?? controls.query.error ?? library.error
    const replaces = !!choice && !!(active || pending) && (active || pending) !== choice.card.id
    const guarded = replaces && !!policy && (policy.all_traffic || aiServiceIds.some(id => policy.services[id] ?? policy.default_services))
    return <>
        <PageTitle title='Выходной прокси' back={{ to: '/settings', label: 'Настройки' }}
            subtitle='Роутер подключается к выбранному прокси через VPN.' />
        {loadError && <p role='alert' className='px-1 text-sm text-destructive'>{loadError.message}</p>}
        {(!status.data || supported && (!policy || !library.data)) && !loadError && <p role='status'>Загружаем прокси…</p>}
        {status.data && !supported && <p className='rounded-card bg-card p-4'>Выходной прокси доступен при работающем ядре Mihomo.</p>}
        {supported && policy && library.data && <>
            <div className='grid grid-cols-1 items-start gap-5 lg:grid-cols-2'>
                <div className='min-w-0 space-y-5'>
                    {cards.length > 0 && <Group title='Сохранённые прокси'>
                        {cards.map(card => <SavedExitProxyCard key={card.id} card={card} pending={pending === card.id} busy={busy}
                            testing={testing === card.id} error={!choice && !removal && error?.id === card.id ? error.text : undefined}
                            onTest={() => void check(card)} onApply={() => { setError(null); setNotice(''); setChoice({ card, added: false }) }}
                            onDelete={() => askDelete(card)} />)}
                    </Group>}
                    {pending && <p role='status' className='rounded-xl border border-warning/40 px-3 py-2 text-sm text-warning'>
                        {policy.kill_switch
                            ? 'Выбранные маршруты заблокированы. Панель повторит проверку и включит прокси, когда он ответит.'
                            : 'Панель ожидает ответа нового прокси. При отказе разрешён резерв через выбранный VPN.'}
                    </p>}
                    {vacant && !pending && <p role='status' className='rounded-xl border border-warning/40 px-3 py-2 text-sm text-warning'>
                        {library.data.waiting_for_proxy
                            ? 'Выходной прокси не выбран. Kill switch блокирует маршруты с включённым прокси. Выберите рабочий прокси, чтобы восстановить соединения.'
                            : 'Выходной прокси не выбран. Маршруты с включённым прокси используют свой VPN.'}
                    </p>}
                    {notice && <p role='status' className='px-1 text-sm text-muted-foreground'>{notice}</p>}
                    <AddExitProxyForm disabled={busy} saving={saving} onSaving={setSaving} onAdded={onAdded} />
                </div>
                <ExitProxyPolicySettings controls={controls} disabled={busy || !!pending} />
            </div>
            {choice && <ProtectionWarning key={choice.card.id} title={choice.added ? 'Прокси сохранён. Активировать сейчас?' : 'Применить этот прокси?'}
                confirmLabel={choice.added ? (vacant ? 'Применить к прежним маршрутам' : 'Только для сервисов') : 'Применить прокси'}
                secondaryAction={choice.added ? (vacant && policy.all_traffic
                    ? { label: 'Только для сервисов', onConfirm: () => void activate('services') }
                    : { label: 'Для всего VPN-трафика', onConfirm: () => void activate('all') }) : undefined}
                cancelLabel={choice.added ? 'Оставить без активации' : 'Отмена'}
                busy={applying} error={error?.id === choice.card.id ? error.text : undefined} delay={guarded ? 5 : 0}
                onConfirm={() => void activate(choice.added && !vacant ? 'services' : 'keep')}
                onCancel={() => { setChoice(null); setError(null) }}>
                <p className='break-all font-mono font-semibold'>{proxyAddress(choice.card)}</p>
                {vacant ? <p>{policy.all_traffic
                    ? 'По прежней настройке прокси будет использоваться для всего VPN-трафика.'
                    : 'По прежней настройке прокси будет использоваться только для выбранных сервисов.'}</p> : choice.added
                    ? <p>Можно включить прокси только для сервисов или для всего трафика, который уже идёт через VPN. Прямые маршруты сохранятся.</p>
                    : <p>{active || pending ? 'Сохранится текущий выбор трафика и карточек сервисов.' : 'После успешной проверки прокси включится для сервисов.'}</p>}
                {replaces && <p>При смене прокси соединения через прежний выход закроются. Пока идёт проверка нового выхода, трафик через эти маршруты будет приостановлен.</p>}
                {choice.added && !active && !pending && !vacant && <p>При первом включении панель проверит соединение. До успешной проверки сохранятся текущие маршруты.</p>}
                {(active || pending) && <p>{policy.kill_switch
                    ? 'Kill switch включён. При ошибке маршруты останутся заблокированы до успешной проверки.'
                    : 'Kill switch выключен. При ошибке разрешён резерв через VPN.'}</p>}
            </ProtectionWarning>}
            {removal && <ProtectionWarning title={removal.state === 'saved' ? 'Удалить сохранённый прокси?' : 'Удалить выбранный прокси?'}
                confirmLabel='Удалить прокси' destructive busy={deleting} delay={removal.state === 'saved' ? 0 : 5}
                onCancel={() => setRemoval(null)} onConfirm={() => void remove()}>
                <p className='break-all font-mono font-semibold'>{proxyAddress(removal.card)}</p>
                {removal.state === 'saved' ? <p>Удалятся карточка и её данные для подключения. Текущие соединения продолжат работать.</p> : <>
                    <p>{removal.state === 'pending' ? 'Панель прекратит попытки подключения к этому прокси.' : 'Открытые соединения через этот прокси закроются.'}</p>
                    {removal.killSwitch
                        ? <p><strong>Kill switch включён.</strong> {removal.state === 'pending' ? 'Все маршруты, приостановленные при переключении, останутся заблокированы' : removal.allTraffic ? 'Все VPN-маршруты будут заблокированы' : 'VPN-маршруты сервисов с включённым прокси будут заблокированы'}, пока вы не выберете рабочий прокси или не отключите защиту.</p>
                        : <p><strong>Kill switch выключен.</strong> {removal.state === 'pending' ? 'Соединения по приостановленным маршрутам' : removal.allTraffic ? 'Все VPN-соединения' : 'VPN-соединения сервисов с включённым прокси'} продолжатся через выбранный VPN. Сайты увидят его выходной IP.</p>}
                    <p className='text-muted-foreground'>Выбор другого прокси выполняется вручную. Остальной трафик сохранит свои маршруты.</p>
                </>}
            </ProtectionWarning>}
        </>}
    </>
}
