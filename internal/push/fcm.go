package push

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"time"

	"golang.org/x/oauth2"
	"golang.org/x/oauth2/google"
)

const (
	fcmScope    = "https://www.googleapis.com/auth/firebase.messaging"
	fcmEndpoint = "https://fcm.googleapis.com/v1/projects/%s/messages:send"
)

// ErrGone means Firebase no longer knows the token: the app was removed or its data cleared.
var ErrGone = errors.New("push token is not registered")

// Message is one notification to one phone.
type Message struct {
	Token   string
	Title   string
	Body    string
	Channel string            // the app's notification channel
	Tag     string            // a newer notification with the same tag replaces the older one
	Data    map[string]string // read by the app when the notification is tapped
}

// FCM sends through Firebase Cloud Messaging's HTTP v1 API.
type FCM struct {
	url  string
	http *http.Client
}

// NewFCM signs in with a service account's JSON key file, or with the machine's default Google
// credentials when file is empty. project is the Firebase project id; empty, the key's own is used.
func NewFCM(ctx context.Context, file, project string) (*FCM, error) {
	var creds *google.Credentials
	var err error
	if file != "" {
		raw, rerr := os.ReadFile(file)
		if rerr != nil {
			return nil, rerr
		}
		creds, err = google.CredentialsFromJSONWithType(ctx, raw, google.ServiceAccount, fcmScope)
	} else {
		creds, err = google.FindDefaultCredentials(ctx, fcmScope)
	}
	if err != nil {
		return nil, err
	}
	if project == "" {
		project = creds.ProjectID
	}
	if project == "" {
		return nil, errors.New("no Firebase project id: set FCM_PROJECT_ID")
	}
	client := oauth2.NewClient(ctx, creds.TokenSource)
	client.Timeout = 15 * time.Second
	return newFCM(fmt.Sprintf(fcmEndpoint, url.PathEscape(project)), client), nil
}

func newFCM(endpoint string, client *http.Client) *FCM {
	return &FCM{url: endpoint, http: client}
}

type fcmNotification struct {
	Title string `json:"title"`
	Body  string `json:"body"`
}

type fcmAndroid struct {
	Priority     string                 `json:"priority"`
	CollapseKey  string                 `json:"collapse_key,omitempty"`
	Notification fcmAndroidNotification `json:"notification"`
}

type fcmAndroidNotification struct {
	ChannelID string `json:"channel_id,omitempty"`
	Tag       string `json:"tag,omitempty"`
}

type fcmMessage struct {
	Token        string            `json:"token"`
	Notification fcmNotification   `json:"notification"`
	Data         map[string]string `json:"data,omitempty"`
	Android      fcmAndroid        `json:"android"`
}

type fcmError struct {
	Error struct {
		Status  string `json:"status"`
		Message string `json:"message"`
		Details []struct {
			ErrorCode string `json:"errorCode"`
		} `json:"details"`
	} `json:"error"`
}

// Send delivers m. ErrGone when Firebase says the token is unregistered or not found.
func (f *FCM) Send(ctx context.Context, m Message) error {
	body, err := json.Marshal(map[string]fcmMessage{"message": {
		Token:        m.Token,
		Notification: fcmNotification{Title: m.Title, Body: m.Body},
		Data:         m.Data,
		Android: fcmAndroid{
			Priority:     "high",
			CollapseKey:  m.Tag,
			Notification: fcmAndroidNotification{ChannelID: m.Channel, Tag: m.Tag},
		},
	}})
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, f.url, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Type", "application/json")
	res, err := f.http.Do(req)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 64<<10))
	if res.StatusCode/100 == 2 {
		return nil
	}
	var e fcmError
	_ = json.Unmarshal(raw, &e)
	// Only Firebase's own answer about the token counts: a bare 404 can also be a wrong project id,
	// which must not drop every phone's token.
	for _, d := range e.Error.Details {
		if d.ErrorCode == "UNREGISTERED" || d.ErrorCode != "" && e.Error.Status == "NOT_FOUND" {
			return ErrGone
		}
	}
	return fmt.Errorf("fcm: %d %s %s", res.StatusCode, e.Error.Status, e.Error.Message)
}
