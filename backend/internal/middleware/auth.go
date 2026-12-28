package middleware

import (
	"errors"
	"net/http"
	"strings"

	"ai-nutrition/backend/internal/config"
	"ai-nutrition/backend/internal/httpctx"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/redis/go-redis/v9"
)

func AuthRequired(cfg config.Config, redisClient *redis.Client) gin.HandlerFunc {
	return func(c *gin.Context) {
		header := c.GetHeader("Authorization")
		if header == "" || !strings.HasPrefix(header, "Bearer ") {
			httpctx.Error(c, http.StatusUnauthorized, "missing bearer token")
			c.Abort()
			return
		}

		tokenValue := strings.TrimPrefix(header, "Bearer ")
		token, err := jwt.Parse(tokenValue, func(token *jwt.Token) (any, error) {
			return []byte(cfg.JWTSecret), nil
		}, jwt.WithValidMethods([]string{jwt.SigningMethodHS256.Alg()}), jwt.WithExpirationRequired())
		if err != nil || !token.Valid {
			httpctx.Error(c, http.StatusUnauthorized, "invalid token")
			c.Abort()
			return
		}

		claims, ok := token.Claims.(jwt.MapClaims)
		if !ok {
			httpctx.Error(c, http.StatusUnauthorized, "invalid token claims")
			c.Abort()
			return
		}

		sub, ok := claims["sub"].(string)
		if !ok || sub == "" {
			httpctx.Error(c, http.StatusUnauthorized, "invalid token subject")
			c.Abort()
			return
		}

		if redisClient != nil {
			sessionID, _ := claims["jti"].(string)
			activeID, err := redisClient.Get(c.Request.Context(), "session:"+sub).Result()
			if err != nil && !errors.Is(err, redis.Nil) {
				httpctx.Error(c, http.StatusServiceUnavailable, "session service unavailable")
				c.Abort()
				return
			}
			if sessionID == "" || errors.Is(err, redis.Nil) || activeID != sessionID {
				httpctx.Error(c, http.StatusUnauthorized, "session expired or logged out")
				c.Abort()
				return
			}
			c.Set("sessionId", sessionID)
		}

		httpctx.SetUserID(c, sub)
		c.Next()
	}
}
