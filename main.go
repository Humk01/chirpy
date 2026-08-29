package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/Humk01/chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
}

type ErrorJson struct {
	Error string `json:"error"`
}

type ChirpRequest struct {
	Body string `json:"body"`
}

type ChirpResponse struct {
	CleanedBody string `json:"cleaned_body"`
}

type signupRequest struct {
	Email string `json:"email"`
}

type User struct {
	ID             uuid.UUID `json:"id"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
	Email          string    `json:"email"`
	HashedPassword string    `json:"-"` // "-" means EXCLUDE from JSON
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

func respondeWithError(w http.ResponseWriter, code int, msg string) {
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

func validateChirp(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	w.Header().Set("Content-Type", "application/json; charset=utf-8")

	var chirpRequest ChirpRequest
	err := json.NewDecoder(r.Body).Decode(&chirpRequest)
	if err != nil {
		log.Print(err)
		respondeWithError(w, http.StatusBadRequest, "invalid JSON")
		return
	}

	if len(chirpRequest.Body) > 140 {
		respondeWithError(w, http.StatusBadRequest, "The chirp is too long")
		return
	}

	chirpResponse := ChirpResponse{
		CleanedBody: formatChirp(chirpRequest.Body),
	}
	respondWithJSON(w, http.StatusOK, chirpResponse)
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

func buildCreateUserParams(email string) database.CreateUserParams {
	return database.CreateUserParams{
		ID:        uuid.New(),
		CreatedAt: time.Now(),
		UpdatedAt: time.Now(),
		Email:     email,
	}
}

func (cfg *apiConfig) signup(w http.ResponseWriter, r *http.Request) {
    // Method check
    if r.Method != http.MethodPost {
        w.Header().Set("Allow", http.MethodPost)
        respondeWithError(w, http.StatusMethodNotAllowed, "Method not allowed")
        return
    }

    //  Parse JSON request
    var input signupRequest
    err := json.NewDecoder(r.Body).Decode(&input)
    if err != nil {
        respondeWithError(w, http.StatusBadRequest, "Invalid JSON")
        return
    }

    // Validate
    if input.Email == "" {
        respondeWithError(w, http.StatusBadRequest, "Email is required")
        return
    }

    //Build params
    params := buildCreateUserParams(input.Email)

    // Call the database
    user, err := cfg.db.CreateUser(r.Context(), params)
    if err != nil {
        // Check for duplicate email (PostgreSQL error code 23505)
        log.Printf("Database error: %v", err)
        respondeWithError(w, http.StatusInternalServerError, "Could not create user")
        return
    }


    response := User{
        ID:        user.ID,
        CreatedAt: user.CreatedAt,
        UpdatedAt: user.UpdatedAt,
        Email:     user.Email,
    }

    respondWithJSON(w, http.StatusCreated, response)
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	db, err := sql.Open("postgres", dbURL)

	dbQueries := database.New(db)

	apiCfg := &apiConfig{
		db: dbQueries,
	}

	mux := http.NewServeMux()
	fs := http.FileServer(http.Dir("."))

	mux.HandleFunc("/api/healthz", Readyness)
	mux.Handle("/", apiCfg.middlewareMetricsInc(fs))
	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app/", fs)))
	mux.HandleFunc("/admin/metrics", apiCfg.metricsHandler)
	mux.HandleFunc("/admin/reset", apiCfg.reset)
	mux.HandleFunc("/api/validate_chirp", validateChirp)
	mux.HandleFunc("/api/users", apiCfg.signup)
	server := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}

	err = server.ListenAndServe()
	if err != nil {
		log.Fatal(err)
	}
}
