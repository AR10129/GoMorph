package middleware

import (
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
)

// NewGlobalLimiter limits requests from everyone together, which addresses
// can't get around.
func NewGlobalLimiter(rate time.Duration, burst int) *GlobalLimiter {
	return &GlobalLimiter{limiter: NewRateLimiter(rate, burst)}
}

type GlobalLimiter struct {
	limiter *RateLimiter
}

func (g *GlobalLimiter) Middleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if !g.limiter.Allow("") {
			c.JSON(http.StatusTooManyRequests, gin.H{"error": "Too many people are converting right now. Please try again in a few minutes."})
			c.Abort()
			return
		}
		c.Next()
	}
}
