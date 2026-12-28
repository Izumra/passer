package ui

import (
	"context"
	_ "embed"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net/http"
	"time"

	"example.com/passer/server/service/screenshot"
)

//go:embed index.html
var indexHTML []byte

type Handler struct {
	shots  *screenshot.Service
	online func() []string
}

func Register(mux *http.ServeMux, shots *screenshot.Service, online func() []string) {
	h := &Handler{shots: shots, online: online}
	mux.HandleFunc("GET /{$}", h.page)
	mux.HandleFunc("GET /api/state", h.state)
	mux.HandleFunc("POST /api/capture", h.capture)
	mux.HandleFunc("GET /api/shots/{id}", h.shot)
}

func (h *Handler) page(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(indexHTML)
}

type shotJSON struct {
	ID          string    `json:"id"`
	Machine     string    `json:"machine"`
	Source      string    `json:"source"`
	SourceLabel string    `json:"sourceLabel"`
	At          time.Time `json:"at"`
}

func sourceLabel(source string) string {
	switch source {
	case "printscreen":
		return "Print Screen"
	case "snip":
		return "Win+Shift+S"
	case "request":
		return "Запрос с сервера"
	case "server":
		return "Экран сервера"
	case "clipboard":
		return "Буфер обмена"
	default:
		return source
	}
}

func toJSON(shot screenshot.Shot) shotJSON {
	return shotJSON{
		ID:          shot.ID,
		Machine:     shot.Machine,
		Source:      shot.Source,
		SourceLabel: sourceLabel(shot.Source),
		At:          shot.At,
	}
}

func (h *Handler) state(w http.ResponseWriter, _ *http.Request) {
	shots := h.shots.List()
	out := make([]shotJSON, 0, len(shots))
	for _, shot := range shots {
		out = append(out, toJSON(shot))
	}
	machines := []string{}
	if h.online != nil {
		machines = h.online()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"serverCapture": h.shots.LocalSupported(),
		"machines":      machines,
		"shots":         out,
	})
}

func (h *Handler) capture(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Target string `json:"target"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "некорректный запрос")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 25*time.Second)
	defer cancel()

	var (
		shot screenshot.Shot
		err  error
	)
	if req.Target == "" || req.Target == "server" {
		shot, err = h.shots.CaptureLocal()
	} else {
		shot, err = h.shots.Request(ctx, req.Target)
	}
	if err != nil {
		code := http.StatusBadGateway
		if errors.Is(err, screenshot.ErrOffline) {
			code = http.StatusConflict
		}
		if errors.Is(err, context.DeadlineExceeded) {
			code = http.StatusGatewayTimeout
			err = errors.New("клиент не ответил вовремя")
		}
		writeErr(w, code, err.Error())
		return
	}
	log.Printf("screenshot %s machine=%s source=%s bytes=%d", shot.ID, shot.Machine, shot.Source, len(shot.PNG))
	writeJSON(w, http.StatusOK, toJSON(shot))
}

func (h *Handler) shot(w http.ResponseWriter, r *http.Request) {
	shot, ok := h.shots.Get(r.PathValue("id"))
	if !ok || len(shot.PNG) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/png")
	w.Header().Set("Cache-Control", "no-store")
	_, _ = w.Write(shot.PNG)
}

func writeErr(w http.ResponseWriter, code int, message string) {
	writeJSON(w, code, map[string]string{"error": message})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}
