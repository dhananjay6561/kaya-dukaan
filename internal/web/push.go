package web

import (
	"encoding/json"
	"errors"
	"net/http"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

func (s *Server) pushRoutes(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/push/token", s.signedIn(s.savePushToken))
	mux.HandleFunc("DELETE /api/push/token", s.signedIn(s.dropPushToken))
}

// pushTokenOK takes a Firebase token as Firebase makes them: printable ASCII with no spaces.
func pushTokenOK(t string) bool {
	if t == "" || len(t) > 4096 {
		return false
	}
	for i := 0; i < len(t); i++ {
		if t[i] <= ' ' || t[i] > '~' {
			return false
		}
	}
	return true
}

// savePushToken keeps the phone's Firebase token for this session, for the shop the session is
// in. A shop_id in the body must be that shop.
func (s *Server) savePushToken(w http.ResponseWriter, r *http.Request) {
	x := sessionFrom(r.Context())
	var body struct {
		Token    string `json:"token"`
		Platform string `json:"platform"`
		ShopID   int64  `json:"shop_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil || !pushTokenOK(body.Token) {
		fail(w, http.StatusBadRequest, "bad_push_token", "send the phone's push token as JSON: {\"token\": \"...\", \"platform\": \"android\"}")
		return
	}
	if body.Platform == "" {
		body.Platform = "android"
	}
	if body.Platform != "android" {
		fail(w, http.StatusBadRequest, "bad_platform", "platform must be android")
		return
	}
	if body.ShopID != 0 && body.ShopID != x.ShopID {
		fail(w, http.StatusForbidden, "not_your_shop", "this is not your shop")
		return
	}
	err := s.Store.SavePushToken(r.Context(), x.ShopID, x.ID, body.Token, body.Platform)
	if errors.Is(err, store.ErrNotFound) {
		fail(w, http.StatusUnauthorized, "login", "sign in first")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) dropPushToken(w http.ResponseWriter, r *http.Request) {
	x := sessionFrom(r.Context())
	if err := s.Store.DropSessionPushToken(r.Context(), x.ShopID, x.ID); err != nil {
		fail(w, http.StatusInternalServerError, "db", err.Error())
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
