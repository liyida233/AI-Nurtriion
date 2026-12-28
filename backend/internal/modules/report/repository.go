package report

import (
	"context"

	"ai-nutrition/backend/internal/models"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type Repository struct {
	db *gorm.DB
}

func NewRepository(db *gorm.DB) Repository {
	return Repository{db: db}
}

func (r Repository) List(ctx context.Context, userID string) ([]models.ProgressReport, error) {
	var reports []models.ProgressReport
	err := r.db.WithContext(ctx).Omit("HTML").Where("user_id = ? AND archived = ?", userID, false).Order("generated_at desc").Limit(50).Find(&reports).Error
	return reports, err
}

func (r Repository) Get(ctx context.Context, userID, id string) (models.ProgressReport, error) {
	var report models.ProgressReport
	err := r.db.WithContext(ctx).Where("id = ? AND user_id = ? AND archived = ?", id, userID, false).First(&report).Error
	return report, err
}

func (r Repository) Save(ctx context.Context, report *models.ProgressReport) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{DoNothing: true}).Create(report).Error
}

func (r Repository) Schedule(ctx context.Context, userID string) (models.ReportSchedule, error) {
	var schedule models.ReportSchedule
	err := r.db.WithContext(ctx).First(&schedule, "user_id = ?", userID).Error
	return schedule, err
}

func (r Repository) SaveSchedule(ctx context.Context, schedule models.ReportSchedule) error {
	return r.db.WithContext(ctx).Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}},
		DoUpdates: clause.AssignmentColumns([]string{"weekly", "monthly"}),
	}).Create(&schedule).Error
}

func (r Repository) EachActiveSchedule(ctx context.Context, process func(models.ReportSchedule)) error {
	var schedules []models.ReportSchedule
	return r.db.WithContext(ctx).Where("weekly = ? OR monthly = ?", true, true).
		FindInBatches(&schedules, 100, func(_ *gorm.DB, _ int) error {
			for _, schedule := range schedules {
				process(schedule)
			}
			return ctx.Err()
		}).Error
}

func (r Repository) Delete(ctx context.Context, userID, id string) (int64, error) {
	result := r.db.WithContext(ctx).Model(&models.ProgressReport{}).
		Where("id = ? AND user_id = ? AND archived = ?", id, userID, false).
		Updates(map[string]any{"archived": true, "summary": "", "html": "", "file_url": ""})
	return result.RowsAffected, result.Error
}

func (r Repository) Exists(ctx context.Context, id string) (bool, error) {
	var count int64
	err := r.db.WithContext(ctx).Model(&models.ProgressReport{}).Where("id = ?", id).Count(&count).Error
	return count > 0, err
}
