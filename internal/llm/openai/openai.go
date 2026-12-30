// Package openai implements the first concrete llm.Provider: a narrow,
// OpenAI-compatible HTTP adapter built only on the standard library. It does
// not import any vendor SDK and does not add module dependencies.
//
// Credentials are never part of a Request or a Response. Config.APIKeyEnv names
// the environment variable that holds the API key; New reads it once at startup.
// The key is only ever sent in the Authorization header and is never written to
// logs, error strings, ProviderError.Message, or tests.
package openai

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/sjzsdu/tongstock/internal/llm"
)

const (
	providerName     = "openai-compatible"
	defaultTimeout   = 60 * time.Second
	maxResponseBytes = 8 << 20 // 8 MiB guard on a non-streaming response body
)

// Config configures a Provider. APIKeyEnv is the NAME of an environment
// variable (for example "DEEPSEEK_API_KEY"), never the key value itself.
// BaseURL, APIKeyEnv and Model are required; Timeout and MaxTokens have usable
// defaults. Streaming is a caller-side preference consumed only by the
// upper-layer configuration assembly: this package never reads it — callers
// choose streaming by calling Provider.Stream (or Provider.Complete) directly.
type Config struct {
	BaseURL   string
	APIKeyEnv string
	Model     string
	Timeout   time.Duration
	MaxTokens int
	Streaming bool // caller-side preference; not read by this adapter
}

// Provider is an OpenAI-compatible llm.Provider. It is safe for concurrent use:
// it holds only immutable configuration and a reusable http.Client.
type Provider struct {
	cfg     Config
	baseURL string // cfg.BaseURL with trailing slashes removed
	apiKey  string // resolved from the environment named by cfg.APIKeyEnv
	client  *http.Client
}

// New validates cfg, resolves the API key from the environment named by
// cfg.APIKeyEnv, and returns a ready Provider. Missing required fields or a
// missing/empty environment variable produce actionable errors naming exactly
// what is missing; the error never contains a key value.
func New(cfg Config) (*Provider, error) {
	if strings.TrimSpace(cfg.BaseURL) == "" {
		return nil, fmt.Errorf("openai: Config.BaseURL is required (e.g. https://api.deepseek.com/v1)")
	}
	if strings.TrimSpace(cfg.APIKeyEnv) == "" {
		return nil, fmt.Errorf("openai: Config.APIKeyEnv is required: it must name the environment variable holding the API key")
	}
	if strings.TrimSpace(cfg.Model) == "" {
		return nil, fmt.Errorf("openai: Config.Model is required (e.g. deepseek-chat)")
	}
	u, err := url.Parse(cfg.BaseURL)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return nil, fmt.Errorf("openai: Config.BaseURL %q is not a valid absolute URL", cfg.BaseURL)
	}

	key, ok := os.LookupEnv(cfg.APIKeyEnv)
	if !ok || strings.TrimSpace(key) == "" {
		return nil, fmt.Errorf("openai: environment variable %q (named by Config.APIKeyEnv) is not set or empty; export it with the provider API key", cfg.APIKeyEnv)
	}

	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultTimeout
	}
	return &Provider{
		cfg:     cfg,
		baseURL: strings.TrimRight(cfg.BaseURL, "/"),
		apiKey:  key,
		client:  &http.Client{},
	}, nil
}

// Name implements llm.Provider.
func (p *Provider) Name() string { return providerName }

// --- wire types for the chat/completions request ---------------------------------

type wireRequest struct {
	Model       string        `json:"model"`
	Messages    []wireMessage `json:"messages"`
	Temperature *float64      `json:"temperature,omitempty"`
	MaxTokens   int           `json:"max_tokens,omitempty"`
	Stream      bool          `json:"stream"`
	Tools       []wireToolDef `json:"tools,omitempty"`
}

type wireMessage struct {
	Role string `json:"role"`
	// Content is the words of the message, or the parts it is made of
	// when the message carries pictures: the text and then one part per
	// picture, as the OpenAI shape for a message with an image.
	Content    any            `json:"content,omitempty"`
	ToolCalls  []wireToolCall `json:"tool_calls,omitempty"`
	ToolCallID string         `json:"tool_call_id,omitempty"`
}

// wireContentPart is one part of a message that carries pictures.
type wireContentPart struct {
	Type     string        `json:"type"`
	Text     string        `json:"text,omitempty"`
	ImageURL *wireImageURL `json:"image_url,omitempty"`
}

// wireImageURL is where the picture is: a link, or the picture itself as
// a data URL when it is sent with the request.
type wireImageURL struct {
	URL string `json:"url"`
}

type wireToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function wireFunction `json:"function"`
}

type wireFunction struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
}

type wireToolDef struct {
	Type     string          `json:"type"`
	Function wireToolDefFunc `json:"function"`
}

