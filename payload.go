package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type WebhookEnvelope struct {
	Action           string              `json:"action"`
	Type             string              `json:"type"`
	CreatedAt        time.Time           `json:"createdAt"`
	URL              string              `json:"url"`
	Actor            WebhookActor        `json:"actor"`
	UpdatedFrom      *WebhookUpdatedFrom `json:"updatedFrom,omitempty"`
	WebhookTimestamp int64               `json:"webhookTimestamp"`
	Data             json.RawMessage     `json:"data"`
}

type WebhookActor struct {
	ID    string `json:"id"`
	Type  string `json:"type"`
	Name  string `json:"name"`
	Email string `json:"email"`
	URL   string `json:"url"`
}

type WebhookUpdatedFrom struct {
	StateID *string `json:"stateId,omitempty"`
}

type IssueData struct {
	ID          string       `json:"id"`
	Identifier  string       `json:"identifier,omitempty"`
	Title       string       `json:"title"`
	Description string       `json:"description,omitempty"`
	TeamID      string       `json:"teamId"`
	CreatorID   string       `json:"creatorId"`
	Assignee    *IssueMember `json:"assignee,omitempty"`
	State       IssueState   `json:"state"`
	Team        IssueTeam    `json:"team"`
}

type IssueMember struct {
	ID string `json:"id"`
}

type IssueState struct {
	Name  string `json:"name"`
	Color string `json:"color"`
}

type IssueTeam struct {
	Name string `json:"name"`
	Key  string `json:"key"`
}

func (i IssueData) AssigneeID() string {
	if i.Assignee == nil {
		return ""
	}
	return i.Assignee.ID
}

type CommentData struct {
	ID     string `json:"id"`
	Body   string `json:"body"`
	UserID string `json:"userId"`
	Issue  struct {
		Identifier string `json:"identifier,omitempty"`
		Title      string `json:"title"`
	} `json:"issue"`
}

type DiscordWebhookPayload struct {
	Username        string          `json:"username,omitempty"`
	AvatarURL       string          `json:"avatar_url,omitempty"`
	AllowedMentions AllowedMentions `json:"allowed_mentions"`
	Embeds          []DiscordEmbed  `json:"embeds"`
}

type AllowedMentions struct {
	Parse []string `json:"parse"`
}

type DiscordEmbed struct {
	Title       string         `json:"title,omitempty"`
	URL         string         `json:"url,omitempty"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color,omitempty"`
	Timestamp   time.Time      `json:"timestamp,omitempty"`
	AuthorName  string         `json:"-"`
	FooterText  string         `json:"-"`
	FooterIcon  string         `json:"-"`
	Fields      []DiscordField `json:"fields,omitempty"`
}

type DiscordField struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Inline bool   `json:"inline"`
}

type discordEmbedJSON struct {
	Title       string         `json:"title,omitempty"`
	URL         string         `json:"url,omitempty"`
	Description string         `json:"description,omitempty"`
	Color       int            `json:"color,omitempty"`
	Timestamp   string         `json:"timestamp,omitempty"`
	Author      *discordAuthor `json:"author,omitempty"`
	Footer      *discordFooter `json:"footer,omitempty"`
	Fields      []DiscordField `json:"fields,omitempty"`
}

type discordAuthor struct {
	Name string `json:"name,omitempty"`
}

type discordFooter struct {
	Text    string `json:"text,omitempty"`
	IconURL string `json:"icon_url,omitempty"`
}

func discordPayload(username, avatarURL string, embed DiscordEmbed) DiscordWebhookPayload {
	return DiscordWebhookPayload{
		Username:  username,
		AvatarURL: avatarURL,
		AllowedMentions: AllowedMentions{
			Parse: []string{},
		},
		Embeds: []DiscordEmbed{embed},
	}
}

func postDiscord(ctx context.Context, client *http.Client, webhookURL string, payload DiscordWebhookPayload) error {
	body, err := json.Marshal(payload)
	if err != nil {
		return err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, webhookURL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("content-type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()

	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return fmt.Errorf("discord webhook returned %s", resp.Status)
	}

	return nil
}

func (e DiscordEmbed) MarshalJSON() ([]byte, error) {
	payload := discordEmbedJSON{
		Title:       e.Title,
		URL:         e.URL,
		Description: truncate(e.Description, 4000),
		Color:       e.Color,
		Fields:      e.Fields,
	}

	if !e.Timestamp.IsZero() {
		payload.Timestamp = e.Timestamp.UTC().Format(time.RFC3339)
	}

	if e.AuthorName != "" {
		payload.Author = &discordAuthor{Name: e.AuthorName}
	}
	if e.FooterText != "" || e.FooterIcon != "" {
		payload.Footer = &discordFooter{
			Text:    e.FooterText,
			IconURL: e.FooterIcon,
		}
	}

	return json.Marshal(payload)
}
