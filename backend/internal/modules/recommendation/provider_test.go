package recommendation

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"ai-nutrition/backend/internal/modules/analytics"
)

func TestCompatibleProvider(t *testing.T) {
	cases := []struct {
		name, content string
		status        int
		wantError     bool
	}{
		{name: "structured response", status: 200, content: `{"suggestions":["Pick one manageable milestone."]}`},
		{name: "malformed response", status: 200, content: "unstructured", wantError: true},
		{name: "empty response", status: 200, content: `{"suggestions":[" " ]}`, wantError: true},
		{name: "unavailable", status: 503, wantError: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				var request chatCompletionRequest
				err := json.NewDecoder(r.Body).Decode(&request)
				if r.Method != http.MethodPost || r.URL.Path != "/chat/completions" || err != nil ||
					request.Model != "test-model" || len(request.Messages) != 2 ||
					r.Header.Get("Authorization") != "Bearer test-only" ||
					!strings.Contains(request.Messages[1].Content, "too_difficult") {
					t.Error("provider request did not match OpenAI-compatible contract")
				}
				w.WriteHeader(tc.status)
				_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{"message": chatMessage{Content: tc.content}}}})
			}))
			defer remote.Close()
			provider := OpenAICompatibleProvider{apiKey: "test-only", baseURL: remote.URL, model: "test-model", client: remote.Client()}
			result, err := provider.Generate(context.Background(), "weekly", analytics.DashboardSummary{Days: 7}, "too_difficult")
			if (err != nil) != tc.wantError {
				t.Fatalf("unexpected error: %v", err)
			}
			if !tc.wantError && result != "- Pick one manageable milestone." {
				t.Fatalf("unexpected recommendation: %s", result)
			}
		})
	}
}

func TestCompatibleProviderHonorsDeadline(t *testing.T) {
	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
	}))
	defer remote.Close()
	provider := OpenAICompatibleProvider{apiKey: "test-only", baseURL: remote.URL, model: "test-model", client: remote.Client()}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Millisecond)
	defer cancel()
	if _, err := provider.Generate(ctx, "weekly", analytics.DashboardSummary{}, ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("wanted deadline error, got %v", err)
	}
}
