package report

import (
	"context"
	"os"
	"path/filepath"
	"time"

	"ai-nutrition/backend/internal/models"
	"ai-nutrition/backend/internal/modules/analytics"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type GeneratedReport struct {
	Report  models.ProgressReport      `json:"report"`
	Metrics analytics.DashboardSummary `json:"metrics"`
}

type Service struct {
	db   *gorm.DB
	repo Repository
}

func NewService(db *gorm.DB) Service {
	return Service{db: db, repo: NewRepository(db)}
}

func (s Service) List(ctx context.Context, userID string) ([]models.ProgressReport, error) {
	return s.repo.List(ctx, userID)
}

func (s Service) Get(ctx context.Context, userID, id string) (models.ProgressReport, error) {
	return s.repo.Get(ctx, userID, id)
}

func (s Service) Generate(ctx context.Context, userID string, req GenerateRequest) (GeneratedReport, error) {
	start, end, period, err := analytics.ResolveRange(req.PeriodType, req.StartDate, req.EndDate)
	if err != nil {
		return GeneratedReport{}, err
	}
	return s.generate(ctx, userID, uuid.NewString(), period, start, end)
}

func (s Service) generate(ctx context.Context, userID, id, period string, start, end time.Time) (GeneratedReport, error) {
	summary, err := analytics.NewService(s.db, nil).BuildSummary(ctx, userID, period, start, end, false)
	if err != nil {
		return GeneratedReport{}, err
	}
	report := models.ProgressReport{
		ID:          id,
		UserID:      userID,
		PeriodType:  period,
		GeneratedAt: time.Now(),
		Summary:     BuildNarrativeSummary(summary),
		FileURL:     "/api/reports/" + id + "/download",
	}
	report.HTML = BuildHTML(id, summary, report.Summary)
	if err := s.repo.Save(ctx, &report); err != nil {
		return GeneratedReport{}, err
	}
	return GeneratedReport{Report: report, Metrics: summary}, nil
}

func (s Service) Delete(ctx context.Context, userID, id string) error {
	report, err := s.repo.Get(ctx, userID, id)
	if err != nil {
		return err
	}
	rows, err := s.repo.Delete(ctx, userID, id)
	if err != nil {
		return err
	}
	if rows == 0 {
		return gorm.ErrRecordNotFound
	}
	if report.HTML == "" && report.FileURL != "" {
		_ = os.Remove(reportHTMLPath(report.ID))
	}
	return nil
}

func reportHTMLPath(reportID string) string {
	return filepath.Join("storage", "reports", reportID+".html")
}
