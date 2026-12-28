package server

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/database"
	"ai-nutrition/backend/internal/models"
	"ai-nutrition/backend/internal/modules/analytics"
	"ai-nutrition/backend/internal/modules/report"
	"github.com/alicebob/miniredis/v2"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/driver/mysql"
	"gorm.io/gorm"
)

func TestFitnessWorkflow(t *testing.T) {
	dsn := os.Getenv("FYP_TEST_MYSQL_DSN")
	if dsn == "" {
		t.Skip("set FYP_TEST_MYSQL_DSN to a dedicated MySQL test database")
	}
	db, err := gorm.Open(mysql.Open(dsn), &gorm.Config{})
	if err != nil {
		t.Fatal(err)
	}
	sqlDB, err := db.DB()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = sqlDB.Close() })
	t.Chdir(t.TempDir())
	if err := database.Migrate(db); err != nil {
		t.Fatal(err)
	}
	if err := database.Seed(db); err != nil {
		t.Fatal(err)
	}

	cache := miniredis.RunT(t)
	redisClient := redis.NewClient(&redis.Options{Addr: cache.Addr()})
	t.Cleanup(func() { _ = redisClient.Close() })
	router := New(config.Config{JWTSecret: "integration-test-secret", AIProvider: "mock", AIRateLimitPerHour: 2}, db, redisClient)
	call := func(method, path, token string, body any, expected int) *httptest.ResponseRecorder {
		t.Helper()
		var input io.Reader
		if body != nil {
			payload, err := json.Marshal(body)
			if err != nil {
				t.Fatal(err)
			}
			input = bytes.NewReader(payload)
		}
		req := httptest.NewRequest(method, "/api"+path, input)
		if input != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		response := httptest.NewRecorder()
		router.ServeHTTP(response, req)
		if response.Code != expected {
			t.Fatalf("%s %s: received %d, want %d: %s", method, path, response.Code, expected, response.Body)
		}
		return response
	}
	register := func() (string, string, map[string]string) {
		credentials := map[string]string{"name": "Test participant", "email": uuid.NewString() + "@example.test", "password": "test-password-123"}
		response := call(http.MethodPost, "/auth/register", "", credentials, http.StatusCreated)
		data := decodeData[struct {
			Token string      `json:"token"`
			User  models.User `json:"user"`
		}](t, response)
		return data.Token, data.User.ID, credentials
	}
	owner, ownerID, credentials := register()
	other, _, _ := register()
	call(http.MethodGet, "/admin/users", other, nil, http.StatusForbidden)
	call(http.MethodPut, "/profile", owner, map[string]any{
		"age": 25, "gender": "female", "heightCm": 170, "weightKg": 70, "activityLevel": "light", "primaryGoal": "consistency",
	}, http.StatusOK)
	summary := func() analytics.DashboardSummary {
		return decodeData[analytics.DashboardSummary](t, call(http.MethodGet, "/dashboard/summary", owner, nil, http.StatusOK))
	}
	if got := summary(); got.TrainingVolume != 0 || got.CalorieStatus != "insufficient_meal_coverage" {
		t.Fatalf("unexpected empty baseline: %+v", got)
	}
	exercises := decodeData[[]models.Exercise](t, call(http.MethodGet, "/workouts/exercises", owner, nil, http.StatusOK))
	today := time.Now().Format("2006-01-02")
	entry := map[string]any{"exerciseId": exercises[0].ID, "sets": 0, "reps": 10, "weightKg": 40}
	workout := map[string]any{"workoutDate": today, "category": "strength", "durationMin": 20, "entries": []any{entry}}
	call(http.MethodPost, "/workouts", owner, workout, http.StatusBadRequest)
	entry["sets"] = 3
	saved := decodeData[struct {
		Session models.WorkoutSession `json:"session"`
	}](t, call(http.MethodPost, "/workouts", owner, workout, http.StatusCreated))
	if saved.Session.ID == "" {
		records := decodeData[[]models.WorkoutSession](t, call(http.MethodGet, "/workouts", owner, nil, http.StatusOK))
		saved.Session = records[0]
	}
	call(http.MethodDelete, "/workouts/"+saved.Session.ID, other, nil, http.StatusNotFound)
	if got := summary(); got.TrainingVolume != 1200 || got.EstimatedWorkoutCount != 1 || got.EstimatedWorkoutKcal <= 0 {
		t.Fatalf("weekly cache did not refresh: got %.0f", got.TrainingVolume)
	}
	foods := decodeData[[]models.FoodItem](t, call(http.MethodGet, "/nutrition/foods", owner, nil, http.StatusOK))
	firstMeal := decodeData[struct {
		Meal models.MealLog `json:"meal"`
	}](t, call(http.MethodPost, "/nutrition/meals", owner, map[string]any{
		"foodItemId": foods[0].ID, "mealType": "lunch", "quantity": 2, "mealTime": time.Now().Format(time.RFC3339),
	}, http.StatusCreated))
	if got := summary(); got.CaloriesIn != foods[0].Calories*2 || got.MealLogDays != 1 || got.CalorieStatus != "insufficient_meal_coverage" {
		t.Fatalf("unexpected incomplete nutrition summary: %+v", got)
	}
	tmpl := decodeData[models.MealTemplate](t, call(http.MethodPost, "/nutrition/templates", owner,
		map[string]any{"name": "Typical lunch", "mealIds": []string{firstMeal.Meal.ID}}, http.StatusCreated))
	replay := map[string]string{"mealTime": time.Now().Format(time.RFC3339)}
	call(http.MethodPost, "/nutrition/templates/"+tmpl.ID+"/log", other, replay, http.StatusNotFound)
	copies := decodeData[[]models.MealLog](t, call(http.MethodPost, "/nutrition/templates/"+tmpl.ID+"/log", owner, replay, http.StatusCreated))
	if len(copies) != 1 || copies[0].TotalCalories != firstMeal.Meal.TotalCalories || copies[0].ID == firstMeal.Meal.ID {
		t.Fatalf("template did not reproduce the logged meal: %+v", copies)
	}
	call(http.MethodDelete, "/nutrition/meals/"+copies[0].ID, owner, nil, http.StatusOK)

	weights := make([]models.BodyRecord, 31)
	for i := range weights {
		weights[i] = models.BodyRecord{ID: uuid.NewString(), UserID: ownerID, RecordDate: time.Now().AddDate(0, 0, i-31), WeightKg: 100 - float64(i)}
	}
	if err := db.Create(&weights).Error; err != nil {
		t.Fatal(err)
	}
	call(http.MethodPost, "/body-records", owner, map[string]any{"recordDate": today, "weightKg": 72}, http.StatusCreated)
	if got := summary(); got.LatestWeightKg != 72 {
		t.Fatalf("newest weight lost after 30 records: %.1f", got.LatestWeightKg)
	}
	goalInput := map[string]any{
		"goalType": "workout_frequency", "targetMetric": "sessions_per_week", "targetValue": 3,
		"deadline": time.Now().AddDate(0, 0, 30).Format("2006-01-02"), "priority": "high",
	}
	goal := decodeData[models.Goal](t, call(http.MethodPost, "/goals", owner, goalInput, http.StatusCreated))
	call(http.MethodPatch, "/goals/"+goal.ID+"/milestones/"+goal.Milestones[0].ID, owner, map[string]bool{"completed": true}, http.StatusOK)
	goalInput["priority"] = "low"
	updated := decodeData[models.Goal](t, call(http.MethodPut, "/goals/"+goal.ID, owner, goalInput, http.StatusOK))
	if updated.Priority != "low" || !updated.Milestones[0].Completed {
		t.Fatalf("goal edit lost milestone progress: %+v", updated)
	}
	goalInput["priority"] = "high"
	goalInput["milestones"] = []map[string]any{{"title": "Invalid", "targetValue": 0, "dueDate": today}}
	call(http.MethodPut, "/goals/"+goal.ID, owner, goalInput, http.StatusUnprocessableEntity)
	call(http.MethodDelete, "/goals/"+goal.ID, other, nil, http.StatusNotFound)
	unchanged := decodeData[models.Goal](t, call(http.MethodGet, "/goals/"+goal.ID, owner, nil, http.StatusOK))
	if unchanged.Priority != "low" || len(unchanged.Milestones) != 3 || !unchanged.Milestones[0].Completed {
		t.Fatalf("failed goal edit changed data: %+v", unchanged)
	}
	if got := summary(); len(got.GoalProgress) != 1 || got.GoalProgress[0].Actual == nil ||
		*got.GoalProgress[0].Actual != 1 || got.GoalProgress[0].Target != 3 || len(got.DailyTrend) != 7 {
		t.Fatalf("unexpected goal or daily trend: %+v", got)
	}
	if got := summary(); got.PreviousPeriod == nil || !got.PreviousPeriod.EndDate.Before(got.StartDate) ||
		got.PreviousPeriod.StartDate.Year() < 2000 {
		t.Fatalf("invalid previous comparison period: %+v", got.PreviousPeriod)
	}

	request := map[string]string{"type": "weekly"}
	rec := decodeData[models.AIRecommendation](t, call(http.MethodPost, "/recommendations/generate", owner, request, http.StatusCreated))
	call(http.MethodPost, "/recommendations/"+rec.ID+"/feedback", owner, map[string]string{"rating": "useful", "suitability": "too_difficult"}, http.StatusCreated)
	call(http.MethodDelete, "/recommendations/"+rec.ID, other, nil, http.StatusNotFound)
	adjusted := decodeData[models.AIRecommendation](t, call(http.MethodPost, "/recommendations/generate", owner, request, http.StatusCreated))
	if !strings.Contains(adjusted.PromptContext, "too_difficult") || !strings.Contains(adjusted.Content, "one manageable change") {
		t.Fatalf("saved feedback was not applied: %+v", adjusted)
	}
	call(http.MethodPost, "/recommendations/generate", owner, request, http.StatusTooManyRequests)

	call(http.MethodPost, "/reports/generate", owner, map[string]string{"periodType": "custom"}, http.StatusBadRequest)
	generated := decodeData[struct {
		Report  models.ProgressReport      `json:"report"`
		Metrics analytics.DashboardSummary `json:"metrics"`
	}](t, call(http.MethodPost, "/reports/generate", owner, map[string]string{"periodType": "weekly"}, http.StatusCreated))
	if generated.Metrics.TrainingVolume != 1200 || !strings.Contains(generated.Report.Summary, "1 of 7 days") {
		t.Fatalf("report does not match the dashboard: %+v", generated)
	}
	pdfPath := generated.Report.FileURL[len("/api"):] + "?format=pdf"
	call(http.MethodGet, pdfPath, other, nil, http.StatusNotFound)
	pdf := call(http.MethodGet, pdfPath, owner, nil, http.StatusOK)
	if pdf.Header().Get("Content-Type") != "application/pdf" || !bytes.HasPrefix(pdf.Body.Bytes(), []byte("%PDF-")) {
		t.Fatal("download did not return a PDF")
	}
	if target := os.Getenv("FYP_TEST_PDF_OUTPUT"); target != "" && filepath.IsAbs(target) {
		if err := os.WriteFile(target, pdf.Body.Bytes(), 0600); err != nil {
			t.Fatal(err)
		}
	}
	call(http.MethodGet, generated.Report.FileURL[len("/api"):], owner, nil, http.StatusOK)
	legacyID := uuid.NewString()
	legacy := models.ProgressReport{ID: legacyID, UserID: ownerID, PeriodType: "daily",
		GeneratedAt: time.Now(), Summary: "Existing report", FileURL: "/api/reports/" + legacyID + "/download"}
	if err := db.Create(&legacy).Error; err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join("storage", "reports"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join("storage", "reports", legacyID+".html"), []byte("<h1>Existing report</h1>"), 0600); err != nil {
		t.Fatal(err)
	}
	legacyDownload := call(http.MethodGet, legacy.FileURL[len("/api"):], owner, nil, http.StatusOK)
	if !strings.Contains(legacyDownload.Body.String(), "Existing report") {
		t.Fatal("legacy HTML report was not served")
	}
	call(http.MethodDelete, "/reports/"+legacyID, owner, nil, http.StatusOK)
	schedules := map[string]bool{"weekly": true, "monthly": true}
	call(http.MethodPut, "/reports/schedule", owner, schedules, http.StatusOK)
	call(http.MethodPut, "/reports/schedule", owner, schedules, http.StatusOK)
	otherSchedule := decodeData[models.ReportSchedule](t, call(http.MethodGet, "/reports/schedule", other, nil, http.StatusOK))
	if otherSchedule.Weekly || otherSchedule.Monthly {
		t.Fatal("report schedule leaked to another user")
	}
	processSchedule := func() {
		t.Helper()
		service := report.NewService(db)
		if err := service.GenerateScheduled(t.Context(), time.Now()); err != nil {
			t.Fatal(err)
		}
	}
	processSchedule()
	processSchedule()
	allReports := decodeData[[]models.ProgressReport](t, call(http.MethodGet, "/reports", owner, nil, http.StatusOK))
	if len(allReports) != 3 {
		t.Fatalf("expected one manual report plus one report per schedule, got %d", len(allReports))
	}
	for _, item := range allReports {
		if item.ID == generated.Report.ID {
			continue
		}
		call(http.MethodDelete, "/reports/"+item.ID, owner, nil, http.StatusOK)
		call(http.MethodGet, "/reports/"+item.ID, owner, nil, http.StatusNotFound)
		break
	}
	processSchedule()
	allReports = decodeData[[]models.ProgressReport](t, call(http.MethodGet, "/reports", owner, nil, http.StatusOK))
	if len(allReports) != 2 {
		t.Fatalf("deleted period was regenerated: %d reports", len(allReports))
	}
	call(http.MethodPost, "/auth/logout", owner, nil, http.StatusOK)
	call(http.MethodGet, "/auth/me", owner, nil, http.StatusUnauthorized)
	credentials["name"] = ""
	login := func() string {
		return decodeData[struct {
			Token string `json:"token"`
		}](t, call(http.MethodPost, "/auth/login", "", credentials, http.StatusOK)).Token
	}
	ownerLoggedIn := login()
	call(http.MethodGet, "/auth/me", owner, nil, http.StatusUnauthorized)

	remote := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		request, err := io.ReadAll(r.Body)
		if err != nil || r.URL.Path != "/chat/completions" || !bytes.Contains(request, []byte("goalProgress")) {
			t.Error("report provider request did not include structured goal metrics")
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"choices": []any{map[string]any{
			"message": map[string]string{"content": `{"suggestions":["Review your recorded training volume alongside your goal."]}`},
		}}})
	}))
	defer remote.Close()
	router = New(config.Config{JWTSecret: "integration-test-secret", AIProvider: "openai_compatible", AIAPIKey: "test-only", AIBaseURL: remote.URL, AIModel: "test-model"}, db, redisClient)
	reportWithAI := decodeData[struct {
		Report models.ProgressReport `json:"report"`
	}](t,
		call(http.MethodPost, "/reports/generate", ownerLoggedIn, map[string]any{"periodType": "weekly", "includeAi": true}, http.StatusCreated))
	if !strings.Contains(reportWithAI.Report.Summary, "AI commentary\n- Review your recorded training volume") {
		t.Fatal("validated report commentary was not saved")
	}
	remote.Close()
	offlineReport := decodeData[struct {
		Report models.ProgressReport `json:"report"`
	}](t,
		call(http.MethodPost, "/reports/generate", ownerLoggedIn, map[string]any{"periodType": "weekly", "includeAi": true}, http.StatusCreated))
	if !strings.Contains(offlineReport.Report.Summary, "AI commentary unavailable") ||
		!strings.Contains(offlineReport.Report.Summary, "1200 kg") {
		t.Fatal("provider failure did not preserve the calculated report")
	}
}

func decodeData[T any](t *testing.T, response *httptest.ResponseRecorder) T {
	t.Helper()
	var envelope struct {
		Data T `json:"data"`
	}
	if err := json.Unmarshal(response.Body.Bytes(), &envelope); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	return envelope.Data
}
