package push

import (
	"context"
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

type sent struct {
	auth string
	path string
	body map[string]any
}

// fakeFCM answers like FCM's send endpoint, with status and body for every request.
func fakeFCM(t *testing.T, status int, body string) (*httptest.Server, *[]sent) {
	t.Helper()
	var got []sent
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var m map[string]any
		raw, _ := io.ReadAll(r.Body)
		if err := json.Unmarshal(raw, &m); err != nil || r.Header.Get("Content-Type") != "application/json" || r.Method != http.MethodPost {
			t.Errorf("not a JSON post: %s %s %q", r.Method, r.Header.Get("Content-Type"), raw)
		}
		got = append(got, sent{r.Header.Get("Authorization"), r.URL.Path, m})
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, body)
	}))
	t.Cleanup(srv.Close)
	return srv, &got
}

func TestSendPostsAHTTPv1Message(t *testing.T) {
	srv, got := fakeFCM(t, 200, `{"name":"projects/kaya-test/messages/1"}`)
	f := newFCM(srv.URL+"/v1/projects/kaya-test/messages:send", srv.Client())
	err := f.Send(context.Background(), message(Summary, 7, "hi", "phone-token"))
	if err != nil {
		t.Fatal(err)
	}
	if len(*got) != 1 {
		t.Fatalf("%d requests", len(*got))
	}
	msg := (*got)[0].body["message"].(map[string]any)
	want := map[string]any{
		"token":        "phone-token",
		"notification": map[string]any{"title": "📒 आज का हिसाब", "body": "आज का हिसाब तैयार है। देखने के लिए खोलिए।"},
		"data":         map[string]any{"screen": "home", "kind": "summary", "shop_id": "7"},
		"android": map[string]any{"priority": "high", "collapse_key": "summary-7",
			"notification": map[string]any{"channel_id": "summary", "tag": "summary-7"}},
	}
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(msg)
	if string(wantJSON) != string(gotJSON) {
		t.Fatalf("sent %s\nwant %s", gotJSON, wantJSON)
	}
}

func TestSendTellsAGoneTokenFromOtherErrors(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		gone   bool
	}{
		{"unregistered", 404, `{"error":{"code":404,"status":"NOT_FOUND","message":"Requested entity was not found.","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"UNREGISTERED"}]}}`, true},
		{"unregistered without a status", 404, `{"error":{"code":404,"details":[{"errorCode":"UNREGISTERED"}]}}`, true},
		{"not found", 404, `{"error":{"code":404,"status":"NOT_FOUND","details":[{"@type":"type.googleapis.com/google.firebase.fcm.v1.FcmError","errorCode":"NOT_FOUND"}]}}`, true},
		{"a bare 404, like a wrong project", 404, `{"error":{"code":404,"status":"NOT_FOUND","message":"Requested entity was not found."}}`, false},
		{"a 404 page", 404, `not found`, false},
		{"bad request", 400, `{"error":{"code":400,"status":"INVALID_ARGUMENT","details":[{"errorCode":"INVALID_ARGUMENT"}]}}`, false},
		{"wrong sender", 403, `{"error":{"code":403,"status":"PERMISSION_DENIED","details":[{"errorCode":"SENDER_ID_MISMATCH"}]}}`, false},
		{"firebase down", 503, `{"error":{"code":503,"status":"UNAVAILABLE"}}`, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			srv, _ := fakeFCM(t, c.status, c.body)
			err := newFCM(srv.URL, srv.Client()).Send(context.Background(), message(HelperEntry, 7, "en", "x"))
			if err == nil || errors.Is(err, ErrGone) != c.gone {
				t.Fatalf("err %v, gone want %v", err, c.gone)
			}
		})
	}
}

func TestSendGivesUpWhenFirebaseIsSlow(t *testing.T) {
	block := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { <-block }))
	defer srv.Close()
	defer close(block)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := newFCM(srv.URL, srv.Client()).Send(ctx, message(Summary, 7, "en", "x")); err == nil {
		t.Fatal("a send with its time up did not fail")
	}
}

// serviceAccount writes a service account key whose token endpoint is tokenURL.
func serviceAccount(t *testing.T, tokenURL, project string) string {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	der, _ := x509.MarshalPKCS8PrivateKey(key)
	raw, _ := json.Marshal(map[string]string{
		"type":           "service_account",
		"project_id":     project,
		"private_key_id": "test-key",
		"private_key":    string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der})),
		"client_email":   "kaya-push@" + project + ".iam.gserviceaccount.com",
		"client_id":      "1",
		"token_uri":      tokenURL,
	})
	file := filepath.Join(t.TempDir(), "service-account.json")
	if err := os.WriteFile(file, raw, 0o600); err != nil {
		t.Fatal(err)
	}
	return file
}

func TestNewFCMSignsInWithTheServiceAccount(t *testing.T) {
	var tokens atomic.Int32
	google := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.Form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" || r.Form.Get("assertion") == "" {
			t.Errorf("token request: %v", r.Form)
		}
		tokens.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"access_token":"google-access-token","token_type":"Bearer","expires_in":3600}`)
	}))
	defer google.Close()
	file := serviceAccount(t, google.URL+"/token", "kaya-from-key")

	f, err := NewFCM(context.Background(), file, "")
	if err != nil {
		t.Fatal(err)
	}
	if want := "https://fcm.googleapis.com/v1/projects/kaya-from-key/messages:send"; f.url != want {
		t.Fatalf("url %s, want %s", f.url, want)
	}
	if g, _ := NewFCM(context.Background(), file, "kaya-set"); !strings.Contains(g.url, "/projects/kaya-set/") {
		t.Fatalf("FCM_PROJECT_ID not used: %s", g.url)
	}

	srv, got := fakeFCM(t, 200, `{}`)
	f.url = srv.URL + "/send"
	for range 2 {
		if err := f.Send(context.Background(), message(Summary, 7, "en", "x")); err != nil {
			t.Fatal(err)
		}
	}
	if len(*got) != 2 || (*got)[0].auth != "Bearer google-access-token" {
		t.Fatalf("requests %+v", *got)
	}
	if n := tokens.Load(); n != 1 {
		t.Fatalf("signed in %d times; the access token should be reused", n)
	}
}

func TestNewFCMRefusesWhatCannotWork(t *testing.T) {
	ctx := context.Background()
	if _, err := NewFCM(ctx, filepath.Join(t.TempDir(), "missing.json"), "kaya"); err == nil {
		t.Fatal("a missing key file")
	}
	if _, err := NewFCM(ctx, serviceAccount(t, "http://127.0.0.1:1/token", ""), ""); err == nil {
		t.Fatal("no project id anywhere")
	}
	bad := filepath.Join(t.TempDir(), "user.json")
	_ = os.WriteFile(bad, []byte(`{"type":"authorized_user","client_id":"x","client_secret":"y","refresh_token":"z"}`), 0o600)
	if _, err := NewFCM(ctx, bad, "kaya"); err == nil {
		t.Fatal("a key that is not a service account")
	}
}
