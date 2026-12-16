package copilot

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const (
	ClientID   = "Ov23li8tweQw6odWQebz"
	OAuthScope = "read:user"
)

type Credentials struct {
	AccessToken string `json:"access_token"`
	TokenType   string `json:"token_type,omitempty"`
}

type Store struct {
	Path string
	HTTP *http.Client

	mu      sync.Mutex
	cached  string
	modTime time.Time
}

func DefaultPath() (string, error) {
	const speakerDir = "/bkupgrade/data/opt/quasar-bridge"
	if info, err := os.Stat(speakerDir); err == nil && info.IsDir() {
		return filepath.Join(speakerDir, "copilot_oauth.json"), nil
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".config", "quasar-bridge", "copilot_oauth.json"), nil
}

func (s *Store) httpClient() *http.Client {
	if s.HTTP != nil {
		return s.HTTP
	}
	return http.DefaultClient
}

func (s *Store) Token(ctx context.Context) (string, error) {
	if env := strings.TrimSpace(os.Getenv("QUASAR_LLM_COPILOT_TOKEN")); env != "" {
		return env, nil
	}
	path := s.Path
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return "", err
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	info, err := os.Stat(path)
	if err != nil {
		return "", fmt.Errorf("copilot oauth file unavailable: %w", err)
	}
	if s.cached != "" && info.ModTime().Equal(s.modTime) {
		return s.cached, nil
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", fmt.Errorf("cannot read copilot oauth file: %w", err)
	}
	var creds Credentials
	if err := json.Unmarshal(raw, &creds); err != nil {
		return "", errors.New("invalid copilot oauth JSON")
	}
	tok := strings.TrimSpace(creds.AccessToken)
	if tok == "" {
		return "", errors.New("copilot oauth access_token is empty")
	}
	s.cached = tok
	s.modTime = info.ModTime()
	return tok, nil
}

func (s *Store) Save(creds Credentials) error {
	path := s.Path
	if path == "" {
		var err error
		path, err = DefaultPath()
		if err != nil {
			return err
		}
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	data, err := json.Marshal(creds)
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	s.mu.Lock()
	s.cached = strings.TrimSpace(creds.AccessToken)
	if info, err := os.Stat(path); err == nil {
		s.modTime = info.ModTime()
	}
	s.mu.Unlock()
	return nil
}

func (s *Store) Login(ctx context.Context, out io.Writer) error {
	body, _ := json.Marshal(map[string]string{
		"client_id": ClientID,
		"scope":     OAuthScope,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/device/code", bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Content-Type", "application/json")
	resp, err := s.httpClient().Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("device code request failed: HTTP %d", resp.StatusCode)
	}
	var dc struct {
		DeviceCode      string `json:"device_code"`
		UserCode        string `json:"user_code"`
		VerificationURI string `json:"verification_uri"`
		ExpiresIn       int    `json:"expires_in"`
		Interval        int    `json:"interval"`
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if err != nil || json.Unmarshal(raw, &dc) != nil || dc.DeviceCode == "" {
		return errors.New("invalid device code response")
	}
	_, _ = fmt.Fprintf(out, "Open %s and enter code: %s\n", dc.VerificationURI, dc.UserCode)
	interval := time.Duration(dc.Interval) * time.Second
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	deadline := time.Now().Add(time.Duration(dc.ExpiresIn) * time.Second)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(interval):
		}
		pollBody, _ := json.Marshal(map[string]string{
			"client_id":   ClientID,
			"device_code": dc.DeviceCode,
			"grant_type":  "urn:ietf:params:oauth:grant-type:device_code",
		})
		preq, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://github.com/login/oauth/access_token", bytes.NewReader(pollBody))
		if err != nil {
			return err
		}
		preq.Header.Set("Accept", "application/json")
		preq.Header.Set("Content-Type", "application/json")
		presp, err := s.httpClient().Do(preq)
		if err != nil {
			continue
		}
		praw, _ := io.ReadAll(io.LimitReader(presp.Body, 64<<10))
		presp.Body.Close()
		var tok struct {
			AccessToken string `json:"access_token"`
			TokenType   string `json:"token_type"`
			Error       string `json:"error"`
		}
		if json.Unmarshal(praw, &tok) != nil {
			continue
		}
		if tok.AccessToken != "" {
			return s.Save(Credentials{AccessToken: tok.AccessToken, TokenType: tok.TokenType})
		}
		switch tok.Error {
		case "authorization_pending":
			continue
		case "slow_down":
			interval += 5 * time.Second
		case "expired_token", "access_denied":
			return fmt.Errorf("copilot oauth failed: %s", tok.Error)
		}
	}
	return errors.New("copilot device authorization timed out")
}
