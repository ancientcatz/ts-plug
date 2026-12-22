package plug

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"time"
)

type readiness struct {
	endpoint        string
	period, timeout time.Duration
}

func (r readiness) validate() error {
	if r.period <= 0 || r.timeout < 0 {
		return errors.New("readiness checks need a positive period and a nonnegative timeout")
	}
	if r.endpoint != "" {
		u, err := url.Parse(r.endpoint)
		if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("--wait-for-upstream requires an HTTP or HTTPS URL")
		}
	}
	return nil
}

func (r readiness) wait(ctx context.Context) error {
	if r.endpoint == "" {
		return nil
	}
	if r.timeout > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, r.timeout)
		defer cancel()
	}
	client := http.Client{Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	defer client.CloseIdleConnections()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, r.endpoint, nil)
	if err != nil {
		return err
	}
	for {
		resp, err := client.Do(req)
		if err == nil {
			resp.Body.Close()
			if resp.StatusCode/100 == 2 {
				return nil
			}
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("waiting for upstream: %w", ctx.Err())
		case <-time.After(r.period):
		}
	}
}
