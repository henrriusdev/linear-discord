package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

const (
	linearBlue          = 0x5E6AD2
	maxWebhookBodyBytes = 1 << 20
)

type App struct {
	httpClient *http.Client
}

func (a *App) handleIndex(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("content-type", "text/html; charset=utf-8")
	w.Header().Set("cache-control", "no-store")
	w.WriteHeader(http.StatusOK)

	indexHTML, err := os.ReadFile("index.html")
	if err != nil {
		writeError(w, err)
		return
	}

	_, _ = w.Write(indexHTML)
}

func (a *App) handleHealth(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (a *App) handleWebhookInfo(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("allow", http.MethodPost)
	writeJSON(w, http.StatusMethodNotAllowed, map[string]any{
		"ok":    false,
		"error": "use POST /api/webhook",
	})
}

func (a *App) handleLinearWebhook(w http.ResponseWriter, r *http.Request) {
	cfg, err := parseWebhookConfig(r.URL.Query())
	if err != nil {
		writeError(w, err)
		return
	}

	body, err := readBodyLimited(w, r, maxWebhookBodyBytes)
	if err != nil {
		return
	}

	var env WebhookEnvelope
	if err := json.Unmarshal(body, &env); err != nil {
		writeError(w, &httpError{status: http.StatusBadRequest, message: "invalid json body"})
		return
	}

	if !allowedEventType(cfg, env.Type) {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"skipped":   true,
			"eventType": env.Type,
		})
		return
	}

	linear := NewLinearClient(cfg.LinearAPIToken, a.httpClient)
	payload, ok, err := a.renderDiscordPayload(r.Context(), env, cfg, linear)
	if err != nil {
		writeError(w, err)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":        true,
			"skipped":   true,
			"eventType": env.Type,
		})
		return
	}

	if err := postDiscord(r.Context(), a.httpClient, cfg.DiscordWebhookURL, payload); err != nil {
		writeError(w, &httpError{status: http.StatusBadGateway, message: err.Error()})
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"forwarded": true,
		"eventType": env.Type,
	})
}

func allowedEventType(cfg WebhookConfig, eventType string) bool {
	_, ok := cfg.AllowedEventTypes[eventType]
	return ok
}

func (a *App) renderDiscordPayload(ctx context.Context, env WebhookEnvelope, cfg WebhookConfig, linear *LinearClient) (DiscordWebhookPayload, bool, error) {
	switch env.Type {
	case "Issue":
		var issue IssueData
		if err := json.Unmarshal(env.Data, &issue); err != nil {
			return DiscordWebhookPayload{}, false, &httpError{status: http.StatusBadRequest, message: "invalid issue payload"}
		}

		switch env.Action {
		case "create":
			return a.renderIssueCreated(ctx, env, issue, cfg, linear)
		case "update":
			if env.UpdatedFrom == nil || env.UpdatedFrom.StateID == nil {
				return DiscordWebhookPayload{}, false, nil
			}
			return a.renderIssueStatusChanged(ctx, env, issue, cfg, linear)
		default:
			return DiscordWebhookPayload{}, false, nil
		}
	case "Comment":
		var comment CommentData
		if err := json.Unmarshal(env.Data, &comment); err != nil {
			return DiscordWebhookPayload{}, false, &httpError{status: http.StatusBadRequest, message: "invalid comment payload"}
		}

		if env.Action != "create" {
			return DiscordWebhookPayload{}, false, nil
		}
		return a.renderCommentCreated(ctx, env, comment, cfg, linear)
	default:
		return DiscordWebhookPayload{}, false, nil
	}
}

func (a *App) renderIssueCreated(ctx context.Context, env WebhookEnvelope, issue IssueData, cfg WebhookConfig, linear *LinearClient) (DiscordWebhookPayload, bool, error) {
	creator := resolveUser(ctx, linear, issue.CreatorID)
	assignee := resolveUser(ctx, linear, issue.AssigneeID())

	footerName := env.Actor.Name
	if creator.Name != "" {
		footerName = creator.Name
	}

	fields := []DiscordField{
		{Name: "Team", Value: markdownLink(issue.Team.Name, teamURL(issue.Team.Key)), Inline: true},
		{Name: "Status", Value: issue.State.Name, Inline: true},
	}

	if assignee.Name != "" {
		fields = append(fields, DiscordField{
			Name:   "Assignee",
			Value:  markdownLink(assignee.Name, assignee.URL),
			Inline: true,
		})
	}

	if desc := strings.TrimSpace(issue.Description); desc != "" {
		fields = append(fields, DiscordField{
			Name:   "Description",
			Value:  truncate(desc, 1024),
			Inline: false,
		})
	}

	return discordPayload(
		cfg.DiscordUsername,
		cfg.DiscordAvatarURL,
		DiscordEmbed{
			Title:       fmt.Sprintf("%s %s", issueReference(issue, env.URL), issue.Title),
			URL:         env.URL,
			Color:       linearBlue,
			Timestamp:   env.CreatedAt,
			AuthorName:  "New issue added",
			FooterText:  footerName,
			FooterIcon:  creator.AvatarURL,
			Description: "",
			Fields:      fields,
		},
	), true, nil
}

