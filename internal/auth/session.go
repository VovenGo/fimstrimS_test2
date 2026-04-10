package auth

import (
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type SessionClaims struct {
	RoomCode string `json:"room_code"`
	GuestID  string `json:"guest_id"`
	Name     string `json:"name"`
	jwt.RegisteredClaims
}

func SignSession(secret, roomCode, guestID, name string) (string, error) {
	claims := SessionClaims{
		RoomCode: roomCode,
		GuestID:  guestID,
		Name:     name,
		RegisteredClaims: jwt.RegisteredClaims{
			IssuedAt:  jwt.NewNumericDate(time.Now()),
			ExpiresAt: jwt.NewNumericDate(time.Now().Add(24 * time.Hour)),
		},
	}
	t := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return t.SignedString([]byte(secret))
}

func ParseSession(secret, token string) (SessionClaims, error) {
	var claims SessionClaims
	parsed, err := jwt.ParseWithClaims(token, &claims, func(t *jwt.Token) (interface{}, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method")
		}
		return []byte(secret), nil
	})
	if err != nil {
		return claims, err
	}
	if !parsed.Valid {
		return claims, fmt.Errorf("invalid token")
	}
	return claims, nil
}
