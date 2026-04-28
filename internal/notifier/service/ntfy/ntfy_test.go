package ntfy

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"donetick.com/core/config"
	nModel "donetick.com/core/internal/notifier/model"
)

func newTestNtfy(t *testing.T, h http.Handler) (*Ntfy, *httptest.Server) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)

	cfg := &config.Config{
		Ntfy: config.NtfyConfig{
			URL:          srv.URL,
			Token:        "tk_test",
			DefaultTitle: "Donetick",
			DefaultTags:  "white_check_mark",
			Timeout:      2 * time.Second,
		},
	}
	return NewNtfy(cfg), srv
}

func newDetail(topic, text string) *nModel.NotificationDetails {
	return &nModel.NotificationDetails{
		Notification: nModel.Notification{
			TargetID: topic,
			Text:     text,
		},
	}
}

func TestNewNtfyReturnsNilWhenURLEmpty(t *testing.T) {
	n := NewNtfy(&config.Config{Ntfy: config.NtfyConfig{}})
	if n != nil {
		t.Fatalf("expected nil when URL is empty, got %v", n)
	}
}

func TestSendNotificationPostsToTopicURLWithHeaders(t *testing.T) {
	var (
		gotPath   string
		gotMethod string
		gotAuth   string
		gotTitle  string
		gotTags   string
		gotBody   string
	)

	n, _ := newTestNtfy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.Path
		gotAuth = r.Header.Get("Authorization")
		gotTitle = r.Header.Get("Title")
		gotTags = r.Header.Get("Tags")
		body, _ := io.ReadAll(r.Body)
		gotBody = string(body)
		w.WriteHeader(http.StatusOK)
	}))

	if err := n.SendNotification(context.Background(), newDetail("chores-artur", "Spuelmaschine ausraeumen")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if gotMethod != http.MethodPost {
		t.Errorf("method: want POST, got %s", gotMethod)
	}
	if gotPath != "/chores-artur" {
		t.Errorf("path: want /chores-artur, got %s", gotPath)
	}
	if gotAuth != "Bearer tk_test" {
		t.Errorf("auth: want 'Bearer tk_test', got %q", gotAuth)
	}
	if gotTitle != "Donetick" {
		t.Errorf("title: want Donetick, got %q", gotTitle)
	}
	if gotTags != "white_check_mark" {
		t.Errorf("tags: want white_check_mark, got %q", gotTags)
	}
	if gotBody != "Spuelmaschine ausraeumen" {
		t.Errorf("body: want 'Spuelmaschine ausraeumen', got %q", gotBody)
	}
}

func TestSendNotificationOmitsAuthHeaderWhenNoToken(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	n := NewNtfy(&config.Config{Ntfy: config.NtfyConfig{URL: srv.URL}})
	if err := n.SendNotification(context.Background(), newDetail("topic", "msg")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotAuth != "" {
		t.Errorf("auth header should be empty when token unset, got %q", gotAuth)
	}
}

func TestSendNotificationErrorsOnEmptyTopic(t *testing.T) {
	n, _ := newTestNtfy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("server should not be hit on empty topic")
	}))

	err := n.SendNotification(context.Background(), newDetail("", "msg"))
	if err == nil || !strings.Contains(err.Error(), "topic") {
		t.Fatalf("expected error mentioning topic, got %v", err)
	}
}

func TestSendNotificationErrorsOn500(t *testing.T) {
	n, _ := newTestNtfy(t, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))

	err := n.SendNotification(context.Background(), newDetail("topic", "msg"))
	if err == nil || !strings.Contains(err.Error(), "500") {
		t.Fatalf("expected error mentioning status 500, got %v", err)
	}
}

func TestSendNotificationStripsTrailingSlashFromURL(t *testing.T) {
	var gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		w.WriteHeader(http.StatusOK)
	}))
	t.Cleanup(srv.Close)

	n := NewNtfy(&config.Config{Ntfy: config.NtfyConfig{URL: srv.URL + "/"}})
	if err := n.SendNotification(context.Background(), newDetail("/leading-slash", "msg")); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/leading-slash" {
		t.Errorf("path: expected /leading-slash, got %s (URL normalisation broken)", gotPath)
	}
}
