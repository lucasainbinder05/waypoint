package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"strings"
)

type adapter struct {
	client    *http.Client
	url, name string
}
type reply struct {
	Reply  string `json:"reply"`
	Tokens *int   `json:"tokens"`
	retry  string
}

var errLimited = errors.New("provider rate limit")

// complete makes a single attempt. Retrying a timeout could duplicate billable work.
func (a adapter) complete(ctx context.Context, messages []Message) (reply, error) {
	var result reply
	turns := make([]map[string]string, len(messages))
	for i, m := range messages {
		turns[i] = map[string]string{"speaker": m.Role, "text": m.Content}
	}
	body, err := json.Marshal(map[string]any{"turns": turns})
	if err != nil {
		return result, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, a.url, bytes.NewReader(body))
	if err != nil {
		return result, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := a.client.Do(req)
	if err != nil {
		return result, err
	}
	defer resp.Body.Close()
	if resp.StatusCode == 429 {
		if n, err := strconv.ParseUint(resp.Header.Get("Retry-After"), 10, 32); err == nil {
			result.retry = strconv.FormatUint(n, 10)
		}
		return result, errLimited
	}
	if resp.StatusCode != 200 {
		return result, errors.New("provider failure")
	}
	const maxResponse = 64 << 10
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxResponse+1))
	if err != nil || len(raw) > maxResponse || json.Unmarshal(raw, &result) != nil || strings.TrimSpace(result.Reply) == "" || (result.Tokens != nil && *result.Tokens < 0) {
		return reply{}, errors.New("invalid provider reply")
	}
	return result, nil
}
