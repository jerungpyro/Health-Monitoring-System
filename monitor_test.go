package main

import (
	"context"
	"strings"
	"testing"
	"time"
)

type fakeChecker struct {
	results []Result
	i       int
}

func (f *fakeChecker) Check(ctx context.Context) (Result, error) {
	r := f.results[f.i]
	f.i++
	return r, nil
}

type fakeNotifier struct {
	messages []string
}

func (f *fakeNotifier) Send(ctx context.Context, text string) error {
	f.messages = append(f.messages, text)
	return nil
}

func TestMonitor_NoAlertOnHealthyStartup(t *testing.T) {
	checker := &fakeChecker{results: []Result{Success, Success, Success}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 3; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 0 {
		t.Fatalf("expected no alerts, got %v", notifier.messages)
	}
}

func TestMonitor_DownAfterThresholdFailures(t *testing.T) {
	results := make([]Result, 5)
	for i := range results {
		results[i] = Failure
	}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 4; i++ {
		m.Tick(context.Background())
	}
	if len(notifier.messages) != 0 {
		t.Fatalf("expected no alert before threshold, got %v", notifier.messages)
	}

	m.Tick(context.Background())
	if len(notifier.messages) != 1 {
		t.Fatalf("expected 1 alert at threshold, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[0], "DOWN") {
		t.Fatalf("expected DOWN alert, got %q", notifier.messages[0])
	}
}

func TestMonitor_CounterResetsBelowThreshold(t *testing.T) {
	checker := &fakeChecker{results: []Result{
		Failure, Failure, Failure, Failure, Success,
		Failure, Failure, Failure, Failure, Failure,
	}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 10; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 1 {
		t.Fatalf("expected exactly 1 alert (counter should reset), got %v", notifier.messages)
	}
}

func TestMonitor_RecoveryAlertAfterDown(t *testing.T) {
	results := []Result{Failure, Failure, Failure, Failure, Failure, Success}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 6; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 2 {
		t.Fatalf("expected DOWN + UP alerts, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[1], "UP") {
		t.Fatalf("expected UP alert, got %q", notifier.messages[1])
	}
}

func TestMonitor_RateLimitedCountsAsAlive(t *testing.T) {
	checker := &fakeChecker{results: []Result{
		Failure, Failure, Failure, Failure, RateLimited,
		Failure, Failure, Failure, Failure, Failure,
	}}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	for i := 0; i < 10; i++ {
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 1 {
		t.Fatalf("expected exactly 1 alert (rate-limited resets counter), got %v", notifier.messages)
	}
}

func TestMonitor_RecoveryMessageIncludesDuration(t *testing.T) {
	results := []Result{Failure, Failure, Failure, Failure, Failure, Success}
	checker := &fakeChecker{results: results}
	notifier := &fakeNotifier{}
	m := NewMonitor(checker, notifier, 5)

	start := time.Date(2026, 7, 23, 12, 0, 0, 0, time.UTC)
	tickTimes := []time.Time{
		start,
		start.Add(1 * time.Minute),
		start.Add(2 * time.Minute),
		start.Add(3 * time.Minute),
		start.Add(4 * time.Minute),
		start.Add(9 * time.Minute),
	}
	idx := 0
	m.now = func() time.Time { return tickTimes[idx] }

	for i := range tickTimes {
		idx = i
		m.Tick(context.Background())
	}

	if len(notifier.messages) != 2 {
		t.Fatalf("expected DOWN + UP alerts, got %v", notifier.messages)
	}
	if !strings.Contains(notifier.messages[1], "5m0s") {
		t.Fatalf("expected duration 5m0s in recovery message, got %q", notifier.messages[1])
	}
}
