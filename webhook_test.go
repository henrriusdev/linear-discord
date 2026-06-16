package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"
)

func TestParseWebhookConfig(t *testing.T) {
	values := url.Values{}
	values.Set("webhookId", "123")
	values.Set("webhookToken", "abc")
	values.Set("linearToken", "lin_api_123")

	cfg, err := parseWebhookConfig(values)
	if err != nil {
		t.Fatalf("parseWebhookConfig() error = %v", err)
	}

	if got, want := cfg.DiscordWebhookURL, "https://discord.com/api/webhooks/123/abc"; got != want {
		t.Fatalf("DiscordWebhookURL = %q, want %q", got, want)
	}
	if got, want := cfg.LinearAPIToken, "lin_api_123"; got != want {
		t.Fatalf("LinearAPIToken = %q, want %q", got, want)
	}
	if _, ok := cfg.AllowedEventTypes["Issue"]; !ok {
		t.Fatalf("Issue event type should be enabled by default")
	}
}

func TestParseDiscordWebhookURL(t *testing.T) {
	id, token, err := parseDiscordWebhookURL("https://discord.com/api/webhooks/123/abc")
	if err != nil {
		t.Fatalf("parseDiscordWebhookURL() error = %v", err)
	}
	if id != "123" || token != "abc" {
		t.Fatalf("unexpected id/token: %q %q", id, token)
	}
}

func TestIssueReferenceFromURL(t *testing.T) {
	got := issueReferenceFromURL("https://linear.app/issue/LIN-1778/foo-bar#comment-1")
	if got != "LIN-1778" {
		t.Fatalf("issueReferenceFromURL() = %q, want %q", got, "LIN-1778")
	}
}

func TestRenderIssueCreated(t *testing.T) {
	app := &App{
		httpClient: &http.Client{Timeout: time.Second},
	}

	env := WebhookEnvelope{
		Action:    "create",
		Type:      "Issue",
		CreatedAt: time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		URL:       "https://linear.app/issue/ENG-42/add-discord-bridge",
		Actor:     WebhookActor{Name: "Ada"},
	}
	issue := IssueData{
		ID:          "issue-1",
		Identifier:  "ENG-42",
		Title:       "Add Discord bridge",
		Description: "Ship it",
		CreatorID:   "user-1",
		State:       IssueState{Name: "Todo", Color: "#5E6AD2"},
		Team:        IssueTeam{Name: "Engineering", Key: "ENG"},
	}

	cfg := WebhookConfig{DiscordUsername: "Linear Bridge"}

	payload, ok, err := app.renderIssueCreated(httptest.NewRequest(http.MethodGet, "/", nil).Context(), env, issue, cfg, nil)
	if err != nil {
		t.Fatalf("renderIssueCreated() error = %v", err)
	}
	if !ok {
		t.Fatalf("renderIssueCreated() unexpectedly skipped")
	}

	var raw struct {
		Embeds []struct {
			Title string `json:"title"`
		} `json:"embeds"`
	}
	if err := json.Unmarshal(mustJSON(t, payload), &raw); err != nil {
		t.Fatalf("json.Unmarshal() error = %v", err)
	}
	if raw.Embeds[0].Title != "ENG-42 Add Discord bridge" {
		t.Fatalf("unexpected title: %q", raw.Embeds[0].Title)
	}
}

func TestRenderIssueStatusChanged(t *testing.T) {
	app := &App{
		httpClient: &http.Client{Timeout: time.Second},
	}

	env := WebhookEnvelope{
		Action:      "update",
		Type:        "Issue",
		CreatedAt:   time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		URL:         "https://linear.app/issue/ENG-42/add-discord-bridge",
		Actor:       WebhookActor{Name: "Ada"},
		UpdatedFrom: &WebhookUpdatedFrom{StateID: strPtr("state-1")},
	}
	issue := IssueData{
		Identifier: "ENG-42",
		Title:      "Add Discord bridge",
		CreatorID:  "user-1",
		State:      IssueState{Name: "In Progress", Color: "#12B886"},
		Team:       IssueTeam{Name: "Engineering", Key: "ENG"},
	}

	cfg := WebhookConfig{DiscordUsername: "Linear Bridge"}

	payload, ok, err := app.renderIssueStatusChanged(httptest.NewRequest(http.MethodGet, "/", nil).Context(), env, issue, cfg, nil)
	if err != nil {
		t.Fatalf("renderIssueStatusChanged() error = %v", err)
	}
	if !ok {
		t.Fatalf("renderIssueStatusChanged() unexpectedly skipped")
	}
	if got, want := payload.Embeds[0].Description, "Status: **In Progress**"; got != want {
		t.Fatalf("unexpected description: %q", got)
	}
	if got, want := payload.Embeds[0].Color, 0x12B886; got != want {
		t.Fatalf("unexpected color: %#x", got)
	}
}

func TestRenderCommentCreated(t *testing.T) {
	app := &App{
		httpClient: &http.Client{Timeout: time.Second},
	}

	env := WebhookEnvelope{
		Action:    "create",
		Type:      "Comment",
		CreatedAt: time.Date(2026, 6, 16, 12, 0, 0, 0, time.UTC),
		URL:       "https://linear.app/issue/ENG-42/add-discord-bridge#comment-1",
		Actor:     WebhookActor{Name: "Pat"},
	}
	comment := CommentData{
		Body:   "This is a comment on the ticket",
		UserID: "user-2",
	}
	comment.Issue.Title = "Add Discord bridge"
	comment.Issue.Identifier = "ENG-42"

	cfg := WebhookConfig{DiscordUsername: "Linear Bridge"}

	payload, ok, err := app.renderCommentCreated(httptest.NewRequest(http.MethodGet, "/", nil).Context(), env, comment, cfg, nil)
	if err != nil {
		t.Fatalf("renderCommentCreated() error = %v", err)
	}
	if !ok {
		t.Fatalf("renderCommentCreated() unexpectedly skipped")
	}
	if got, want := payload.Embeds[0].Title, "ENG-42 Add Discord bridge"; got != want {
		t.Fatalf("unexpected title: %q", got)
	}
	if got, want := payload.Embeds[0].Description, "This is a comment on the ticket"; got != want {
		t.Fatalf("unexpected description: %q", got)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("json.Marshal() error = %v", err)
	}
	return b
}

func strPtr(value string) *string {
	return &value
}
