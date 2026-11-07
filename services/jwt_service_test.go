package services

import (
	"fmt"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

type Claims struct {
	Username string `json:"username"`
	jwt.RegisteredClaims
}

type TestSuite struct {
	name       string
	username   string
	secret     string
	tokenValid bool
}

func TestJWTService_GenerateToken(t *testing.T) {

	testsuite := []TestSuite{
		{
			name:       "Success Generate Token",
			username:   "testuser",
			secret:     "secret",
			tokenValid: true,
		},
		{
			name:       "Fail Generate Token",
			username:   "testuser",
			secret:     "wrongsecret",
			tokenValid: false,
		},
	}

	for _, tc := range testsuite {
		t.Run(tc.name, func(t *testing.T) {

			// arrange
			jwtService := JWTService{
				Secret: "secret",
			}

			expirationTime := time.Now().Add(2 * time.Hour)
			claims := Claims{
				Username: tc.name,
				RegisteredClaims: jwt.RegisteredClaims{
					ExpiresAt: jwt.NewNumericDate(expirationTime),
					IssuedAt:  jwt.NewNumericDate(time.Now()),
					Issuer:    "manga_app",
				},
			}

			// act
			tokenString, err := jwtService.GenerateToken(claims)

			// assert
			if err != nil {
				t.Errorf("Got error generating token: %v", err)
			}

			if tokenString == "" {
				t.Errorf("Got nil token: %v", tokenString)
			}

			parsedToken, err := jwt.ParseWithClaims(tokenString, &Claims{}, func(token *jwt.Token) (any, error) {

				if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
					return nil, fmt.Errorf("Unexpected signing method: %v", token.Header["alg"])
				}
				return []byte(tc.secret), nil
			})

			if tc.tokenValid != parsedToken.Valid {
				t.Errorf("Expected tokenValid: %v ,Got: %v", tc.tokenValid, parsedToken.Valid)
			}

		})
	}

}
