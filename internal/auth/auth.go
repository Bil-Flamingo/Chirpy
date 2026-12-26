package auth

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

func GetAPIKey(headers http.Header) (string, error) {
	// extract api key from "Authorization" headers
	auth := headers.Get("Authorization")
	if auth == "" {
		return "", errors.New("No auth header")
	}
	// strip "ApiKey" and white space
	if !strings.HasPrefix(auth, "ApiKey") {
		return "", errors.New("No API Key found")
	}
	auth = strings.TrimPrefix(auth, "ApiKey")
	auth = strings.TrimSpace(auth)
	if auth == "" {
		return "", errors.New("No key found")
	}
	return auth, nil
}

func HashPassword(password string) (string, error) {
	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return "", err
	}
	return hash, err
}

func CheckPasswordHash(password, hash string) (bool, error) {
	match, err := argon2id.ComparePasswordAndHash(password, hash)
	if err != nil {
		return false, err
	}
	return match, err
}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	claims := jwt.RegisteredClaims{
		Issuer:    "chirpy-access",
		IssuedAt:  jwt.NewNumericDate(time.Now().UTC()),
		ExpiresAt: jwt.NewNumericDate(time.Now().UTC().Add(expiresIn)),
		Subject:   userID.String(),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString([]byte(tokenSecret))
	if err != nil {
		return "", err
	}
	return signed, nil
}

func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	claims := jwt.RegisteredClaims{}
	tok, err := jwt.ParseWithClaims(tokenString, &claims, func(t *jwt.Token) (interface{}, error) { return []byte(tokenSecret), nil })
	if err != nil {
		return uuid.Nil, err
	}
	sub, err := tok.Claims.GetSubject()
	if err != nil {
		return uuid.Nil, err
	}
	parsedSub, err := uuid.Parse(sub)
	if err != nil {
		return uuid.Nil, err
	}
	return parsedSub, nil
}

func GetBearerToken(headers http.Header) (string, error) {
	auth := headers.Get("Authorization")
	if auth == "" {
		return "", errors.New("No auth header")
	}
	token := strings.TrimPrefix(auth, "Bearer")
	token = strings.TrimSpace(token)
	return token, nil
}

func MakeRefreshToken() string {
	//use rand.read to gen 32byte data. import crypto/rand
	refreshTok := make([]byte, 32)
	_, err := rand.Read(refreshTok)
	if err != nil {
		return ""
	}
	// encode into string using hex.encode to string import encoding/hex
	refreshEncoded := hex.EncodeToString(refreshTok)
	return refreshEncoded
}
