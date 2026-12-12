package web

import (
	"context"
	"errors"
	"net"
	"net/http"
	"strings"

	"github.com/jackc/pgx/v5/pgconn"
)

// broke answers an error the client cannot fix. The details go to the log, never to the page: 503
// while the database cannot be reached, so the page knows to try again, and 500 with code otherwise.
func (s *Server) broke(w http.ResponseWriter, code string, err error) {
	if dbDown(err) {
		s.Log.Warn("database unavailable", "err", err)
		fail(w, http.StatusServiceUnavailable, "unavailable", "Kaya can't reach her database right now. Try again in a minute.")
		return
	}
	s.Log.Error("request failed", "code", code, "err", err)
	fail(w, http.StatusInternalServerError, code, "Something went wrong on Kaya's side. Try again.")
}

// dbDown reports whether err means the database could not be reached, is shutting down or is too
// busy (a lock or statement timeout), rather than that one query went wrong.
func dbDown(err error) bool {
	var connect *pgconn.ConnectError
	var netErr net.Error
	var pg *pgconn.PgError
	switch {
	case errors.As(err, &connect), errors.As(err, &netErr), pgconn.Timeout(err), errors.Is(err, context.DeadlineExceeded):
		return true
	case errors.As(err, &pg):
		return strings.HasPrefix(pg.Code, "08") || strings.HasPrefix(pg.Code, "53") || strings.HasPrefix(pg.Code, "57P") ||
			pg.Code == "55P03" || pg.Code == "57014"
	}
	return false
}
