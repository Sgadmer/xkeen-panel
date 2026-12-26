import { useQuery } from '@tanstack/react-query'
import { IconShieldCheckFilled } from '@tabler/icons-react'
import { Group, Row } from '@/components/ios'
import { api } from '@/lib/api'

type Policy = { enabled: boolean }

export function useKillSwitch(enabled = true) {
    return useQuery({ queryKey: ['kill-switch'], queryFn: () => api.get<Policy>('/api/kill-switch'), enabled })
}

// The protection cannot be switched off: this only says what it does.
export function FailureProtection() {
    return <Group title='Если VPN или прокси не отвечает'>
        <Row icon={<IconShieldCheckFilled aria-hidden className='size-7 shrink-0 text-success' />}
            label='Напрямую ничего не уходит'
            hint='Роутер блокирует только те подключения, которым нужен сломавшийся VPN или прокси, и сам включает их, когда связь вернётся. Сервис просто не открывается, пока идёт замена сервера. Эта защита работает всегда, выключить её нельзя.' />
    </Group>
}
