package groq

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"mime/multipart"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"
)

const baseURL = "https://api.groq.com/openai/v1"

// BaseURL can be pointed at a test server.
var BaseURL = baseURL

func (c *Client) base() string { return BaseURL }

type Client struct {
	key        string
	sttModel   string
	chatModels []string
	http       *http.Client

	budget  time.Duration // one ChatJSON call, every model together
	attempt time.Duration // one model
	rest    time.Duration // how long chat is skipped after restAfter outages in a row
	stt     time.Duration // one transcription

	mu        sync.Mutex
	outages   int
	restUntil time.Time
}

const (
	chatBudget  = 8 * time.Second
	chatAttempt = 5 * time.Second
	chatRest    = time.Minute
	sttTimeout  = 20 * time.Second
	restAfter   = 3
)

// ErrResting is returned while chat is skipped after repeated outages, so the caller's built-in
// parser answers at once instead of every message waiting out the budget again.
var ErrResting = errors.New("groq: skipped for a minute after repeated outages")

// New takes the chat models in order of preference. When one is rate limited or down, the next one
// answers, since each model has its own limits. A model named twice is tried once.
func New(key, sttModel string, chatModels ...string) *Client {
	var models []string
	for _, m := range chatModels {
		if m = strings.TrimSpace(m); m != "" && !slices.Contains(models, m) {
			models = append(models, m)
		}
	}
	return &Client{key: key, sttModel: sttModel, chatModels: models, http: &http.Client{Timeout: 45 * time.Second},
		budget: chatBudget, attempt: chatAttempt, rest: chatRest, stt: sttTimeout}
}

// StatusError is a non-2xx answer from Groq.
type StatusError struct {
	Code int
	Body string
}

func (e *StatusError) Error() string { return fmt.Sprintf("groq: %d %s", e.Code, e.Body) }

// retryable reports whether another model might succeed where this one failed.
func retryable(err error) bool {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Code == http.StatusTooManyRequests || se.Code >= 500 || se.Code == http.StatusNotFound || se.Code == http.StatusBadRequest
	}
	return err != nil
}

// outage reports an error that says Groq itself is down, as opposed to this request. A rate limit
// answers at once and passes, so it is not one: counting it would turn the models off for every shop
// during a busy minute.
func outage(err error) bool {
	var se *StatusError
	if errors.As(err, &se) {
		return se.Code >= 500
	}
	var ue *url.Error
	return errors.As(err, &ue)
}

type Transcript struct {
	Text       string  `json:"text"`
	Lang       string  `json:"lang"`
	Confidence float64 `json:"confidence"`
}

var whisperLangs = map[string]string{
	"hindi": "hi", "english": "en", "kannada": "kn", "tamil": "ta", "telugu": "te", "marathi": "mr",
	"bengali": "bn", "gujarati": "gu", "punjabi": "pa", "malayalam": "ml", "urdu": "hi",
}

// Transcribe runs Whisper. Confidence comes from the segments' average log-probability and
// no-speech probability, so noise and silence come back low. It shares the chat's outage rest, since
// a hung Groq usually hangs both.
func (c *Client) Transcribe(ctx context.Context, audio []byte, filename, lang, prompt string) (*Transcript, error) {
	if c.resting(time.Now()) {
		return nil, ErrResting
	}
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, c.stt)
	defer cancel()
	var body bytes.Buffer
	w := multipart.NewWriter(&body)
	part, err := w.CreateFormFile("file", filename)
	if err != nil {
		return nil, err
	}
	if _, err := part.Write(audio); err != nil {
		return nil, err
	}
	_ = w.WriteField("model", c.sttModel)
	_ = w.WriteField("response_format", "verbose_json")
	_ = w.WriteField("temperature", "0")
	if lang != "" && lang != "auto" {
		_ = w.WriteField("language", lang)
	}
	if prompt != "" {
		_ = w.WriteField("prompt", prompt)
	}
	if err := w.Close(); err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/audio/transcriptions", &body)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", w.FormDataContentType())
	var out struct {
		Text     string `json:"text"`
		Language string `json:"language"`
		Segments []struct {
			AvgLogprob   float64 `json:"avg_logprob"`
			NoSpeechProb float64 `json:"no_speech_prob"`
		} `json:"segments"`
	}
	if err := c.do(req, &out); err != nil {
		if caller.Err() == nil {
			c.note(outage(err))
		}
		return nil, err
	}
	c.note(false)
	t := &Transcript{Text: strings.TrimSpace(out.Text), Lang: whisperLangs[strings.ToLower(out.Language)], Confidence: 1}
	if t.Lang == "" && len(out.Language) == 2 {
		t.Lang = out.Language
	}
	if len(out.Segments) > 0 {
		var lp, ns float64
		for _, s := range out.Segments {
			lp += s.AvgLogprob
			ns = math.Max(ns, s.NoSpeechProb)
		}
		lp /= float64(len(out.Segments))
		t.Confidence = math.Exp(lp) * (1 - ns)
	}
	if t.Text == "" {
		t.Confidence = 0
	}
	return t, nil
}

// ChatJSON asks for a single JSON object, falling through the model list on rate limits and outages.
// The whole call, every model together, ends within the budget, and after a few outages in a row
// chat is skipped for a while.
func (c *Client) ChatJSON(ctx context.Context, system, user string) (string, error) {
	if len(c.chatModels) == 0 {
		return "", errors.New("groq: no chat model configured")
	}
	if c.resting(time.Now()) {
		return "", ErrResting
	}
	caller := ctx
	ctx, cancel := context.WithTimeout(ctx, c.budget)
	defer cancel()
	var lastErr error
	for _, model := range c.chatModels {
		try, stop := context.WithTimeout(ctx, c.attempt)
		out, err := c.chatOnce(try, model, system, user)
		stop()
		if err == nil {
			c.note(false)
			return out, nil
		}
		lastErr = err
		if ctx.Err() != nil || !retryable(err) {
			break
		}
	}
	if caller.Err() == nil {
		c.note(outage(lastErr))
	}
	return "", lastErr
}

func (c *Client) resting(now time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return now.Before(c.restUntil)
}

func (c *Client) note(down bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if !down {
		c.outages = 0
		return
	}
	if c.outages++; c.outages >= restAfter {
		c.restUntil = time.Now().Add(c.rest)
	}
}

func (c *Client) chatOnce(ctx context.Context, model, system, user string) (string, error) {
	payload := map[string]any{
		"model":           model,
		"temperature":     0,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	if strings.HasPrefix(model, "openai/gpt-oss") {
		payload["reasoning_effort"] = "low"
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.base()+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := c.do(req, &out); err != nil {
		return "", err
	}
	if len(out.Choices) == 0 || strings.TrimSpace(out.Choices[0].Message.Content) == "" {
		return "", &StatusError{Code: http.StatusBadGateway, Body: "empty response"}
	}
	return out.Choices[0].Message.Content, nil
}

func (c *Client) do(req *http.Request, out any) error {
	req.Header.Set("Authorization", "Bearer "+c.key)
	resp, err := c.http.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 300 {
		msg := string(body)
		if len(msg) > 300 {
			msg = msg[:300]
		}
		return &StatusError{Code: resp.StatusCode, Body: msg}
	}
	return json.Unmarshal(body, out)
}
