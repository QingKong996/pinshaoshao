package ratelimit

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/redis/go-redis/v9"
)

type Role string

const (
	RoleUser  Role = "user"
	RoleShop  Role = "shop"
	RoleAdmin Role = "admin"
)

type Layer int

const (
	LayerNone      Layer = 0
	LayerPrimary   Layer = 1
	LayerSecondary Layer = 2

	LayerAPI     = LayerPrimary
	LayerSubject = LayerSecondary
)

type Principal struct {
	Role   Role
	ID     int
	Method string
	Route  string
}

type WindowDecision struct {
	Allowed    bool
	Limit      int
	Remaining  int
	RetryAfter time.Duration
}

type DualWindowDecision struct {
	Allowed            bool
	Layer              Layer
	PrimaryLimit       int
	PrimaryRemaining   int
	SecondaryLimit     int
	SecondaryRemaining int
	RetryAfter         time.Duration
}

type Limiter interface {
	Acquire(ctx context.Context, principal Principal) (DualWindowDecision, error)
}

type EntryLimiter interface {
	AcquireAPI(ctx context.Context) (WindowDecision, error)
	AcquirePublic(ctx context.Context, ip string) (DualWindowDecision, error)
	AcquireWebhook(ctx context.Context, ip string) (DualWindowDecision, error)
}

type UnauthenticatedLimiter interface {
	AcquireUnauthenticated(ctx context.Context, ip string) (WindowDecision, error)
}

type PublicLimiter interface {
	AcquirePublic(ctx context.Context, ip string) (DualWindowDecision, error)
}

type RedisLimiter struct {
	client *redis.Client
	config Config
}

func NewRedisLimiter(ctx context.Context, redisURL string, config Config) (*RedisLimiter, error) {
	if strings.TrimSpace(redisURL) == "" {
		return nil, fmt.Errorf("REDIS_URL is not set")
	}
	if err := config.validate(); err != nil {
		return nil, err
	}

	options, err := redis.ParseURL(redisURL)
	if err != nil {
		return nil, fmt.Errorf("parse REDIS_URL: %w", err)
	}
	client := redis.NewClient(options)
	if err := client.Ping(ctx).Err(); err != nil {
		_ = client.Close()
		return nil, fmt.Errorf("ping redis: %w", err)
	}
	return &RedisLimiter{client: client, config: config}, nil
}

func newRedisLimiter(client *redis.Client, config Config) *RedisLimiter {
	return &RedisLimiter{client: client, config: config}
}

func (l *RedisLimiter) Close() error {
	return l.client.Close()
}

func (l *RedisLimiter) Acquire(ctx context.Context, principal Principal) (DualWindowDecision, error) {
	if principal.ID <= 0 {
		return DualWindowDecision{}, fmt.Errorf("rate limit principal ID must be positive")
	}
	if principal.Role != RoleUser && principal.Role != RoleShop && principal.Role != RoleAdmin {
		return DualWindowDecision{}, fmt.Errorf("unsupported rate limit role %q", principal.Role)
	}
	if principal.Method == "" || principal.Route == "" {
		return DualWindowDecision{}, fmt.Errorf("rate limit method and route are required")
	}

	apiKey := fmt.Sprintf(
		"rate_limit:{%s:%d}:api:%s:%s",
		principal.Role,
		principal.ID,
		principal.Method,
		principal.Route,
	)
	subjectKey := fmt.Sprintf(
		"rate_limit:{%s:%d}:subject",
		principal.Role,
		principal.ID,
	)

	decision, err := l.acquireDualWindow(ctx, apiKey, l.config.APILimit, subjectKey, l.config.SubjectLimit)
	if err != nil {
		return DualWindowDecision{}, fmt.Errorf("run sliding window: %w", err)
	}
	return decision, nil
}

func (l *RedisLimiter) AcquireAPI(ctx context.Context) (WindowDecision, error) {
	decision, err := l.acquireWindow(ctx, "rate_limit:api:total", l.config.APITotalLimit)
	if err != nil {
		return WindowDecision{}, fmt.Errorf("run API total sliding window: %w", err)
	}
	return decision, nil
}

func (l *RedisLimiter) AcquireUnauthenticated(
	ctx context.Context,
	ip string,
) (WindowDecision, error) {
	normalizedIP, err := normalizeIP(ip)
	if err != nil {
		return WindowDecision{}, err
	}

	decision, err := l.acquireWindow(
		ctx,
		"rate_limit:unauthenticated:"+normalizedIP,
		l.config.UnauthenticatedLimit,
	)
	if err != nil {
		return WindowDecision{}, fmt.Errorf("run unauthenticated sliding window: %w", err)
	}
	return decision, nil
}

func (l *RedisLimiter) AcquirePublic(ctx context.Context, ip string) (DualWindowDecision, error) {
	return l.acquireIPScoped(ctx, ip, "rate_limit:unauthenticated:", l.config.UnauthenticatedLimit, "public")
}

func (l *RedisLimiter) AcquireWebhook(ctx context.Context, ip string) (DualWindowDecision, error) {
	return l.acquireIPScoped(ctx, ip, "rate_limit:webhook:", l.config.WebhookLimit, "webhook")
}

