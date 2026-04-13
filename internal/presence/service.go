package presence

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/go-redis/redis/v8"
	"github.com/google/uuid"
)

type Service struct {
	rdb   *redis.Client
	mu    sync.Mutex
	local map[string]localToken
}

type localToken struct {
	token     string
	expiresAt time.Time
}

func New(addr string) *Service {
	return &Service{rdb: redis.NewClient(&redis.Options{Addr: addr}), local: map[string]localToken{}}
}

func (s *Service) Ping(ctx context.Context) error {
	return s.rdb.Ping(ctx).Err()
}

func (s *Service) SetResumeToken(ctx context.Context, roomCode, guestID, token string) error {
	key := fmt.Sprintf("resume:%s:%s", roomCode, guestID)
	s.storeLocal(key, token, 90*time.Second)
	_ = s.rdb.Set(ctx, key, token, 90*time.Second).Err()
	return nil
}

func (s *Service) IssueResumeToken(ctx context.Context, roomCode, guestID string) (string, error) {
	token := strings.ReplaceAll(uuid.NewString(), "-", "")
	if err := s.SetResumeToken(ctx, roomCode, guestID, token); err != nil {
		return "", err
	}
	return token, nil
}

func (s *Service) ConsumeResumeToken(ctx context.Context, roomCode, guestID, token string) bool {
	key := fmt.Sprintf("resume:%s:%s", roomCode, guestID)
	stored, err := s.rdb.Get(ctx, key).Result()
	if err != nil {
		return s.consumeLocal(key, token)
	}
	if stored != token {
		return false
	}
	if err := s.rdb.Del(ctx, key).Err(); err != nil {
		return false
	}
	return true
}

func (s *Service) TouchLiveness(ctx context.Context, roomCode, guestID string) {
	_ = s.rdb.Set(ctx, fmt.Sprintf("alive:%s:%s", roomCode, guestID), "1", 70*time.Second).Err()
}

func (s *Service) storeLocal(key, token string, ttl time.Duration) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.local[key] = localToken{
		token:     token,
		expiresAt: time.Now().Add(ttl),
	}
}

func (s *Service) consumeLocal(key, token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	stored, ok := s.local[key]
	if !ok {
		return false
	}
	if time.Now().After(stored.expiresAt) {
		delete(s.local, key)
		return false
	}
	if stored.token != token {
		return false
	}
	delete(s.local, key)
	return true
}
