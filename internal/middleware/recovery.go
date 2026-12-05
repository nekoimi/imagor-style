package middleware

import (
	"net/http"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"

	"github.com/nekoimi/imagor-style/internal/pkg/errcode"
	"github.com/nekoimi/imagor-style/internal/pkg/resp"
)

func Recovery(logger *zap.Logger) gin.HandlerFunc {
	return func(c *gin.Context) {
		defer func() {
			if r := recover(); r != nil {
				// A streaming handler cannot send a JSON error after partial image
				// bytes. Let net/http abort the connection to prevent caching them.
				if r == http.ErrAbortHandler {
					panic(r)
				}
				logger.Error("panic recovered",
					zap.Any("error", r),
					zap.String("method", c.Request.Method),
					zap.String("path", c.Request.URL.Path),
				)
				resp.Error(c, http.StatusInternalServerError, errcode.Internal)
				c.Abort()
			}
		}()
		c.Next()
	}
}
