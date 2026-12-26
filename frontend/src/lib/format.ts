import type { AutoScope, Server, Status } from '@/types'

const regions = new Intl.DisplayNames(['ru'], { type: 'region' })

export function countryName(code?: string) {
    if (!code || code.length !== 2) return ''
    try {
        return regions.of(code.toUpperCase()) ?? code
    } catch {
        return code
    }
}

export function countryFlag(code?: string) {
    const upper = code?.toUpperCase()
    if (!upper || !/^[A-Z]{2}$/.test(upper)) return ''
    return String.fromCodePoint(...Array.from(upper, letter => 0x1F1E6 + letter.charCodeAt(0) - 65))
}

// The picture a provider put into a name: the flag of a country, or else any emoji.
export function nameEmblem(...names: (string | undefined)[]) {
    for (const name of names) {
        const flag = name?.match(/[\u{1F1E6}-\u{1F1FF}]{2}/u) ?? name?.match(/(?![©®™])\p{Extended_Pictographic}(?:\uFE0F|\p{Emoji_Modifier}|\u200D\p{Extended_Pictographic})*/u)
        if (flag) return flag[0]
    }
    return ''
}

export function countryLabel(code?: string) {
    return [countryFlag(code), countryName(code)].filter(Boolean).join(' ')
}

// Two entries of the excluded locations are not countries, both codes ISO
// leaves for private use: «Без страны» (ZZ) and «Режимы провайдера» (XP).
export const NO_COUNTRY = 'ZZ'
export const PROVIDER_MODES = 'XP'

export function locationName(code: string) {
    return code === NO_COUNTRY ? 'Без страны' : code === PROVIDER_MODES ? 'Режимы провайдера' : countryName(code)
}

export function locationLabel(code: string) {
    return code === NO_COUNTRY || code === PROVIDER_MODES ? locationName(code) : countryLabel(code)
}

// Whether automatic choice skips a server of this location; a server without
// one is skipped when «Без страны» is excluded.
export function locationExcluded(avoid: string[], code?: string) {
    return avoid.includes((code || NO_COUNTRY).toUpperCase())
}

// Whether automatic choice skips this server: by its location, and a
// provider's mode also when «Режимы провайдера» is excluded.
export function serverExcluded(avoid: string[], server: Server) {
    return (server.protocol === 'xray-profile' && avoid.includes(PROVIDER_MODES)) || locationExcluded(avoid, serverCountry(server))
}

export function withCountryFlag(name: string, code?: string) {
    const flag = countryFlag(code)
    return flag && !/\p{Regional_Indicator}{2}/u.test(name) ? flag + ' ' + name : name
}

export function scopeLabel(scope: { kind: string; country?: string; name: string }) {
    if (scope.kind === 'all') return 'Все локации'
    if (scope.kind === 'country' && scope.country) return countryLabel(scope.country)
    return scope.name
}

export function unavailableCountryReason(scope: AutoScope, avoided: string[]) {
    switch (scope.unavailable_reason) {
        case 'country_filter': return scope.country && avoided.includes(scope.country)
            ? 'страна исключена в настройках' : 'нет подходящих серверов'
        case 'unsupported': return 'нет совместимых серверов'
        case 'no_servers': return 'больше нет в подписках'
        default: return 'нет подходящих серверов'
    }
}

export function serverCountry(server?: Server) {
    return (server?.country_override || server?.country || '').toUpperCase()
}

// Go marshals an unset time as year 1
export function isSet(iso?: string) {
    return !!iso && !iso.startsWith('0001')
}

export function timeAgo(iso?: string) {
    if (!isSet(iso)) return ''
    const minutes = Math.round((Date.now() - new Date(iso!).getTime()) / 60000)
    if (minutes < 1) return 'только что'
    if (minutes < 60) return `${minutes} мин`
    const hours = Math.round(minutes / 60)
    if (hours < 24) return `${hours} ч`
    return `${Math.round(hours / 24)} дн`
}

// "только что", "5 мин назад": timeAgo with the word that only a duration takes.
export function agoLabel(iso?: string) {
    const ago = timeAgo(iso)
    return ago && ago !== 'только что' ? ago + ' назад' : ago
}

// Russian plural: plural(4, 'запись', 'записи', 'записей') gives "записи".
export function plural(n: number, one: string, few: string, many: string) {
    const tens = Math.abs(n) % 100, units = tens % 10
    if (tens > 10 && tens < 20) return many
    if (units === 1) return one
    return units >= 2 && units <= 4 ? few : many
}

export type Tone = 'good' | 'warn' | 'bad' | 'idle'

export type StatusInfo = { label: string; tone: Tone; detail?: string }

export function staleCheck(at?: string, now = Date.now()) {
    const t = Date.parse(at || '')
    return !Number.isFinite(t) || now - t > 65_000 || t > now + 5000
}

