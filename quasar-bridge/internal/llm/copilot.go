package llm

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"uuid"
)

const defaultCopilotBaseURL = "https://api.individual.githubcopilot.com"

type copilotRouteCache struct {
	tier         string
	model        string
	sessionToken string
	expiresAt    time.Time
}

func parseCopilotAutoTier(model string) (string, bool) {
	m := strings.ToLower(strings.TrimSpace(model))
	switch m {
	case "", "auto", "fast", "auto:fast":
		return "fast", true
	case "balance", "auto:balance":
		return "balance", true
	case "efficiency", "auto:efficiency":
		return "efficiency", true
	case "intelligence", "auto:intelligence":
		return "intelligence", true
	default:
		return "", false
	}
}

func lastUserMessageText(messages []Message) string {
	for i := len(messages) - 1; i >= 0; i-- {
		if messages[i].Role == "user" && strings.TrimSpace(messages[i].Content) != "" {
			return messages[i].Content
		}
	}
	return "hi"
}

func (c *Client) copilotBaseURL() string {
	if strings.TrimSpace(c.BaseURL) != "" {
		return strings.TrimRight(c.BaseURL, "/")
	}
	return defaultCopilotBaseURL
}

func (c *Client) copilotToken(ctx context.Context) (string, error) {
	if c.AccessToken != nil {
		tok, err := c.AccessToken(ctx)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(tok) != "" {
			return strings.TrimSpace(tok), nil
		}
	}
	if strings.TrimSpace(c.APIKey) != "" {
		return strings.TrimSpace(c.APIKey), nil
	}
	return "", errors.New("Copilot OAuth token is required")
}

func setCopilotHeaders(req *http.Request, oauthToken, sessionToken string, acceptSSE bool) {
	req.Header.Set("Authorization", "Bearer "+oauthToken)
	req.Header.Set("Content-Type", "application/json")
	if acceptSSE {
		req.Header.Set("Accept", "text/event-stream")
	} else {
		req.Header.Set("Accept", "application/json")
	}
	req.Header.Set("User-Agent", "opencode/1.0")
	req.Header.Set("Openai-Intent", "conversation-agent")
	req.Header.Set("X-Initiator", "user")
	req.Header.Set("X-Interaction-Type", "conversation-agent")
	req.Header.Set("X-Interaction-Id", uuid.NewV4().String())
	req.Header.Set("X-GitHub-Api-Version", "2026-08-01")
	if sessionToken != "" {
		req.Header.Set("Copilot-Session-Token", sessionToken)
	}
}

