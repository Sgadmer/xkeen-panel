package api

import (
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/go-chi/chi/v5"
	"xkeen-panel/internal/cardcontroller"
)

func decodeExitProxy(w http.ResponseWriter, r *http.Request, input any) bool {
	d := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10))
	d.DisallowUnknownFields()
	if d.Decode(input) != nil || d.Decode(&struct{}{}) != io.EOF {
		writeJSON(w, 400, map[string]string{"error": "Недопустимые настройки выходного прокси."})
		return false
	}
	return true
}

func exitProxyResponse(w http.ResponseWriter, status int, v any, err error) {
	if err != nil {
		writeJSON(w, status, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, 200, v)
}

func (h *Handlers) mountExitProxy(r chi.Router) {
	r.Route("/exit-proxy", func(r chi.Router) {
		r.Use(func(next http.Handler) http.Handler {
			return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Cache-Control", "no-store")
				next.ServeHTTP(w, r)
			})
		})
		r.Get("/", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.Cards.ExitProxy()
			exitProxyResponse(w, 503, v, err)
		})
		r.Put("/", func(w http.ResponseWriter, r *http.Request) {
			var patch cardcontroller.ExitProxyPatch
			if !decodeExitProxy(w, r, &patch) {
				return
			}
			h.watchdog.LockChanges()
			defer h.watchdog.UnlockChanges()
			v, err := h.Cards.SetExitProxy(r.Context(), patch)
			exitProxyResponse(w, 409, v, err)
		})
		r.Post("/test", func(w http.ResponseWriter, r *http.Request) {
			var patch cardcontroller.ExitProxyPatch
			if !decodeExitProxy(w, r, &patch) {
				return
			}
			v, err := h.Cards.TestExitProxy(r.Context(), patch)
			exitProxyResponse(w, 409, v, err)
		})
		r.Get("/devices", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.Cards.DeviceExits(r.Context())
			exitProxyResponse(w, 503, map[string]any{"devices": v}, err)
		})
		// Hardware addresses travel in the body: in a path the browser escapes
		// their colons.
		r.Put("/devices", func(w http.ResponseWriter, r *http.Request) {
			var choice struct {
				Changes map[string]string `json:"changes"` // hardware address -> proxy card, "" for the common settings
			}
			if !decodeExitProxy(w, r, &choice) {
				return
			}
			var added []string
			for mac, card := range choice.Changes {
				if card != "" {
					added = append(added, mac)
				}
			}
			if len(added) > 0 {
				// Traffic of a device outside the VPN never reaches the core, so
				// its proxy would be a promise nobody keeps.
				outside, err := h.Devices.OutsideVPN(added)
				if err != nil {
					writeJSON(w, http.StatusBadGateway, map[string]string{"error": err.Error()})
					return
				}
				if len(outside) > 0 {
					writeJSON(w, http.StatusConflict, map[string]string{"error": "Выходят напрямую, мимо VPN: " + strings.Join(outside, ", ") + ". Сначала включите для них VPN в разделе «Устройства»."})
					return
				}
			}
			h.watchdog.LockChanges()
			defer h.watchdog.UnlockChanges()
			if err := h.Cards.SetDeviceExits(r.Context(), choice.Changes); err != nil {
				exitProxyResponse(w, http.StatusConflict, nil, err)
				return
			}
			v, err := h.Cards.DeviceExits(r.Context())
			exitProxyResponse(w, 503, map[string]any{"devices": v}, err)
		})
		r.Get("/cards", func(w http.ResponseWriter, r *http.Request) {
			v, err := h.Cards.ExitProxyCards()
			exitProxyResponse(w, 503, v, err)
		})
		r.Post("/cards", func(w http.ResponseWriter, r *http.Request) {
			var e cardcontroller.ExitProxyEndpoint
			if !decodeExitProxy(w, r, &e) {
				return
			}
			v, err := h.Cards.AddExitProxyCard(e)
			exitProxyResponse(w, 409, v, err)
		})
		r.Delete("/cards/{id}", func(w http.ResponseWriter, r *http.Request) {
			var confirmation struct {
				State         string `json:"state"`
				Action        string `json:"action"`
				ReplacementID string `json:"replacement_id"`
				KillSwitch    *bool  `json:"kill_switch"`
				AllTraffic    *bool  `json:"all_traffic"`
			}
			if !decodeExitProxy(w, r, &confirmation) {
				return
			}
			if confirmation.KillSwitch == nil || (confirmation.State != "saved" && confirmation.AllTraffic == nil) ||
				(confirmation.State != "saved" && confirmation.State != "active" && confirmation.State != "pending") {
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Требуется подтверждение удаления с текущим состоянием прокси."})
				return
			}
			h.watchdog.LockChanges()
			defer h.watchdog.UnlockChanges()
			allTraffic := confirmation.AllTraffic != nil && *confirmation.AllTraffic
			v, err := h.Cards.DeleteExitProxyCardWithAction(r.Context(), chi.URLParam(r, "id"), confirmation.State, *confirmation.KillSwitch, allTraffic, confirmation.Action, confirmation.ReplacementID)
			exitProxyResponse(w, http.StatusConflict, v, err)
		})
		r.Post("/cards/{id}/test", func(w http.ResponseWriter, r *http.Request) {
			if !decodeExitProxy(w, r, &struct{}{}) {
				return
			}
			v, err := h.Cards.TestExitProxyCard(r.Context(), chi.URLParam(r, "id"))
			exitProxyResponse(w, 409, v, err)
		})
		r.Post("/cards/{id}/servers", func(w http.ResponseWriter, r *http.Request) {
			if !decodeExitProxy(w, r, &struct{}{}) {
				return
			}
			v, err := h.Cards.ExitProxyCardServers(r.Context(), chi.URLParam(r, "id"))
			exitProxyResponse(w, 409, v, err)
		})
		r.Post("/cards/{id}/password", func(w http.ResponseWriter, r *http.Request) {
			if !decodeExitProxy(w, r, &struct{}{}) {
				return
			}
			password, err := h.Cards.ExitProxyCardPassword(chi.URLParam(r, "id"))
			exitProxyResponse(w, 409, map[string]string{"password": password}, err)
		})
		r.Post("/cards/{id}/apply", func(w http.ResponseWriter, r *http.Request) {
			var choice struct {
				Scope string `json:"scope"`
			}
			if !decodeExitProxy(w, r, &choice) {
				return
			}
			h.watchdog.LockChanges()
			defer h.watchdog.UnlockChanges()
			v, err := h.Cards.ApplyExitProxyCard(r.Context(), chi.URLParam(r, "id"), choice.Scope)
			exitProxyResponse(w, 409, v, err)
		})
	})
}
