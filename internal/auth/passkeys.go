package auth

import (
	"encoding/base64"
	"encoding/hex"
	"errors"
	"time"

	"github.com/go-webauthn/webauthn/webauthn"
)

// MaxPasskeys is far more than one owner has devices, and keeps a stolen
// session from filling the account file.
const MaxPasskeys = 20

var (
	ErrPasskeyKnown    = errors.New("этот ключ доступа уже добавлен")
	ErrTooManyPasskeys = errors.New("сохранено 20 ключей доступа — удалите ненужный")
)

// Passkey is what the owner sees in the list of keys.
type Passkey struct {
	ID string `json:"id"`
	// Keeper names where the key is stored: Windows Hello, iCloud Keychain.
	// Empty when the keeper did not introduce itself.
	Keeper string `json:"keeper,omitempty"`
	// Device is the kind of device the key was added on.
	Device  string     `json:"device,omitempty"`
	AddedAt *time.Time `json:"added_at,omitempty"`
}

// The identifiers under which the keepers of passkeys introduce themselves.
// An unknown one is not an error: the key works the same without a name.
var passkeyKeepers = map[string]string{
	"08987058cadc4b81b6e130de50dcbe96": "Windows Hello",
	"9ddd1817af5a4672a2b93e3dd95000a9": "Windows Hello",
	"6028b017b1d44c02b4b3afcdafc96bb2": "Windows Hello",
	"fbfc3007154e4ecc8c0b6e020557d7bd": "Пароли Apple",
	"dd4ec289e01d41c9bb8970fa845d4bf2": "Пароли Apple",
	"adce000235bcc60a648b0b25f1f05503": "Chrome на Mac",
	"ea9b8d664d011d213ce4b6b48cb575d4": "Менеджер паролей Google",
	"d345266801fd4c12926c83a4204853aa": "Менеджер паролей Microsoft",
	"53414d53554e47000000000000000000": "Samsung Pass",
	"bada5566a7aa401fbd9645619a55120d": "1Password",
	"d548826e79b4db40a3d811116f7e8349": "Bitwarden",
	"531126d6e717415c93203d9aa6981239": "Dashlane",
	"50726f746f6e5061737350726f746f6e": "Proton Pass",
	"fdb141b25d84443e8a354698c205a502": "KeePassXC",
}

func passkeyID(c webauthn.Credential) string { return base64.RawURLEncoding.EncodeToString(c.ID) }

// Passkeys lists the registered keys in the order they were added.
func (um *UserManager) Passkeys() []Passkey {
	um.mu.RLock()
	defer um.mu.RUnlock()
	keys := []Passkey{}
	if um.user == nil {
		return keys
	}
	for _, c := range um.user.Credentials {
		key := Passkey{ID: passkeyID(c), Keeper: passkeyKeepers[hex.EncodeToString(c.Authenticator.AAGUID)]}
		if note, ok := um.user.PasskeyNotes[key.ID]; ok {
			added := note.AddedAt
			key.Device, key.AddedAt = note.Device, &added
		}
		keys = append(keys, key)
	}
	return keys
}
