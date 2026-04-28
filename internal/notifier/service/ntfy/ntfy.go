// Package ntfy implements a notification provider for ntfy.sh
// (https://ntfy.sh) — a simple HTTP-based pub-sub service that is
// commonly used by self-hosters because it can be self-hosted itself.
//
// Notifications are sent as HTTP POST requests to {URL}/{topic} with
// the message in the request body. Optional Bearer-token authentication
// and a configurable title, tags and priority are supported.
package ntfy

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"donetick.com/core/config"
	nModel "donetick.com/core/internal/notifier/model"
	"donetick.com/core/logging"
)

// Ntfy is a notification provider that sends messages to an ntfy server.
//
// A nil receiver means ntfy is not configured. Callers should check for
// nil before invoking SendNotification (the central Notifier dispatcher
// in internal/notifier already does this).
type Ntfy struct {
	baseURL         string
	token           string
	defaultTitle    string
	defaultTags     string
	defaultPriority string
	client          *http.Client
}

// NewNtfy returns a configured Ntfy provider, or nil when no URL is set
// in the config. Returning nil allows the dependency-injection wiring to
// still resolve while keeping the dispatcher's "is not initialized,
// skipping" branch active for unconfigured installations.
func NewNtfy(cfg *config.Config) *Ntfy {
	if cfg.Ntfy.URL == "" {
		return nil
	}
	timeout := cfg.Ntfy.Timeout
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	title := cfg.Ntfy.DefaultTitle
	if title == "" {
		title = "Donetick"
	}
	return &Ntfy{
		baseURL:         strings.TrimRight(cfg.Ntfy.URL, "/"),
		token:           cfg.Ntfy.Token,
		defaultTitle:    title,
		defaultTags:     cfg.Ntfy.DefaultTags,
		defaultPriority: cfg.Ntfy.DefaultPriority,
		client:          &http.Client{Timeout: timeout},
	}
}

// SendNotification publishes the notification to {baseURL}/{TargetID}
// where TargetID is the ntfy topic name set per user. The notification
// text becomes the message body; Title, Tags and Priority are sent as
// ntfy-specific headers (https://docs.ntfy.sh/publish/#publish-as-json).
func (n *Ntfy) SendNotification(c context.Context, notification *nModel.NotificationDetails) error {
	log := logging.FromContext(c)
	if notification.TargetID == "" {
		return errors.New("ntfy: targetID (topic) is empty")
	}

	url := n.baseURL + "/" + strings.TrimLeft(notification.TargetID, "/")
	req, err := http.NewRequestWithContext(c, http.MethodPost, url, bytes.NewBufferString(notification.Text))
	if err != nil {
		return err
	}
	req.Header.Set("Title", n.defaultTitle)
	if n.defaultTags != "" {
		req.Header.Set("Tags", n.defaultTags)
	}
	if n.defaultPriority != "" {
		req.Header.Set("Priority", n.defaultPriority)
	}
	if n.token != "" {
		req.Header.Set("Authorization", "Bearer "+n.token)
	}

	resp, err := n.client.Do(req)
	if err != nil {
		log.Debug("ntfy send failed", "err", err)
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 400 {
		return fmt.Errorf("ntfy: unexpected status %d", resp.StatusCode)
	}
	return nil
}
