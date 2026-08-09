package source

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/egorovli/octopus/internal/model"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(request *http.Request) (*http.Response, error) {
	return f(request)
}

func TestClientFetchesAndClassifiesPayload(t *testing.T) {
	t.Parallel()

	httpClient := clientWithResponse(t, http.StatusOK,
		`[{"name":"GOS Suchy Las","serviceGroups":[{"serviceGroup":"BASEN","peopleCount":12},{"serviceGroup":"SAUNA","peopleCount":3}]}]`,
		nil,
		func(request *http.Request) {
			if request.Method != http.MethodGet {
				t.Errorf("method = %s", request.Method)
			}
			if request.Header.Get("Accept") != "application/json" {
				t.Errorf("Accept = %q", request.Header.Get("Accept"))
			}
			if request.Header.Get("User-Agent") != "test-agent" {
				t.Errorf("User-Agent = %q", request.Header.Get("User-Agent"))
			}
		},
	)

	client := NewClient("https://example.test/counts", "test-agent", "GOS Suchy Las", "BASEN", httpClient)
	result := client.Fetch(context.Background())
	if result.Outcome != model.OutcomeOK || result.HTTPStatus != http.StatusOK || len(result.Counts) != 2 {
		t.Fatalf("Fetch() = %+v", result)
	}
}

func TestClientClassifiesMissingGroup(t *testing.T) {
	t.Parallel()

	httpClient := clientWithResponse(t, http.StatusOK,
		`[{"name":"GOS Suchy Las","serviceGroups":[]}]`, nil, nil)
	result := NewClient("https://example.test/counts", "test", "GOS Suchy Las", "BASEN", httpClient).Fetch(context.Background())
	if result.Outcome != model.OutcomeMissingGroup || len(result.RawJSON) == 0 {
		t.Fatalf("Fetch() = %+v", result)
	}
}

func TestClientClassifiesInvalidJSONAndRetainsRawBody(t *testing.T) {
	t.Parallel()

	httpClient := clientWithResponse(t, http.StatusOK, `not-json`, nil, nil)
	result := NewClient("https://example.test/counts", "test", "x", "y", httpClient).Fetch(context.Background())
	if result.Outcome != model.OutcomeParseError || string(result.RawJSON) != "not-json" {
		t.Fatalf("Fetch() = %+v", result)
	}
}

func TestClientHandlesHTTPErrorAndRetryAfter(t *testing.T) {
	t.Parallel()

	headers := make(http.Header)
	headers.Set("Retry-After", "120")
	httpClient := clientWithResponse(t, http.StatusServiceUnavailable, "", headers, nil)
	result := NewClient("https://example.test/counts", "test", "x", "y", httpClient).Fetch(context.Background())
	if result.Outcome != model.OutcomeHTTPError || result.HTTPStatus != http.StatusServiceUnavailable {
		t.Fatalf("Fetch() = %+v", result)
	}
	if result.RetryAfter != 2*time.Minute {
		t.Fatalf("RetryAfter = %s", result.RetryAfter)
	}
}

func TestClientHandlesTimeout(t *testing.T) {
	t.Parallel()

	httpClient := &http.Client{
		Timeout: 10 * time.Millisecond,
		Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
			<-request.Context().Done()
			return nil, request.Context().Err()
		}),
	}
	result := NewClient("https://example.test/counts", "test", "x", "y", httpClient).Fetch(context.Background())
	if result.Outcome != model.OutcomeTimeout {
		t.Fatalf("Fetch() outcome = %q, error = %q", result.Outcome, result.Error)
	}
}

func TestClientRejectsOversizedResponse(t *testing.T) {
	t.Parallel()

	httpClient := clientWithResponse(t, http.StatusOK, strings.Repeat("x", maxResponseBytes+1), nil, nil)
	result := NewClient("https://example.test/counts", "test", "x", "y", httpClient).Fetch(context.Background())
	if result.Outcome != model.OutcomeParseError || !strings.Contains(result.Error, "exceeds") {
		t.Fatalf("Fetch() = %+v", result)
	}
}

func clientWithResponse(
	t *testing.T,
	status int,
	body string,
	headers http.Header,
	inspect func(*http.Request),
) *http.Client {
	t.Helper()
	return &http.Client{Transport: roundTripFunc(func(request *http.Request) (*http.Response, error) {
		if inspect != nil {
			inspect(request)
		}
		return &http.Response{
			StatusCode: status,
			Header:     headers,
			Body:       io.NopCloser(strings.NewReader(body)),
			Request:    request,
		}, nil
	})}
}
