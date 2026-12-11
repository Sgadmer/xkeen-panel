// The file stays in the browser. Only the first separators belong to the
// format; passwords may themselves contain both ':' and '@'.
export function importExitProxy(text: string) {
    const lines = text.replace(/^\uFEFF/, '').split(/\r?\n/).filter(line => line.trim() !== '')
    if (lines.length !== 1) throw new Error('В файле должна быть одна строка с данными прокси.')
    const line = lines[0]
    const at = line.indexOf('@')
    const separator = line.indexOf(':', at + 1)
    const endpoint = line.slice(0, at)
    const pair = /^(?:\[([a-f\d:.]+)\]|((?:\d{1,3}\.){3}\d{1,3})):(\d{1,5})$/i.exec(endpoint)
    if (!pair || at < 1 || separator <= at + 1 || separator === line.length - 1 || /[\x00-\x1f\x7f]/.test(line)) {
        throw new Error('Проверьте формат строки: IP:порт@логин:пароль.')
    }
    const host = pair[1] || pair[2]
    const port = Number(pair[3])
    if (port < 1 || port > 65535) throw new Error('Порт должен быть от 1 до 65535.')
    if (pair[1]) {
        try { new URL('http://[' + host + ']/') } catch { throw new Error('Проверьте IPv6-адрес в квадратных скобках.') }
    } else if (host.split('.').some(part => Number(part) > 255 || String(Number(part)) !== part)) {
        throw new Error('Проверьте IPv4-адрес в файле.')
    }
    return { host, port: String(port), username: line.slice(at + 1, separator), password: line.slice(separator + 1) }
}