// One vocabulary for every screen. killSwitch is the global kill switch when
// known: it decides whether a dead VPN pauses the internet or lets it out directly.
export function statusInfo(s?: Status, killSwitch?: boolean): StatusInfo {
    if (!s) return { label: 'Загрузка', tone: 'idle' }
    if (s.restarting) return { label: 'Перезапуск', tone: 'warn' }
    if (s.process_unknown) return { label: 'Состояние ядра неизвестно', tone: 'warn' }
    if (!s.xray_running) return { label: 'VPN остановлен', tone: 'bad', detail: 'Ядро XKeen не запущено.' }
    if (!isSet(s.last_check)) return { label: 'Проверяю', tone: 'idle' }
    const vpn = s.selective ? 'VPN для Re:filter' : 'VPN'
    if (s.core === 'mihomo' && !s.proxy_checked) {
        if (s.current_server === 'DIRECT') return s.selective
            ? { label: 'Re:filter напрямую', tone: 'warn', detail: 'Для адресов из Re:filter выбран прямой выход.' }
            : { label: 'Напрямую', tone: 'idle', detail: 'Неопознанный трафик идёт без VPN.' }
        if (s.current_server === 'REJECT') return { label: 'Заблокировано', tone: 'warn', detail: s.selective ? 'Адреса из Re:filter заблокированы.' : 'Неопознанный трафик заблокирован.' }
        return { label: 'Нет данных', tone: 'idle', detail: 'Ядро не подтвердило результат проверки VPN.' }
    }
    if (s.core === 'mihomo') {
        const recent = s.paths?.filter(p => !staleCheck(p.checked)) ?? []
        if (!s.internet && !s.connected && !staleCheck(s.last_check))
            return { label: 'Нет интернета', tone: 'bad', detail: 'Роутер не смог подключиться к двум независимым внешним адресам.' }
        if (recent.some(p => p.id === 'vpn' && p.state === 'bad') && !s.connected && !staleCheck(s.last_check))
            return { label: 'VPN недоступен', tone: 'bad', detail: 'Основной маршрут не прошёл обе проверки.' }
        const problem = recent.find(p => p.state === 'bad')
        if (problem || s.routes_down?.length) return {
            label: 'Есть проблемы', tone: 'warn',
            detail: problem?.reason || 'Проверьте маршруты сервисов в диагностике.',
        }
        if (!recent.some(p => p.id === 'vpn') || recent.length !== s.paths?.length || s.routes_unknown ||
            recent.some(p => p.state === 'unknown') || staleCheck(s.last_check) || !s.connected)
            return { label: 'Нет данных', tone: 'idle', detail: 'Ожидаем свежие результаты проверок.' }
        return { label: 'Всё работает', tone: 'good' }
    }
    if (s.connected && s.proxy_checked) return { label: vpn + ' работает', tone: 'good' }
    if (s.connected) return { label: 'Не подтверждено', tone: 'warn' }
    if (!s.internet) return { label: 'Нет интернета у провайдера', tone: 'bad', detail: 'Роутер не выходит в интернет даже напрямую — VPN тут ни при чём.' }
    if (s.searching) return { label: vpn + ' ищет сервер', tone: 'warn', detail: 'Сервер автовыбора не ответил — панель проверяет остальные серверы пула.' }
    const paused = s.held || killSwitch === true
    const detail = s.selective
        ? paused ? 'Адреса из Re:filter не открываются: защита не выпускает их напрямую.' : undefined
        : paused ? 'Интернет приостановлен: защита не выпускает трафик напрямую.'
            : killSwitch === false ? 'Трафик идёт напрямую, с домашнего адреса.' : undefined
    return { label: vpn + ' не работает', tone: 'bad', detail }
}

// The cards whose own VPN route stopped answering.
export function routesDownText(s?: Status) {
    const names = s?.routes_down ?? []
    return names.length ? `Не отвечает VPN: ${names.join(', ')}` : ''
}

export const toneText: Record<Tone, string> = {
    good: 'text-success',
    warn: 'text-warning',
    bad: 'text-destructive',
    idle: 'text-muted-foreground',
}

export const toneFill: Record<Tone, string> = {
    good: 'bg-success/15',
    warn: 'bg-warning/15',
    bad: 'bg-destructive/15',
    idle: 'bg-fill',
}

export const toneDot: Record<Tone, string> = {
    good: 'bg-success',
    warn: 'bg-warning',
    bad: 'bg-destructive',
    idle: 'bg-muted-foreground',
}

export type PanelEvent = { time: string; text: string; count: number }

const pad = (n: number) => String(n).padStart(2, '0')

const routine = [
    /\[OK\]/,
    /Watchdog (запущен|остановлен)/,
    /\[HEALTH\] https?:/,
    /\[WARN\]/,
]

// The panel log doubles as an event feed once routine heartbeat lines are
// dropped. The same event repeated in a row is shown once, with its count.
export function panelEvents(lines: string[], limit: number): PanelEvent[] {
    const events: PanelEvent[] = []
    // The log is written in the router's time, the same as the owner's.
    const now = new Date()
    const today = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`
    for (let i = lines.length - 1; i >= 0; i--) {
        const line = lines[i]
        if (routine.some(re => re.test(line))) continue
        const m = line.match(
            /^(\d{4})-(\d{2})-(\d{2}) (\d{2}:\d{2}):\d{2} (?:\[[^\]]+\] )?(.*)$/,
        )
        if (!m) continue
        const text = m[5]
            .replace(/\s*\((manual|sub-\d+)\)/g, '')
            .replace(/:\s*(manual|sub-\d+)$/, '')
        const last = events[events.length - 1]
        if (last?.text === text) {
            last.count++
            continue
        }
        if (events.length >= limit) break
        const day = `${m[1]}-${m[2]}-${m[3]}` === today
            ? ''
            : new Date(+m[1], +m[2] - 1, +m[3]).toLocaleDateString('ru-RU', {
                  day: 'numeric',
                  month: 'short',
              }) + ' '
        events.push({ time: day + m[4], text, count: 1 })
    }
    return events
}

// <200 ms green, 200–499 orange, slower or no answer red; 0 is not measured yet.
export function latencyTone(ms: number): Tone {
    if (ms < 0) return 'bad'
    if (ms === 0) return 'idle'
    if (ms < 200) return 'good'
    if (ms < 500) return 'warn'
    return 'bad'
}
