package recommendation

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"time"

	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/models"
	"ai-nutrition/backend/internal/modules/analytics"
	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
	"gorm.io/gorm"
)

var (
	errInvalidOutput       = errors.New("recommendation did not pass output validation")
	errProviderUnavailable = errors.New("recommendation provider is temporarily unavailable")
	errProviderTimeout     = errors.New("recommendation provider timed out")
	errRateLimited         = errors.New("AI recommendation rate limit exceeded")
)

type Service struct {
	cfg      config.Config
	db       *gorm.DB
	repo     Repository
	provider Provider
	redis    *redis.Client
}

func NewService(cfg config.Config, db *gorm.DB, redisClient *redis.Client) Service {
	return Service{
		cfg:      cfg,
		db:       db,
		repo:     NewRepository(db),
		provider: NewProvider(cfg),
		redis:    redisClient,
	}
}

func (s Service) List(ctx context.Context, userID string) ([]models.AIRecommendation, error) {
	return s.repo.List(ctx, userID)
}

func (s Service) Get(ctx context.Context, userID, id string) (models.AIRecommendation, error) {
	return s.repo.Get(ctx, userID, id)
}

func (s Service) Generate(ctx context.Context, userID string, req GenerateRequest) (models.AIRecommendation, error) {
	if err := s.CheckRateLimit(ctx, userID); err != nil {
		return models.AIRecommendation{}, err
	}
	summary, err := analytics.BuildSummary(ctx, s.db, userID, "weekly")
	if err != nil {
		return models.AIRecommendation{}, err
	}

	preference, err := s.repo.LatestPreference(ctx, userID, req.Type)
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return models.AIRecommendation{}, err
	}

	contextPayload, err := json.MarshalIndent(gin.H{
		"provider":            s.cfg.AIProvider,
		"type":                req.Type,
		"summary":             summary,
		"previousSuitability": preference,
	}, "", "  ")
	if err != nil {
		return models.AIRecommendation{}, err
	}

	content, err := s.provider.Generate(ctx, req.Type, summary, preference)
	if err != nil {
		var networkError net.Error
		if errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &networkError) && networkError.Timeout()) {
			return models.AIRecommendation{}, errProviderTimeout
		}
		if errors.Is(err, errInvalidOutput) || errors.Is(err, context.Canceled) {
			return models.AIRecommendation{}, err
		}
		slog.Warn("recommendation provider failed", "provider", s.cfg.AIProvider, "error_type", fmt.Sprintf("%T", err))
		return models.AIRecommendation{}, errProviderUnavailable
	}
	if !IsSafeGeneralWellness(content) {
		return models.AIRecommendation{}, errInvalidOutput
	}

	recommendation := models.AIRecommendation{
		ID:            uuid.NewString(),
		UserID:        userID,
		Type:          req.Type,
		PromptContext: string(contextPayload),
		Content:       content,
	}
	return recommendation, s.repo.Save(ctx, &recommendation)
}

func (s Service) CheckRateLimit(ctx context.Context, userID string) error {
	if s.redis == nil || s.cfg.AIRateLimitPerHour <= 0 {
		return nil
	}
	key := "rate:ai:" + userID + ":" + strconv.FormatInt(time.Now().Unix()/3600, 10)
	count, err := s.redis.Incr(ctx, key).Result()
	if err != nil {
		return nil
	}
	if count == 1 {
		_ = s.redis.Expire(ctx, key, time.Hour).Err()
	}
	if count > int64(s.cfg.AIRateLimitPerHour) {
		return errRateLimited
	}
	return nil
}

func (s Service) Delete(ctx context.Context, userID, id string) error {
	rows, err := s.repo.Delete(ctx, userID, id)
	if err != nil {
		return err
	}
	if rows == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

func (s Service) AddFeedback(ctx context.Context, userID, recommendationID string, req FeedbackRequest) (models.RecommendationFeedback, error) {
	if _, err := s.repo.Get(ctx, userID, recommendationID); err != nil {
		return models.RecommendationFeedback{}, err
	}
	feedback := models.RecommendationFeedback{
		ID:               uuid.NewString(),
		RecommendationID: recommendationID,
		Rating:           req.Rating,
		Suitability:      req.Suitability,
		Comment:          req.Comment,
	}
	return feedback, s.repo.CreateFeedback(ctx, &feedback)
}

func (s Service) ListFeedback(ctx context.Context, userID, recommendationID string) ([]models.RecommendationFeedback, error) {
	if _, err := s.repo.Get(ctx, userID, recommendationID); err != nil {
		return nil, err
	}
	return s.repo.ListFeedback(ctx, recommendationID)
}
