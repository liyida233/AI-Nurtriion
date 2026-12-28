package report

import (
	"context"
	"log/slog"
	"time"

	"ai-nutrition/backend/internal/models"
	"github.com/google/uuid"
)

func (s Service) RunScheduler(ctx context.Context) {
	ticker := time.NewTicker(time.Hour)
	defer ticker.Stop()
	for ctx.Err() == nil {
		if err := s.GenerateScheduled(ctx, time.Now()); err != nil && ctx.Err() == nil {
			slog.Error("could not process report schedules", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}

// GenerateScheduled backfills the latest closed period when the server starts.
func (s Service) GenerateScheduled(ctx context.Context, now time.Time) error {
	loc := now.Location()
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	weekStart := today.AddDate(0, 0, -(int(today.Weekday())+6)%7)
	monthStart := time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, loc)

	return s.repo.EachActiveSchedule(ctx, func(schedule models.ReportSchedule) {
		if schedule.Weekly {
			s.generateScheduledPeriod(ctx, schedule.UserID, "weekly", weekStart.AddDate(0, 0, -7), weekStart)
		}
		if schedule.Monthly {
			s.generateScheduledPeriod(ctx, schedule.UserID, "monthly", monthStart.AddDate(0, -1, 0), monthStart)
		}
	})
}

func (s Service) generateScheduledPeriod(ctx context.Context, userID, period string, start, next time.Time) {
	key := "fitness-report:" + userID + ":" + period + ":" + start.Format("2006-01-02")
	id := uuid.NewSHA1(uuid.NameSpaceURL, []byte(key)).String()
	exists, err := s.repo.Exists(ctx, id)
	if err == nil && !exists {
		_, err = s.generate(ctx, userID, id, period, start, next.Add(-time.Nanosecond), false)
	}
	if err != nil && ctx.Err() == nil {
		slog.Error("could not generate scheduled report", "period", period, "error", err)
	}
}
