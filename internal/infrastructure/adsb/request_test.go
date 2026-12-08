package adsb

import (
	"bytes"
	"errors"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"testing"
)

var errConnectionRefused = errors.New("connection refused")

func TestRequestAircraftEdgeAndErrorCases(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name      string
		transport roundTripFunc
		wantLen   int
		wantLog   string
	}{
		{
			name: "empty aircraft array returns empty slice without error",
			transport: func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, "application/json", `{"aircraft":[]}`), nil
			},
			wantLen: 0,
			wantLog: "",
		},
		{
			name: "non-200 status logs ErrNonOkResponse",
			transport: func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusBadGateway, "application/json", `{}`), nil
			},
			wantLen: 0,
			wantLog: ErrNonOkResponse.Error(),
		},
		{
			name: "empty body logs ErrEmptyResponseBody",
			transport: func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, "application/json", ""), nil
			},
			wantLen: 0,
			wantLog: ErrEmptyResponseBody.Error(),
		},
		{
			name: "non-JSON content type logs ErrNonJSONContent",
			transport: func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, "text/html", "<html>oops</html>"), nil
			},
			wantLen: 0,
			wantLog: ErrNonJSONContent.Error(),
		},
		{
			name: "malformed JSON logs unmarshal error",
			transport: func(_ *http.Request) (*http.Response, error) {
				return jsonResponse(http.StatusOK, "application/json", "{bad-json"), nil
			},
			wantLen: 0,
			wantLog: "failed to unmarshal Json",
		},
		{
			name: "transport error logs failure",
			transport: func(_ *http.Request) (*http.Response, error) {
				return nil, errConnectionRefused
			},
			wantLen: 0,
			wantLog: errConnectionRefused.Error(),
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()

			var logBuf bytes.Buffer
			client := &http.Client{Transport: testCase.transport}
			req, err := NewAircraftRequestWithClient(
				RequestOptions{Lat: 53.55, Lon: 9.99, Radius: 100},
				client,
				&logBuf,
			)
			if err != nil {
				t.Fatalf("NewAircraftRequestWithClient() error = %v", err)
			}

			got := req.RequestAircraft()
			if len(got) != testCase.wantLen {
				t.Fatalf("len(RequestAircraft()) = %d, want %d", len(got), testCase.wantLen)
			}
			if testCase.wantLog != "" && !strings.Contains(logBuf.String(), testCase.wantLog) {
				t.Fatalf("log output %q missing expected substring %q", logBuf.String(), testCase.wantLog)
			}
		})
	}
}

func TestFlightrouteRequestCachingAndClearCache(t *testing.T) {
	t.Parallel()

	var httpCalls atomic.Int32
	client := &http.Client{
		Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) {
			httpCalls.Add(1)
			body := `{"response":{"flightroute":{"callsign":"BAW123",` +
				`"origin":{"iata_code":"LHR","name":"Heathrow"},` +
				`"destination":{"iata_code":"JFK","name":"JFK"}}}}`
			return jsonResponse(http.StatusOK, "application/json", body), nil
		}),
	}

	req, err := NewFlightrouteRequestWithClient(client, io.Discard)
	if err != nil {
		t.Fatalf("NewFlightrouteRequestWithClient() error = %v", err)
	}

	// First call fetches from web and caches result.
	routes := req.GetFlightroutes([]string{"BAW123"})
	if routes["BAW123"].Origin.IataCode != "LHR" {
		t.Fatalf("unexpected first route: %+v", routes["BAW123"])
	}
	if httpCalls.Load() != 1 {
		t.Fatalf("expected 1 HTTP call, got %d", httpCalls.Load())
	}

	// Second call is served from cache with no additional HTTP requests.
	routes2 := req.GetFlightroutes([]string{"BAW123"})
	if routes2["BAW123"].Origin.IataCode != "LHR" {
		t.Fatalf("unexpected cached route: %+v", routes2["BAW123"])
	}
	if httpCalls.Load() != 1 {
		t.Fatalf("expected cache hit with still 1 HTTP call, got %d", httpCalls.Load())
	}

	// After ClearFlightrouteCache, another lookup hits the web again.
	req.ClearFlightrouteCache()
	_ = req.GetFlightroutes([]string{"BAW123"})
	if httpCalls.Load() != 2 {
		t.Fatalf("expected 2 HTTP calls after ClearFlightrouteCache, got %d", httpCalls.Load())
	}
}

func TestValidateURL(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		rawURL  string
		wantErr error
	}{
		{
			name:    "valid aircraft host",
			rawURL:  "https://opendata.adsb.fi/api/v2/lat/1/lon/2/dist/10",
			wantErr: nil,
		},
		{
			name:    "valid flightroute host",
			rawURL:  "https://api.adsbdb.com/v0/callsign/BAW123",
			wantErr: nil,
		},
		{
			name:    "insecure http rejected",
			rawURL:  "http://opendata.adsb.fi/api/v2/lat/1/lon/2/dist/10",
			wantErr: ErrInvalidURL,
		},
		{
			name:    "unauthorized host rejected",
			rawURL:  "https://example.com/v0/callsign/BAW123",
			wantErr: ErrUnauthorizedHost,
		},
	}

	for _, testCase := range tests {
		t.Run(testCase.name, func(t *testing.T) {
			t.Parallel()
			got, err := validateURL(testCase.rawURL)
			if testCase.wantErr != nil {
				if !errors.Is(err, testCase.wantErr) {
					t.Fatalf("validateURL(%q) error = %v, want %v", testCase.rawURL, err, testCase.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("validateURL(%q) unexpected error: %v", testCase.rawURL, err)
			}
			if got != testCase.rawURL {
				t.Fatalf("validateURL(%q) = %q, want %q", testCase.rawURL, got, testCase.rawURL)
			}
		})
	}
}
