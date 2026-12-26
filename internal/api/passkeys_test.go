package api

import (
	"bytes"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/fxamacker/cbor/v2"
	"github.com/go-webauthn/webauthn/webauthn"

	"xkeen-panel/internal/auth"
	"xkeen-panel/internal/models"
)

const passkeyOrigin, passkeyHost = "https://panel.example.com", "panel.example.com"

// softKey is one device with a key of its own.
type softKey struct {
	key    *ecdsa.PrivateKey
	id     []byte
	aaguid []byte
}

func newSoftKey(t *testing.T, aaguid []byte) *softKey {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	id := make([]byte, 16)
	_, _ = rand.Read(id)
	return &softKey{key, id, aaguid}
}

var b64 = base64.RawURLEncoding

func clientData(kind, challenge string) []byte {
	return []byte(`{"type":"` + kind + `","challenge":"` + challenge + `","origin":"` + passkeyOrigin + `","crossOrigin":false}`)
}

func (k *softKey) create(t *testing.T, challenge string) map[string]any {
	t.Helper()
	public, err := k.key.PublicKey.Bytes() // 0x04, X, Y
	if err != nil {
		t.Fatal(err)
	}
	cose, err := cbor.Marshal(map[int]any{1: 2, 3: -7, -1: 1, -2: public[1:33], -3: public[33:]})
	if err != nil {
		t.Fatal(err)
	}
	host := sha256.Sum256([]byte(passkeyHost))
	data := append(host[:], 0x45, 0, 0, 0, 0) // present, verified, key attached
	data = append(data, k.aaguid...)
	data = binary.BigEndian.AppendUint16(data, uint16(len(k.id)))
	data = append(append(data, k.id...), cose...)
	object, err := cbor.Marshal(map[string]any{"fmt": "none", "attStmt": map[string]any{}, "authData": data})
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key", "response": map[string]any{
		"attestationObject": b64.EncodeToString(object), "clientDataJSON": b64.EncodeToString(clientData("webauthn.create", challenge)), "transports": []string{"internal"}}}
}

