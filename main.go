package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	password "github.com/Humk01/chirpy/internal/auth"
	"github.com/Humk01/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	jwtSECRET      string
	polkaKey       string
}

type ErrorJson struct {
	Error string `json:"error"`
}

type ChirpRequest struct {
	Body   string `json:"body"`
	UserID string `json:"user_id,omitempty"`
}

type chirpResponse struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

type signupRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type updateRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type LoginRequest struct {
	Email           string `json:"email"`
	Password        string `json:"password"`
	ExpiresInSecond int    `json:"expires_in_second,omitempty"`
}

type User struct {
	ID             uuid.UUID `json:"id"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Email          string    `json:"email"`
	IsChirpyRed    bool      `json:"is_chirpy_red"`
	HashedPassword string    `json:"-"` // "-" means EXCLUDE from JSON
}

type PolkaWebhookRequest struct {
	Event string `json:"event"`
	Data  struct {
		UserID string `json:"user_id"`
	} `json:"data"`
}

func respondWithJSON(w http.ResponseWriter, code int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)

	data, err := json.Marshal(payload)
	if err != nil {
		log.Print(err)
		return
	}

	w.Write(data)
}

func respondWithError(w http.ResponseWriter, code int, msg string) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)

	errorJson := ErrorJson{
		Error: msg,
	}
	data, err := json.Marshal(errorJson)
	if err != nil {
		log.Print(err)
		return
	}

	w.Write(data)
}

func formatChirp(msg string) string {
	words := strings.Fields(msg)

	for i, word := range words {
		check := strings.ToLower(word)
		if check == "kerfuffle" || check == "sharbert" || check == "fornax" {
			words[i] = strings.Repeat("*", 4)
		}
	}

	return strings.Join(words, " ")
}

func (cfg *apiConfig) CreateChirp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	// Extract token from Authorization header
	tokenString, err := password.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed authorization header")
		return
	}

	// Validate JWT and get user ID
	userID, err := password.ValidateJWT(tokenString, cfg.jwtSECRET)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid or expired token")
		return
	}

	// Parse only the body (no user_id!)
	var chirpRequest struct {
		Body string `json:"body"`
	}
	err = json.NewDecoder(r.Body).Decode(&chirpRequest)
	if err != nil {
		log.Print(err)
		respondWithError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	// Validate: Body is required
	if chirpRequest.Body == "" {
		respondWithError(w, http.StatusBadRequest, "Body is required")
		return
	}

	if len(chirpRequest.Body) > 140 {
		respondWithError(w, http.StatusBadRequest, "The chirp is too long")
		return
	}

	// Use the userID from the token - DO NOT parse from request body!
	chirpsDB := database.AddChirpsParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Body:      formatChirp(chirpRequest.Body),
		UserID:    userID, // Use the authenticated user ID from the token
	}

	chirp, err := cfg.db.AddChirps(r.Context(), chirpsDB)
	if err != nil {
		log.Printf("Database error while adding chirp: %v", err)
		if strings.Contains(err.Error(), "23503") || strings.Contains(err.Error(), "foreign key") {
			respondWithError(w, http.StatusBadRequest, "User does not exist")
			return
		}
		respondWithError(w, http.StatusInternalServerError, "Could not create chirp")
		return
	}

	response := chirpResponse{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}

	respondWithJSON(w, http.StatusCreated, response)
}

func (cfg *apiConfig) getChirps(w http.ResponseWriter, r *http.Request) {
	// Only allow GET
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	var dbChirps []database.Chirp
	var err error

	// Check for optional sort query parameter (default is asc)
	sort := r.URL.Query().Get("sort")
	if sort == "" {
		sort = "asc"
	}

	// Validate sort parameter
	if sort != "asc" && sort != "desc" {
		respondWithError(w, http.StatusBadRequest, "Invalid sort parameter: must be 'asc' or 'desc'")
		return
	}

	// Check for optional author_id query parameter
	authorID := r.URL.Query().Get("author_id")
	if authorID != "" {
		// Parse author_id as UUID and fetch chirps for that author
		authorUUID, err := uuid.Parse(authorID)
		if err != nil {
			respondWithError(w, http.StatusBadRequest, "Invalid author_id format")
			return
		}
		if sort == "desc" {
			dbChirps, err = cfg.db.GetChirpsByAuthorDesc(r.Context(), authorUUID)
		} else {
			dbChirps, err = cfg.db.GetChirpsByAuthor(r.Context(), authorUUID)
		}
	} else {
		// Fetch all chirps from the database
		if sort == "desc" {
			dbChirps, err = cfg.db.GetChirpsDesc(r.Context())
		} else {
			dbChirps, err = cfg.db.GetChirps(r.Context())
		}
	}

	if err != nil {
		log.Printf("Error fetching chirps: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not retrieve chirps")
		return
	}

	// Map to response struct
	response := make([]chirpResponse, len(dbChirps))
	for i, chirp := range dbChirps {
		response[i] = chirpResponse{
			ID:        chirp.ID,
			CreatedAt: chirp.CreatedAt,
			UpdatedAt: chirp.UpdatedAt,
			Body:      chirp.Body,
			UserID:    chirp.UserID,
		}
	}

	// Return as JSON array
	respondWithJSON(w, http.StatusOK, response)
}

func (cfg *apiConfig) GetOneChirp(w http.ResponseWriter, r *http.Request) {
	log.Printf("GetOneChirp called with path: %s", r.URL.Path)
	if r.Method != http.MethodGet {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	idStr := r.PathValue("chirpsID")
	if idStr == "" {
		respondWithError(w, http.StatusBadRequest, "Missing chirp id")
		return
	}

	// Parse as UUID
	chirpID, err := uuid.Parse(idStr)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid chirp ID format")
		return
	}

	// Fetch from database
	chirp, err := cfg.db.GetChirp(r.Context(), chirpID)
	if err != nil {
		// Check if chirp was not found
		if errors.Is(err, sql.ErrNoRows) {
			respondWithError(w, http.StatusNotFound, "Chirp not found")
			return
		}
		// Other database errors
		log.Printf("Error fetching chirp: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not retrieve chirp")
		return
	}

	response := chirpResponse{
		ID:        chirp.ID,
		CreatedAt: chirp.CreatedAt,
		UpdatedAt: chirp.UpdatedAt,
		Body:      chirp.Body,
		UserID:    chirp.UserID,
	}

	respondWithJSON(w, http.StatusOK, response)
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) metricsHandler(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	hits := cfg.fileserverHits.Load()

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, `<html>
  <body>
    <h1>Welcome, Chirpy Admin</h1>
    <p>Chirpy has been visited %d times!</p>
  </body>
</html>`, hits)
	log.Println("Method:", r.Method)
}

func (cfg *apiConfig) reset(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	err := cfg.db.DeleteAllUsers(r.Context())
	if err != nil {
		log.Printf("Reset error: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	cfg.fileserverHits.Store(0)
	value := cfg.fileserverHits.Load()

	w.Header().Set("Content-type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	fmt.Fprintf(w, "The value is now %d", value)
}

func Readyness(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte("OK"))
}

func buildCreateUserParams(email, password string) database.CreateUserParams {
	return database.CreateUserParams{
		ID:             uuid.New(),
		CreatedAt:      time.Now(),
		UpdatedAt:      time.Now(),
		Email:          email,
		HashedPassword: password,
	}
}

func (cfg *apiConfig) Login(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Parse JSON request
	var input LoginRequest
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// Default to 1 hour if missing or invalid
	if input.ExpiresInSecond < 1 {
		input.ExpiresInSecond = 3600
	}
	input.ExpiresInSecond = 3600

	// Lookup user by email
	user, err := cfg.db.LoginUser(r.Context(), input.Email)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Incorrect email or password")
		return
	}

	// Compare password with stored hash
	match, err := password.CheckPasswordHash(input.Password, user.HashedPassword)
	if err != nil || !match {
		respondWithError(w, http.StatusUnauthorized, "Incorrect email or password")
		return
	}

	// Create JWT access token
	expiresIn := time.Duration(input.ExpiresInSecond) * time.Second
	tokenString, err := password.MakeJWT(user.ID, cfg.jwtSECRET, expiresIn)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Failed to create token")
		return
	}

	// Generate a secure refresh token and store it in the database.
	// The refresh token is a 32-byte hex string that can be used to obtain a new access token.
	refreshTokenString, err := password.MakeRefreshToken()
	if err != nil {
		log.Printf("Error generating refresh token: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not create session")
		return
	}

	refreshParams := database.CreateRefreshTokenParams{
		Token:     refreshTokenString,
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		UserID:    user.ID,
		ExpiresAt: time.Now().Add(60 * 24 * time.Hour), // 60 days
		RevokedAt: sql.NullTime{Valid: false},
	}

	refreshToken, err := cfg.db.CreateRefreshToken(r.Context(), refreshParams)
	if err != nil {
		log.Printf("Error saving refresh token: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not create session")
		return
	}

	// Return user data with both access and refresh tokens
	respondWithJSON(w, http.StatusOK, map[string]interface{}{
		"id":            user.ID,
		"created_at":    user.CreatedAt,
		"updated_at":    user.UpdatedAt,
		"email":         user.Email,
		"is_chirpy_red": user.IsChirpyRed,
		"token":         tokenString,
		"refresh_token": refreshToken.Token,
	})
}

func (cfg *apiConfig) signup(w http.ResponseWriter, r *http.Request) {
	// Method check
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	//  Parse JSON request
	var input signupRequest
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// Validate
	if input.Email == "" {
		respondWithError(w, http.StatusBadRequest, "Email is required")
		return
	}

	if len(input.Password) < 2 || input.Password == "unset" {
		respondWithError(w, http.StatusBadRequest, "invalid password")
		return
	}

	password, err := password.HashPassword(input.Password)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Could not hash password")
	}

	//Build params
	params := buildCreateUserParams(input.Email, password)

	// Call the database
	user, err := cfg.db.CreateUser(r.Context(), params)
	if err != nil {
		// Check for duplicate email (PostgreSQL error code 23505)
		log.Printf("Database error: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not create user")
		return
	}

	response := User{
		ID:          user.ID,
		CreatedAt:   user.CreatedAt,
		UpdatedAt:   user.UpdatedAt,
		Email:       user.Email,
		IsChirpyRed: user.IsChirpyRed,
	}

	respondWithJSON(w, http.StatusCreated, response)
}

func (cfg *apiConfig) Refresh(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Extract refresh token from Authorization header using the helper
	refreshTokenString, err := password.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, err.Error())
		return
	}

	// Look up the refresh token in the database
	token, err := cfg.db.GetRefreshToken(r.Context(), refreshTokenString)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid or expired refresh token")
		return
	}

	// Check if token is expired
	if time.Now().After(token.ExpiresAt) {
		respondWithError(w, http.StatusUnauthorized, "Refresh token has expired")
		return
	}

	// Check if token is revoked (revoked_at is not NULL)
	if token.RevokedAt.Valid {
		respondWithError(w, http.StatusUnauthorized, "Refresh token has been revoked")
		return
	}

	// Create a new access token (JWT) valid for 1 hour
	accessToken, err := password.MakeJWT(token.UserID, cfg.jwtSECRET, time.Hour)
	if err != nil {
		log.Printf("Error creating access token: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not create access token")
		return
	}

	// Return the new access token
	respondWithJSON(w, http.StatusOK, map[string]string{
		"token": accessToken,
	})
}

func (cfg *apiConfig) Revoke(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Extract refresh token from Authorization header
	refreshTokenString, err := password.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, err.Error())
		return
	}

	// Look up the refresh token in the database
	token, err := cfg.db.GetRefreshToken(r.Context(), refreshTokenString)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid refresh token")
		return
	}

	// Check if token is already revoked
	if token.RevokedAt.Valid {
		respondWithError(w, http.StatusUnauthorized, "Refresh token has already been revoked")
		return
	}

	// Revoke the token by setting revoked_at to current time
	now := time.Now()
	err = cfg.db.RevokeRefreshToken(r.Context(), database.RevokeRefreshTokenParams{
		RevokedAt: sql.NullTime{
			Time:  now,
			Valid: true,
		},
		UpdatedAt: now,
		Token:     refreshTokenString,
	})
	if err != nil {
		log.Printf("Error revoking refresh token: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not revoke token")
		return
	}

	// Return 204 No Content on success
	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) UpdateData(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPut {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Parse JSON request
	var input updateRequest
	err := json.NewDecoder(r.Body).Decode(&input)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// Validate at least one field is provided
	if input.Email == "" && input.Password == "" {
		respondWithError(w, http.StatusBadRequest, "At least one field must be provided")
		return
	}

	// Extract access token from Authorization header
	accessTokenString, err := password.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, err.Error())
		return
	}

	// Validate JWT and extract user ID
	userID, err := password.ValidateJWT(accessTokenString, cfg.jwtSECRET)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid or expired token")
		return
	}

	// Hash password
	var hashedPassword string
	if input.Password != "" {
		hash, err := password.HashPassword(input.Password)
		if err != nil {
			log.Printf("Error hashing password: %v", err)
			respondWithError(w, http.StatusInternalServerError, "Could not update password")
			return
		}
		hashedPassword = hash
	}

	// Update user in database
	updatedUser, err := cfg.db.UpdateUser(r.Context(), database.UpdateUserParams{
		ID: userID,
		Email: sql.NullString{
			String: input.Email,
			Valid:  input.Email != "", // Only set if provided
		},
		Password: sql.NullString{
			String: hashedPassword,
			Valid:  input.Password != "", // Only set if provided
		},
	})
	if err != nil {
		log.Printf("Error updating user: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not update user")
		return
	}

	// Return updated user (without password)
	respondWithJSON(w, http.StatusOK, map[string]interface{}{
		"id":            updatedUser.ID,
		"created_at":    updatedUser.CreatedAt,
		"updated_at":    updatedUser.UpdatedAt,
		"email":         updatedUser.Email,
		"is_chirpy_red": updatedUser.IsChirpyRed,
	})
}

func (cfg *apiConfig) DeleteChirp(w http.ResponseWriter, r *http.Request) {
	// Check method
	if r.Method != http.MethodDelete {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Extract chirp ID from URL path
	// Expecting: /api/chirps/{chirpID}
	pathParts := strings.Split(r.URL.Path, "/")
	if len(pathParts) < 4 {
		respondWithError(w, http.StatusBadRequest, "Invalid URL path")
		return
	}
	chirpIDStr := pathParts[3]

	chirpID, err := uuid.Parse(chirpIDStr)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid chirp ID format")
		return
	}

	// Extract access token from Authorization header
	accessTokenString, err := password.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, err.Error())
		return
	}

	// Validate JWT and extract user ID
	userID, err := password.ValidateJWT(accessTokenString, cfg.jwtSECRET)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Invalid or expired token")
		return
	}

	// Get the chirp to check ownership
	chirp, err := cfg.db.GetChirp(r.Context(), chirpID)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			respondWithError(w, http.StatusNotFound, "Chirp not found")
			return
		}
		log.Printf("Error fetching chirp: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not fetch chirp")
		return
	}

	// Check if the user is the author
	if chirp.UserID != userID {
		respondWithError(w, http.StatusForbidden, "You are not authorized to delete this chirp")
		return
	}

	// Delete the chirp
	err = cfg.db.DeleteChirp(r.Context(), chirpID)
	if err != nil {
		log.Printf("Error deleting chirp: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not delete chirp")
		return
	}

	// Return 204 No Content on success
	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) PolkaWebhook(w http.ResponseWriter, r *http.Request) {
	// Check method
	if r.Method != http.MethodPost {
		respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		return
	}

	// Validate API key
	apiKey, err := password.GetAPIKey(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Missing or malformed API key")
		return
	}

	if apiKey != cfg.polkaKey {
		respondWithError(w, http.StatusUnauthorized, "Invalid API key")
		return
	}

	// Parse JSON request
	var input PolkaWebhookRequest
	err = json.NewDecoder(r.Body).Decode(&input)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid JSON")
		return
	}

	// If event is not "user.upgraded", ignore it (204)
	if input.Event != "user.upgraded" {
		w.WriteHeader(http.StatusNoContent)
		return
	}

	// Parse user ID from request
	userID, err := uuid.Parse(input.Data.UserID)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Invalid user ID format")
		return
	}

	// Check if user exists
	_, err = cfg.db.GetUserByID(r.Context(), userID)
	if err != nil {
		if strings.Contains(err.Error(), "no rows") {
			respondWithError(w, http.StatusNotFound, "User not found")
			return
		}
		log.Printf("Error fetching user: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not fetch user")
		return
	}

	// Update user's Chirpy Red status
	_, err = cfg.db.UpdateUserIsChirpyRed(r.Context(), userID)
	if err != nil {
		log.Printf("Error updating user: %v", err)
		respondWithError(w, http.StatusInternalServerError, "Could not update user")
		return
	}

	// Return 204 No Content on success
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	jwtSecret := os.Getenv("JWTSECRET")
	polkaKey := os.Getenv("POLKA_KEY")
	db, err := sql.Open("postgres", dbURL)

	dbQueries := database.New(db)

	apiCfg := &apiConfig{
		db:        dbQueries,
		jwtSECRET: jwtSecret,
		polkaKey:  polkaKey,
	}

	mux := http.NewServeMux()
	fs := http.FileServer(http.Dir("."))

	mux.HandleFunc("/api/healthz", Readyness)
	mux.Handle("/", apiCfg.middlewareMetricsInc(fs))
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app/", fs)))
	mux.HandleFunc("/admin/metrics", apiCfg.metricsHandler)
	mux.HandleFunc("/admin/reset", apiCfg.reset)
	mux.HandleFunc("/api/users", apiCfg.signup)
	mux.HandleFunc("GET /api/chirps/{chirpsID}", apiCfg.GetOneChirp)
	mux.HandleFunc("POST /api/login", apiCfg.Login)
	mux.HandleFunc("POST /api/refresh", apiCfg.Refresh)
	mux.HandleFunc("POST /api/revoke", apiCfg.Revoke)
	mux.HandleFunc("PUT /api/users", apiCfg.UpdateData)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.DeleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.PolkaWebhook)
	mux.HandleFunc("/api/chirps", func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet:
			apiCfg.getChirps(w, r)
		case http.MethodPost:
			apiCfg.CreateChirp(w, r)
		default:
			respondWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
		}
	})
	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	err = server.ListenAndServe()
	if err != nil {
		log.Fatal(err)
	}
}
