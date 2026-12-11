import { useState } from 'react'
import { Group } from '@/components/ios'
import { type ExitProxyCard, type ExitProxyConnection, type ProxyProtocol, exitCardsPath } from '@/hooks/useExitProxy'
import { api } from '@/lib/api'
import { importExitProxy } from '@/lib/importExitProxy'

const empty = { protocol: 'socks5' as ProxyProtocol, host: '', port: '', username: '', password: '' }
const inputStyle = 'mt-1.5 block min-h-11 w-full rounded-xl border border-white/10 bg-fill px-3 text-[16px] text-foreground focus:border-tint focus:outline-none'

export function AddExitProxyForm({ disabled, saving, onSaving, onAdded }: {
    disabled: boolean
    saving: boolean
    onSaving: (busy: boolean) => void
    onAdded: (card: ExitProxyCard) => void
}) {
    const [fields, setFields] = useState(empty)
    const [imported, setImported] = useState(false)
    const [reading, setReading] = useState(false)
    const [error, setError] = useState('')
    const busy = disabled || reading || saving
    function edit<K extends keyof typeof empty>(key: K, value: typeof empty[K]) {
        setFields(previous => ({ ...previous, [key]: value }))
        setError('')
    }
    async function readFile(file?: File) {
        if (!file) return
        setReading(true)
        setError('')
        try {
            if (file.size > 8192) throw new Error('Выберите текстовый файл с одной строкой данных прокси.')
            const importedFields = importExitProxy(await file.text())
            setFields(previous => ({ ...previous, ...importedFields }))
            setImported(true)
        } catch (cause) {
            setError(cause instanceof Error ? cause.message : 'Не удалось прочитать файл.')
        } finally { setReading(false) }
    }
    const host = fields.host.trim()
    const port = Number(fields.port)
    const incompleteAuth = !!fields.username !== !!fields.password
    const valid = host && Number.isInteger(port) && port > 0 && port <= 65535 && !incompleteAuth
    async function add() {
        if (busy || !valid) return
        onSaving(true)
        setError('')
        const connection: ExitProxyConnection = { protocol: fields.protocol, host, port }
        if (fields.username) { connection.username = fields.username; connection.password = fields.password }
        try {
            const card = await api.post<ExitProxyCard>(exitCardsPath, connection)
            setFields(empty)
            setImported(false)
            onAdded(card)
        } catch (cause) { setError(cause instanceof Error ? cause.message : 'Не удалось сохранить прокси.') }
        finally { onSaving(false) }
    }
    return <Group title='Добавить прокси'>
        <form className='space-y-4 py-4' onSubmit={event => { event.preventDefault(); void add() }}>
            <fieldset disabled={busy} className='grid grid-cols-1 gap-3 sm:grid-cols-2'>
                <div className='sm:col-span-2'>
                    <label className='relative inline-flex min-h-10 cursor-pointer items-center rounded-xl border px-3 text-sm text-tint focus-within:ring-2 focus-within:ring-tint'>
                        Из файла
                        <input type='file' aria-label='Из файла' className='absolute inset-0 w-full cursor-pointer opacity-0' accept='.txt,text/plain'
                            onChange={event => { const file = event.target.files?.[0]; event.target.value = ''; void readFile(file) }} />
                    </label>
                    <p className='mt-1 text-[13px] text-muted-foreground'>Одна строка в формате IP:порт@логин:пароль. Файл читается на этом устройстве.</p>
                </div>
                <label className='min-w-0 text-sm font-medium sm:col-span-2'>Протокол
                    <select className={inputStyle} value={fields.protocol} onChange={event => edit('protocol', event.target.value as ProxyProtocol)}>
                        <option value='socks5'>SOCKS5</option><option value='http'>HTTP CONNECT</option>
                    </select>
                </label>
                <label className='min-w-0 text-sm font-medium'>IP-адрес
                    <input required value={fields.host} className={inputStyle} placeholder='203.0.113.10' autoCapitalize='none' autoComplete='off'
                        spellCheck={false} onChange={event => edit('host', event.target.value)} />
                </label>
                <label className='min-w-0 text-sm font-medium'>Порт
                    <input required type='number' min={1} max={65535} step={1} inputMode='numeric' value={fields.port} className={inputStyle}
                        placeholder='10000' onChange={event => edit('port', event.target.value)} />
                </label>
                <label className='min-w-0 text-sm font-medium'>Логин
                    <input type={imported ? 'password' : 'text'} value={fields.username} className={inputStyle} autoComplete='off' autoCapitalize='none'
                        spellCheck={false} onChange={event => edit('username', event.target.value)} />
                </label>
                <label className='min-w-0 text-sm font-medium'>Пароль
                    <input type='password' value={fields.password} className={inputStyle} autoComplete='new-password'
                        onChange={event => edit('password', event.target.value)} />
                </label>
            </fieldset>
            {incompleteAuth && <p className='text-sm text-warning'>Для авторизации заполните и логин, и пароль.</p>}
            <button type='submit' disabled={!valid || busy} className='min-h-11 rounded-xl bg-primary px-4 font-semibold text-primary-foreground disabled:opacity-40'>
                {saving ? 'Добавляем…' : 'Добавить прокси'}
            </button>
            {error && <p role='alert' className='text-sm text-destructive'>{error}</p>}
        </form>
    </Group>
}
