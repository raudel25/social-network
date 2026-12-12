package controllers

import (
	"fmt"
	"log/slog"
	"net/http"
	"regexp"
	"runtime/debug"
	"social-network-api/internal/models"
	"time"

	"github.com/gin-gonic/gin"
	"github.com/google/uuid"
)

const requestIDHeader = "X-Request-ID"

// A request id from the client is kept only if it is short and plain, so it
// cannot inject anything into the logs
var validRequestID = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

// RequestLogger logs one line per request with its id, which it also returns
// in X-Request-ID so a client can report it. The errors that handlers attach
// to the context (c.Error), such as the database error behind a 500, are
// logged in that line. The path is logged without its query string, which
// may hold tokens.
func RequestLogger() gin.HandlerFunc {
	return func(c *gin.Context) {
		start := time.Now()

		id := c.GetHeader(requestIDHeader)
		if !validRequestID.MatchString(id) {
			id = uuid.NewString()
		}
		c.Header(requestIDHeader, id)

		c.Next()

		status := c.Writer.Status()
		attrs := []any{
			"request_id", id,
			"method", c.Request.Method,
			"path", c.Request.URL.Path,
			"status", status,
			"duration_ms", time.Since(start).Milliseconds(),
			"ip", c.ClientIP(),
		}
		if jwt, ok := c.Get(jwtContextKey); ok {
			attrs = append(attrs, "user_id", jwt.(*models.JWTDto).ID)
		}
		if len(c.Errors) > 0 {
			attrs = append(attrs, "error", c.Errors.String())
		}

		level := slog.LevelInfo
		if status >= http.StatusInternalServerError {
			level = slog.LevelError
		}
		slog.Log(c.Request.Context(), level, "request", attrs...)
	}
}

// Recovery answers a panic with a 500 and attaches it, with its stack, to the
// request so RequestLogger logs it. It must run after RequestLogger.
func Recovery() gin.HandlerFunc {
	return gin.CustomRecoveryWithWriter(nil, func(c *gin.Context, recovered any) {
		_ = c.Error(fmt.Errorf("panic: %v\n%s", recovered, debug.Stack()))
		c.AbortWithStatusJSON(http.StatusInternalServerError, gin.H{"ok": false, "message": "Internal server error"})
	})
}
