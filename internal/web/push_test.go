package web

import (
	"context"
	"fmt"
	"net/http"
	"slices"
	"testing"

	"github.com/dhananjay6561/kaya-dukaan/internal/store"
)

func phoneTokens(t *testing.T, st *store.Store, shopID int64) []string {
	t.Helper()
	list, err := st.PushTokens(context.Background(), shopID, false)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, p := range list {
		out = append(out, p.Token)
	}
	return out
}

func TestAPhoneRegistersAndUnregistersItsPushToken(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	phone := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	url := ts.URL + "/api/push/token"

	if resp, _ := call(t, "POST", url, `{"token":"owner-phone"}`, "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("without a session: %d", resp.StatusCode)
	}
	for _, body := range []string{``, `{}`, `{"token":""}`, `{"token":"has space"}`, `{"token":"x","platform":"ios"}`, `not json`} {
		if resp, _ := call(t, "POST", url, body, phone, nil, ""); resp.StatusCode != http.StatusBadRequest {
			t.Fatalf("%q: %d", body, resp.StatusCode)
		}
	}
	if resp, out := call(t, "POST", url, `{"token":"owner-phone","platform":"android"}`, phone, nil, ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("register: %d %v", resp.StatusCode, out)
	}
	if got := phoneTokens(t, st, x.a.ID); !slices.Equal(got, []string{"owner-phone"}) {
		t.Fatalf("tokens: %v", got)
	}
	if resp, _ := call(t, "DELETE", url, "", phone, nil, ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("unregister: %d", resp.StatusCode)
	}
	if got := phoneTokens(t, st, x.a.ID); len(got) != 0 {
		t.Fatalf("still kept: %v", got)
	}
	if resp, _ := call(t, "DELETE", url, "", "", nil, ""); resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unregister without a session: %d", resp.StatusCode)
	}
}

func TestAShopCannotRegisterAPushTokenForAnother(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	phone := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
	url := ts.URL + "/api/push/token"

	body := fmt.Sprintf(`{"token":"a-phone","shop_id":%d}`, x.b.ID)
	if resp, out := call(t, "POST", url, body, phone, nil, ""); resp.StatusCode != http.StatusForbidden || out["error"] != "not_your_shop" {
		t.Fatalf("another shop's id: %d %v", resp.StatusCode, out)
	}
	if got := phoneTokens(t, st, x.b.ID); len(got) != 0 {
		t.Fatalf("shop b got a token: %v", got)
	}
	if got := phoneTokens(t, st, x.a.ID); len(got) != 0 {
		t.Fatalf("shop a kept a refused token: %v", got)
	}
	body = fmt.Sprintf(`{"token":"a-phone","shop_id":%d}`, x.a.ID)
	if resp, _ := call(t, "POST", url, body, phone, nil, ""); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("its own shop's id: %d", resp.StatusCode)
	}
	if got := phoneTokens(t, st, x.b.ID); len(got) != 0 {
		t.Fatalf("shop b sees shop a's token: %v", got)
	}
}

func TestACookieFromAnotherSiteCannotRegisterAPushToken(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	x := twoShops(t, st)
	token := signIn(t, st, x.a.ID, x.aOwner.ID, "web")
	cookie := &http.Cookie{Name: userCookie, Value: token}
	if resp, _ := call(t, "POST", ts.URL+"/api/push/token", `{"token":"x"}`, "", cookie, "https://evil.example"); resp.StatusCode != http.StatusForbidden {
		t.Fatalf("cross-site: %d", resp.StatusCode)
	}
	if got := phoneTokens(t, st, x.a.ID); len(got) != 0 {
		t.Fatalf("kept: %v", got)
	}
}

func TestEndingASessionOnTheWebDropsItsPushToken(t *testing.T) {
	cases := []struct {
		name string
		end  func(t *testing.T, base string, x shops, owner, helper string)
	}{
		{"the helper logs out", func(t *testing.T, base string, _ shops, _, helper string) {
			if resp, _ := call(t, "POST", base+"/api/auth/logout", "", helper, nil, ""); resp.StatusCode != http.StatusNoContent {
				t.Fatalf("logout: %d", resp.StatusCode)
			}
		}},
		{"the owner signs the helper's phone out", func(t *testing.T, base string, _ shops, owner, helper string) {
			_, me := call(t, "GET", base+"/api/me", "", helper, nil, "")
			sid := int64(me["session_id"].(float64))
			if resp, _ := call(t, "DELETE", fmt.Sprintf("%s/api/auth/sessions/%d", base, sid), "", owner, nil, ""); resp.StatusCode != http.StatusNoContent {
				t.Fatalf("sign out: %d", resp.StatusCode)
			}
		}},
		{"the owner removes the helper", func(t *testing.T, base string, x shops, owner, _ string) {
			url := fmt.Sprintf("%s/api/shops/%d/members/%d", base, x.a.ID, x.aHelper.ID)
			if resp, _ := call(t, "DELETE", url, "", owner, nil, ""); resp.StatusCode != http.StatusOK {
				t.Fatalf("remove: %d", resp.StatusCode)
			}
		}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := testStore(t)
			s, ts := newTestServer(t, nil)
			s.Store = st
			x := twoShops(t, st)
			owner := signIn(t, st, x.a.ID, x.aOwner.ID, "app")
			helper := signIn(t, st, x.a.ID, x.aHelper.ID, "app")
			for token, body := range map[string]string{owner: `{"token":"owner-phone"}`, helper: `{"token":"helper-phone"}`} {
				if resp, _ := call(t, "POST", ts.URL+"/api/push/token", body, token, nil, ""); resp.StatusCode != http.StatusNoContent {
					t.Fatalf("register: %d", resp.StatusCode)
				}
			}
			c.end(t, ts.URL, x, owner, helper)
			if got := phoneTokens(t, st, x.a.ID); !slices.Equal(got, []string{"owner-phone"}) {
				t.Fatalf("tokens left: %v", got)
			}
			if resp, _ := call(t, "POST", ts.URL+"/api/push/token", `{"token":"helper-phone"}`, helper, nil, ""); resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("an ended session registered again: %d", resp.StatusCode)
			}
		})
	}
}
