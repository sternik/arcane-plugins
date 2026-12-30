package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type (
	tokenCache struct {
		mu      sync.Mutex
		key     string
		token   string
		expires time.Time
	}
)

var (
	httpClient = &http.Client{Timeout: 15 * time.Second}
	tokens     tokenCache
)

func settingsKey(cfg settings) string {
	sum := sha256.Sum256([]byte(cfg.URL + "\x00" + cfg.Identity + "\x00" + cfg.Secret))
	return hex.EncodeToString(sum[:])
}

// authToken logs in to the Proxy Manager with the admin email and password and caches the JWT.
// Nginx Proxy Manager has no long-lived API tokens.
func authToken(ctx context.Context, cfg settings) (string, error) {
	tokens.mu.Lock()
	defer tokens.mu.Unlock()

	key := settingsKey(cfg)
	if tokens.key == key && tokens.token != "" && time.Now().Before(tokens.expires.Add(-30*time.Second)) {
		return tokens.token, nil
	}

	payload, err := json.Marshal(map[string]string{
		"identity": cfg.Identity,
		"secret":   cfg.Secret,
	})
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.URL+"/tokens", bytes.NewReader(payload))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json")

	resp, err := httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf(tr("login: %w", "logowanie: %w"), err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		message := readErrorMessage(resp)
		lower := strings.ToLower(message)
		if resp.StatusCode == http.StatusBadRequest || resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			if message == "" || strings.Contains(lower, "invalid") || strings.Contains(lower, "bad credentials") ||
				strings.Contains(lower, "credential") || strings.Contains(lower, "unauthorized") {
				return "", errors.New(tr("login failed: invalid email or password (check the settings)", "logowanie nie powiodło się: nieprawidłowy e-mail lub hasło (sprawdź ustawienia)"))
			}
		}
		if message == "" {
			return "", fmt.Errorf("%s: HTTP %s", tr("login failed", "logowanie nie powiodło się"), resp.Status)
		}
		return "", fmt.Errorf("%s: %s", tr("login failed", "logowanie nie powiodło się"), message)
	}

	var result struct {
		Token   string    `json:"token"`
		Expires time.Time `json:"expires"`
	}
	if decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&result); decodeErr != nil {
		return "", fmt.Errorf(tr("login: %w", "logowanie: %w"), decodeErr)
	}
	if result.Token == "" {
		return "", errors.New(tr("login: the Proxy Manager returned no token", "logowanie: Proxy Manager nie zwrócił tokenu"))
	}
	if result.Expires.IsZero() {
		result.Expires = time.Now().Add(5 * time.Minute)
	}
	tokens.key, tokens.token, tokens.expires = key, result.Token, result.Expires
	return result.Token, nil
}

func invalidateToken(cfg settings) {
	tokens.mu.Lock()
	defer tokens.mu.Unlock()
	if tokens.key == settingsKey(cfg) {
		tokens.token = ""
		tokens.expires = time.Time{}
	}
}

// listProxyHosts reads every proxy host from the Proxy Manager. It never writes.
func listProxyHosts(ctx context.Context, cfg settings) ([]proxyHost, error) {
	for attempt := 0; attempt < 2; attempt++ {
		token, err := authToken(ctx, cfg)
		if err != nil {
			return nil, err
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, cfg.URL+"/nginx/proxy-hosts", nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")

		resp, err := httpClient.Do(req)
		if err != nil {
			return nil, fmt.Errorf(tr("list proxy hosts: %w", "lista hostów proxy: %w"), err)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			_ = resp.Body.Close()
			if attempt == 0 {
				invalidateToken(cfg)
				continue
			}
			return nil, fmt.Errorf(tr("list proxy hosts: HTTP %s", "lista hostów proxy: HTTP %s"), resp.Status)
		}
		if resp.StatusCode != http.StatusOK {
			defer func() { _ = resp.Body.Close() }()
			return nil, responseError(tr("list proxy hosts", "lista hostów proxy"), resp)
		}
		var hosts []proxyHost
		decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 8<<20)).Decode(&hosts)
		_ = resp.Body.Close()
		if decodeErr != nil {
			return nil, fmt.Errorf(tr("list proxy hosts: %w", "lista hostów proxy: %w"), decodeErr)
		}
		return hosts, nil
	}
	return nil, errors.New(tr("list proxy hosts: unauthorized", "lista hostów proxy: brak autoryzacji"))
}

func sendJSON(ctx context.Context, cfg settings, operation, method, path string, body, out any) error {
	var payload []byte
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		payload = data
	}
	for attempt := 0; attempt < 2; attempt++ {
		token, err := authToken(ctx, cfg)
		if err != nil {
			return err
		}
		req, err := http.NewRequestWithContext(ctx, method, cfg.URL+path, bytes.NewReader(payload))
		if err != nil {
			return err
		}
		req.Header.Set("Authorization", "Bearer "+token)
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			return fmt.Errorf("%s: %w", operation, err)
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			_ = resp.Body.Close()
			if attempt == 0 {
				invalidateToken(cfg)
				continue
			}
			return fmt.Errorf("%s: HTTP %s", operation, resp.Status)
		}
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			defer func() { _ = resp.Body.Close() }()
			return responseError(operation, resp)
		}
		if out != nil {
			decodeErr := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(out)
			_ = resp.Body.Close()
			if decodeErr != nil {
				return fmt.Errorf("%s: %w", operation, decodeErr)
			}
			return nil
		}
		_ = resp.Body.Close()
		return nil
	}
	return fmt.Errorf("%s: HTTP %d", operation, http.StatusUnauthorized)
}

func createProxyHost(ctx context.Context, cfg settings, body map[string]any) (proxyHost, error) {
	var created proxyHost
	err := sendJSON(ctx, cfg, tr("create proxy host", "tworzenie hosta proxy"), http.MethodPost, "/nginx/proxy-hosts", body, &created)
	return created, err
}

func updateProxyHost(ctx context.Context, cfg settings, id int, body map[string]any) error {
	return sendJSON(ctx, cfg, tr("update proxy host", "aktualizacja hosta proxy"), http.MethodPut, "/nginx/proxy-hosts/"+strconv.Itoa(id), body, nil)
}

func readErrorMessage(resp *http.Response) string {
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	message := strings.TrimSpace(string(body))
	var parsed struct {
		Error struct {
			Message string `json:"message"`
		} `json:"error"`
		Message string `json:"message"`
		Detail  string `json:"detail"`
	}
	if json.Unmarshal(body, &parsed) == nil {
		switch {
		case parsed.Error.Message != "":
			message = parsed.Error.Message
		case parsed.Message != "":
			message = parsed.Message
		case parsed.Detail != "":
			message = parsed.Detail
		}
	}
	return message
}

func deleteProxyHost(ctx context.Context, cfg settings, id int) error {
	return sendJSON(ctx, cfg, tr("delete proxy host", "usuwanie hosta proxy"), http.MethodDelete, "/nginx/proxy-hosts/"+strconv.Itoa(id), nil, nil)
}

func responseError(operation string, resp *http.Response) error {
	message := readErrorMessage(resp)
	if message == "" {
		return fmt.Errorf("%s: HTTP %s", operation, resp.Status)
	}
	return fmt.Errorf("%s: HTTP %s: %s", operation, resp.Status, message)
}
