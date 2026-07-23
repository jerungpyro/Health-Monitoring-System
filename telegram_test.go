package main

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNotifier_SendsExpectedPayload(t *testing.T) {
	var gotBody sendMessageRequest
	var gotPath string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotPath = r.URL.Path
		json.NewDecoder(r.Body).Decode(&gotBody)
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 1

	if err := n.Send(context.Background(), "hello"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotPath != "/botTESTTOKEN/sendMessage" {
		t.Errorf("unexpected path: %s", gotPath)
	}
	if gotBody.ChatID != "12345" || gotBody.Text != "hello" {
		t.Errorf("unexpected body: %+v", gotBody)
	}
}

func TestNotifier_RetriesThenSucceeds(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		if attempts < 3 {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":true}`))
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 5
	n.baseDelay = time.Millisecond

	if err := n.Send(context.Background(), "hello"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

func TestNotifier_GivesUpAfterMaxAttempts(t *testing.T) {
	attempts := 0
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		attempts++
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 3
	n.baseDelay = time.Millisecond

	err := n.Send(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error after exhausting retries")
	}
	if attempts != 3 {
		t.Errorf("expected 3 attempts, got %d", attempts)
	}
}

func TestNotifier_TransportErrorDoesNotLeakToken(t *testing.T) {
	const token = "SECRETTOKEN123"
	n := NewNotifier(token, "12345")
	n.apiBase = "http://127.0.0.1:1"
	n.maxAttempts = 1

	err := n.Send(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error for unreachable address")
	}
	if strings.Contains(err.Error(), token) {
		t.Errorf("error leaked bot token: %v", err)
	}
}

func TestNotifier_LogicalAPIError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"ok":false,"description":"Bad Request: chat not found"}`))
	}))
	defer server.Close()

	n := NewNotifier("TESTTOKEN", "12345")
	n.apiBase = server.URL
	n.maxAttempts = 1

	err := n.Send(context.Background(), "hello")
	if err == nil {
		t.Fatal("expected error for logical API failure")
	}
	if !strings.Contains(err.Error(), "chat not found") {
		t.Errorf("expected error to contain description, got: %v", err)
	}
}