type wireToolDefFunc struct {
	Name        string          `json:"name"`
	Description string          `json:"description,omitempty"`
	Parameters  json.RawMessage `json:"parameters,omitempty"`
}

// buildRequestBody translates the provider-agnostic llm.Request into the
// OpenAI chat/completions JSON shape. The same builder serves Complete and
// Stream; only the Stream flag differs.
func (p *Provider) buildRequestBody(req llm.Request, stream bool) ([]byte, error) {
	model := req.Model
	if model == "" {
		model = p.cfg.Model
	}
	wr := wireRequest{
		Model:       model,
		Messages:    make([]wireMessage, 0, len(req.Messages)),
		Temperature: req.Temperature,
		MaxTokens:   req.MaxTokens,
		Stream:      stream,
	}
	if wr.MaxTokens == 0 && p.cfg.MaxTokens > 0 {
		wr.MaxTokens = p.cfg.MaxTokens
	}
	for _, m := range req.Messages {
		wm := wireMessage{
			Role:       string(m.Role),
			Content:    messageContent(m),
			ToolCallID: m.ToolCallID,
		}
		for _, tc := range m.ToolCalls {
			wm.ToolCalls = append(wm.ToolCalls, wireToolCall{
				ID:   tc.ID,
				Type: "function",
				Function: wireFunction{
					Name:      tc.Name,
					Arguments: string(tc.Arguments),
				},
			})
		}
		wr.Messages = append(wr.Messages, wm)
	}
	for _, td := range req.Tools {
		wr.Tools = append(wr.Tools, wireToolDef{
			Type: "function",
			Function: wireToolDefFunc{
				Name:        td.Name,
				Description: td.Description,
				Parameters:  td.Parameters,
			},
		})
	}
	return json.Marshal(wr)
}

// --- wire types for the chat/completions response --------------------------------

type wireRespToolCall struct {
	ID       string `json:"id"`
	Type     string `json:"type"`
	Function struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	} `json:"function"`
}

type wireRespMessage struct {
	Role      string             `json:"role"`
	Content   string             `json:"content"`
	ToolCalls []wireRespToolCall `json:"tool_calls"`
}

type wireChoice struct {
	Index        int             `json:"index"`
	Message      wireRespMessage `json:"message"`
	FinishReason string          `json:"finish_reason"`
}

type wireUsage struct {
	PromptTokens     int `json:"prompt_tokens"`
	CompletionTokens int `json:"completion_tokens"`
	TotalTokens      int `json:"total_tokens"`
}

type chatResponse struct {
	ID      string       `json:"id"`
	Model   string       `json:"model"`
	Choices []wireChoice `json:"choices"`
	Usage   wireUsage    `json:"usage"`
}

// effectiveTimeout returns the timeout for the single non-streaming Complete
// request: the per-request llm.Request.Timeout when set, otherwise the
// provider-level Config.Timeout. Stream deliberately does not use this helper:
// applying Config.Timeout to a stream's total duration would cut healthy long
// streams, so Stream only honors an explicit llm.Request.Timeout (opt-in).
func (p *Provider) effectiveTimeout(req llm.Request) time.Duration {
	if req.Timeout > 0 {
		return req.Timeout
	}
	return p.cfg.Timeout
}

// Complete implements llm.Provider. It performs a single non-streaming POST to
// {BaseURL}/chat/completions and maps backend failures onto llm's stable
// sentinels via llm.ProviderError.
func (p *Provider) Complete(ctx context.Context, req llm.Request) (llm.Response, error) {
	body, err := p.buildRequestBody(req, false)
	if err != nil {
		return llm.Response{}, p.providerError(llm.CodeInvalidResponse, "cannot encode request")
	}

	callCtx := ctx
	var cancel context.CancelFunc = func() {}
	if d := p.effectiveTimeout(req); d > 0 {
		callCtx, cancel = context.WithTimeout(ctx, d)
	}
	defer cancel()

	start := time.Now()
	resp, err := p.post(callCtx, body, "")
	if err != nil {
		if pe, ok := err.(*llm.ProviderError); ok {
			return llm.Response{}, pe
		}
		return llm.Response{}, p.mapTransportError(ctx, err)
	}
	defer resp.Body.Close()

	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes))
	if err != nil {
		return llm.Response{}, p.providerError(llm.CodeInvalidResponse, "cannot read response body")
	}
	var cr chatResponse
	if err := json.Unmarshal(data, &cr); err != nil {
		return llm.Response{}, p.providerError(llm.CodeInvalidResponse, "response is not valid JSON")
	}
	if len(cr.Choices) == 0 {
		return llm.Response{}, p.providerError(llm.CodeInvalidResponse, "response has no choices")
	}

	ch := cr.Choices[0]
	toolCalls := make([]llm.ToolCall, 0, len(ch.Message.ToolCalls))
	for _, tc := range ch.Message.ToolCalls {
		args := normalizeArgs(tc.Function.Arguments)
		if !json.Valid(args) {
			return llm.Response{}, p.providerError(llm.CodeToolCallFailed, "tool call arguments are not valid JSON")
		}
		toolCalls = append(toolCalls, llm.ToolCall{
			ID:        tc.ID,
			Name:      tc.Function.Name,
			Arguments: args,
		})
	}

	model := cr.Model
	if model == "" {
		model = req.Model
	}
	if model == "" {
		model = p.cfg.Model
	}

	return llm.Response{
		Text:         ch.Message.Content,
		FinishReason: llm.FinishReason(ch.FinishReason),
		Usage: llm.Usage{
			InputTokens:  cr.Usage.PromptTokens,
			OutputTokens: cr.Usage.CompletionTokens,
			TotalTokens:  cr.Usage.TotalTokens,
		},
		ToolCalls: toolCalls,
		Provider:  p.Name(),
		Model:     model,
		RequestID: cr.ID,
		Latency:   time.Since(start),
	}, nil
}

