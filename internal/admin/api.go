package admin

import (
	"encoding/json"
	"errors"
	"log/slog"
	"net/http"

	"static-share/internal/store"
	"static-share/internal/web"
	"static-share/internal/words"
)

// userError is a problem with the owner's input. Its text is shown to them.
type userError string

func (e userError) Error() string { return string(e) }

// problem makes a userError from the words file.
func problem(key string, args ...any) userError { return userError(words.T(key, args...)) }

// reply answers with JSON.
func reply(w http.ResponseWriter, v any) { writeJSON(w, http.StatusOK, v) }

// fail answers with a sentence for the owner.
func fail(w http.ResponseWriter, status int, text string) {
	writeJSON(w, status, map[string]string{"error": text})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	if v == nil {
		v = struct{}{}
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// failed hides the details of an unexpected error from the page and logs them.
func (h *Handler) failed(w http.ResponseWriter, r *http.Request, err error) {
	var own userError
	switch {
	case errors.As(err, &own):
		fail(w, http.StatusUnprocessableEntity, own.Error())
	case errors.Is(err, store.ErrNotFound):
		fail(w, http.StatusNotFound, words.T("error.gone"))
	default:
		slog.Error("request failed", "request", r.Pattern, "error", web.Cause(err))
		fail(w, http.StatusInternalServerError, words.T("error.server"))
	}
}

func readJSON(w http.ResponseWriter, r *http.Request, v any) error {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxJSON)).Decode(v); err != nil {
		return problem("error.unclear")
	}
	return nil
}
