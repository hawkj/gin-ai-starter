package authapi

import (
	"crypto/sha256"
	"fmt"
	"time"
)

// MaxPendingBody is the maximum JSON body size read by rate-limit middleware for POST auth routes.
func MaxPendingBody() int { return maxPendingBody }

func pendingRegistrationKey(prefix, normalizedEmail string) string {
	h := sha256.Sum256([]byte(normalizedEmail))
	return prefix + fmt.Sprintf("%x", h)
}

func refreshCurKey(subUUID string) string {
	return "refresh:cur:" + subUUID
}

// RateLimitKey builds a fixed-window Redis key (scope + dimension + value + bucket).
func RateLimitKey(scope, dimension, value string, windowSec int) string {
	now := time.Now().Unix()
	bucket := now / int64(windowSec)
	return fmt.Sprintf("rl:v1:%s:%s:%s:%d", scope, dimension, value, bucket)
}
