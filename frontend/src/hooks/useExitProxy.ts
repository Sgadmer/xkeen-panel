import { useIsMutating, useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { api } from '@/lib/api'

export type ProxyProtocol = 'socks5' | 'http'
export type ExitProxyMode = 'auto' | 'vpn' | 'proxy'

export type ExitProxyPolicy = {
    configured: boolean
    protocol: ProxyProtocol
    host: string
    port: number
    has_credentials: boolean
    all_traffic: boolean
    kill_switch: boolean
    service_modes: Record<string, ExitProxyMode>
    can_restore: boolean
    saved_service_modes?: Record<string, ExitProxyMode>
    services: Record<string, boolean>
    default_services: boolean
    active_connections_pending?: boolean
    pending_id?: string
    vacant?: boolean
    waiting_for_proxy?: boolean
}

export type ExitProxyConnection = { protocol: ProxyProtocol; host: string; port: number; username?: string; password?: string }
export type ExitProxyChange = {
    all_traffic?: boolean
    service_modes?: Record<string, ExitProxyMode>
    resume_without_proxy?: boolean
    leave_pause?: boolean
}

export const exitProxyKey = ['exit-proxy']
export const exitProxyPath = '/api/exit-proxy'
export const exitCardsKey = ['exit-proxy-cards']
export const exitCardsPath = exitProxyPath + '/cards'

export type ExitProxyCheck = {
    ok: boolean
    checked_at: string
    ip?: string
    country_code?: string
    city?: string
    provider?: string
    udp?: 'refused' | 'no_reply' | 'verified' | 'unsupported' | 'unavailable' | 'untested'
    error?: string
}

export type ExitProxyLabel = { code: string; country_code?: string; city?: string }

export type ExitProxyCard = {
    id: string
    label?: ExitProxyLabel
    protocol: ProxyProtocol
    host: string
    port: number
    username: string
    has_password: boolean
    active: boolean
    last_check?: ExitProxyCheck
    trouble?: { reason: string; text: string; checked_at: string }
}

export type ExitProxyLibrary = { cards: ExitProxyCard[]; active_id: string; pending_id?: string; vacant?: boolean; waiting_for_proxy?: boolean }
export type DeviceExit = { mac: string; proxy_id: string; address?: string; blocked: boolean }
export const deviceExitsKey = ['device-exits']
export const deviceExitsPath = exitProxyPath + '/devices'

export type ExitProxyScope = 'services' | 'all' | 'keep' | 'restore' | 'fresh'

export function useExitProxy(enabled: boolean) {
    const client = useQueryClient()
    const query = useQuery({
        queryKey: exitProxyKey,
        queryFn: () => api.get<ExitProxyPolicy>(exitProxyPath),
        enabled,
        refetchInterval: query => query.state.data?.pending_id ? 5000 : false,
    })
    const change = useMutation({
        mutationKey: exitProxyKey,
        mutationFn: (patch: ExitProxyChange) => api.put<ExitProxyPolicy>(exitProxyPath, patch),
        onMutate: () => client.cancelQueries({ queryKey: exitProxyKey }),
        onSuccess: async policy => {
            client.setQueryData(exitProxyKey, policy)
            void client.invalidateQueries({ queryKey: exitCardsKey })
            await client.invalidateQueries({ queryKey: ['service-routes'] })
        },
        onError: () => { void client.invalidateQueries({ queryKey: exitProxyKey }) },
    })
    const busy = useIsMutating({ mutationKey: exitProxyKey }) > 0
    return { query, change, busy }
}

export type ExitProxyControls = ReturnType<typeof useExitProxy>
