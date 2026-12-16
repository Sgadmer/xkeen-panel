import { countryLabel, locationExcluded, scopeLabel, unavailableCountryReason } from '@/lib/format'
import { poolGroup, sourceGroups, type ProbeGroup } from '@/lib/probeGroups'
import type { AutoScope, Server } from '@/types'

export interface ServiceTarget {
    id: string
    name: string
    kind: 'server' | 'profile' | 'pool'
    country?: string
    sources?: string[]
}

interface RouteOption {
    id: string
    label: string
    server?: Server
    batch?: ProbeGroup
    detail?: string
    disabled?: boolean
    kind: ServiceTarget['kind']
}

export interface RouteGroup {
    key: string
    title: string
    order: number
    targets: RouteOption[]
    batch?: ProbeGroup
}

const poolGroups = {
    all: { title: 'Автовыбор', order: 0 },
    country: { title: 'Пулы стран', order: 1 },
    source: { title: 'Пулы подписок', order: 2 },
    custom: { title: 'Мультипулы', order: 3 },
    pool: { title: 'Пулы', order: 4 },
}

const collator = new Intl.Collator('ru', { numeric: true })

export function serviceRouteOptions(targets: ServiceTarget[], scopes: AutoScope[] = [], avoided: string[] = [], defaultServiceTarget?: string, servers: Server[] = []) {
    // ReadServiceRoutes lists a shared target once, under its first catalog name.
    // Use that same representative for its numeric probe ID, including ID 0.
    const byTarget = new Map<string, Server>()
    for (const server of servers) {
        if (server.target_id && !byTarget.has(server.target_id)) byTarget.set(server.target_id, server)
    }
    const scopeById = new Map(scopes.map(scope => [scope.id, scope]))
    const subscriptions = sourceGroups(servers)
    const groups = new Map<string, RouteGroup>()
    for (const target of targets) {
        const server = target.kind === 'pool' ? undefined : byTarget.get(target.id)
        const scope = target.kind === 'pool' ? scopeById.get(target.id) : undefined
        let key: string
        let title: string
        let order: number
        let label = target.name
        let detail: string | undefined
        let subscription: ProbeGroup | undefined
        let disabled = false
        if (target.kind === 'pool') {
            const kind = target.id === defaultServiceTarget ? 'all' : scope?.kind ?? (target.country ? 'country' : 'pool')
            key = kind
            title = poolGroups[kind].title
            order = poolGroups[kind].order
            if (scope) {
                label = scopeLabel(scope)
                disabled = (kind === 'country' || kind === 'source') && scope.member_count === 0
                detail = !disabled ? 'Серверов: ' + scope.member_count
                    : kind === 'country' ? unavailableCountryReason(scope, avoided) : 'нет подходящих серверов'
            } else if (target.country) {
                label = countryLabel(target.country)
            }
        } else {
            const sources = [...new Set(target.sources?.filter(s => s.trim()))].sort(collator.compare)
            // Names can repeat. A single subscription is identified by its catalog key.
            if (server && sources.length <= 1) subscription = subscriptions.get(server.source_id || 'legacy')
            key = 'providers:' + JSON.stringify([sources, subscription?.id])
            title = sources.length > 1 ? 'Общие · ' + sources.join(' + ') : sources[0] || 'Без провайдера'
            order = sources.length > 1 ? 6 : sources.length ? 5 : 7
            if (target.kind === 'profile') detail = 'Режим провайдера'
            if (target.kind === 'server' && locationExcluded(avoided, target.country)) detail = 'Только вручную'
            const note = target.kind === 'server' ? server?.description : undefined
            if (note) detail = [note.length > 30 ? note.slice(0, 29).trimEnd() + '…' : note, detail].filter(Boolean).join(' · ')
        }
        let group = groups.get(key)
        if (!group) {
            group = { key, title, order, targets: [], batch: subscription }
            groups.set(key, group)
        }
        group.targets.push({ id: target.id, label, detail, kind: target.kind, disabled, server, batch: poolGroup(scope) })
    }
    for (const group of groups.values()) {
        if (group.targets[0].kind !== 'pool') {
            // A shared-target section is a list, not one of its parent subscriptions.
            if (!group.batch) {
                const listed = group.targets.flatMap(item => item.server ? [item.server.id] : [])
                if (listed.length) group.batch = { kind: 'list', id: group.key, ids: listed }
            }
            group.targets.sort((a, b) => Number(b.kind === 'profile') - Number(a.kind === 'profile') || collator.compare(a.label, b.label))
        }
        const counts = new Map<string, number>()
        for (const item of group.targets) counts.set(item.label, (counts.get(item.label) ?? 0) + 1)
        for (const item of group.targets) {
            if ((counts.get(item.label) ?? 0) > 1) {
                item.detail = [item.detail, item.id.slice(0, 8)].filter(Boolean).join(' · ')
            }
        }
    }
    return [...groups.values()].sort((a, b) => a.order - b.order || collator.compare(a.title, b.title))
}
