package middleware

import (
	"fmt"
	"time"
)

// MaxJSONBodyBytes is the maximum JSON body size for user-auth JSON handlers and rate-limit peek.
const MaxJSONBodyBytes = 1 << 20

// RateLimitKey builds a fixed-window Redis key (scope + dimension + value + bucket).
func RateLimitKey(scope, dimension, value string, windowSec int) string {
	now := time.Now().Unix()
	bucket := now / int64(windowSec)
	return fmt.Sprintf("rl:v1:%s:%s:%s:%d", scope, dimension, value, bucket)
}
