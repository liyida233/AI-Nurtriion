package goal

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

func (r Repository) List(ctx context.Context, userID string) ([]models.Goal, error) {
	var goals []models.Goal
	err := r.db.WithContext(ctx).
		Preload("Milestones", func(db *gorm.DB) *gorm.DB { return db.Order("due_date asc") }).
		Where("user_id = ?", userID).
		Order("created_at desc").
		Find(&goals).Error
	return goals, err
}

func (r Repository) Get(ctx context.Context, userID, id string) (models.Goal, error) {
	var goal models.Goal
	err := r.db.WithContext(ctx).
		Preload("Milestones", func(db *gorm.DB) *gorm.DB { return db.Order("due_date asc") }).
		Where("id = ? AND user_id = ?", id, userID).
		First(&goal).Error
	return goal, err
}

func (r Repository) UpdateStatus(ctx context.Context, userID, goalID, status string) error {
	return r.db.WithContext(ctx).Model(&models.Goal{}).Where("id = ? AND user_id = ?", goalID, userID).
		Update("status", status).Error
}

func (r Repository) Update(ctx context.Context, goal models.Goal, milestones []models.GoalMilestone) error {
	return r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var existing models.Goal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&existing, "id = ? AND user_id = ?", goal.ID, goal.UserID).Error; err != nil {
			return err
		}
		if err := tx.Model(&models.Goal{}).Where("id = ? AND user_id = ?", goal.ID, goal.UserID).
			Select("GoalType", "TargetMetric", "TargetValue", "Deadline", "Priority").Updates(goal).Error; err != nil {
			return err
		}
		if milestones == nil {
			return nil
		}
		if err := tx.Delete(&models.GoalMilestone{}, "goal_id = ?", goal.ID).Error; err != nil {
			return err
		}
		if len(milestones) == 0 {
			return nil
		}
		return tx.Create(&milestones).Error
	})
}

func (r Repository) Create(ctx context.Context, goal *models.Goal) error {
	return r.db.WithContext(ctx).Create(goal).Error
}

func (r Repository) Delete(ctx context.Context, userID, id string) (int64, error) {
	var rows int64
	err := r.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var goal models.Goal
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&goal, "id = ? AND user_id = ?", id, userID).Error; err != nil {
			return err
		}
		if err := tx.Delete(&models.GoalMilestone{}, "goal_id = ?", id).Error; err != nil {
			return err
		}
		result := tx.Delete(&models.Goal{}, "id = ? AND user_id = ?", id, userID)
		rows = result.RowsAffected
		return result.Error
	})
	return rows, err
}

func (r Repository) GetMilestone(ctx context.Context, goalID, milestoneID string) (models.GoalMilestone, error) {
	var milestone models.GoalMilestone
	err := r.db.WithContext(ctx).Where("id = ? AND goal_id = ?", milestoneID, goalID).First(&milestone).Error
	return milestone, err
}

func (r Repository) SaveMilestone(ctx context.Context, milestone *models.GoalMilestone) error {
	return r.db.WithContext(ctx).Model(&models.GoalMilestone{}).
		Where("id = ? AND goal_id = ?", milestone.ID, milestone.GoalID).
		Update("completed", milestone.Completed).Error
}