func (a *App) renderIssueStatusChanged(ctx context.Context, env WebhookEnvelope, issue IssueData, cfg WebhookConfig, linear *LinearClient) (DiscordWebhookPayload, bool, error) {
	creator := resolveUser(ctx, linear, issue.CreatorID)
	footerName := env.Actor.Name
	if creator.Name != "" {
		footerName = creator.Name
	}

	color := parseHexColor(issue.State.Color, linearBlue)

	return discordPayload(
		cfg.DiscordUsername,
		cfg.DiscordAvatarURL,
		DiscordEmbed{
			Title:       fmt.Sprintf("%s %s", issueReference(issue, env.URL), issue.Title),
			URL:         env.URL,
			Color:       color,
			Timestamp:   env.CreatedAt,
			AuthorName:  "Status changed",
			FooterText:  footerName,
			FooterIcon:  creator.AvatarURL,
			Description: fmt.Sprintf("Status: **%s**", issue.State.Name),
		},
	), true, nil
}

func (a *App) renderCommentCreated(ctx context.Context, env WebhookEnvelope, comment CommentData, cfg WebhookConfig, linear *LinearClient) (DiscordWebhookPayload, bool, error) {
	user := resolveUser(ctx, linear, comment.UserID)
	footerName := env.Actor.Name
	if user.Name != "" {
		footerName = user.Name
	}

	return discordPayload(
		cfg.DiscordUsername,
		cfg.DiscordAvatarURL,
		DiscordEmbed{
			Title:       fmt.Sprintf("%s %s", issueReferenceFromComment(comment, env.URL), comment.Issue.Title),
			URL:         env.URL,
			Color:       linearBlue,
			Timestamp:   env.CreatedAt,
			AuthorName:  "New comment",
			FooterText:  footerName,
			FooterIcon:  user.AvatarURL,
			Description: truncate(strings.TrimSpace(comment.Body), 4000),
		},
	), true, nil
}

func issueReference(issue IssueData, rawURL string) string {
	if ref := strings.TrimSpace(issue.Identifier); ref != "" {
		return ref
	}
	if ref := issueReferenceFromURL(rawURL); ref != "" {
		return ref
	}
	return "Linear issue"
}

func issueReferenceFromComment(comment CommentData, rawURL string) string {
	if ref := strings.TrimSpace(comment.Issue.Identifier); ref != "" {
		return ref
	}
	if ref := issueReferenceFromURL(rawURL); ref != "" {
		return ref
	}
	return "Linear issue"
}

func issueReferenceFromURL(rawURL string) string {
	parsed, err := url.Parse(rawURL)
	if err != nil {
		return ""
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 2 || parts[0] != "issue" {
		return ""
	}

	return strings.TrimSpace(parts[1])
}

func teamURL(key string) string {
	if key == "" {
		return "https://linear.app"
	}
	return "https://linear.app/team/" + url.PathEscape(key)
}

func markdownLink(label, target string) string {
	label = strings.TrimSpace(label)
	target = strings.TrimSpace(target)
	if label == "" {
		return ""
	}
	if target == "" {
		return label
	}
	return fmt.Sprintf("[%s](%s)", label, target)
}

func parseHexColor(value string, fallback int) int {
	value = strings.TrimSpace(strings.TrimPrefix(value, "#"))
	if len(value) != 6 {
		return fallback
	}

	n, err := strconv.ParseInt(value, 16, 32)
	if err != nil {
		return fallback
	}
	return int(n)
}

func truncate(value string, max int) string {
	value = strings.TrimSpace(value)
	if len(value) <= max {
		return value
	}
	if max <= 3 {
		return value[:max]
	}
	return value[:max-3] + "..."
}

func readBodyLimited(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, limit)
	defer r.Body.Close()

	body, err := io.ReadAll(r.Body)
	if err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			return nil, &httpError{status: http.StatusRequestEntityTooLarge, message: "request body too large"}
		}
		return nil, &httpError{status: http.StatusBadRequest, message: "unable to read request body"}
	}

	return body, nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("content-type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, err error) {
	status := http.StatusInternalServerError
	message := "internal server error"

	var httpErr *httpError
	if errors.As(err, &httpErr) {
		status = httpErr.status
		message = httpErr.message
	}

	writeJSON(w, status, map[string]any{
		"ok":    false,
		"error": message,
	})
}

func withLogging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		lrw := &loggingResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(lrw, r)
		log.Printf("%s %s %d %s", r.Method, r.URL.Path, lrw.status, time.Since(start).Round(time.Millisecond))
	})
}

type loggingResponseWriter struct {
	http.ResponseWriter
	status int
}

func (w *loggingResponseWriter) WriteHeader(status int) {
	w.status = status
	w.ResponseWriter.WriteHeader(status)
}

type httpError struct {
	status  int
	message string
}

func (e *httpError) Error() string {
	return e.message
}
