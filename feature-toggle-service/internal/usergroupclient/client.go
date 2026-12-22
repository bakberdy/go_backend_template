// Package usergroupclient calls user-group-service, which owns the groups.
package usergroupclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"feature-toggle-service/internal/toggle"
)

const (
	timeout        = 5 * time.Second
	maxConnections = 100
	maxAnswerBytes = 5 << 20
)

// Client is a toggle.GroupService.
type Client struct {
	address string
	token   func() (string, error)
	http    *http.Client
}

// New returns a client for the service at address. token returns the token of
// this service; without sign-in it is nil.
func New(address string, token func() (string, error)) *Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	// Go keeps only 2 connections per host for later. The other requests would
	// spend the little time they have on a new one.
	transport.MaxIdleConns = maxConnections
	transport.MaxIdleConnsPerHost = maxConnections
	transport.MaxConnsPerHost = maxConnections
	return &Client{address: strings.TrimSuffix(address, "/"), token: token, http: &http.Client{
		Transport: transport,
		Timeout:   timeout,
		// The service never redirects. Its token must not go anywhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

func (c *Client) GroupsOfUser(ctx context.Context, userID string) ([]string, error) {
	var answer struct {
		Groups []string `json:"groups"`
	}
	err := c.send(ctx, http.MethodGet, "/internal/users/"+url.PathEscape(userID)+"/groups", nil, &answer)
	return answer.Groups, err
}

func (c *Client) AddUses(ctx context.Context, name string, groups []string) error {
	return c.send(ctx, http.MethodPost, "/internal/group-uses", map[string]any{"item": name, "groups": groups}, nil)
}

func (c *Client) ReplaceUses(ctx context.Context, uses map[string][]string) (unknown []string, err error) {
	var answer struct {
		UnknownGroups []string `json:"unknown_groups"`
	}
	err = c.send(ctx, http.MethodPut, "/internal/group-uses", map[string]any{"uses": uses}, &answer)
	return answer.UnknownGroups, err
}

// send sends a request and reads the JSON answer into answer. Both may be nil.
// Every error is an UnknownGroupsError or wraps ErrGroupsUnavailable.
func (c *Client) send(ctx context.Context, method, path string, body, answer any) error {
	status, data, err := c.exchange(ctx, method, path, body)
	if err != nil {
		return fmt.Errorf("%w: %w", toggle.ErrGroupsUnavailable, err)
	}
	if status != http.StatusOK && status != http.StatusNoContent {
		var refused struct {
			Code          string   `json:"code"`
			UnknownGroups []string `json:"unknown_groups"`
		}
		_ = json.Unmarshal(data, &refused) // the status says enough
		if refused.Code == "unknown_groups" {
			return toggle.UnknownGroupsError(refused.UnknownGroups)
		}
		return fmt.Errorf("%w: user-group-service answered %d %s", toggle.ErrGroupsUnavailable, status, refused.Code)
	}
	if answer == nil {
		return nil
	}
	if err := json.Unmarshal(data, answer); err != nil {
		return fmt.Errorf("%w: read the answer: %w", toggle.ErrGroupsUnavailable, err)
	}
	return nil
}

func (c *Client) exchange(ctx context.Context, method, path string, body any) (status int, data []byte, err error) {
	var content []byte
	if body != nil {
		if content, err = json.Marshal(body); err != nil {
			return 0, nil, err
		}
	}
	request, err := http.NewRequestWithContext(ctx, method, c.address+path, bytes.NewReader(content))
	if err != nil {
		return 0, nil, withoutAddress(err)
	}
	request.Header.Set("Content-Type", "application/json")
	if c.token != nil {
		token, err := c.token()
		if err != nil {
			return 0, nil, err
		}
		request.Header.Set("Authorization", "Bearer "+token)
	}
	response, err := c.http.Do(request)
	if err != nil {
		return 0, nil, withoutAddress(err)
	}
	defer response.Body.Close()
	// Only a connection whose answer was read to the end can be used again.
	data, err = io.ReadAll(io.LimitReader(response.Body, maxAnswerBytes))
	return response.StatusCode, data, err
}

// withoutAddress returns the cause of a failed request. The error itself names
// the address, and with it the user ID, which must not get into the log.
func withoutAddress(err error) error {
	var failed *url.Error
	if errors.As(err, &failed) {
		return failed.Err
	}
	return err
}
