package main

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestChecker_Success(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"ok"}`))
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != Success {
		t.Errorf("expected Success, got %v", result)
	}
}

func TestChecker_RateLimited(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusTooManyRequests)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if result != RateLimited {
		t.Errorf("expected RateLimited, got %v", result)
	}
}

func TestChecker_ServerError(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected error for 500 response")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_Timeout(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		w.WriteHeader(http.StatusOK)
	}))
	defer server.Close()

	checker := NewChecker(server.URL, 10*time.Millisecond)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected timeout error")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_ConnectionRefused(t *testing.T) {
	checker := NewChecker("http://127.0.0.1:1", time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected connection error")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}

func TestChecker_UnexpectedBody(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"degraded"}`))
	}))
	defer server.Close()

	checker := NewChecker(server.URL, time.Second)
	result, err := checker.Check(context.Background())
	if err == nil {
		t.Fatal("expected error for unexpected status field")
	}
	if result != Failure {
		t.Errorf("expected Failure, got %v", result)
	}
}
