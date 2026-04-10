package auth

import "golang.org/x/crypto/bcrypt"

type ServicePasswordVerifier struct {
	hash []byte
	raw  string
}

func NewServicePasswordVerifier(hash, raw string) *ServicePasswordVerifier {
	return &ServicePasswordVerifier{hash: []byte(hash), raw: raw}
}

func (s *ServicePasswordVerifier) Verify(raw string) bool {
	if s.raw != "" {
		return raw == s.raw
	}
	return bcrypt.CompareHashAndPassword(s.hash, []byte(raw)) == nil
}

func HashPassword(raw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(raw), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(b), nil
}

func VerifyPassword(hash, raw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(raw)) == nil
}