func (c *Client) getOrRefreshCopilotRoute(ctx context.Context, oauthToken, tier, prompt string, forceRefresh bool) (copilotRouteCache, error) {
	c.copilotMu.Lock()
	if !forceRefresh && c.copilotRoute != nil && c.copilotRoute.tier == tier && time.Now().Add(5*time.Minute).Before(c.copilotRoute.expiresAt) {
		cached := *c.copilotRoute
		c.copilotMu.Unlock()
		return cached, nil
	}
	c.copilotMu.Unlock()

	body, _ := json.Marshal(map[string]string{
		"tier":   tier,
		"prompt": prompt,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.copilotBaseURL()+"/auto", bytes.NewReader(body))
	if err != nil {
		return copilotRouteCache{}, err
	}
	setCopilotHeaders(req, oauthToken, "", false)
	hc := c.httpClientNoRedirect()
	resp, err := hc.Do(req)
	if err != nil {
		return copilotRouteCache{}, fmt.Errorf("copilot /auto transport: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return copilotRouteCache{}, copilotHTTPError(resp)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	if err != nil {
		return copilotRouteCache{}, errors.New("cannot read copilot /auto response")
	}
	var parsed struct {
		SelectedModel struct {
			ID string `json:"id"`
		} `json:"selected_model"`
		SessionToken string `json:"session_token"`
		ExpiresAt    int64  `json:"expires_at"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || parsed.SelectedModel.ID == "" || parsed.SessionToken == "" {
		return copilotRouteCache{}, errors.New("invalid copilot /auto response")
	}
	exp := time.Unix(parsed.ExpiresAt, 0)
	if parsed.ExpiresAt == 0 {
		exp = time.Now().Add(12 * time.Hour)
	}
	route := copilotRouteCache{
		tier:         tier,
		model:        parsed.SelectedModel.ID,
		sessionToken: parsed.SessionToken,
		expiresAt:    exp,
	}
	c.copilotMu.Lock()
	c.copilotRoute = &route
	c.copilotMu.Unlock()
	return route, nil
}

func (c *Client) httpClientNoRedirect() *http.Client {
	hc := c.HTTP
	if hc == nil {
		hc = http.DefaultClient
	}
	clone := *hc
	clone.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	return &clone
}

type copilotStatusError struct {
	code int
	msg  string
}

func (e *copilotStatusError) Error() string { return e.msg }

func copilotHTTPError(resp *http.Response) error {
	snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
	text := strings.TrimSpace(string(snippet))
	switch resp.StatusCode {
	case http.StatusUnauthorized:
		return &copilotStatusError{code: resp.StatusCode, msg: "Copilot OAuth unauthorized (401): re-auth required"}
	case http.StatusForbidden:
		return &copilotStatusError{code: resp.StatusCode, msg: "Copilot access forbidden (403): check subscription or permissions"}
	case http.StatusTooManyRequests:
		return &copilotStatusError{code: resp.StatusCode, msg: "Copilot rate limit exceeded (429)"}
	default:
		if text != "" {
			return &copilotStatusError{code: resp.StatusCode, msg: fmt.Sprintf("Copilot HTTP %d: %s", resp.StatusCode, text)}
		}
		return &copilotStatusError{code: resp.StatusCode, msg: fmt.Sprintf("Copilot HTTP %d", resp.StatusCode)}
	}
}

func (c *Client) copilot(ctx context.Context, messages []Message, structured bool, tools []Tool) (Message, error) {
	ctx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()

	oauthToken, err := c.copilotToken(ctx)
	if err != nil {
		return Message{}, err
	}
	if tier, isAuto := parseCopilotAutoTier(c.Model); isAuto {
		prompt := lastUserMessageText(messages)
		for attempt := 0; attempt < 2; attempt++ {
			route, err := c.getOrRefreshCopilotRoute(ctx, oauthToken, tier, prompt, attempt > 0)
			if err != nil {
				return Message{}, err
			}
			msg, err := c.copilotResponses(ctx, oauthToken, route.sessionToken, route.model, messages, structured, tools)
			if err != nil {
				var st *copilotStatusError
				if attempt == 0 && errors.As(err, &st) && st.code == http.StatusUnauthorized {
					c.copilotMu.Lock()
					c.copilotRoute = nil
					c.copilotMu.Unlock()
					continue
				}
				return Message{}, err
			}
			return msg, nil
		}
	}
	return c.copilotChatCompletions(ctx, oauthToken, c.Model, messages, structured, tools)
}

func (c *Client) copilotResponses(ctx context.Context, oauthToken, sessionToken, model string, messages []Message, structured bool, tools []Tool) (Message, error) {
	var instructions strings.Builder
	input := make([]any, 0, len(messages))
	for _, m := range messages {
		if len(m.responseOutput) > 0 {
			for _, item := range m.responseOutput {
				input = append(input, item)
			}
			continue
		}
		if m.Role == "system" {
			if instructions.Len() > 0 {
				instructions.WriteByte('\n')
			}
			instructions.WriteString(m.Content)
			continue
		}
		if m.Role == "tool" {
			input = append(input, map[string]any{"type": "function_call_output", "call_id": m.ToolCallID, "output": m.Content})
			continue
		}
		if m.Content != "" || len(m.ToolCalls) == 0 {
			input = append(input, map[string]any{"role": m.Role, "content": m.Content})
		}
		for _, call := range m.ToolCalls {
			input = append(input, map[string]any{
				"type": "function_call", "call_id": call.ID,
				"name": call.Function.Name, "arguments": call.Function.Arguments,
			})
		}
	}
	reqBody := map[string]any{
		"model": model,
		"input": input,
		"stream": true,
	}
	if instructions.Len() > 0 {
		reqBody["instructions"] = instructions.String()
	}
	if structured {
		reqBody["text"] = map[string]any{"format": map[string]string{"type": "json_object"}}
	}
	if len(tools) > 0 {
		defs := make([]any, 0, len(tools))
		for _, t := range tools {
			defs = append(defs, map[string]any{
				"type":        "function",
				"name":        t.Function.Name,
				"description": t.Function.Description,
				"parameters":  t.Function.Parameters,
			})
		}
		reqBody["tools"] = defs
		reqBody["tool_choice"] = "auto"
		reqBody["parallel_tool_calls"] = false
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return Message{}, errors.New("cannot encode Copilot request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.copilotBaseURL()+"/responses", bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	setCopilotHeaders(req, oauthToken, sessionToken, true)
	resp, err := c.httpClientNoRedirect().Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("Copilot transport: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, copilotHTTPError(resp)
	}
	data, err := readResponseStream(resp.Body)
	if err != nil {
		return Message{}, err
	}
	return parseResponse(data)
}

func (c *Client) copilotChatCompletions(ctx context.Context, oauthToken, model string, messages []Message, structured bool, tools []Tool) (Message, error) {
	reqBody := map[string]any{
		"model":       model,
		"messages":    messages,
		"stream":      false,
		"temperature": 0,
		"max_tokens":  1024,
	}
	if structured {
		reqBody["response_format"] = map[string]string{"type": "json_object"}
	}
	if len(tools) > 0 {
		reqBody["tools"] = tools
		reqBody["tool_choice"] = "auto"
		reqBody["parallel_tool_calls"] = false
	}
	body, err := json.Marshal(reqBody)
	if err != nil {
		return Message{}, errors.New("cannot encode Copilot request")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.copilotBaseURL()+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return Message{}, err
	}
	setCopilotHeaders(req, oauthToken, "", false)
	resp, err := c.httpClientNoRedirect().Do(req)
	if err != nil {
		return Message{}, fmt.Errorf("Copilot transport: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return Message{}, copilotHTTPError(resp)
	}
	const maxResponseBytes = 2 << 20
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBytes+1))
	if err != nil {
		return Message{}, errors.New("cannot read Copilot response")
	}
	var result struct {
		Choices []struct {
			Message      Message `json:"message"`
			FinishReason string  `json:"finish_reason"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &result); err != nil {
		return Message{}, errors.New("invalid Copilot response")
	}
	if len(result.Choices) == 0 || (strings.TrimSpace(result.Choices[0].Message.Content) == "" && len(result.Choices[0].Message.ToolCalls) == 0) {
		return Message{}, errors.New("Copilot returned no answer")
	}
	m := result.Choices[0].Message
	m.Role = "assistant"
	return m, nil
}
