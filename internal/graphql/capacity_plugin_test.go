package graphql

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/WeBuildAgents/commercespine-claude-plugin/internal/config"
)

// No request ever leaves the test process, including the authentication control.
type simulatedCapacityResponse struct {
	status int
	body   string
	calls  int
}

func (s *simulatedCapacityResponse) RoundTrip(req *http.Request) (*http.Response, error) {
	s.calls++
	return &http.Response{StatusCode: s.status, Header: http.Header{}, Request: req,
		Body: io.NopCloser(strings.NewReader(s.body))}, nil
}

func TestCapacityResponses(t *testing.T) {
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	file, err := os.ReadFile("responses.json")
	if err != nil {
		t.Fatal(err)
	}
	var responses map[string]json.RawMessage
	if err := json.Unmarshal(file, &responses); err != nil {
		t.Fatal(err)
	}
	if _, err := config.WriteCredentials(config.Credentials{Token: "synthetic-no-access"}); err != nil {
		t.Fatal(err)
	}
	original := http.DefaultTransport
	t.Cleanup(func() { http.DefaultTransport = original })
	for _, tc := range []struct {
		key    string
		status int
	}{
		{"auth", 401}, {"blocked", 200}, {"flat", 403}, {"grace", 200},
	} {
		t.Run(tc.key, func(t *testing.T) {
			mock := &simulatedCapacityResponse{status: tc.status, body: string(responses[tc.key])}
			http.DefaultTransport = mock
			data, err := Execute(`{accountBriefing(accountId:"synthetic"){accountId}}`, nil)
			if mock.calls != 1 {
				t.Fatalf("expected one call, got %d", mock.calls)
			}
			var auth *AuthError
			var request *RequestError
			isAuth := errors.As(err, &auth)
			if tc.key == "auth" {
				if !isAuth {
					t.Fatal("401 did not request authentication")
				}
				return
			}
			if isAuth {
				t.Fatal("capacity denial was classified as an authentication failure")
			}
			if tc.key == "grace" {
				if err != nil || !strings.Contains(string(data), "capacityWarnings") {
					t.Error("missing grace warning")
				}
				return
			}
			if !errors.As(err, &request) {
				t.Fatalf("expected a business error, got %T", err)
			}
			details, _ := json.Marshal(request.Details)
			visible := fmt.Sprint(err) + string(details)
			for _, field := range []string{"ACCOUNT_CAPACITY_BLOCKED", "/settings/billing"} {
				if !strings.Contains(visible, field) {
					t.Errorf("missing %s", field)
				}
			}
		})
	}
}
