import { api } from './api'

function b64urlToBuf(s: string): ArrayBuffer {
    const pad = '='.repeat((4 - (s.length % 4)) % 4)
    const b64 = (s + pad).replace(/-/g, '+').replace(/_/g, '/')
    const bin = atob(b64)
    const buf = new Uint8Array(bin.length)
    for (let i = 0; i < bin.length; i++) buf[i] = bin.charCodeAt(i)
    return buf.buffer
}

function bufToB64url(buf: ArrayBuffer): string {
    const bytes = new Uint8Array(buf)
    let bin = ''
    for (let i = 0; i < bytes.length; i++) bin += String.fromCharCode(bytes[i])
    return btoa(bin).replace(/\+/g, '-').replace(/\//g, '_').replace(/=+$/, '')
}

export function passkeySupported(): boolean {
    return (
        typeof window !== 'undefined' &&
        window.isSecureContext &&
        typeof window.PublicKeyCredential !== 'undefined'
    )
}

export function isIOSDevice(): boolean {
    if (typeof navigator === 'undefined') return false
    return /iPhone|iPad|iPod/.test(navigator.userAgent) ||
        (navigator.platform === 'MacIntel' && navigator.maxTouchPoints > 1)
}

/** How this device unlocks a key, in the words its own dialogs use. */
export function unlockHint(): string {
    const agent = typeof navigator === 'undefined' ? '' : navigator.userAgent
    if (isIOSDevice()) return 'Face ID, Touch ID или код-пароль.'
    if (/Android/.test(agent)) return 'Отпечаток, лицо или блокировка экрана.'
    if (/Windows/.test(agent)) return 'Windows Hello: PIN-код, отпечаток или лицо.'
    if (/Macintosh/.test(agent)) return 'Touch ID или пароль от Mac.'
    return 'Отпечаток, лицо или PIN-код устройства.'
}

// Browsers explain a failed ceremony in English and for developers.
function explain(error: unknown, action: 'add' | 'login'): Error {
    if (!(error instanceof DOMException)) return error instanceof Error ? error : new Error('Ключ доступа не сработал')
    switch (error.name) {
        case 'InvalidStateError':
            return new Error('На этом устройстве ключ для панели уже есть. Ключ из «Паролей» Apple или менеджера паролей Google сам появляется на других ваших устройствах с той же учётной записью.')
        case 'NotAllowedError':
        case 'AbortError':
            return new Error(action === 'add' ? 'Ключ не сохранён: окно закрыто или время вышло.' : 'Вход не завершён: окно закрыто, время вышло или на этом устройстве нет ключа для панели.')
        case 'SecurityError':
            return new Error('Ключ доступа привязан к другому адресу. Откройте панель по её HTTPS-адресу.')
        case 'NotSupportedError':
        case 'ConstraintError':
            return new Error('Здесь нельзя хранить ключ доступа. Включите блокировку экрана или PIN-код и попробуйте снова.')
    }
    return new Error('Ключ доступа не сработал: ' + error.name)
}

/** Whether the browser can offer a key right in the login field, beside saved passwords. */
export async function autofillSupported(): Promise<boolean> {
    try {
        return passkeySupported() && !!(await PublicKeyCredential.isConditionalMediationAvailable?.())
    } catch {
        return false
    }
}

// registerPasskey runs the passkey registration ceremony (requires a session).
export async function registerPasskey(): Promise<void> {
    /* eslint-disable @typescript-eslint/no-explicit-any */
    const opts: any = await api.post<any>('/api/account/passkey/register/begin')
    const pk = opts.publicKey
    pk.challenge = b64urlToBuf(pk.challenge)
    pk.user.id = b64urlToBuf(pk.user.id)
    if (pk.excludeCredentials) {
        pk.excludeCredentials.forEach((c: any) => (c.id = b64urlToBuf(c.id)))
    }

    // Keep the key on the device in hand, not behind a QR code. A hint, not a ban: a security key still works.
    pk.hints = ['client-device']

    const cred = (await navigator.credentials.create({
        publicKey: pk,
    }).catch(error => { throw explain(error, 'add') })) as PublicKeyCredential | null
    if (!cred) throw new Error('Ключ доступа не создан')

    const resp = cred.response as AuthenticatorAttestationResponse
    await api.post('/api/account/passkey/register/finish', {
        id: cred.id,
        rawId: bufToB64url(cred.rawId),
        type: cred.type,
        response: {
            attestationObject: bufToB64url(resp.attestationObject),
            clientDataJSON: bufToB64url(resp.clientDataJSON),
            // Where the key lives. Without it every browser has to offer a QR code at sign-in.
            transports: resp.getTransports?.() ?? [],
        },
        clientExtensionResults: cred.getClientExtensionResults(),
    })
}

/** Runs the login ceremony and returns the token. With `offer` nothing pops up: the browser
    waits with the key in the login field until the owner picks it or the signal aborts. */
export async function getPasskeyToken(remember: () => boolean, offer?: AbortSignal): Promise<string> {
    const opts: any = await api.post<any>('/api/auth/login/passkey/begin')
    const pk = opts.publicKey
    pk.challenge = b64urlToBuf(pk.challenge)
    if (pk.allowCredentials) {
        pk.allowCredentials.forEach((c: any) => (c.id = b64urlToBuf(c.id)))
    }

    offer?.throwIfAborted()
    const cred = (await navigator.credentials.get({
        publicKey: pk,
        ...(offer && { mediation: 'conditional' as const, signal: offer }),
    }).catch(error => { throw offer?.aborted ? error : explain(error, 'login') })) as PublicKeyCredential | null
    if (!cred) throw new Error('Не удалось получить ключ доступа')

    const resp = cred.response as AuthenticatorAssertionResponse
    const data = await api.post<{ token: string }>(
        '/api/auth/login/passkey/finish' + (remember() ? '?remember=1' : ''),
        {
            id: cred.id,
            rawId: bufToB64url(cred.rawId),
            type: cred.type,
            response: {
                authenticatorData: bufToB64url(resp.authenticatorData),
                clientDataJSON: bufToB64url(resp.clientDataJSON),
                signature: bufToB64url(resp.signature),
                userHandle: resp.userHandle ? bufToB64url(resp.userHandle) : '',
            },
            clientExtensionResults: cred.getClientExtensionResults(),
        },
    )
    /* eslint-enable @typescript-eslint/no-explicit-any */
    return data.token
}