// setHeaders applies the headers common to every request. The API key is used
// here and nowhere else: it is never logged or embedded in an error.
func (p *Provider) setHeaders(r *http.Request) {
	r.Header.Set("Content-Type", "application/json")
	r.Header.Set("Authorization", "Bearer "+p.apiKey)
	r.Header.Set("Accept", "application/json")
}

// post sends the body to the chat endpoint and returns the response of
// the first attempt the gateway accepted.
//
// A rejected attempt is tried again: the gateway fans the request out to
// several upstream channels, and one of them may refuse this account for a
// reason that has nothing to do with the request — a channel the account
// has no subscription for, say. Another attempt usually lands on a channel
// that works, so the reading the reader asked for is not lost to the
// routing of the gateway.
func (p *Provider) post(ctx context.Context, body []byte, accept string) (*http.Response, error) {
	var last error
	for attempt := 0; attempt < maxAttempts; attempt++ {
		if attempt > 0 {
			if err := waitFor(ctx, retryWaits[attempt-1]); err != nil {
				return nil, err
			}
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
		if err != nil {
			return nil, p.providerError(llm.CodeInvalidResponse, "cannot build request")
		}
		p.setHeaders(req)
		if accept != "" {
			req.Header.Set("Accept", accept)
		}
		resp, err := p.client.Do(req)
		if err != nil {
			return nil, err
		}
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			return resp, nil
		}
		detail := errorBodyDetail(resp.Body)
		_ = resp.Body.Close()
		last = p.httpStatusError(resp.StatusCode, resp.Header, detail)
		if !retryableStatus(resp.StatusCode) {
			return nil, last
		}
	}
	return nil, last
}

// maxAttempts is how many times one request is tried. The gateway gives
// the request to one of several upstream channels; one of them may refuse
// this account, and the next attempt usually finds a channel that works.
const maxAttempts = 3

// retryWaits are the waits between the attempts: the first retry is quick,
// the second a little longer.
var retryWaits = []time.Duration{100 * time.Millisecond, 300 * time.Millisecond}

// retryableStatus says whether a rejected request is worth another attempt.
// An authentication failure is not: the key is wrong, and another attempt
// says the same. The rest — a busy gateway, a channel that refuses this
// account, a request it dislikes — may well be answered by another channel.
func retryableStatus(status int) bool {
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return false
	case status == http.StatusRequestTimeout,
		status == http.StatusTooManyRequests,
		status >= 500:
		return true
	case status == http.StatusBadRequest:
		// Which channel the gateway picked is the gateway's business, not
		// the request's.
		return true
	default:
		return false
	}
}

// waitFor waits for d, or until the context ends.
func waitFor(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-timer.C:
		return nil
	}
}

// messageContent is the content of one message: its words, or the
// parts it is made of when it carries pictures.
//
// A picture is sent as a data URL, so that the request itself holds it
// and the model reads it without fetching anything.
func messageContent(m llm.Message) any {
	if len(m.Images) == 0 {
		return m.Content
	}
	parts := make([]wireContentPart, 0, len(m.Images)+1)
	if m.Content != "" {
		parts = append(parts, wireContentPart{Type: "text", Text: m.Content})
	}
	for _, image := range m.Images {
		parts = append(parts, wireContentPart{
			Type:     "image_url",
			ImageURL: &wireImageURL{URL: imageDataURL(image)},
		})
	}
	return parts
}

// imageDataURL is a picture as a data URL: its type, and its bytes.
func imageDataURL(image llm.Image) string {
	mime := strings.TrimSpace(image.Mime)
	if mime == "" {
		mime = "image/png"
	}
	return "data:" + mime + ";base64," + base64.StdEncoding.EncodeToString(image.Data)
}

