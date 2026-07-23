package main

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Result int

const (
	Success Result = iota
	RateLimited
	Failure
)

func (r Result) String() string {
	switch r {
	case Success:
		return "success"
	case RateLimited:
		return "rate_limited"
	case Failure:
		return "failure"
	default:
		return "unknown"
	}
}

type Checker struct {
	url    string
	client *http.Client
}

func NewChecker(url string, timeout time.Duration) *Checker {
	return &Checker{
		url:    url,
		client: &http.Client{Timeout: timeout},
	}
}

type healthBody struct {
	Status string `json:"status"`
}

func (c *Checker) Check(ctx context.Context) (Result, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return Failure, fmt.Errorf("build request: %w", err)
	}

	resp, err := c.client.Do(req)
	if err != nil {
		return Failure, err
	}
	defer resp.Body.Close()

	switch resp.StatusCode {
	case http.StatusOK:
		var body healthBody
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			return Failure, fmt.Errorf("decode body: %w", err)
		}
		if body.Status != "ok" {
			return Failure, fmt.Errorf("unexpected status field: %q", body.Status)
		}
		return Success, nil
	case http.StatusTooManyRequests:
		return RateLimited, nil
	default:
		return Failure, fmt.Errorf("unexpected status code: %d", resp.StatusCode)
	}
}
