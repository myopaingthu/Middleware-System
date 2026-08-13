// Package hisclient talks to the hospital information systems the middleware sits in
// front of.
package hisclient

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/url"
	"time"

	"github.com/myopaingthu/hospital-middleware/internal/config"
	"github.com/myopaingthu/hospital-middleware/internal/domain"
)

// maxResponseBytes caps how much an upstream can make us buffer; a hospital system
// having a bad day should not be able to exhaust our memory.
const maxResponseBytes int64 = 1 << 20

// Client fetches patients from the hospital information systems declared in config.
//
// Only the base URLs from configuration are ever dialled: the caller supplies a
// hospital code, never a URL, so no request can be redirected to an arbitrary host.
type Client struct {
	httpClient *http.Client
	baseURLs   map[string]string
	maxRetries int
	baseDelay  time.Duration
}

// Option customises a Client.
type Option func(*Client)

// WithHTTPClient replaces the underlying HTTP client, mainly for tests.
func WithHTTPClient(httpClient *http.Client) Option {
	return func(c *Client) { c.httpClient = httpClient }
}

// WithBaseDelay sets the first retry delay.
func WithBaseDelay(delay time.Duration) Option {
	return func(c *Client) { c.baseDelay = delay }
}

// New builds a Client from configuration.
func New(cfg config.HIS, opts ...Option) *Client {
	baseURLs := make(map[string]string, len(cfg.BaseURLs))
	maps.Copy(baseURLs, cfg.BaseURLs)

	client := &Client{
		httpClient: &http.Client{
			Timeout: cfg.Timeout,
			Transport: &http.Transport{
				MaxIdleConns:        50,
				MaxIdleConnsPerHost: 10,
				IdleConnTimeout:     90 * time.Second,
				TLSHandshakeTimeout: 5 * time.Second,
			},
		},
		baseURLs:   baseURLs,
		maxRetries: cfg.MaxRetries,
		baseDelay:  100 * time.Millisecond,
	}

	for _, opt := range opts {
		opt(client)
	}

	return client
}

// Supports reports whether the hospital has an information system configured.
func (c *Client) Supports(hospitalCode string) bool {
	_, ok := c.baseURLs[hospitalCode]

	return ok
}

// FetchPatient retrieves a patient from the hospital's information system by national
// id or passport id. Transient upstream failures are retried; a missing patient is not.
func (c *Client) FetchPatient(ctx context.Context, hospitalCode, id string) (domain.HISPatient, error) {
	baseURL, ok := c.baseURLs[hospitalCode]
	if !ok {
		return domain.HISPatient{}, fmt.Errorf("%w: %s", domain.ErrHISNotConfigured, hospitalCode)
	}

	endpoint := baseURL + "/patient/search/" + url.PathEscape(id)

	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		if attempt > 0 {
			if err := sleep(ctx, c.baseDelay<<(attempt-1)); err != nil {
				return domain.HISPatient{}, err
			}
		}

		patient, err := c.fetch(ctx, endpoint)
		if err == nil {
			return patient, nil
		}

		if !isRetryable(err) {
			return domain.HISPatient{}, err
		}

		lastErr = err
	}

	return domain.HISPatient{}, lastErr
}

func (c *Client) fetch(ctx context.Context, endpoint string) (domain.HISPatient, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return domain.HISPatient{}, fmt.Errorf("hisclient: building request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return domain.HISPatient{}, fmt.Errorf("hisclient: request cancelled: %w", ctxErr)
		}

		return domain.HISPatient{}, fmt.Errorf("%w: %w", domain.ErrHISUnavailable, err)
	}
	defer resp.Body.Close() //nolint:errcheck // response body close error is not actionable

	switch {
	case resp.StatusCode == http.StatusNotFound:
		return domain.HISPatient{}, domain.ErrPatientNotFound
	case resp.StatusCode >= http.StatusInternalServerError:
		return domain.HISPatient{}, fmt.Errorf("%w: upstream status %d", domain.ErrHISUnavailable, resp.StatusCode)
	case resp.StatusCode != http.StatusOK:
		return domain.HISPatient{}, fmt.Errorf("%w: upstream status %d", domain.ErrHISBadResponse, resp.StatusCode)
	}

	var patient domain.HISPatient

	decoder := json.NewDecoder(io.LimitReader(resp.Body, maxResponseBytes))
	if err := decoder.Decode(&patient); err != nil {
		return domain.HISPatient{}, fmt.Errorf("%w: decoding body: %w", domain.ErrHISBadResponse, err)
	}

	return patient, nil
}

// isRetryable reports whether another attempt could plausibly succeed. Only upstream
// unavailability qualifies: a 404 or a malformed body will not change on a retry.
func isRetryable(err error) bool {
	if errors.Is(err, context.Canceled) || errors.Is(err, context.DeadlineExceeded) {
		return false
	}

	var netErr net.Error
	if errors.As(err, &netErr) && netErr.Timeout() {
		return true
	}

	return errors.Is(err, domain.ErrHISUnavailable)
}

func sleep(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()

	select {
	case <-ctx.Done():
		return fmt.Errorf("hisclient: waiting to retry: %w", ctx.Err())
	case <-timer.C:
		return nil
	}
}
