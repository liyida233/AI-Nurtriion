package recommendation

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"

	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/modules/analytics"
)

type Provider interface {
	Generate(ctx context.Context, kind string, summary analytics.DashboardSummary, preference string) (string, error)
}

type MockProvider struct{}

func (p MockProvider) Generate(_ context.Context, kind string, summary analytics.DashboardSummary, preference string) (string, error) {
	lines := []string{
		"Weekly recommendation:",
		"- Keep this as general wellness guidance, not medical advice.",
	}

	if kind == "meal" || kind == "weekly" {
		if float64(summary.MealLogDays) < summary.Days {
			lines = append(lines, "- Review meal logging coverage before drawing conclusions about the full week.")
		} else if summary.Protein < 60*summary.Days {
			lines = append(lines, "- Review whether logged meals include a variety of protein sources.")
		}
		if summary.CalorieStatus == "surplus" {
			lines = append(lines, "- Compare the estimated calorie balance with your stated goal.")
		}
	}

	if kind == "workout" || kind == "weekly" {
		if summary.WorkoutSessions < 3 {
			lines = append(lines, "- Workout consistency can improve; schedule three short sessions before increasing intensity.")
		} else {
			lines = append(lines, "- Workout frequency is on track; progress by adding small increases in reps, sets, or weight.")
		}
	}

	if summary.WeightTrend == "increasing" && summary.CalorieBalance > 0 {
		lines = append(lines, "- Body trend and calorie balance both point upward; check whether this matches your current goal.")
	}
	if summary.ActiveGoals == 0 {
		lines = append(lines, "- Add one SMART goal so future recommendations can be more targeted.")
	}
	switch preference {
	case "too_difficult":
		lines = append(lines, "- Start with one manageable change and review it at your next check-in.")
	case "too_easy":
		lines = append(lines, "- Pick a measurable milestone and review it after a week of consistent logging.")
	case "not_suitable":
		lines = append(lines, "- Choose a different routine or meal option that fits your preferences and schedule.")
	}

	return strings.Join(lines, "\n"), nil
}

type OpenAICompatibleProvider struct {
	apiKey  string
	baseURL string
	model   string
	client  *http.Client
}

func NewProvider(cfg config.Config) Provider {
	if cfg.AIProvider == "openai_compatible" || cfg.AIProvider == "openai" {
		return OpenAICompatibleProvider{
			apiKey:  cfg.AIAPIKey,
			baseURL: strings.TrimRight(cfg.AIBaseURL, "/"),
			model:   cfg.AIModel,
			client:  &http.Client{Timeout: 25 * time.Second},
		}
	}
	return MockProvider{}
}

func (p OpenAICompatibleProvider) Generate(ctx context.Context, kind string, summary analytics.DashboardSummary, preference string) (string, error) {
	if p.apiKey == "" {
		return "", errors.New("AI_API_KEY is required for openai_compatible provider")
	}

	prompt, err := buildPrompt(kind, summary, preference)
	if err != nil {
		return "", err
	}

	payload := chatCompletionRequest{
		Model: p.model,
		Messages: []chatMessage{
			{
				Role:    "system",
				Content: "Use only supplied indicators for general wellness guidance. Do not invent measurements or infer a calorie balance when meal coverage is incomplete. Avoid diagnosis, treatment, calorie prescriptions, and unsafe training advice.",
			},
			{
				Role:    "user",
				Content: prompt,
			},
		},
		Temperature: 0.4,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.baseURL+"/chat/completions", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+p.apiKey)

	resp, err := p.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", errors.New("AI provider returned non-success status")
	}

	var decoded chatCompletionResponse
	if err := json.NewDecoder(io.LimitReader(resp.Body, 256<<10)).Decode(&decoded); err != nil {
		return "", err
	}
	if len(decoded.Choices) == 0 {
		return "", errors.New("AI provider returned no choices")
	}
	content := strings.TrimSpace(decoded.Choices[0].Message.Content)
	var output struct {
		Suggestions []string `json:"suggestions"`
	}
	if err := json.Unmarshal([]byte(content), &output); err != nil || len(output.Suggestions) < 1 || len(output.Suggestions) > 5 {
		return "", errInvalidOutput
	}
	for i, item := range output.Suggestions {
		item = strings.TrimSpace(item)
		if item == "" || len(item) > 500 {
			return "", errInvalidOutput
		}
		output.Suggestions[i] = "- " + item
	}
	return strings.Join(output.Suggestions, "\n"), nil
}

func buildPrompt(kind string, summary analytics.DashboardSummary, preference string) (string, error) {
	payload, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return "", err
	}
	return "Recommendation type: " + kind + "\nPrevious suitability: " + preference +
		"\nUser analytics JSON:\n" + string(payload) +
		"\nAdapt the difficulty or approach to the previous suitability. Return only a JSON object with a suggestions array containing 1-5 concise strings.", nil
}

type chatCompletionRequest struct {
	Model       string        `json:"model"`
	Messages    []chatMessage `json:"messages"`
	Temperature float64       `json:"temperature"`
}

type chatMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type chatCompletionResponse struct {
	Choices []struct {
		Message chatMessage `json:"message"`
	} `json:"choices"`
}