func (k *softKey) sign(t *testing.T, challenge string) map[string]any {
	t.Helper()
	client := clientData("webauthn.get", challenge)
	host, sum := sha256.Sum256([]byte(passkeyHost)), sha256.Sum256(client)
	data := append(host[:], 0x05, 0, 0, 0, 0)
	digest := sha256.Sum256(append(bytes.Clone(data), sum[:]...))
	signature, err := ecdsa.SignASN1(rand.Reader, k.key, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	return map[string]any{"id": b64.EncodeToString(k.id), "rawId": b64.EncodeToString(k.id), "type": "public-key", "response": map[string]any{
		"authenticatorData": b64.EncodeToString(data), "clientDataJSON": b64.EncodeToString(client), "signature": b64.EncodeToString(signature), "userHandle": ""}}
}

// Several devices keep keys of their own: each signs in, each is named in the
// list, and removing one leaves the others working.
func TestEveryDeviceHasItsOwnPasskey(t *testing.T) {
	dir := t.TempDir()
	users := auth.NewUserManager(dir)
	if err := users.CreatePendingUser("owner", "fixture-password", "FIXTURESECRET"); err != nil {
		t.Fatal(err)
	}
	if err := users.ConfirmSetup(); err != nil {
		t.Fatal(err)
	}
	h := NewWebAuthnHandler(users, &models.Config{DataDir: dir, WebAuthnRPID: passkeyHost, WebAuthnOrigins: []string{passkeyOrigin}})

	var cookies []*http.Cookie
	call := func(handle http.HandlerFunc, agent string, body any) (int, []byte) {
		t.Helper()
		raw, _ := json.Marshal(body)
		r := httptest.NewRequest("POST", "/", bytes.NewReader(raw))
		r.Header.Set("User-Agent", agent)
		for _, c := range cookies {
			r.AddCookie(c)
		}
		w := httptest.NewRecorder()
		handle(w, r)
		cookies = w.Result().Cookies()
		return w.Code, w.Body.Bytes()
	}
	type descriptor struct {
		ID         string   `json:"id"`
		Transports []string `json:"transports"`
	}
	type options struct {
		PublicKey struct {
			Challenge string       `json:"challenge"`
			Exclude   []descriptor `json:"excludeCredentials"`
			Allow     []descriptor `json:"allowCredentials"`
		} `json:"publicKey"`
	}
	begin := func(handle http.HandlerFunc) options {
		t.Helper()
		code, body := call(handle, "", nil)
		var o options
		if err := json.Unmarshal(body, &o); err != nil || code != 200 {
			t.Fatal(code, string(body), err)
		}
		return o
	}
	add := func(k *softKey, agent string) (int, string) {
		t.Helper()
		code, body := call(h.HandleRegisterFinish, agent, k.create(t, begin(h.HandleRegisterBegin).PublicKey.Challenge))
		return code, string(body)
	}
	login := func(k *softKey) int {
		t.Helper()
		code, _ := call(h.HandleLoginFinish, "", k.sign(t, begin(h.HandleLoginBegin).PublicKey.Challenge))
		return code
	}

	hello, _ := b64.DecodeString("CJhwWMrcS4G24TDeUNy-lg")
	phone, computer, tablet := newSoftKey(t, make([]byte, 16)), newSoftKey(t, hello), newSoftKey(t, make([]byte, 16))
	for _, device := range []struct {
		key   *softKey
		agent string
	}{{phone, "Mozilla/5.0 (iPhone; CPU iPhone OS 26_0 like Mac OS X)"}, {computer, "Mozilla/5.0 (Windows NT 10.0; Win64; x64)"}, {tablet, "Mozilla/5.0 (Linux; Android 16; Pixel Tablet)"}} {
		if code, body := add(device.key, device.agent); code != 200 {
			t.Fatal("a key was refused", device.agent, code, body)
		}
	}
	if code, _ := add(phone, ""); code != http.StatusConflict {
		t.Fatal("the same key was saved twice", code)
	}
	if o := begin(h.HandleRegisterBegin); len(o.PublicKey.Exclude) != 3 {
		t.Fatal("a device that has a key is not told so", o)
	}
	if o := begin(h.HandleLoginBegin); len(o.PublicKey.Allow) != 3 || len(o.PublicKey.Allow[1].Transports) != 1 || o.PublicKey.Allow[1].Transports[0] != "internal" {
		t.Fatal("the browser is not told where the key lives", o)
	}
	for _, k := range []*softKey{phone, computer, tablet} {
		if code := login(k); code != 200 {
			t.Fatal("a saved key does not sign in", code)
		}
	}
	if code := login(newSoftKey(t, hello)); code != http.StatusUnauthorized {
		t.Fatal("a foreign key signed in", code)
	}

	// The list survives a restart of the panel.
	again := auth.NewUserManager(dir)
	if err := again.Load(); err != nil {
		t.Fatal(err)
	}
	keys := again.Passkeys()
	if len(keys) != 3 || keys[0].Device != "iPhone" || keys[0].Keeper != "" || keys[1].Device != "Windows" || keys[1].Keeper != "Windows Hello" || keys[2].Device != "Android" || keys[2].AddedAt == nil {
		t.Fatalf("%+v", keys)
	}

	if code, _ := call(h.HandlePasskeyDelete, "", map[string]string{"id": b64.EncodeToString(phone.id)}); code != 200 {
		t.Fatal(code)
	}
	if login(phone) != http.StatusUnauthorized || login(computer) != 200 || login(tablet) != 200 || len(users.Passkeys()) != 2 {
		t.Fatal("removing one key touched the others")
	}
}

func TestPasskeysHaveALimit(t *testing.T) {
	users := auth.NewUserManager(t.TempDir())
	_ = users.CreatePendingUser("owner", "fixture-password", "FIXTURESECRET")
	if err := users.ConfirmSetup(); err != nil {
		t.Fatal(err)
	}
	h := NewWebAuthnHandler(users, &models.Config{WebAuthnRPID: passkeyHost})
	for i := range auth.MaxPasskeys + 1 {
		w := httptest.NewRecorder()
		h.HandleRegisterBegin(w, httptest.NewRequest("POST", "/", nil))
		if full := i == auth.MaxPasskeys; full != (w.Code == http.StatusConflict) || !full && w.Code != 200 {
			t.Fatal(i, w.Code, w.Body.String())
		} else if full {
			if !strings.Contains(w.Body.String(), "удалите ненужный") {
				t.Fatal(w.Body.String())
			}
			return
		}
		key := newSoftKey(t, make([]byte, 16))
		cred := webauthn.Credential{ID: key.id}
		if err := users.AddWebAuthnCredential(&cred, "Mac"); err != nil {
			t.Fatal(err)
		}
	}
}
