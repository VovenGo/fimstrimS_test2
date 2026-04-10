package presence

import (
	"context"
	"fmt"
	"time"

	"github.com/go-redis/redis/v8"
)

type Service struct {
	rdb *redis.Client
}

func New(addr string) *Service {
	return &Service{rdb: redis.NewClient(&redis.Options{Addr: addr})}
}

func (s *Service) Ping(ctx context.Context) error {
	return s.rdb.Ping(ctx).Err()
}

func (s *Service) SetResumeToken(ctx context.Context, roomCode, guestID, token string) error {
	key := fmt.Sprintf("resume:%s:%s", roomCode, guestID)
	return s.rdb.Set(ctx, key, token, 90*time.Second).Err()
}

func (s *Service) ValidateResumeToken(ctx context.Context, roomCode, guestID, token string) bool {
	key := fmt.Sprintf("resume:%s:%s", roomCode, guestID)
	stored, err := s.rdb.Get(ctx, key).Result()
	if err != nil {
		return false
	}
	return stored == token
}

func (s *Service) TouchLiveness(ctx context.Context, roomCode, guestID string) {
	_ = s.rdb.Set(ctx, fmt.Sprintf("alive:%s:%s", roomCode, guestID), "1", 70*time.Second).Err()
}
