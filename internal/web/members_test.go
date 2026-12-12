package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"testing"
	"time"
)

func TestDashboardListsAndRemovesHelpers(t *testing.T) {
	st := testStore(t)
	s, ts := newTestServer(t, nil)
	s.Store = st
	ctx := context.Background()
	a, err := st.CreateShop(ctx, "919811110001")
	if err != nil {
		t.Fatal(err)
	}
	b, err := st.CreateShop(ctx, "919822220002")
	if err != nil {
		t.Fatal(err)
	}
	if err := st.FinishOnboarding(ctx, a.ID, "Shree Ganesh Kirana", "Sharma ji", "hi"); err != nil {
		t.Fatal(err)
	}
	owner, err := st.Owner(ctx, a.ID)
	if err != nil {
		t.Fatal(err)
	}
	code, err := st.NewJoinCode(ctx, a.ID, &owner.ID, time.Minute)
	if err != nil {
		t.Fatal(err)
	}
	_, helper, err := st.Join(ctx, "919833330012", code)
	if err != nil {
		t.Fatal(err)
	}
	bOwner, err := st.Owner(ctx, b.ID)
	if err != nil {
		t.Fatal(err)
	}

	remove := func(path string) int {
		t.Helper()
		req, err := http.NewRequest(http.MethodDelete, ts.URL+path, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		return resp.StatusCode
	}
	list := func(shop int64) []member {
		t.Helper()
		resp, err := http.Get(fmt.Sprintf("%s/api/shops/%d/members", ts.URL, shop))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out []member
		if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || resp.StatusCode != http.StatusOK {
			t.Fatalf("members of %d: %d %v", shop, resp.StatusCode, err)
		}
		return out
	}

	got := list(a.ID)
	if len(got) != 2 || got[0].Role != "owner" || got[0].Name != "Sharma ji" || got[0].Phone != "98xxxx01" ||
		got[1].ID != helper.ID || got[1].Role != "helper" || got[1].Phone != "98xxxx12" || got[1].AddedBy == nil || *got[1].AddedBy != owner.ID {
		t.Fatalf("shop a's members: %+v", got)
	}
	if got := list(b.ID); len(got) != 1 || got[0].ID != bOwner.ID {
		t.Fatalf("shop b's members: %+v", got)
	}

	for _, path := range []string{
		fmt.Sprintf("/api/shops/%d/members/%d", b.ID, helper.ID),
		fmt.Sprintf("/api/shops/%d/members/%d", a.ID, owner.ID),
		fmt.Sprintf("/api/shops/%d/members/%d", a.ID, bOwner.ID),
	} {
		if code := remove(path); code != http.StatusNotFound {
			t.Fatalf("DELETE %s: %d, want 404", path, code)
		}
	}
	if code := remove(fmt.Sprintf("/api/shops/%d/members/x", a.ID)); code != http.StatusBadRequest {
		t.Fatalf("a member id that is not a number: %d", code)
	}
	if code := remove(fmt.Sprintf("/api/shops/%d/members/%d", a.ID, helper.ID)); code != http.StatusOK {
		t.Fatalf("removing the helper: %d", code)
	}
	if got := list(a.ID); len(got) != 1 || got[0].ID != owner.ID {
		t.Fatalf("shop a after removing the helper: %+v", got)
	}
	if code := remove(fmt.Sprintf("/api/shops/%d/members/%d", a.ID, helper.ID)); code != http.StatusNotFound {
		t.Fatalf("removing the helper twice: %d", code)
	}
	if sh, m, err := st.MemberByPhone(ctx, "919833330012"); err != nil || sh != nil || m != nil {
		t.Fatalf("the removed helper still finds %+v as %+v (err %v)", sh, m, err)
	}

	resp, err := http.Get(fmt.Sprintf("%s/api/shops/%d/state", ts.URL, a.ID))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var state struct {
		Members []member `json:"members"`
		Actions []struct {
			Summary   string `json:"summary"`
			WrittenBy *struct {
				Role  string `json:"role"`
				Name  string `json:"name"`
				Phone string `json:"phone"`
			} `json:"written_by"`
		} `json:"actions"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&state); err != nil {
		t.Fatal(err)
	}
	if len(state.Members) != 1 || len(state.Actions) == 0 || state.Actions[0].Summary != "Helper hataya: 98xxxx12" ||
		state.Actions[0].WrittenBy == nil || state.Actions[0].WrittenBy.Name != "Sharma ji" || state.Actions[0].WrittenBy.Phone != "98xxxx01" {
		t.Fatalf("state after removing the helper: %+v", state)
	}
}
