import { Link } from 'react-router-dom'
import { DeviceGroups, NewDevicesGroup } from '@/components/deviceList'
import { Group, PageTitle, Row } from '@/components/ios'
import { useDevices, useStatus } from '@/hooks/usePanelData'

export function DevicesPage() {
    const query = useDevices()
    const data = query.data
    const core = useStatus().data?.core

    if (query.error) {
        return (
            <>
                <PageTitle title='Устройства' />
                <Group footer='Панель читает список устройств через API роутера на 127.0.0.1:79 — тот же, что использует XKeen.'>
                    <Row
                        label='Не удалось получить список устройств'
                        hint={query.error.message}
                    />
                </Group>
            </>
        )
    }

    const inVpn = data?.devices.filter(d => d.vpn).length ?? 0

    return (
        <>
            <PageTitle
                title='Устройства'
                subtitle={
                    data ? `По правилам панели: ${inVpn} из ${data.devices.length}` : ' '
                }
            />

            {data && !data.policy_found && (
                <Group footer='Без политики XKeen проксирует все устройства роутера. Создайте её в мастере настройки — тогда здесь можно будет выбирать устройства.'>
                    <Row label='Политика xkeen не найдена' tone='destructive' />
                    <Row label='Открыть мастер настройки' to='/welcome' />
                </Group>
            )}

            {data?.policy_found && <p className='px-1 text-sm text-muted-foreground'>«По правилам» — устройство идёт через VPN и прокси так, как настроено в карточках сервисов. «Напрямую» — через провайдера, с домашнего адреса. Другой прокси для устройства назначается на экране <Link to='/settings/exit-proxy' className='text-tint'>«Выходной прокси»</Link>.</p>}
            {data?.policy_found && <NewDevicesGroup data={data} />}
            {data && <DeviceGroups data={data} columns manage showConnections={core === 'mihomo'} />}
        </>
    )
}
