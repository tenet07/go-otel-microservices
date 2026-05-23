package gateway

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/redis/go-redis/v9"
)

// luaScript is a Redis Lua script implementing a sliding-window token bucket.
// KEYS[1] = rate limit key, ARGV[1] = max requests, ARGV[2] = window seconds
var luaScript = redis.NewScript(`
local key     = KEYS[1]
local limit   = tonumber(ARGV[1])
local window  = tonumber(ARGV[2])
local now     = tonumber(redis.call("TIME")[1])
local cutoff  = now - window

redis.call("ZREMRANGEBYSCORE", key, "-inf", cutoff)
local count = redis.call("ZCARD", key)

if count < limit then
  redis.call("ZADD", key, now, now .. "-" .. math.random(1000000))
  redis.call("EXPIRE", key, window)
  return 1
end
return 0
`)

// RateLimiter is a Redis-backed sliding-window rate limiter.
type RateLimiter struct {
	client     *redis.Client
	maxReqs    int
	windowSecs int
}

// NewRateLimiter creates a new RateLimiter.
func NewRateLimiter(client *redis.Client, maxReqs, windowSecs int) *RateLimiter {
	return &RateLimiter{client: client, maxReqs: maxReqs, windowSecs: windowSecs}
}

// Allow returns true if the key is within the rate limit.
func (r *RateLimiter) Allow(ctx context.Context, key string) (bool, error) {
	result, err := luaScript.Run(ctx, r.client,
		[]string{fmt.Sprintf("rl:%s", key)},
		r.maxReqs,
		r.windowSecs,
	).Int()
	if err != nil {
		return false, err
	}
	return result == 1, nil
}

// Middleware returns an http.Handler middleware that enforces rate limits per client IP.
func (r *RateLimiter) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		ctx, cancel := context.WithTimeout(req.Context(), 100*time.Millisecond)
		defer cancel()

		allowed, err := r.Allow(ctx, req.RemoteAddr)
		if err != nil || !allowed {
			http.Error(w, `{"error":"rate limit exceeded"}`, http.StatusTooManyRequests)
			return
		}
		next.ServeHTTP(w, req)
	})
}
