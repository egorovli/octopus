package source

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/egorovli/octopus/internal/model"
)

const maxResponseBytes = 1 << 20

type Result struct {
	Outcome    model.Outcome
	HTTPStatus int
	RawJSON    []byte
	Error      string
	Counts     []model.Count
	RetryAfter time.Duration
}

type Client struct {
	endpoint       string
	userAgent      string
	targetLocation string
	targetGroup    string
	httpClient     *http.Client
}

func NewClient(endpoint, userAgent, targetLocation, targetGroup string, httpClient *http.Client) *Client {
	return &Client{
		endpoint:       endpoint,
		userAgent:      userAgent,
		targetLocation: targetLocation,
		targetGroup:    targetGroup,
		httpClient:     httpClient,
	}
}

func (c *Client) Fetch(ctx context.Context) Result {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, c.endpoint, nil)
	if err != nil {
		return Result{Outcome: model.OutcomeHTTPError, Error: fmt.Sprintf("build request: %v", err)}
	}
	request.Header.Set("Accept", "application/json")
	request.Header.Set("User-Agent", c.userAgent)

	response, err := c.httpClient.Do(request)
	if err != nil {
		outcome := model.OutcomeHTTPError
		var netError net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &netError) && netError.Timeout()) {
			outcome = model.OutcomeTimeout
		}
		return Result{Outcome: outcome, Error: err.Error()}
	}
	defer response.Body.Close()

	body, err := io.ReadAll(io.LimitReader(response.Body, maxResponseBytes+1))
	if err != nil {
		return Result{
			Outcome:    model.OutcomeHTTPError,
			HTTPStatus: response.StatusCode,
			Error:      fmt.Sprintf("read response: %v", err),
		}
	}
	if len(body) > maxResponseBytes {
		return Result{
			Outcome:    model.OutcomeParseError,
			HTTPStatus: response.StatusCode,
			Error:      fmt.Sprintf("response exceeds %d bytes", maxResponseBytes),
		}
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return Result{
			Outcome:    model.OutcomeHTTPError,
			HTTPStatus: response.StatusCode,
			Error:      fmt.Sprintf("unexpected HTTP status %d", response.StatusCode),
			RetryAfter: parseRetryAfter(response.Header.Get("Retry-After"), time.Now()),
		}
	}

	counts, targetFound, err := ParseCounts(body, c.targetLocation, c.targetGroup)
	if err != nil {
		return Result{
			Outcome:    model.OutcomeParseError,
			HTTPStatus: response.StatusCode,
			RawJSON:    body,
			Error:      err.Error(),
		}
	}
	outcome := model.OutcomeOK
	if !targetFound {
		outcome = model.OutcomeMissingGroup
	}
	return Result{
		Outcome:    outcome,
		HTTPStatus: response.StatusCode,
		RawJSON:    body,
		Counts:     counts,
	}
}

func parseRetryAfter(value string, now time.Time) time.Duration {
	value = strings.TrimSpace(value)
	if value == "" {
		return 0
	}
	if seconds, err := strconv.Atoi(value); err == nil && seconds >= 0 {
		return time.Duration(seconds) * time.Second
	}
	if date, err := http.ParseTime(value); err == nil && date.After(now) {
		return date.Sub(now)
	}
	return 0
}
