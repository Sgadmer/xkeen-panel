import type { AutoScope, Server } from '@/types'

// The IDs describe the displayed snapshot. For a saved source or pool, the
// router resolves its membership again when the user actually starts a check.
export type ProbeGroup = { kind: 'pool' | 'source' | 'list'; id: string; ids: number[] }

export function poolGroup(scope?: AutoScope): ProbeGroup | undefined {
    if (!scope?.id || !scope.member_count || scope.server_ids?.length !== scope.member_count) return
    return { kind: 'pool', id: scope.id, ids: scope.server_ids }
}

export function sourceGroups(servers: Server[]) {
    const groups = new Map<string, ProbeGroup>()
    for (const server of servers) {
        const id = server.source_id || 'legacy'
        let group = groups.get(id)
        if (!group) {
            group = { kind: 'source', id, ids: [] }
            groups.set(id, group)
        }
        group.ids.push(server.id)
    }
    return groups
}
