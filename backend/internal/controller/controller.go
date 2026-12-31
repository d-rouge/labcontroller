// Package controller calls the private API of the bot controller, which runs the bot processes.
package controller

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"
)

const (
	minTokenLength  = 32
	requestTimeout  = 8 * time.Second
	maxResponseSize = 4 << 20
)

// ErrUnavailable reports that the controller gave no usable answer. After a command, the outcome is unknown.
var ErrUnavailable = errors.New("bot controller unavailable")

// Refusal is an answer of the controller that rejects the request. Code comes from its documented list.
type Refusal struct{ Code string }

func (r Refusal) Error() string { return "bot controller refused the request: " + r.Code }

// Client identifies itself with a token that is valid for every owner, so callers must pass the owner of the session.
type Client struct {
	base, token string
	http        *http.Client
}

// New checks the address and the token without contacting the controller.
func New(address, token string) (*Client, error) {
	u, err := url.Parse(address)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.Scheme+"://"+u.Host != address {
		return nil, errors.New("CONTROLLER_URL must be an HTTP address with scheme and host only")
	}
	if len(token) < minTokenLength {
		return nil, fmt.Errorf("CONTROLLER_TOKEN must have at least %d characters", minTokenLength)
	}
	return &Client{base: address + "/v1", token: token, http: &http.Client{
		Timeout: requestTimeout,
		// The zero Proxy keeps the token off any proxy named in the environment.
		Transport:     &http.Transport{MaxIdleConns: 8, MaxConnsPerHost: 16, IdleConnTimeout: 30 * time.Second},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}, nil
}

// BotPath is the path of a bot, or of the bots of an owner when no other segment follows.
func BotPath(ownerID string, segments ...string) string {
	return ownerPath(ownerID, "bots", segments)
}

// AccountPath is the path of an exchange account, or of the accounts of an owner when no other segment follows.
func AccountPath(ownerID string, segments ...string) string {
	return ownerPath(ownerID, "accounts", segments)
}

// BacktestPath is the path of a backtest, or of the backtests of an owner when no other segment follows.
func BacktestPath(ownerID string, segments ...string) string {
	return ownerPath(ownerID, "backtests", segments)
}

func ownerPath(ownerID, collection string, segments []string) string {
	target := "/owners/" + url.PathEscape(ownerID) + "/" + collection
	for _, segment := range segments {
		target += "/" + url.PathEscape(segment)
	}
	return target
}

// Get reads target into out.
func (c *Client) Get(ctx context.Context, target string, out any) error {
	return c.call(ctx, http.MethodGet, target, nil, out)
}

// Post sends a command. A nil body sends none.
func (c *Client) Post(ctx context.Context, target string, body, out any) error {
	return c.call(ctx, http.MethodPost, target, body, out)
}

// Delete removes target.
func (c *Client) Delete(ctx context.Context, target string) error {
	var nothing struct{}
	return c.call(ctx, http.MethodDelete, target, nil, &nothing)
}

// Put creates the resource at target. Repeating the same request is harmless.
func (c *Client) Put(ctx context.Context, target string, body, out any) error {
	return c.call(ctx, http.MethodPut, target, body, out)
}

func (c *Client) call(ctx context.Context, method, target string, body, out any) error {
	var payload io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode controller request: %w", err)
		}
		payload = bytes.NewReader(encoded)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base+target, payload)
	if err != nil {
		return fmt.Errorf("create controller request: %w", err)
	}
	req.Header.Set("Authorization", "Bearer "+c.token)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	response, err := c.http.Do(req)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	defer func() { _ = response.Body.Close() }()
	content, err := io.ReadAll(io.LimitReader(response.Body, maxResponseSize+1))
	if err != nil {
		return fmt.Errorf("%w: %w", ErrUnavailable, err)
	}
	if len(content) > maxResponseSize {
		return fmt.Errorf("%w: response too large", ErrUnavailable)
	}
	if response.StatusCode == http.StatusOK {
		if err := json.Unmarshal(content, out); err != nil {
			return fmt.Errorf("%w: decode response: %w", ErrUnavailable, err)
		}
		return nil
	}
	var problem struct {
		Code string `json:"code"`
	}
	if json.Unmarshal(content, &problem) != nil || problem.Code == "" {
		return fmt.Errorf("%w: status %d", ErrUnavailable, response.StatusCode)
	}
	return Refusal{Code: problem.Code}
}
