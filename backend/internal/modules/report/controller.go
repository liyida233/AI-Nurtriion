package report

import (
	"bytes"
	"errors"
	"fmt"
	"net/http"
	"os"

	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/httpctx"
	"ai-nutrition/backend/internal/models"
	"ai-nutrition/backend/internal/modules/recommendation"
	"github.com/gin-gonic/gin"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

type Controller struct {
	service Service
	limiter recommendation.Service
}

func RegisterRoutes(router *gin.RouterGroup, db *gorm.DB, cfg config.Config, redisClient *redis.Client) {
	service := NewService(db)
	if recommendation.HasLiveProvider(cfg) {
		service = service.WithProvider(recommendation.NewProvider(cfg))
	}
	controller := Controller{service: service, limiter: recommendation.NewService(cfg, db, redisClient)}
	router.GET("", controller.List)
	router.GET("/options", func(ctx *gin.Context) { httpctx.OK(ctx, gin.H{"aiCommentary": service.provider != nil}) })
	router.POST("/generate", controller.Generate)
	router.GET("/schedule", controller.Schedule)
	router.PUT("/schedule", controller.SaveSchedule)
	router.GET("/:id/download", controller.Download)
	router.GET("/:id", controller.Get)
	router.DELETE("/:id", controller.Delete)
}

func (c Controller) Schedule(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	schedule, err := c.service.repo.Schedule(ctx.Request.Context(), userID)
	if errors.Is(err, gorm.ErrRecordNotFound) {
		err = nil
	}
	respond(ctx, schedule, err)
}

func (c Controller) SaveSchedule(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	var request models.ReportSchedule
	if !bind(ctx, &request) {
		return
	}
	request.UserID = userID
	respond(ctx, request, c.service.repo.SaveSchedule(ctx.Request.Context(), request))
}

func (c Controller) List(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	reports, err := c.service.List(ctx.Request.Context(), userID)
	respond(ctx, reports, err)
}

func (c Controller) Generate(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	var req GenerateRequest
	if !bind(ctx, &req) {
		return
	}
	if req.IncludeAI && c.service.provider != nil {
		if err := c.limiter.CheckRateLimit(ctx.Request.Context(), userID); err != nil {
			httpctx.Error(ctx, http.StatusTooManyRequests, "AI request limit reached. Generate a standard report or try again later.")
			return
		}
	}
	report, err := c.service.Generate(ctx.Request.Context(), userID, req)
	respondCreated(ctx, report, err)
}

func (c Controller) Get(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	report, err := c.service.Get(ctx.Request.Context(), userID, ctx.Param("id"))
	respond(ctx, report, err)
}

func (c Controller) Delete(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	err := c.service.Delete(ctx.Request.Context(), userID, ctx.Param("id"))
	respond(ctx, gin.H{"deleted": true}, err)
}

func (c Controller) Download(ctx *gin.Context) {
	userID, ok := userID(ctx)
	if !ok {
		return
	}
	id := ctx.Param("id")
	format := ctx.Query("format")
	if format != "" && format != "html" && format != "pdf" {
		httpctx.Error(ctx, http.StatusBadRequest, "format must be html or pdf")
		return
	}
	report, err := c.service.Get(ctx.Request.Context(), userID, id)
	if err != nil {
		respond(ctx, nil, err)
		return
	}
	if format == "pdf" {
		var content bytes.Buffer
		if err := WritePDF(&content, report.Summary); err != nil {
			respond(ctx, nil, err)
			return
		}
		ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "progress-report-"+report.ID+".pdf"))
		ctx.Data(http.StatusOK, "application/pdf", content.Bytes())
		return
	}
	if report.HTML != "" {
		ctx.Header("Content-Disposition", fmt.Sprintf("attachment; filename=%q", "progress-report-"+report.ID+".html"))
		ctx.Data(http.StatusOK, "text/html; charset=utf-8", []byte(report.HTML))
		return
	}
	path := reportHTMLPath(report.ID)
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			err = gorm.ErrRecordNotFound
		}
		respond(ctx, nil, err)
		return
	}
	ctx.FileAttachment(path, "progress-report-"+id+".html")
}

func bind(ctx *gin.Context, req any) bool {
	if err := ctx.ShouldBindJSON(req); err != nil {
		httpctx.Error(ctx, http.StatusBadRequest, err.Error())
		return false
	}
	return true
}

func userID(ctx *gin.Context) (string, bool) {
	value, err := httpctx.UserID(ctx)
	if err != nil {
		httpctx.Error(ctx, http.StatusUnauthorized, err.Error())
		return "", false
	}
	return value, true
}

func respond(ctx *gin.Context, data any, err error) {
	if err != nil {
		status := http.StatusInternalServerError
		message := err.Error()
		if errors.Is(err, gorm.ErrRecordNotFound) {
			status = http.StatusNotFound
			message = "resource not found"
		}
		if message == "period must be daily, weekly, monthly, or custom" ||
			message == "startDate is required for custom period" ||
			message == "endDate is required for custom period" ||
			message == "endDate must be after startDate" || message == "custom period cannot exceed 366 days" {
			status = http.StatusBadRequest
		}
		if status == http.StatusInternalServerError {
			message = "could not complete report request"
		}
		httpctx.Error(ctx, status, message)
		return
	}
	httpctx.OK(ctx, data)
}

func respondCreated(ctx *gin.Context, data any, err error) {
	if err != nil {
		respond(ctx, data, err)
		return
	}
	httpctx.Created(ctx, data)
}
