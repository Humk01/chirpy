package password

import (
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// generateTestToken creates a signed JWT for testing purposes.
func generateTestToken(userID uuid.UUID, secret string, expiresIn time.Duration) string {
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Subject:   userID.String(),
		Issuer:    "test-issuer",
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(expiresIn)),
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signedString, _ := token.SignedString([]byte(secret))
	return signedString
}

func TestValidateJWT_Valid(t *testing.T) {
	secret := "supersecret123"
	userID := uuid.New()
	tokenString := generateTestToken(userID, secret, 1*time.Hour)

	gotUserID, err := ValidateJWT(tokenString, secret)
	if err != nil {
		t.Fatalf("Expected no error, got: %v", err)
	}
	if gotUserID != userID {
		t.Fatalf("Expected userID %v, got %v", userID, gotUserID)
	}
}

func TestValidateJWT_Expired(t *testing.T) {
	secret := "supersecret123"
	userID := uuid.New()
	tokenString := generateTestToken(userID, secret, -1*time.Hour)

	gotUserID, err := ValidateJWT(tokenString, secret)
	if err == nil {
		t.Fatal("Expected error for expired token, got nil")
	}
	if gotUserID != uuid.Nil {
		t.Fatalf("Expected uuid.Nil on error, got %v", gotUserID)
	}
	t.Logf("Successfully rejected expired token with error: %v", err)
}

func TestValidateJWT_WrongSecret(t *testing.T) {
	correctSecret := "supersecret123"
	wrongSecret := "wrongsecret456"
	userID := uuid.New()

	tokenString := generateTestToken(userID, correctSecret, 1*time.Hour)

	gotUserID, err := ValidateJWT(tokenString, wrongSecret)
	if err == nil {
		t.Fatal("Expected error for wrong secret, got nil")
	}
	if gotUserID != uuid.Nil {
		t.Fatalf("Expected uuid.Nil on error, got %v", gotUserID)
	}
	t.Logf("Successfully rejected wrong-secret token with error: %v", err)
}

func TestValidateJWT_MissingSubject(t *testing.T) {
	secret := "supersecret123"
	now := time.Now().UTC()
	claims := jwt.RegisteredClaims{
		Issuer:    "test-issuer",
		IssuedAt:  jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(now.Add(1 * time.Hour)),
	}
	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	tokenString, _ := token.SignedString([]byte(secret))

	gotUserID, err := ValidateJWT(tokenString, secret)
	if err == nil {
		t.Fatal("Expected error for missing subject, got nil")
	}
	if gotUserID != uuid.Nil {
		t.Fatalf("Expected uuid.Nil on error, got %v", gotUserID)
	}
}