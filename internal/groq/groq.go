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
	"slices"
	"strings"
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
}

// New takes the chat models in order of preference. When one is rate limited or down, the next one
// answers, since each model has its own limits. A model named twice is tried once.
func New(key, sttModel string, chatModels ...string) *Client {
	var models []string
	for _, m := range chatModels {
		if m = strings.TrimSpace(m); m != "" && !slices.Contains(models, m) {
			models = append(models, m)
		}
	}
	return &Client{key: key, sttModel: sttModel, chatModels: models, http: &http.Client{Timeout: 45 * time.Second}}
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
// no-speech probability, so noise and silence come back low.
func (c *Client) Transcribe(ctx context.Context, audio []byte, filename, lang, prompt string) (*Transcript, error) {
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
		return nil, err
	}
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
func (c *Client) ChatJSON(ctx context.Context, system, user string) (string, error) {
	if len(c.chatModels) == 0 {
		return "", errors.New("groq: no chat model configured")
	}
	var lastErr error
	for _, model := range c.chatModels {
		out, err := c.chatOnce(ctx, model, system, user)
		if err == nil {
			return out, nil
		}
		lastErr = err
		if ctx.Err() != nil || !retryable(err) {
			break
		}
	}
	return "", lastErr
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
