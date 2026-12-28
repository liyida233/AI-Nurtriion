package analytics

import (
	"math"
	"sort"
	"strings"

	"ai-nutrition/backend/internal/models"
)

// Category proxies from the 2024 Adult Compendium of Physical Activities.
// This is gross activity energy. The profile-based TDEE already includes activity.
func workoutEnergy(category string, minutes int, weightKg float64) (float64, bool) {
	var met float64
	switch strings.ToLower(strings.TrimSpace(category)) {
	case "strength":
		met = 3.5 // 02054, resistance training
	case "cardio":
		met = 5 // 02048, moderate elliptical training proxy
	case "flexibility", "mobility":
		met = 2.3 // 02101, mild stretching
	case "sports":
		met = 4 // 15710, general volleyball proxy
	default:
		return 0, false
	}
	if minutes <= 0 || weightKg <= 0 {
		return 0, false
	}
	return met * 3.5 * weightKg * float64(minutes) / 200, true
}

func compareGoals(summary DashboardSummary, goals []models.Goal) []GoalProgress {
	out := make([]GoalProgress, 0)
	seen := make(map[string]bool)
	for _, goal := range goals {
		if goal.Status != "active" || goal.Deadline.Before(startOfDay(summary.EndDate)) || goal.CreatedAt.After(summary.EndDate) || goal.TargetValue <= 0 {
			continue
		}
		target := goal.TargetValue
		var actual *float64
		switch goal.TargetMetric {
		case "sessions_per_week":
			target, actual = target*summary.Days/7, number(float64(summary.WorkoutSessions))
		case "calories_per_day", "protein_g_per_day", "carbs_g_per_day", "fat_g_per_day":
			if float64(summary.MealLogDays) == summary.Days {
				totals := map[string]float64{"calories_per_day": summary.CaloriesIn, "protein_g_per_day": summary.Protein, "carbs_g_per_day": summary.Carbohydrates, "fat_g_per_day": summary.Fat}
				actual = number(totals[goal.TargetMetric] / summary.Days)
			}
		case "weight_kg":
			if summary.LatestWeightKg > 0 && goal.GoalType != "weight_loss" {
				actual = number(summary.LatestWeightKg)
			}
		default:
			continue
		}
		if goal.TargetMetric == "weight_kg" && goal.GoalType == "weight_loss" {
			continue // Legacy weight_loss targets describe a change, not an absolute weight.
		}
		if seen[goal.TargetMetric] {
			continue
		}
		seen[goal.TargetMetric] = true
		status := "insufficient_data"
		if actual != nil {
			switch {
			case math.Abs(*actual-target) < 0.01:
				status = "at_target"
			case *actual < target:
				status = "below_target"
			default:
				status = "above_target"
			}
		}
		out = append(out, GoalProgress{Metric: goal.TargetMetric, Target: target, Actual: actual, Status: status})
	}
	return out
}

func number(value float64) *float64 { return &value }

func sortGoalsForComparison(goals []models.Goal) {
	rank := map[string]int{"high": 3, "medium": 2, "low": 1}
	sort.SliceStable(goals, func(i, j int) bool {
		if rank[goals[i].Priority] != rank[goals[j].Priority] {
			return rank[goals[i].Priority] > rank[goals[j].Priority]
		}
		return goals[i].CreatedAt.After(goals[j].CreatedAt)
	})
}

func weightOutlook(recent []models.BodyRecord, summary DashboardSummary) (string, bool) {
	warning := false
	for i := 1; i < len(recent); i++ {
		days := calendarDays(recent[i-1].RecordDate, recent[i].RecordDate) - 1
		if days == 1 && math.Abs(recent[i].WeightKg-recent[i-1].WeightKg) >= 3 {
			warning = true
		}
	}
	if warning || summary.Days < 7 || summary.Days > 14 || float64(summary.MealLogDays) != summary.Days ||
		summary.EstimatedTDEE <= 0 || summary.RecentWeightDirection == "insufficient_data" {
		return "insufficient_data", warning
	}
	switch {
	case summary.RecentWeightDirection == "decreasing" && summary.CalorieBalance < 0:
		return "may_decrease", false
	case summary.RecentWeightDirection == "increasing" && summary.CalorieBalance > 0:
		return "may_increase", false
	case summary.RecentWeightDirection == "stable":
		return "no_clear_direction", false
	default:
		return "signals_disagree", false
	}
}
