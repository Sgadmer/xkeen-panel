import { useEffect, useRef, useState } from 'react'
import { useQuery, useQueryClient } from '@tanstack/react-query'
import { PageTitle } from '@/components/ios'
import { AddExitProxyForm } from '@/components/addExitProxyForm'
import { proxyAddress, SavedExitProxyCard } from '@/components/savedExitProxyCard'
import { ExitProxyPolicySettings, isDirectRoute } from '@/components/exitProxyControls'
import { ExitProxyDecisionDialog, type ProxyDecision } from '@/components/exitProxyDecisionDialog'
import { ProtectionWarning } from '@/components/protectionWarning'
import { ProxyDevices } from '@/components/proxyDevices'
import { type DeviceExit, deviceExitsKey, deviceExitsPath, exitCardsKey, exitCardsPath, exitProxyKey, useExitProxy, type ExitProxyCard, type ExitProxyLibrary, type ExitProxyScope } from '@/hooks/useExitProxy'
import { useDevices, useStatus } from '@/hooks/usePanelData'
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
        refetchInterval: query => query.state.data?.pending_id ? 5000 : 30000,
    })
    const exits = useQuery({
        queryKey: deviceExitsKey,
        queryFn: () => api.get<{ devices: DeviceExit[] }>(deviceExitsPath),
        enabled: supported,
        refetchInterval: query => query.state.data?.devices.length ? 15000 : false,
    })
    const devices = useDevices()
    const policy = controls.query.data
    const [choice, setChoice] = useState<Choice | null>(null)
    const [removal, setRemoval] = useState<Removal | null>(null)
    const [recovery, setRecovery] = useState<'vpn' | 'proxy' | null>(null)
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
    const vacant = !pending && !active && !!library.data?.vacant
    const waiting = vacant && !!library.data?.waiting_for_proxy
    const canRestore = !active && !pending && !waiting && !!policy?.can_restore
    const routes = useQuery({
        queryKey: ['service-routes'],
        queryFn: () => api.get<{ services: { id: string; name: string; target: string; inherited_route?: { kind: string } }[] }>('/api/service-routes'),
        enabled: supported && !!removal && removal.state !== 'saved',
    }).data
    const affected = [
        ...(policy?.all_traffic ? ['Неопознанный трафик'] : []),
        ...(routes?.services ?? []).filter(service => !isDirectRoute(service) && policy?.services[service.id]).map(service => service.name),
    ]
    const alternatives = cards.filter(card => card.id !== removal?.card.id)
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

    function refreshRoutes() {
        return Promise.all([
            client.invalidateQueries({ queryKey: exitCardsKey }),
            client.invalidateQueries({ queryKey: exitProxyKey }),
            client.invalidateQueries({ queryKey: ['service-routes'] }),
        ])
    }

    function closeDialogs() {
        setChoice(null)
        setRecovery(null)
        setRemoval(null)
        setError(null)
    }

    async function activate(card: ExitProxyCard, scope: ExitProxyScope) {
        if (busy) return
        setApplying(true)
        setError(null)
        setNotice('')
        try {
            const next = await api.post<ExitProxyLibrary>(exitCardsPath + '/' + encodeURIComponent(card.id) + '/apply', { scope })
            client.setQueryData(exitCardsKey, next)
            if (next.active_id === card.id) {
                const failedProbe = next.cards.find(item => item.id === card.id)?.last_check?.ok === false
                setNotice(failedProbe
                    ? 'Прокси выбран. Автопулы подбирают совместимые VPN-серверы.'
                    : 'Выбран прокси ' + proxyAddress(card) + '.')
            }
            closeDialogs()
        } catch (cause) {
            setError({ id: card.id, text: cause instanceof Error ? cause.message : 'Не удалось применить прокси.' })
        } finally {
            await refreshRoutes()
            if (client.getQueryData<ExitProxyLibrary>(exitCardsKey)?.pending_id === card.id) {
                setChoice(null)
                setRecovery(null)
            }
            setApplying(false)
        }
    }

    function cardState(id: string) {
        return id === pending ? 'pending' : id === active ? 'active' : 'saved'
    }

    function askDelete(card: ExitProxyCard) {
        if (!policy || busy) return
        setError(null)
        setNotice('')
        setRemoval({ card, state: cardState(card.id), killSwitch: policy.kill_switch, allTraffic: policy.all_traffic })
    }

    async function remove(decision?: ProxyDecision) {
        if (!removal || busy || (removal.state !== 'saved' && !decision)) return
        const { card, state, killSwitch, allTraffic } = removal
        if (!cards.some(item => item.id === card.id) || cardState(card.id) !== state ||
            policy?.kill_switch !== killSwitch || policy.all_traffic !== allTraffic) {
            closeDialogs()
            setNotice('Состояние прокси изменилось. Проверьте текущий выбор перед удалением.')
            return
        }
        setDeleting(true)
        setError(null)
        try {
            // Replacement is a single server transaction. Never delete the source card
            // in a second request after testing or selecting the candidate in the UI.
            const next = await api.del<ExitProxyLibrary>(exitCardsPath + '/' + encodeURIComponent(card.id), {
                state, kill_switch: killSwitch, all_traffic: allTraffic, action: decision?.action,
                replacement_id: decision?.action === 'swap' ? decision.replacement.id : undefined,
            })
            client.setQueryData(exitCardsKey, next)
            if (!next.cards.some(item => item.id === card.id)) {
                setNotice(decision?.action === 'swap' && next.active_id === decision.replacement.id && !next.pending_id
                    ? 'Прежний прокси удалён. Выбран ' + proxyAddress(decision.replacement) + '.'
                    : 'Прокси ' + proxyAddress(card) + ' удалён.')
            }
            closeDialogs()
        } catch (cause) {
            setError({ id: card.id, text: cause instanceof Error ? cause.message : 'Не удалось удалить прокси.' })
        } finally {
            await refreshRoutes()
            setDeleting(false)
        }
    }

    function openRecovery(kind: 'vpn' | 'proxy') {
        setNotice('')
        setError(null)
        controls.change.reset()
        setRecovery(kind)
    }

    function resumeWithoutProxy() {
        if (!waiting || busy) return
        controls.change.mutate({ resume_without_proxy: true }, {
            onSuccess: () => {
                setNotice('Подключения через прокси переведены на VPN.')
                closeDialogs()
            },
        })
    }

    const loadError = status.error ?? controls.query.error ?? library.error
    const replaces = !!choice && !!(active || pending) && (active || pending) !== choice.card.id
    return <>
        <PageTitle title='Выходной прокси' back={{ to: '/settings', label: 'Настройки' }}
            subtitle='Роутер подключается к выбранному прокси через VPN.' />
        {loadError && <p role='alert' className='px-1 text-sm text-destructive'>{loadError.message}</p>}
        {(!status.data || supported && (!policy || !library.data)) && !loadError && <p role='status'>Загружаем прокси…</p>}
        {status.data && !supported && <p className='rounded-card bg-card p-4'>Выходной прокси доступен при работающем ядре Mihomo.</p>}
        {supported && policy && library.data && <>
            <div className='min-w-0 space-y-5'>
                    {pending && <p role='status' className='rounded-xl border border-warning/40 px-3 py-2 text-sm text-warning'>
                        Подключения через прокси приостановлены. Панель повторит проверку и подключит прокси, когда он ответит.
                    </p>}
                    {vacant && <section className='space-y-3 rounded-card bg-card p-4 text-sm'>
                        <div role='status' className='space-y-1'>
                            <h2 className={'text-base font-semibold ' + (waiting ? 'text-warning' : 'text-foreground')}>
                                {waiting ? 'Подключения через прокси приостановлены' : 'VPN без прокси'}
                            </h2>
                            <p className='text-muted-foreground'>{waiting
                                ? cards.length ? 'Выберите сохранённый прокси, добавьте новый или продолжите через VPN без прокси.'
                                    : 'Добавьте новый прокси или продолжите через VPN без него.'
                                : canRestore ? 'При подключении нового прокси можно вернуть прежние настройки сервисов.' : 'Выходной прокси не выбран.'}</p>
                        </div>
                        {waiting && <div className='flex flex-wrap gap-2'>
                            <button type='button' disabled={busy} aria-haspopup='dialog' onClick={() => openRecovery('vpn')}
                                className='min-h-11 flex-auto rounded-xl bg-primary px-3 py-2 font-semibold text-primary-foreground disabled:opacity-40'>
                                Перейти на VPN без прокси
                            </button>
                            {cards.length > 0 && <button type='button' disabled={busy} aria-haspopup='dialog' onClick={() => openRecovery('proxy')}
                                className='min-h-11 flex-auto rounded-xl bg-fill px-3 py-2 font-medium text-tint disabled:opacity-40'>Выбрать прокси</button>}
                        </div>}
                    </section>}
                    {notice && <p role='status' className='px-1 text-sm text-muted-foreground'>{notice}</p>}
                    {cards.length > 0 && <section className='space-y-1.5'>
                        <h2 className='px-4 text-[13px] uppercase tracking-[-0.08px] text-muted-foreground'>Сохранённые прокси</h2>
                        {(exits.error || devices.error) && <p role='alert' className='px-4 text-sm text-destructive'>Не удалось загрузить устройства: {(exits.error ?? devices.error)?.message}</p>}
                        <div className='grid grid-cols-[repeat(auto-fill,minmax(min(100%,18.5rem),1fr))] gap-4'>
                        {cards.map(card => <SavedExitProxyCard key={card.id} card={card} pending={pending === card.id} busy={busy}
                            testing={testing === card.id} error={!choice && !removal && !recovery && error?.id === card.id ? error.text : undefined}
                            onTest={() => void check(card)} onApply={() => { setError(null); setNotice(''); setChoice({ card, added: false }) }}
                            onDelete={() => askDelete(card)}>
                            {exits.data && devices.data && <ProxyDevices card={card} cards={cards} exits={exits.data.devices}
                                devices={devices.data.devices} disabled={busy} />}
                        </SavedExitProxyCard>)}
                        </div>
                    </section>}
                    <div className='grid grid-cols-1 items-start gap-5 lg:grid-cols-2'>
                        <AddExitProxyForm disabled={busy} saving={saving} onSaving={setSaving} onAdded={onAdded} />
                        <ExitProxyPolicySettings controls={controls} disabled={busy || !!pending} />
                    </div>
            </div>
            {choice && <ProtectionWarning key={choice.card.id}
                title={canRestore ? 'Вернуть прежние настройки прокси?' : choice.added ? active || pending ? 'Прокси сохранён. Какой использовать?' : 'Прокси сохранён. Подключить сейчас?' : 'Применить этот прокси?'}
                confirmLabel={canRestore ? 'Вернуть прежние настройки' : waiting ? 'Проверить и подключить' : choice.added && (active || pending) ? 'Включить новый' : 'Применить прокси'}
                secondaryAction={canRestore ? { label: 'Настроить заново', onConfirm: () => void activate(choice.card, 'fresh') } : undefined}
                cancelLabel={!choice.added ? 'Отмена' : active || pending ? 'Оставить текущий' : 'Пока не включать'} preferCancel={choice.added}
                busy={applying} error={error?.id === choice.card.id ? error.text : undefined}
                onConfirm={() => void activate(choice.card, canRestore ? 'restore' : 'keep')} onCancel={closeDialogs}>
                <p className='break-all font-mono font-semibold'>{proxyAddress(choice.card)}</p>
                {canRestore ? <>
                    <p>Можно вернуть настройки, которые действовали до перехода на VPN без прокси.</p>
                    <p>Если выберете «Настроить заново», прокси включится по умолчанию. Все сервисы перейдут в режим «По умолчанию».</p>
                </> : waiting ? <p>Панель проверит подключение. Приостановленные маршруты сохранят прежние настройки.</p>
                    : active || pending ? <p>Общая настройка прокси и выбор для каждого сервиса сохранятся.</p>
                    : <p>Панель проверит подключение. При первом включении сервисы с VPN будут использовать прокси по умолчанию.</p>}
                {replaces && <p>Соединения через прежний прокси закроются. На время проверки нового прокси они будут приостановлены.</p>}
                {(active || pending) && <p>Если проверка не пройдёт, подключения останутся приостановленными.</p>}
                <p className='text-muted-foreground'>Прямые подключения не изменятся.</p>
            </ProtectionWarning>}
            {removal?.state === 'saved' && <ProtectionWarning title='Удалить сохранённый прокси?'
                confirmLabel='Удалить прокси' destructive busy={deleting} error={error?.text}
                onCancel={closeDialogs} onConfirm={() => void remove()}>
                <p className='break-all font-mono font-semibold'>{proxyAddress(removal.card)}</p>
                <p>Удалятся карточка и её данные для подключения. Текущие соединения продолжат работать.</p>
            </ProtectionWarning>}
            {removal && removal.state !== 'saved' && <ExitProxyDecisionDialog
                key={removal.card.id + ':' + alternatives.map(card => card.id).join(':')}
                removal={{ card: removal.card, state: removal.state }} affected={affected} alternatives={alternatives} busy={deleting}
                error={error?.text} onChange={() => setError(null)} onConfirm={decision => void remove(decision)} onCancel={closeDialogs} />}
            {recovery === 'proxy' && waiting && cards.length > 0 && <ExitProxyDecisionDialog
                key={cards.map(card => card.id).join(':')} alternatives={cards} busy={applying}
                error={error?.text} onChange={() => setError(null)} onCancel={closeDialogs}
                onConfirm={decision => { if (decision.action === 'swap') void activate(decision.replacement, 'keep') }} />}
            {recovery === 'vpn' && waiting && <ProtectionWarning title='Перейти на VPN без прокси?'
                confirmLabel='Перейти на VPN' busy={controls.change.isPending} error={controls.change.error?.message}
                onCancel={() => { controls.change.reset(); closeDialogs() }} onConfirm={resumeWithoutProxy}>
                <p>Роутер снимет паузу. Сайты, которые открывались через прокси, увидят IP вашего VPN-сервера.</p>
                <p>Напрямую ничего не пойдёт. Настройки прокси для сервисов можно будет вернуть позже.</p>
            </ProtectionWarning>}
        </>}
    </>
}
