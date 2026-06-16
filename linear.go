package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

const linearGraphQLEndpoint = "https://api.linear.app/graphql"
const defaultLinearTimeout = 10 * time.Second

type LinearClient struct {
	token      string
	httpClient *http.Client
	cache      sync.Map
}

type LinearUser struct {
	Name      string
	AvatarURL string
	URL       string
}

func NewLinearClient(token string, httpClient *http.Client) *LinearClient {
	if strings.TrimSpace(token) == "" {
		return nil
	}
	if httpClient == nil {
		httpClient = &http.Client{Timeout: defaultLinearTimeout}
	}

	return &LinearClient{
		token:      strings.TrimSpace(token),
		httpClient: httpClient,
	}
}

func resolveUser(ctx context.Context, client *LinearClient, id string) LinearUser {
	if client == nil || strings.TrimSpace(id) == "" {
		return LinearUser{}
	}

	if cached, ok := client.cache.Load(id); ok {
		if user, ok := cached.(LinearUser); ok {
			return user
		}
	}

	user, err := client.User(ctx, id)
	if err != nil {
		return LinearUser{}
	}

	if user.Name != "" || user.AvatarURL != "" || user.URL != "" {
		client.cache.Store(id, user)
	}
	return user
}

func (c *LinearClient) User(ctx context.Context, id string) (LinearUser, error) {
	if c == nil || strings.TrimSpace(c.token) == "" || strings.TrimSpace(id) == "" {
		return LinearUser{}, nil
	}

	requestBody, err := json.Marshal(map[string]any{
		"query": `query ($id: ID!) { user(id: $id) { name avatarUrl url } }`,
		"variables": map[string]string{
			"id": id,
		},
	})
	if err != nil {
		return LinearUser{}, err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, linearGraphQLEndpoint, bytes.NewReader(requestBody))
	if err != nil {
		return LinearUser{}, err
	}
	req.Header.Set("authorization", "Bearer "+c.token)
	req.Header.Set("content-type", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return LinearUser{}, err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return LinearUser{}, fmt.Errorf("linear user lookup returned %s", resp.Status)
	}

	var parsed struct {
		Data struct {
			User *struct {
				Name      string `json:"name"`
				AvatarURL string `json:"avatarUrl"`
				URL       string `json:"url"`
			} `json:"user"`
		} `json:"data"`
		Errors []struct {
			Message string `json:"message"`
		} `json:"errors"`
	}

	if err := json.NewDecoder(resp.Body).Decode(&parsed); err != nil {
		return LinearUser{}, err
	}
	if len(parsed.Errors) > 0 {
		return LinearUser{}, errors.New(parsed.Errors[0].Message)
	}
	if parsed.Data.User == nil {
		return LinearUser{}, nil
	}

	return LinearUser{
		Name:      strings.TrimSpace(parsed.Data.User.Name),
		AvatarURL: strings.TrimSpace(parsed.Data.User.AvatarURL),
		URL:       strings.TrimSpace(parsed.Data.User.URL),
	}, nil
}