// normalizeArgs accepts both OpenAI-style arguments (a JSON string that itself
// contains JSON) and compatible endpoints that return an object directly, and
// always returns raw JSON bytes suitable for llm.ToolCall.Arguments.
func normalizeArgs(raw json.RawMessage) json.RawMessage {
	if len(raw) == 0 {
		return json.RawMessage("{}")
	}
	if raw[0] == '"' {
		var s string
		if err := json.Unmarshal(raw, &s); err == nil {
			if s == "" {
				return json.RawMessage("{}")
			}
			return json.RawMessage(s)
		}
	}
	return raw
}

// --- error mapping -------------------------------------------------------------

// providerError builds a short, non-sensitive llm.ProviderError carrying a
// stable ErrorCode so callers can branch with errors.Is.
func (p *Provider) providerError(code llm.ErrorCode, msg string) *llm.ProviderError {
	return &llm.ProviderError{Provider: p.Name(), Code: code, Message: msg}
}

func (p *Provider) httpStatusError(status int, h http.Header, detail string) error {
	suffix := ""
	if detail != "" {
		suffix = ": " + detail
	}
	switch {
	case status == http.StatusUnauthorized || status == http.StatusForbidden:
		return p.providerError(llm.CodeAuth, "authentication failed"+suffix)
	case status == http.StatusTooManyRequests:
		pe := p.providerError(llm.CodeRateLimited, "rate limited"+suffix)
		if d := parseRetryAfter(h.Get("Retry-After")); d > 0 {
			pe.RetryAfter = d
		}
		return pe
	case status == http.StatusRequestTimeout || status >= 500:
		return p.providerError(llm.CodeTimeout, "upstream timeout or unavailable"+suffix)
	default:
		return p.providerError(llm.CodeUnknown, fmt.Sprintf("unexpected HTTP status %d%s", status, suffix))
	}
}

// errorBodyLimit bounds what is read of a rejected response: the provider's
// own words, never its whole page.
const errorBodyLimit = 4 << 10

// errorBodyDetail is the message a provider carries in a rejected request.
// OpenAI and its compatible endpoints put it under error.message, some under
// message alone; an error that is a plain string is taken as it is. Anything
// else is left out rather than shown raw, so that a proxy's HTML page never
// reaches the user. The message is collapsed to one line and kept short: it
// ends up in an error the page shows.
func errorBodyDetail(body io.Reader) string {
	data, err := io.ReadAll(io.LimitReader(body, errorBodyLimit))
	if err != nil || len(data) == 0 {
		return ""
	}
	var payload struct {
		Error   json.RawMessage `json:"error"`
		Message string          `json:"message"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		return ""
	}
	if len(payload.Error) > 0 {
		var obj struct {
			Message string `json:"message"`
		}
		if err := json.Unmarshal(payload.Error, &obj); err == nil {
			if msg := cleanErrorText(obj.Message); msg != "" {
				return msg
			}
		}
		var text string
		if err := json.Unmarshal(payload.Error, &text); err == nil {
			if msg := cleanErrorText(text); msg != "" {
				return msg
			}
		}
	}
	return cleanErrorText(payload.Message)
}

// cleanErrorText makes one line of a provider message, short enough to show
// under a button.
func cleanErrorText(s string) string {
	return truncate(strings.Join(strings.Fields(s), " "), 300)
}

// mapTransportError classifies errors returned by http.Client.Do. Context
// deadlines, client timeouts and net.Error timeouts all map to ErrTimeout; a
// cancelled context is returned as-is so callers still see context.Canceled.
func (p *Provider) mapTransportError(ctx context.Context, err error) error {
	if cerr := ctx.Err(); cerr != nil {
		if errors.Is(cerr, context.DeadlineExceeded) {
			return p.providerError(llm.CodeTimeout, "request deadline exceeded")
		}
		return cerr
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return p.providerError(llm.CodeTimeout, "request timed out")
	}
	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return p.providerError(llm.CodeTimeout, "request timed out")
	}
	return p.providerError(llm.CodeUnknown, "request could not be completed")
}

// parseRetryAfter understands both Retry-After forms: integer seconds and an
// HTTP date. Unparseable or non-positive values yield 0.
func parseRetryAfter(v string) time.Duration {
	v = strings.TrimSpace(v)
	if v == "" {
		return 0
	}
	if secs, err := strconv.Atoi(v); err == nil && secs > 0 {
		return time.Duration(secs) * time.Second
	}
	if t, err := http.ParseTime(v); err == nil {
		if d := time.Until(t); d > 0 {
			return d
		}
	}
	return 0
}

// truncate keeps error messages short so a ProviderError.Message can never carry
// a full prompt or response body.
func truncate(s string, n int) string {
	if len(s) > n {
		return s[:n]
	}
	return s
}
