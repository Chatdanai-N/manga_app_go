package services

import "github.com/golang-jwt/jwt/v5"

type TokenService interface {
	GenerateToken(claims jwt.Claims) (string, error)
}

type JWTService struct {
	Secret string
}

func (j JWTService) GenerateToken(claims jwt.Claims) (string, error) {
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)

	return token.SignedString([]byte(j.Secret))
}
