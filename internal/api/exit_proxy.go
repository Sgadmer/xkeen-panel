package api

import (
	"encoding/json"
	"io"
	"net/http"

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
				writeJSON(w, http.StatusBadRequest, map[string]string{"error": "Требуется подтверждение удаления с текущим состоянием прокси и kill switch."})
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
