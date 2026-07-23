package main

import (
	"context"
	"fmt"
	"log"
	"time"
)

type state int

const (
	stateUnknown state = iota
	stateUp
	stateDown
)

type HealthChecker interface {
	Check(ctx context.Context) (Result, error)
}

type AlertSender interface {
	Send(ctx context.Context, text string) error
}

type Monitor struct {
	checker   HealthChecker
	notifier  AlertSender
	threshold int
	now       func() time.Time

	state            state
	consecutiveFails int
	downSince        time.Time
}

func NewMonitor(checker HealthChecker, notifier AlertSender, threshold int) *Monitor {
	return &Monitor{
		checker:   checker,
		notifier:  notifier,
		threshold: threshold,
		now:       time.Now,
		state:     stateUnknown,
	}
}

func (m *Monitor) Tick(ctx context.Context) {
	result, err := m.checker.Check(ctx)
	if err != nil {
		log.Printf("health check error: %v", err)
	}

	switch result {
	case Success, RateLimited:
		m.consecutiveFails = 0
		switch m.state {
		case stateUnknown:
			m.state = stateUp
		case stateDown:
			downFor := m.now().Sub(m.downSince).Round(time.Second)
			m.state = stateUp
			m.alert(ctx, fmt.Sprintf(
				"KOWAJA backend is back UP at %s (was down for %s)",
				m.now().Format(time.RFC3339), downFor,
			))
		}
	case Failure:
		m.consecutiveFails++
		if m.state != stateDown && m.consecutiveFails >= m.threshold {
			m.downSince = m.now()
			m.state = stateDown
			m.alert(ctx, fmt.Sprintf(
				"KOWAJA backend is DOWN as of %s (%d consecutive failed checks)",
				m.now().Format(time.RFC3339), m.consecutiveFails,
			))
		}
	}
}

func (m *Monitor) alert(ctx context.Context, text string) {
	if err := m.notifier.Send(ctx, text); err != nil {
		log.Printf("failed to send telegram alert: %v", err)
	}
}
