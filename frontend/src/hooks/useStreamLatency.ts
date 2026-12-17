import { useEffect, useMemo, useRef } from 'react'
import { useMutation, useMutationState, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'
import type { ProbeGroup } from '@/lib/probeGroups'
import type { Server } from '@/types'

type ProbeJob = {
    run: number
    running: boolean
    /** The owner pressed the button again; results measured before stay. */
    stopped?: boolean
    /** Started by the panel itself: pool servers and new servers. */
    background?: boolean
    ids: number[]
    results: { id: number; latency_ms: number }[]
    error?: string
    /** An automatic pool change can outlive the check that triggered it. */
    pool_update_pending?: boolean
}

const path = '/api/servers/check/job'
const key = ['server-check-job']
const startKey = ['server-check-start']

type Selection = number[] | ProbeGroup | undefined

function probeRequest(selection: Selection) {
    if (selection === undefined) return undefined
    if (Array.isArray(selection)) return { server_ids: selection }
    if (selection.kind === 'pool') return { pool_id: selection.id }
    if (selection.kind === 'source') return { source_id: selection.id }
    return { server_ids: selection.ids }
}

export function useStreamLatency(servers?: Server[]) {
    const qc = useQueryClient()
    const byId = useMemo(() => new Map(servers?.map(s => [s.id, s])), [servers])
    const status = useQuery({
        queryKey: key,
        queryFn: () => api.get<ProbeJob>(path),
        staleTime: 0,
        refetchOnMount: 'always',
        refetchInterval: query => (query.state.data?.running ? 1000 : 8000),
        refetchIntervalInBackground: false,
    })
    const start = useMutation({
        mutationKey: startKey,
        mutationFn: (selection: Selection) => api.post<ProbeJob>(path, probeRequest(selection)),
        onMutate: () => qc.cancelQueries({ queryKey: key }),
        onSuccess: job => qc.setQueryData(key, job),
        onSettled: () => { void qc.invalidateQueries({ queryKey: key }) },
    })
    const stop = useMutation({
        mutationFn: () => api.del<ProbeJob>(path),
        onMutate: () => qc.cancelQueries({ queryKey: key }),
        onSuccess: job => qc.setQueryData(key, job),
        onSettled: () => { void qc.invalidateQueries({ queryKey: key }) },
    })
    const starts = useMutationState({
        filters: { mutationKey: startKey, status: 'pending' },
        select: mutation => mutation.state.variables as Selection,
    })
    const job = status.data
    const run = job?.run
    const running = job?.running
    const poolUpdatePending = !!job?.pool_update_pending
    const wasPending = useRef(false)
    useEffect(() => {
        const poolUpdated = wasPending.current && !poolUpdatePending
        wasPending.current = poolUpdatePending
        if (!poolUpdated && (!run || running)) return
        for (const name of ['servers', 'pool', 'multipools', 'status', 'service-routes']) {
            void qc.invalidateQueries({ queryKey: [name] })
        }
    }, [qc, run, running, poolUpdatePending])
    const starting = starts.length > 0 && !running
    const selection = starting ? starts[0] : running && start.data?.run === run ? start.variables : undefined
    const startingIds = starting ? (Array.isArray(selection) ? selection : selection?.ids ?? [...byId.keys()]) : []
    const measured = new Map(starting ? [] : job?.results.map(m => [m.id, m.latency_ms]))
    const pending = new Set(
        job?.running ? job.ids.filter(id => !measured.has(id)) : startingIds,
    )
    const activeIds = new Set(job?.running ? job.ids : startingIds)
    return {
        byId,
        checkingGroup: (group: ProbeGroup) => {
            if (selection && !Array.isArray(selection)) return group.kind === selection.kind && group.id === selection.id
            return activeIds.size > 0 && activeIds.size === group.ids.length && group.ids.every(id => activeIds.has(id))
        },
        check: (selection?: Selection) => {
            if (selection && (Array.isArray(selection) ? !selection.length : !selection.id || !selection.ids.length)) return
            // A background run gives way to the owner's check.
            if ((!running || job?.background) && !qc.isMutating({ mutationKey: startKey })) start.mutate(selection)
        },
        stop: () => { if (running && !stop.isPending) stop.mutate() },
        stopping: stop.isPending,
        // The last run was stopped by the owner and nothing runs now.
        stopped: !running && !starting && !!job?.stopped,
        background: !!running && !!job?.background,
        poolUpdatePending,
        checking: starting || !!running || status.isLoading,
        error:
            start.error?.message || stop.error?.message || status.error?.message || job?.error || '',
        progress: { completed: measured.size, total: starting ? pending.size : job?.ids.length ?? 0 },
        isPendingServer: (id: number) => (starting && starts[0] === undefined) || pending.has(id),
        latencyFor: (id: number) => (running ? measured.get(id) : undefined),
    }
}
