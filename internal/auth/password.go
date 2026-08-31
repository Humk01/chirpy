package password

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/alexedwards/argon2id"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

var JWTsecret []byte

func HashPassword(password string) (string, error) {
	hash, err := argon2id.CreateHash(password, argon2id.DefaultParams)
	if err != nil {
		return "", err
	}
	return hash, nil
}

func CheckPasswordHash(password, hash string) (bool, error) {
	return argon2id.ComparePasswordAndHash(password, hash)

}

func MakeJWT(userID uuid.UUID, tokenSecret string, expiresIn time.Duration) (string, error) {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Issuer:    "chirp-access",
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(expiresIn)),
		Subject:   userID.String(),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return token.SignedString([]byte(tokenSecret))
}

// ValidateJWT validates the signature of a JWT string and extracts the user ID
// from the Subject claim. Returns the user ID as a uuid.UUID.
func ValidateJWT(tokenString, tokenSecret string) (uuid.UUID, error) {
	// The keyFunc returns the secret key as []byte for HMAC verification.
	// It also enforces that the signing method is HMAC (HS256, HS384, HS512).
	keyFunc := func(token *jwt.Token) (interface{}, error) {
		// Ensure the signing method is HMAC to prevent algorithm confusion attacks.
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", token.Header["alg"])
		}
		return []byte(tokenSecret), nil
	}

	// Parse and validate the token.
	// We use jwt.RegisteredClaims because we only need standard fields (Subject, Exp, etc.).
	parsedToken, err := jwt.ParseWithClaims(tokenString, &jwt.RegisteredClaims{}, keyFunc)
	if err != nil {
		return uuid.Nil, fmt.Errorf("failed to parse/validate token: %w", err)
	}

	// Extract the claims and verify the token is valid.
	claims, ok := parsedToken.Claims.(*jwt.RegisteredClaims)
	if !ok || !parsedToken.Valid {
		return uuid.Nil, errors.New("invalid token claims or token not valid")
	}

	// Ensure the Subject claim is present.
	if claims.Subject == "" {
		return uuid.Nil, errors.New("subject claim is missing")
	}

	// Parse the Subject (string) into a uuid.UUID.
	userID, err := uuid.Parse(claims.Subject)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid user ID format in subject: %w", err)
	}

	return userID, nil
}

// GetBearerToken extracts the token from the Authorization header.
// It expects the header to be in the format: "Bearer <token>".
// Returns the token string if valid, otherwise returns an error.
func GetBearerToken(headers http.Header) (string, error) {
	// Get the Authorization header
	authHeader := headers.Get("Authorization")
	if authHeader == "" {
		return "", errors.New("authorization header not found")
	}

	// Check if it starts with "Bearer " (case-sensitive per spec)
	const prefix = "Bearer "
	if !strings.HasPrefix(authHeader, prefix) {
		return "", errors.New("invalid authorization header format: expected 'Bearer <token>'")
	}

	// Strip the prefix and trim any extra whitespace
	token := strings.TrimPrefix(authHeader, prefix)
	token = strings.TrimSpace(token)

	// Ensure the token is not empty
	if token == "" {
		return "", errors.New("authorization header missing token")
	}

	return token, nil
}

// GetAPIKey extracts the API key from the Authorization header.
// It expects the header to be in the format: "ApiKey <key>".
// Returns the API key string if valid, otherwise returns an error.
func GetAPIKey(headers http.Header) (string, error) {
	// Get the Authorization header
	authHeader := headers.Get("Authorization")
	if authHeader == "" {
		return "", errors.New("authorization header not found")
	}

	// Check if it starts with "ApiKey " (case-sensitive)
	const prefix = "ApiKey "
	if !strings.HasPrefix(authHeader, prefix) {
		return "", errors.New("invalid authorization header format: expected 'ApiKey <key>'")
	}

	// Strip the prefix and trim any extra whitespace
	key := strings.TrimPrefix(authHeader, prefix)
	key = strings.TrimSpace(key)

	// Ensure the key is not empty
	if key == "" {
		return "", errors.New("authorization header missing API key")
	}

	return key, nil
}

func MakeRefreshToken() (string, error) {
	bytes := make([]byte, 32)
	_, err := rand.Read(bytes)
	if err != nil {
		return "", err
	}
	return hex.EncodeToString(bytes), nil
}
