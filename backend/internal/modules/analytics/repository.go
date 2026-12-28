package analytics

import (
	"context"
	"slices"
	"time"

	"ai-nutrition/backend/internal/models"
	"gorm.io/gorm"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return Repository{db: db}
}

func (r Repository) WorkoutSessions(ctx context.Context, userID string, start, end time.Time) ([]models.WorkoutSession, error) {
	var sessions []models.WorkoutSession
	err := r.db.WithContext(ctx).
		Preload("Entries.Exercise").
		Where("user_id = ? AND workout_date >= ? AND workout_date <= ?", userID, start, end).
		Find(&sessions).Error
	return sessions, err
}

func (r Repository) Meals(ctx context.Context, userID string, start, end time.Time) ([]models.MealLog, error) {
	var meals []models.MealLog
	err := r.db.WithContext(ctx).Where("user_id = ? AND meal_time >= ? AND meal_time <= ?", userID, start, end).Find(&meals).Error
	return meals, err
}

func (r Repository) ComparePeriod(ctx context.Context, userID string, start, end time.Time) (*PeriodComparison, error) {
	comparison := &PeriodComparison{}
	err := r.db.WithContext(ctx).Table("workout_sessions AS sessions").
		Select("COUNT(DISTINCT sessions.id) AS workout_sessions, COALESCE(SUM(entries.sets * entries.reps * entries.weight_kg), 0) AS training_volume").
		Joins("LEFT JOIN workout_entries AS entries ON entries.session_id = sessions.id").
		Where("sessions.user_id = ? AND sessions.workout_date >= ? AND sessions.workout_date <= ?", userID, start, end).
		Scan(comparison).Error
	if err != nil {
		return nil, err
	}
	err = r.db.WithContext(ctx).Model(&models.MealLog{}).
		Select("COALESCE(SUM(total_calories), 0) AS calories_in, COUNT(DISTINCT DATE(meal_time)) AS meal_log_days").
		Where("user_id = ? AND meal_time >= ? AND meal_time <= ?", userID, start, end).Scan(comparison).Error
	comparison.StartDate, comparison.EndDate = start, end
	return comparison, err
}

func (r Repository) WeightRange(ctx context.Context, userID string, start, end time.Time) ([]models.BodyRecord, error) {
	var records []models.BodyRecord
	err := r.db.WithContext(ctx).Select("record_date", "weight_kg").
		Where("user_id = ? AND record_date >= ? AND record_date <= ?", userID, start, end).
		Order("record_date ASC, created_at ASC, id ASC").Find(&records).Error
	return records, err
}

func (r Repository) Profile(ctx context.Context, userID string) (models.UserProfile, error) {
	var profile models.UserProfile
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).First(&profile).Error
	return profile, err
}

func (r Repository) BodyRecords(ctx context.Context, userID string, end time.Time) ([]models.BodyRecord, error) {
	var records []models.BodyRecord
	err := r.db.WithContext(ctx).Where("user_id = ? AND record_date <= ?", userID, end).
		Order("record_date DESC, created_at DESC, id DESC").Limit(30).Find(&records).Error
	slices.Reverse(records)
	return records, err
}

func (r Repository) ActiveGoalCount(ctx context.Context, userID string) (int64, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.Goal{}).Where("user_id = ? AND status = ?", userID, "active").Count(&count).Error
	return count, err
}

func (r Repository) Goals(ctx context.Context, userID string) ([]models.Goal, error) {
	var goals []models.Goal
	err := r.db.WithContext(ctx).Preload("Milestones").Where("user_id = ?", userID).Find(&goals).Error
	return goals, err
}

func (r Repository) SaveSnapshot(ctx context.Context, snapshot *models.AnalyticsSnapshot) error {
	return r.db.WithContext(ctx).Create(snapshot).Error
}

func (r Repository) ListSnapshots(ctx context.Context, userID string) ([]models.AnalyticsSnapshot, error) {
	var snapshots []models.AnalyticsSnapshot
	err := r.db.WithContext(ctx).Where("user_id = ?", userID).Order("created_at desc").Limit(50).Find(&snapshots).Error
	return snapshots, err
}
