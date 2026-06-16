package main

import (
	"errors"
	"fmt"
	"net/url"
	"os"
	"strings"
)

const (
	defaultHost        = "0.0.0.0"
	defaultPort        = "3000"
	defaultDiscordName = "Linear"
)

var allowedEventTypesDefault = []string{"Issue", "Comment"}

type WebhookConfig struct {
	DiscordWebhookURL string
	LinearAPIToken    string
	DiscordUsername   string
	DiscordAvatarURL  string
	AllowedEventTypes map[string]struct{}
}

func parseWebhookConfig(values url.Values) (WebhookConfig, error) {
	cfg := WebhookConfig{
		DiscordUsername:   defaultDiscordName,
		AllowedEventTypes: make(map[string]struct{}),
	}

	for _, item := range allowedEventTypesDefault {
		cfg.AllowedEventTypes[item] = struct{}{}
	}

	discordWebhookURL, err := parseDiscordWebhook(values)
	if err != nil {
		return WebhookConfig{}, err
	}
	cfg.DiscordWebhookURL = discordWebhookURL

	cfg.LinearAPIToken = firstNonEmpty(values, "linearToken", "linearApiToken", "linear_api_token")

	if raw := firstNonEmpty(values, "discordUsername", "discord_username"); raw != "" {
		cfg.DiscordUsername = raw
	}

	cfg.DiscordAvatarURL = firstNonEmpty(values, "discordAvatarURL", "discord_avatar_url")

	if raw := firstNonEmpty(values, "events", "eventTypes", "event_types"); raw != "" {
		cfg.AllowedEventTypes = make(map[string]struct{})
		for _, item := range csvList(raw) {
			cfg.AllowedEventTypes[item] = struct{}{}
		}
		if len(cfg.AllowedEventTypes) == 0 {
			for _, item := range allowedEventTypesDefault {
				cfg.AllowedEventTypes[item] = struct{}{}
			}
		}
	}

	return cfg, nil
}

func parseDiscordWebhook(values url.Values) (string, error) {
	if raw := firstNonEmpty(values, "discordWebhookURL", "discordWebhookUrl", "discord_webhook_url"); raw != "" {
		id, token, err := parseDiscordWebhookURL(raw)
		if err != nil {
			return "", err
		}
		return buildDiscordWebhookURL(id, token), nil
	}

	id := firstNonEmpty(values, "webhookId", "discordWebhookId", "discord_webhook_id")
	token := firstNonEmpty(values, "webhookToken", "discordWebhookToken", "discord_webhook_token")
	if id == "" || token == "" {
		return "", errors.New("missing required query parameters webhookId and webhookToken")
	}

	return buildDiscordWebhookURL(id, token), nil
}

func parseDiscordWebhookURL(raw string) (string, string, error) {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "", "", fmt.Errorf("invalid discordWebhookURL: %w", err)
	}
	if parsed.Scheme != "https" && parsed.Scheme != "http" {
		return "", "", errors.New("discordWebhookURL must use http or https")
	}

	host := strings.ToLower(parsed.Hostname())
	if host != "discord.com" && host != "discordapp.com" && !strings.HasSuffix(host, ".discord.com") {
		return "", "", errors.New("discordWebhookURL must point to Discord")
	}

	parts := strings.Split(strings.Trim(parsed.Path, "/"), "/")
	if len(parts) < 4 || parts[0] != "api" || parts[1] != "webhooks" {
		return "", "", errors.New("discordWebhookURL must look like https://discord.com/api/webhooks/<id>/<token>")
	}

	id := strings.TrimSpace(parts[2])
	token := strings.TrimSpace(parts[3])
	if id == "" || token == "" {
		return "", "", errors.New("discordWebhookURL is missing webhook id or token")
	}

	return id, token, nil
}

func buildDiscordWebhookURL(id, token string) string {
	return "https://discord.com/api/webhooks/" + url.PathEscape(strings.TrimSpace(id)) + "/" + url.PathEscape(strings.TrimSpace(token))
}

func firstNonEmpty(values url.Values, names ...string) string {
	for _, name := range names {
		if raw := strings.TrimSpace(values.Get(name)); raw != "" {
			return raw
		}
	}
	return ""
}

func csvList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}

	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part != "" {
			out = append(out, part)
		}
	}
	return out
}

func getenv(name string) string {
	return strings.TrimSpace(os.Getenv(name))
}

func envOrDefault(name, fallback string) string {
	if value := getenv(name); value != "" {
		return value
	}
	return fallback
}
