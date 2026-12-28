package nutrition

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"ai-nutrition/backend/internal/httpctx"
	"ai-nutrition/backend/internal/models"
	"ai-nutrition/backend/internal/modules/shared"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

func (c Controller) ListTemplates(ctx *gin.Context) {
	owner, ok := userID(ctx)
	if !ok {
		return
	}
	var items []models.MealTemplate
	err := c.service.repo.db.WithContext(ctx.Request.Context()).Where("user_id = ?", owner).Order("created_at DESC").Find(&items).Error
	respond(ctx, items, err)
}

func (c Controller) SaveTemplate(ctx *gin.Context) {
	owner, ok := userID(ctx)
	if !ok {
		return
	}
	var req struct {
		Name    string   `json:"name" binding:"required,max=100"`
		MealIDs []string `json:"mealIds" binding:"required,min=1,max=20,unique,dive,uuid4"`
	}
	if !bind(ctx, &req) {
		return
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		httpctx.Error(ctx, http.StatusBadRequest, "enter a template name")
		return
	}
	db := c.service.repo.db.WithContext(ctx.Request.Context())
	var meals []models.MealLog
	if err := db.Where("user_id = ? AND id IN ?", owner, req.MealIDs).Order("meal_time ASC, id ASC").Find(&meals).Error; err != nil {
		respond(ctx, nil, err)
		return
	}
	if len(meals) != len(req.MealIDs) {
		httpctx.Error(ctx, http.StatusBadRequest, "select distinct meals from your journal")
		return
	}
	item := models.MealTemplate{ID: uuid.NewString(), UserID: owner, Name: name}
	for _, meal := range meals {
		item.Items = append(item.Items, models.MealTemplateItem{FoodItemID: meal.FoodItemID, MealType: meal.MealType, Quantity: meal.Quantity})
	}
	respondCreated(ctx, item, db.Create(&item).Error)
}

func (c Controller) LogTemplate(ctx *gin.Context) {
	owner, ok := userID(ctx)
	if !ok {
		return
	}
	var req struct {
		MealTime string `json:"mealTime" binding:"required"`
	}
	if !bind(ctx, &req) {
		return
	}
	if _, err := parseMealTime(req.MealTime); err != nil {
		httpctx.Error(ctx, http.StatusBadRequest, err.Error())
		return
	}
	meals, err := c.service.logTemplate(ctx.Request.Context(), owner, ctx.Param("id"), req.MealTime)
	if errors.Is(err, errTemplateFoodMissing) {
		httpctx.Error(ctx, http.StatusConflict, "a food in this template is no longer available")
		return
	}
	respondCreated(ctx, meals, err)
}

var errTemplateFoodMissing = errors.New("template food missing")

func (s Service) logTemplate(ctx context.Context, owner, id, when string) ([]models.MealLog, error) {
	mealTime, err := parseMealTime(when)
	if err != nil {
		return nil, err
	}
	var meals []models.MealLog
	err = s.repo.db.WithContext(ctx).Transaction(func(tx *gorm.DB) error {
		var template models.MealTemplate
		if err := tx.First(&template, "id = ? AND user_id = ?", id, owner).Error; err != nil {
			return err
		}
		for _, item := range template.Items {
			var food models.FoodItem
			if err := tx.First(&food, "id = ?", item.FoodItemID).Error; err != nil {
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return errTemplateFoodMissing
				}
				return err
			}
			total := CalculateMealTotals(food, item.Quantity)
			meals = append(meals, models.MealLog{ID: uuid.NewString(), UserID: owner, FoodItemID: food.ID,
				MealTime: mealTime, MealType: item.MealType, Quantity: item.Quantity,
				TotalCalories: total.Calories, TotalProtein: total.Protein, TotalCarbs: total.Carbs, TotalFat: total.Fat})
		}
		return tx.Create(&meals).Error
	})
	if err == nil {
		shared.InvalidateDashboard(ctx, s.redis, owner)
	}
	return meals, err
}

func (c Controller) DeleteTemplate(ctx *gin.Context) {
	owner, ok := userID(ctx)
	if !ok {
		return
	}
	result := c.service.repo.db.WithContext(ctx.Request.Context()).Delete(&models.MealTemplate{}, "id = ? AND user_id = ?", ctx.Param("id"), owner)
	err := result.Error
	if err == nil && result.RowsAffected == 0 {
		err = gorm.ErrRecordNotFound
	}
	respond(ctx, gin.H{"deleted": true}, err)
}
