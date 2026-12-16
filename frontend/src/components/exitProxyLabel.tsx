import type { ExitProxyLabel } from '@/hooks/useExitProxy'
import { countryFlag, countryName } from '@/lib/format'

export function ProxyLabel({ label, inRoute = false }: { label: ExitProxyLabel; inRoute?: boolean }) {
    const country = countryName(label.country_code)
    const location = [country, label.city].filter(Boolean).join(', ')
    const text = ['Прокси #' + label.code, location && 'Последняя проверка · ' + location].filter(Boolean).join(' · ')
    return <span className='inline-flex min-w-0 max-w-full items-baseline gap-x-1 whitespace-nowrap' title={text}>
        {inRoute && <span>→</span>}
        {country && <span aria-label={country} role='img'>{countryFlag(label.country_code)}</span>}
        <span>{inRoute ? 'прокси' : 'Прокси'}</span>
        {label.city && <span className='truncate'>{label.city}</span>}
        <span className='shrink-0 font-mono text-[0.92em]'>#{label.code}</span>
    </span>
}
