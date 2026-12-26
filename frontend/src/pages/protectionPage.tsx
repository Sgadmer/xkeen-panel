import { Group, PageTitle, Row } from '@/components/ios'
import { FailureProtection } from '@/components/killSwitch'
import { IPv6Block } from '@/components/ipv6Block'
import { ProtectionSummary } from '@/components/protectionSummary'
import { useStatus } from '@/hooks/usePanelData'
import { RoutingModeForm } from '@/pages/routingModePage'

// Everything that decides whether traffic may leave past the VPN, in one place.
export function ProtectionPage() {
    const status = useStatus().data
    const mihomo = status?.core === 'mihomo'
    return <>
        <PageTitle title='Защита' subtitle='Что происходит, когда VPN недоступен или адрес не опознан' back={{ to: '/settings', label: 'Настройки' }} />
        <div className='grid grid-cols-1 gap-5 lg:grid-cols-2 lg:items-start'>
            <div className='flex min-w-0 flex-col gap-5'>
                <ProtectionSummary />
                {mihomo && <FailureProtection />}
                {mihomo && <IPv6Block />}
                <Group>
                    <Row label='Карточки сервисов' hint='Каким путём идёт каждый сервис' to='/services' />
                    <Row label='Устройства' hint='Какие устройства идут по правилам панели, а какие напрямую' to='/devices' />
                    <Row label='Исключения' hint='Адреса напрямую или через VPN без прокси' to='/exclusions' />
                </Group>
            </div>
            <div className='flex min-w-0 flex-col gap-5'>
                <RoutingModeForm />
            </div>
        </div>
    </>
}
