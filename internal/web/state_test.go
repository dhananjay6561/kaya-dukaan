package web

import (
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"regexp"
	"strings"
	"testing"
)

func TestNotifyWhileRoutesStartsIsRaceFree(t *testing.T) {
	for range 20 {
		s := &Server{Log: slog.New(slog.NewTextHandler(io.Discard, nil)), AdminPassword: "pw"}
		done := make(chan struct{})
		go func() {
			defer close(done)
			for i := range 500 {
				s.Notify(int64(i))
			}
		}()
		h := s.Routes()
		<-done
		if h == nil || s.Routes() == nil {
			t.Fatal("no handler")
		}
	}
}

func TestThePagesHandleWhatTheServerSends(t *testing.T) {
	read := func(fsys fs.FS, name string) string {
		raw, err := fs.ReadFile(fsys, name)
		if err != nil {
			t.Fatal(err)
		}
		return string(raw)
	}
	app, admin := read(static, "static/app.js"), read(adminFiles, "admin/admin.js")
	for _, typ := range []eventType{eventHello, eventShop, eventWhatsApp} {
		if !strings.Contains(app, `m.type === "`+string(typ)+`"`) {
			t.Errorf("static/app.js never handles the %q event", typ)
		}
	}
	for _, typ := range []eventType{eventHello, eventAdminShop, eventAdminShopGone, eventAdminAudit} {
		if !strings.Contains(admin, `m.type === "`+string(typ)+`"`) {
			t.Errorf("admin/admin.js never handles the %q event", typ)
		}
	}
	key := func(k, then string) *regexp.Regexp {
		return regexp.MustCompile(`[{,\s]` + regexp.QuoteMeta(k) + `: ` + then)
	}
	audits := []string{"login", "login_failed", "logout"}
	for name, act := range adminActions {
		if !key(name, `\{ label:`).MatchString(admin) {
			t.Errorf("admin/admin.js has no button for the %q action", name)
		}
		audits = append(audits, act.audit)
	}
	for _, a := range audits {
		if !key(a, `"`).MatchString(admin) {
			t.Errorf("admin/admin.js has no audit label for %q", a)
		}
	}
	for _, code := range []string{"demo_shop", "logout_not_saved"} {
		if !strings.Contains(admin, `err.code === "`+code+`"`) {
			t.Errorf("admin/admin.js no longer reads the %q error", code)
		}
	}
	if want := fmt.Sprintf("paid for %d days", paidDays); !strings.Contains(admin, want) {
		t.Errorf("admin/admin.js should ask %q", want)
	}
}
