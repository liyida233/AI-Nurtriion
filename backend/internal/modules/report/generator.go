package report

import (
	"fmt"
	"html"
	"io"
	"strings"

	"ai-nutrition/backend/internal/modules/analytics"
	"github.com/go-pdf/fpdf"
)

func BuildNarrativeSummary(summary analytics.DashboardSummary) string {
	lines := []string{
		fmt.Sprintf("%s progress report", title(summary.Period)),
		fmt.Sprintf("Period: %s to %s.", summary.StartDate.Format("2006-01-02"), summary.EndDate.Format("2006-01-02")),
		fmt.Sprintf("Workout sessions: %d. Total training volume: %.0f kg.", summary.WorkoutSessions, summary.TrainingVolume),
		fmt.Sprintf("Nutrition: meals logged on %d of %.0f days. Logged totals: %.0f kcal, %.0f g protein, %.0f g carbs, %.0f g fat.", summary.MealLogDays, summary.Days, summary.CaloriesIn, summary.Protein, summary.Carbohydrates, summary.Fat),
	}
	switch summary.CalorieStatus {
	case "deficit", "maintenance", "surplus":
		lines = append(lines, fmt.Sprintf("Estimated calorie balance: %.0f kcal over the period (%s).", summary.CalorieBalance, summary.CalorieStatus))
	case "profile_required":
		lines = append(lines, "Calorie balance: unavailable until profile details are complete.")
	default:
		lines = append(lines, "Calorie balance: unavailable because some days have no meal logs.")
	}
	if summary.LatestWeightKg > 0 {
		lines = append(lines, fmt.Sprintf("Body progress: latest recorded weight %.1f kg. Trend: %s.", summary.LatestWeightKg, strings.ReplaceAll(summary.WeightTrend, "_", " ")))
	} else {
		lines = append(lines, "Body progress: no weight records available for this report.")
	}
	if comparison := summary.PreviousPeriod; comparison != nil {
		lines = append(lines, fmt.Sprintf("Previous period (%s to %s): %d workout sessions and %.0f kg of recorded training volume.",
			comparison.StartDate.Format("2006-01-02"), comparison.EndDate.Format("2006-01-02"), comparison.WorkoutSessions, comparison.TrainingVolume))
	}
	if summary.EstimatedWorkoutCount > 0 {
		lines = append(lines, fmt.Sprintf("Logged workouts: about %.0f kcal across %d estimable sessions. This value is separate from TDEE.",
			summary.EstimatedWorkoutKcal, summary.EstimatedWorkoutCount))
	}
	for _, goal := range summary.GoalProgress {
		metric := strings.ReplaceAll(goal.Metric, "_", " ")
		if goal.Metric == "sessions_per_week" {
			metric = "sessions in this period"
		}
		actual := "insufficient data"
		if goal.Actual != nil {
			actual = fmt.Sprintf("%.1f", *goal.Actual)
		}
		lines = append(lines, fmt.Sprintf("Goal (%s): %s logged, target %.1f.", metric, actual, goal.Target))
	}
	if summary.TotalMilestones > 0 {
		lines = append(lines, fmt.Sprintf("Goals: %d active goals. Milestone adherence: %.0f%% (%d of %d).", summary.ActiveGoals, summary.GoalAdherence, summary.CompletedMilestones, summary.TotalMilestones))
	} else {
		lines = append(lines, "Goals: no active or completed goal milestones to score.")
	}

	if summary.WorkoutConsistency < 100 {
		lines = append(lines, "Insight: recorded workout frequency is below the application's reference for this period.")
	}
	if summary.ActiveGoals == 0 {
		lines = append(lines, "Insight: no active goals were found, so progress interpretation is less targeted.")
	}

	return strings.Join(lines, "\n")
}

func WritePDF(output io.Writer, narrative string) error {
	pdf := fpdf.New("P", "mm", "A4", "")
	pdf.SetTitle("Fitness and Nutrition Progress Report", false)
	pdf.SetMargins(22, 24, 22)
	pdf.SetAutoPageBreak(true, 22)
	pdf.AddPage()
	pdf.SetTextColor(17, 46, 71)
	pdf.SetFont("Helvetica", "B", 21)
	pdf.MultiCell(0, 11, "Fitness and Nutrition Progress Report", "", "L", false)
	pdf.Ln(5)
	pdf.SetDrawColor(8, 120, 108)
	pdf.Line(22, pdf.GetY(), 188, pdf.GetY())
	pdf.Ln(8)
	pdf.SetTextColor(32, 47, 62)
	pdf.SetFont("Helvetica", "", 12)
	translate := pdf.UnicodeTranslatorFromDescriptor("")
	for _, line := range strings.Split(narrative, "\n") {
		pdf.MultiCell(0, 7, translate(line), "", "L", false)
		pdf.Ln(3)
	}
	return pdf.Output(output)
}

func title(value string) string {
	if value == "" {
		return value
	}
	return strings.ToUpper(value[:1]) + value[1:]
}

func BuildHTML(reportID string, summary analytics.DashboardSummary, narrative string) string {
	escapedNarrative := html.EscapeString(narrative)
	escapedNarrative = strings.ReplaceAll(escapedNarrative, "\n", "<br>")
	return fmt.Sprintf(`<!doctype html>
<html lang="en">
<head>
  <meta charset="utf-8">
  <title>Progress Report %s</title>
  <style>
    body { font-family: Arial, sans-serif; color: #18202d; margin: 40px; }
    h1 { color: #1f4e79; }
    .grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 12px; margin: 24px 0; }
    .metric { border: 1px solid #d9e2ec; border-radius: 8px; padding: 14px; }
    .metric span { color: #667085; display: block; font-size: 12px; margin-bottom: 6px; }
    .metric strong { font-size: 20px; }
    .summary { line-height: 1.6; }
  </style>
</head>
<body>
  <h1>%s Progress Report</h1>
  <p>Report ID: %s</p>
  <div class="grid">
    <div class="metric"><span>Workout sessions</span><strong>%d</strong></div>
    <div class="metric"><span>Training volume</span><strong>%.0f kg</strong></div>
    <div class="metric"><span>Calories in</span><strong>%.0f kcal</strong></div>
    <div class="metric"><span>Calorie status</span><strong>%s</strong></div>
    <div class="metric"><span>Meal logging coverage</span><strong>%d / %.0f days</strong></div>
  </div>
  <div class="summary">%s</div>
</body>
</html>`,
		html.EscapeString(reportID),
		html.EscapeString(title(summary.Period)),
		html.EscapeString(reportID),
		summary.WorkoutSessions,
		summary.TrainingVolume,
		summary.CaloriesIn,
		html.EscapeString(strings.ReplaceAll(summary.CalorieStatus, "_", " ")),
		summary.MealLogDays,
		summary.Days,
		escapedNarrative,
	)
}