func (l *RedisLimiter) acquireIPScoped(
	ctx context.Context,
	ip string,
	keyPrefix string,
	secondaryLimit int,
	label string,
) (DualWindowDecision, error) {
	normalizedIP, err := normalizeIP(ip)
	if err != nil {
		return DualWindowDecision{}, err
	}
	decision, err := l.acquireDualWindow(
		ctx,
		"rate_limit:api:total",
		l.config.APITotalLimit,
		keyPrefix+normalizedIP,
		secondaryLimit,
	)
	if err != nil {
		return DualWindowDecision{}, fmt.Errorf("run %s sliding window: %w", label, err)
	}
	return decision, nil
}

func normalizeIP(ip string) (string, error) {
	parsedIP := net.ParseIP(strings.TrimSpace(ip))
	if parsedIP == nil {
		return "", fmt.Errorf("invalid unauthenticated client IP %q", ip)
	}
	return parsedIP.String(), nil
}

func (l *RedisLimiter) acquireWindow(
	ctx context.Context,
	key string,
	limit int,
) (WindowDecision, error) {
	values, err := singleWindowScript.Run(
		ctx,
		l.client,
		[]string{key},
		l.config.Window.Milliseconds(),
		limit,
		uuid.NewString(),
	).Int64Slice()
	if err != nil {
		return WindowDecision{}, err
	}
	if len(values) != 3 {
		return WindowDecision{}, fmt.Errorf("sliding window returned %d values", len(values))
	}
	return WindowDecision{
		Allowed:    values[0] == 1,
		Limit:      limit,
		Remaining:  max(0, limit-int(values[1])),
		RetryAfter: time.Duration(values[2]) * time.Millisecond,
	}, nil
}

func (l *RedisLimiter) acquireDualWindow(
	ctx context.Context,
	primaryKey string,
	primaryLimit int,
	secondaryKey string,
	secondaryLimit int,
) (DualWindowDecision, error) {
	values, err := dualWindowScript.Run(
		ctx,
		l.client,
		[]string{primaryKey, secondaryKey},
		l.config.Window.Milliseconds(),
		primaryLimit,
		secondaryLimit,
		uuid.NewString(),
	).Int64Slice()
	if err != nil {
		return DualWindowDecision{}, err
	}
	if len(values) != 5 {
		return DualWindowDecision{}, fmt.Errorf("sliding window returned %d values", len(values))
	}
	return DualWindowDecision{
		Allowed:            values[0] == 1,
		Layer:              Layer(values[1]),
		PrimaryLimit:       primaryLimit,
		PrimaryRemaining:   max(0, primaryLimit-int(values[2])),
		SecondaryLimit:     secondaryLimit,
		SecondaryRemaining: max(0, secondaryLimit-int(values[3])),
		RetryAfter:         time.Duration(values[4]) * time.Millisecond,
	}, nil
}

var singleWindowScript = redis.NewScript(`
local window_ms = tonumber(ARGV[1])
local limit = tonumber(ARGV[2])
local member = ARGV[3]

local redis_time = redis.call('TIME')
local now_ms = tonumber(redis_time[1]) * 1000 + math.floor(tonumber(redis_time[2]) / 1000)
local cutoff = now_ms - window_ms

redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', cutoff)
local count = redis.call('ZCARD', KEYS[1])
if count >= limit then
    local oldest = redis.call('ZRANGE', KEYS[1], 0, 0, 'WITHSCORES')
    local retry_after = window_ms
    if oldest[2] ~= nil then
        retry_after = math.max(1, tonumber(oldest[2]) + window_ms - now_ms)
    end
    return {0, count, retry_after}
end

redis.call('ZADD', KEYS[1], now_ms, member)
redis.call('PEXPIRE', KEYS[1], window_ms)
return {1, count + 1, 0}
`)

var dualWindowScript = redis.NewScript(`
local window_ms = tonumber(ARGV[1])
local primary_limit = tonumber(ARGV[2])
local secondary_limit = tonumber(ARGV[3])
local member = ARGV[4]

local redis_time = redis.call('TIME')
local now_ms = tonumber(redis_time[1]) * 1000 + math.floor(tonumber(redis_time[2]) / 1000)
local cutoff = now_ms - window_ms

redis.call('ZREMRANGEBYSCORE', KEYS[1], '-inf', cutoff)
redis.call('ZREMRANGEBYSCORE', KEYS[2], '-inf', cutoff)

local primary_count = redis.call('ZCARD', KEYS[1])
local secondary_count = redis.call('ZCARD', KEYS[2])
local layer = 0

if primary_count >= primary_limit then
    layer = 1
elseif secondary_count >= secondary_limit then
    layer = 2
end

if layer ~= 0 then
    local oldest = redis.call('ZRANGE', KEYS[layer], 0, 0, 'WITHSCORES')
    local retry_after = window_ms
    if oldest[2] ~= nil then
        retry_after = math.max(1, tonumber(oldest[2]) + window_ms - now_ms)
    end
    return {0, layer, primary_count, secondary_count, retry_after}
end

redis.call('ZADD', KEYS[1], now_ms, member)
redis.call('ZADD', KEYS[2], now_ms, member)
redis.call('PEXPIRE', KEYS[1], window_ms)
redis.call('PEXPIRE', KEYS[2], window_ms)

return {1, 0, primary_count + 1, secondary_count + 1, 0}
`)
