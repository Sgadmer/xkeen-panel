package auth

import (
	"crypto/rand"
	"encoding/base64"
	"os"
	"reflect"
	"time"

	"xkeen-panel/internal/models"

	"github.com/go-webauthn/webauthn/webauthn"
)

// webAuthnUser implements webauthn.User over a snapshot of the account.
type webAuthnUser struct {
	id          []byte
	name        string
	credentials []webauthn.Credential
}

func (u *webAuthnUser) WebAuthnID() []byte                         { return u.id }
func (u *webAuthnUser) WebAuthnName() string                       { return u.name }
func (u *webAuthnUser) WebAuthnDisplayName() string                { return u.name }
func (u *webAuthnUser) WebAuthnCredentials() []webauthn.Credential { return u.credentials }

// WebAuthnUser returns the user for WebAuthn ceremonies, generating a stable
// user handle if there is none yet.
func (um *UserManager) WebAuthnUser() (webauthn.User, error) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if um.user == nil {
		return nil, os.ErrNotExist
	}

	if len(um.user.WebAuthnID) == 0 {
		id := make([]byte, 32)
		if _, err := rand.Read(id); err != nil {
			return nil, err
		}
		um.user.WebAuthnID = id
		if err := um.persistLocked(); err != nil {
			return nil, err
		}
	}

	creds := make([]webauthn.Credential, len(um.user.Credentials))
	copy(creds, um.user.Credentials)

	return &webAuthnUser{id: um.user.WebAuthnID, name: um.user.Username, credentials: creds}, nil
}

// AddWebAuthnCredential stores one more passkey; device says what it was added on.
func (um *UserManager) AddWebAuthnCredential(cred *webauthn.Credential, device string) error {
	um.mu.Lock()
	defer um.mu.Unlock()

	if um.user == nil {
		return os.ErrNotExist
	}
	for _, c := range um.user.Credentials {
		if string(c.ID) == string(cred.ID) {
			return ErrPasskeyKnown
		}
	}
	if len(um.user.Credentials) >= MaxPasskeys {
		return ErrTooManyPasskeys
	}
	previous := um.user.Credentials
	um.user.Credentials = append(previous[:len(previous):len(previous)], *cred)
	if um.user.PasskeyNotes == nil {
		um.user.PasskeyNotes = map[string]models.PasskeyNote{}
	}
	um.user.PasskeyNotes[passkeyID(*cred)] = models.PasskeyNote{Device: device, AddedAt: time.Now().UTC()}
	if err := um.persistLocked(); err != nil {
		// A key that is not on the disk must not look saved.
		um.user.Credentials = previous
		delete(um.user.PasskeyNotes, passkeyID(*cred))
		return err
	}
	return nil
}

// UpdateWebAuthnCredential updates a stored passkey, e.g. its signature counter.
func (um *UserManager) UpdateWebAuthnCredential(cred *webauthn.Credential) {
	um.mu.Lock()
	defer um.mu.Unlock()

	if um.user == nil {
		return
	}
	for i := range um.user.Credentials {
		if string(um.user.Credentials[i].ID) == string(cred.ID) {
			// Most passkeys never advance their counter. Rewriting the account
			// file on every login would only add chances to damage it.
			if reflect.DeepEqual(um.user.Credentials[i], *cred) {
				return
			}
			um.user.Credentials[i] = *cred
			_ = um.persistLocked()
			return
		}
	}
}

// RemoveWebAuthnCredential deletes a passkey by the base64url of its ID.
func (um *UserManager) RemoveWebAuthnCredential(idB64 string) error {
	um.mu.Lock()
	defer um.mu.Unlock()

	if um.user == nil {
		return os.ErrNotExist
	}
	kept := um.user.Credentials[:0]
	for _, c := range um.user.Credentials {
		if base64.RawURLEncoding.EncodeToString(c.ID) != idB64 {
			kept = append(kept, c)
		}
	}
	um.user.Credentials = kept
	delete(um.user.PasskeyNotes, idB64)
	return um.persistLocked()
}

// HasWebAuthnCredentials reports whether any passkey is registered.
func (um *UserManager) HasWebAuthnCredentials() bool {
	um.mu.RLock()
	defer um.mu.RUnlock()
	return um.user != nil && len(um.user.Credentials) > 0
}
