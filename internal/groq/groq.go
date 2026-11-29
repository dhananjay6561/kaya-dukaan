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
	"strings"
	"time"
)

const baseURL = "https://api.groq.com/openai/v1"

type Client struct {
	key       string
	sttModel  string
	chatModel string
	http      *http.Client
}

func New(key, sttModel, chatModel string) *Client {
	return &Client{key: key, sttModel: sttModel, chatModel: chatModel, http: &http.Client{Timeout: 45 * time.Second}}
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
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/audio/transcriptions", &body)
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

// ChatJSON asks the chat model for a single JSON object.
func (c *Client) ChatJSON(ctx context.Context, system, user string) (string, error) {
	payload := map[string]any{
		"model":           c.chatModel,
		"temperature":     0,
		"response_format": map[string]string{"type": "json_object"},
		"messages": []map[string]string{
			{"role": "system", "content": system},
			{"role": "user", "content": user},
		},
	}
	if strings.HasPrefix(c.chatModel, "openai/gpt-oss") {
		payload["reasoning_effort"] = "low"
	}
	raw, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, baseURL+"/chat/completions", bytes.NewReader(raw))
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
	if len(out.Choices) == 0 {
		return "", errors.New("groq: empty response")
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
		return fmt.Errorf("groq %s: %d %s", req.URL.Path, resp.StatusCode, msg)
	}
	return json.Unmarshal(body, out)
}
