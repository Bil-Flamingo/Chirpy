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

	"github.com/Bil-Flamingo/Chirpy/internal/auth"
	"github.com/Bil-Flamingo/Chirpy/internal/database"
	"github.com/google/uuid"
	"github.com/joho/godotenv"
	_ "github.com/lib/pq"
)

type apiConfig struct {
	fileserverHits atomic.Int32
	db             *database.Queries
	platform       string
	secret         string
	polkaKey       string
}

func (cfg *apiConfig) middlewareMetricsInc(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		cfg.fileserverHits.Add(1)
		next.ServeHTTP(w, r)
	})
}

func (cfg *apiConfig) handleClear(w http.ResponseWriter, r *http.Request) {
	if cfg.platform != "dev" {
		w.WriteHeader(http.StatusForbidden)
	} else {
		ctx := r.Context()
		err := cfg.db.ResetUsers(ctx)
		if err != nil {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		cfg.fileserverHits.Store(0)
		w.WriteHeader(http.StatusOK)
	}
}

func (cfg *apiConfig) handleMetrics(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(fmt.Sprintf("Hits: %d", cfg.fileserverHits.Load())))
}

type user struct {
	ID          uuid.UUID `json:"id"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
	Email       string    `json:"email"`
	Access      string    `json:"token"`
	Refresh     string    `json:"refresh_token"`
	IsChirpyRed bool      `json:"is_chirpy_red"`
}

func (cfg *apiConfig) createUser(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(r.Body)
	var params parameters
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't decode parameters", err)
		return
	}
	hash, err := auth.HashPassword(params.Password)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't hash password", err)
		return
	}
	ctx := r.Context()
	usr, err := cfg.db.CreateUser(ctx, database.CreateUserParams{params.Email, hash})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldnt create user", err)
		return
	}
	newUser := user{
		ID:          usr.ID,
		CreatedAt:   usr.CreatedAt,
		UpdatedAt:   usr.UpdatedAt,
		Email:       usr.Email,
		IsChirpyRed: usr.IsChirpyRed,
	}
	respondWithJSON(w, http.StatusCreated, newUser)
}

type chirp struct {
	ID        uuid.UUID `json:"id"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Body      string    `json:"body"`
	UserID    uuid.UUID `json:"user_id"`
}

func (cfg *apiConfig) createChirp(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Body   string    `json:"body"`
		UserID uuid.UUID `json:"user_id"`
		Token  string    `json:"token"`
	}
	bearTok, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}
	userID, err := auth.ValidateJWT(bearTok, cfg.secret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}
	decoder := json.NewDecoder(r.Body)
	params := parameters{}
	err = decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't decode parameters", err)
		return
	}
	const maxChirpLength = 140
	if len(params.Body) > maxChirpLength {
		respondWithError(w, http.StatusBadRequest, "Chirp is too long", nil)
		return
	}
	splitString := strings.Split(params.Body, " ")
	for i, word := range splitString {
		if strings.ToLower(word) == "kerfuffle" {
			splitString[i] = "****"
		}
		if strings.ToLower(word) == "sharbert" {
			splitString[i] = "****"
		}
		if strings.ToLower(word) == "fornax" {
			splitString[i] = "****"
		}
	}
	newBody := strings.Join(splitString, " ")
	ctx := r.Context()
	chp, err := cfg.db.CreateChirp(ctx, database.CreateChirpParams{
		Body:   newBody,
		UserID: userID,
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldnt create chirp", err)
		return
	}
	newChirp := chirp{
		ID:        chp.ID,
		CreatedAt: chp.CreatedAt,
		UpdatedAt: chp.UpdatedAt,
		Body:      chp.Body,
		UserID:    userID,
	}
	respondWithJSON(w, http.StatusCreated, newChirp)
}

func (cfg *apiConfig) getChirps(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	chirps, err := cfg.db.GetChirps(ctx)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't retrieve chirps", err)
		return
	}
	allChirps := []chirp{}
	for _, chp := range chirps {
		allChirps = append(allChirps, chirp{
			ID:        chp.ID,
			CreatedAt: chp.CreatedAt,
			UpdatedAt: chp.UpdatedAt,
			Body:      chp.Body,
			UserID:    chp.UserID})
	}
	respondWithJSON(w, http.StatusOK, allChirps)
}

func (cfg *apiConfig) getChirp(w http.ResponseWriter, r *http.Request) {
	chirpID := r.PathValue("chirpID")
	ctx := r.Context()
	id, err := uuid.Parse(chirpID)
	if err != nil {
		respondWithError(w, 404, "Couldn't retrieve parse UUID", err)
		return
	}
	chp, err := cfg.db.GetChirp(ctx, id)
	if err != nil {
		respondWithError(w, 404, "Couldn't retrieve chirp", err)
		return
	}
	foundChirp := chirp{
		ID:        chp.ID,
		CreatedAt: chp.CreatedAt,
		UpdatedAt: chp.UpdatedAt,
		Body:      chp.Body,
		UserID:    chp.UserID}
	respondWithJSON(w, http.StatusOK, foundChirp)
}

func (cfg *apiConfig) LogIn(w http.ResponseWriter, r *http.Request) {
	type parameters struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	decoder := json.NewDecoder(r.Body)
	var params parameters
	err := decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't decode parameters", err)
		return
	}
	pass := params.Password
	ctx := r.Context()
	usr, err := cfg.db.GetUser(ctx, params.Email)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't locate pass hash", err)
		return
	}
	hash := usr.HashedPassword
	match, err := auth.CheckPasswordHash(pass, hash)
	if err != nil || !match {
		respondWithError(w, http.StatusUnauthorized, "Couldn't verify password", err)
		return
	}
	refresh := auth.MakeRefreshToken()
	_, err = cfg.db.GenerateRefresh(ctx, database.GenerateRefreshParams{
		Token:     refresh,
		UserID:    usr.ID,
		ExpiresAt: time.Now().UTC().Add(time.Hour * 24 * 60),
	})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't save refresh token", err)
		return
	}
	tok, err := auth.MakeJWT(usr.ID, cfg.secret, 1*time.Hour)
	if err != nil {
		respondWithError(w, 500, "failed to generate JWT", err)
		return
	}
	response := user{
		ID:          usr.ID,
		CreatedAt:   usr.CreatedAt,
		UpdatedAt:   usr.UpdatedAt,
		Email:       usr.Email,
		Access:      tok,
		Refresh:     refresh,
		IsChirpyRed: usr.IsChirpyRed,
	}
	respondWithJSON(w, http.StatusOK, response)
}

func respondWithError(w http.ResponseWriter, code int, msg string, err error) {
	if err != nil {
		log.Println(err)
	}
	if code > 499 {
		log.Printf("Responding with 5XX error: %s", msg)
	}
	type errorResponse struct {
		Error string `json:"error"`
	}
	respondWithJSON(w, code, errorResponse{
		Error: msg,
	})
}

func respondWithJSON(w http.ResponseWriter, code int, payload interface{}) {
	w.Header().Set("Content-Type", "application/json")
	dat, err := json.Marshal(payload)
	if err != nil {
		log.Printf("Error marshalling JSON: %s", err)
		w.WriteHeader(500)
		return
	}
	w.WriteHeader(code)
	w.Write(dat)
}

func (cfg *apiConfig) Refresh(w http.ResponseWriter, r *http.Request) {
	type response struct {
		Access string `json:"token"`
	}
	refresh, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "No token found", err)
		return
	}
	user, err := cfg.db.GetUserFromRefresh(r.Context(), refresh)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't get user from refresh token", err)
		return
	}
	access, err := auth.MakeJWT(
		user.ID,
		cfg.secret,
		time.Hour,
	)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldn't validate access token", err)
	}
	respondWithJSON(w, http.StatusOK, response{
		Access: access,
	})
}

func (cfg *apiConfig) Revoke(w http.ResponseWriter, r *http.Request) {
	refresh, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Couldn't get token", err)
		return
	}
	_, err = cfg.db.RevokeRefresh(r.Context(), refresh)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't revoke refresh key", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (cfg *apiConfig) UpdateDetails(w http.ResponseWriter, r *http.Request) {
	bearTok, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}
	var userID uuid.UUID
	userID, err = auth.ValidateJWT(bearTok, cfg.secret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}
	type parameters struct {
		NewEmail    string `json:"email"`
		NewPassword string `json:"password"`
	}
	decoder := json.NewDecoder(r.Body)
	var params parameters
	err = decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Incorrect details", err)
		return
	}
	var hash string
	hash, err = auth.HashPassword(params.NewPassword)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldn't hash password", err)
		return
	}
	ctx := r.Context()
	var dbUser database.User
	dbUser, err = cfg.db.UpdateDetails(ctx, database.UpdateDetailsParams{ID: userID, HashedPassword: hash, Email: params.NewEmail})
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Couldnt update user", err)
		return
	}
	updatedUser := user{
		ID:          dbUser.ID,
		CreatedAt:   dbUser.CreatedAt,
		UpdatedAt:   dbUser.UpdatedAt,
		Email:       dbUser.Email,
		IsChirpyRed: dbUser.IsChirpyRed,
	}
	respondWithJSON(w, http.StatusOK, updatedUser)
}

func (cfg *apiConfig) DeleteChirp(w http.ResponseWriter, r *http.Request) {
	chirpID, err := uuid.Parse(r.PathValue("chirpID"))
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Couldnt parse chirpID", err)
		return
	}
	bearTok, err := auth.GetBearerToken(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Unauthorized", err)
		return
	}
	var userID uuid.UUID
	userID, err = auth.ValidateJWT(bearTok, cfg.secret)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "Couldnt validate access token", err)
		return
	}
	ctx := r.Context()
	var chirp database.Chirp
	chirp, err = cfg.db.GetChirp(ctx, chirpID)
	if err != nil {
		respondWithError(w, http.StatusNotFound, "Chirp not found", err)
		return
	}
	if chirp.UserID != userID {
		respondWithError(w, http.StatusForbidden, "Only the original poster can delete their chirp", err)
		return
	}
	err = cfg.db.DeleteChirp(ctx, chirpID)
	if err != nil {
		respondWithError(w, http.StatusInternalServerError, "Chirp not found", err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
	return
}

func (cfg *apiConfig) UpgradeUser(w http.ResponseWriter, r *http.Request) {

	//get apiKey from header usingdb.auth....
	key, err := auth.GetAPIKey(r.Header)
	if err != nil {
		respondWithError(w, http.StatusUnauthorized, "No API Key found", err)
		return
	}
	// compare against "polkaKey"
	// if err, return 401
	if key != cfg.polkaKey {
		respondWithError(w, http.StatusUnauthorized, "No correct API Key", nil)
		return
	}

	type event struct {
		Event string `json:"event"`
		Data  struct {
			UserID uuid.UUID `json:"user_id"`
		} `json:"data"`
	}
	decoder := json.NewDecoder(r.Body)
	var params event
	err = decoder.Decode(&params)
	if err != nil {
		respondWithError(w, http.StatusBadRequest, "Couldn't decode parameters", err)
		return
	}
	if params.Event != "user.upgraded" {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	ctx := r.Context()
	var rowsUpdated int64
	rowsUpdated = 0
	if params.Event == "user.upgraded" {
		rowsUpdated, err = cfg.db.UpgradeUser(ctx, params.Data.UserID)
		if err != nil {
			respondWithError(w, http.StatusInternalServerError, "Couldn't upgrade user", err)
			return
		}
	}
	if rowsUpdated == 0 {
		respondWithError(w, http.StatusNotFound, "User not found", nil)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func main() {
	godotenv.Load()
	dbURL := os.Getenv("DB_URL")
	platform := os.Getenv("PLATFORM")
	db, err := sql.Open("postgres", dbURL)
	if err != nil {
		log.Fatal(err)
	}
	dbQueries := database.New(db)

	dir := http.Dir(".")
	apiCfg := &apiConfig{
		db:       dbQueries,
		platform: platform,
		secret:   os.Getenv("SECRET"),
		polkaKey: os.Getenv("POLKA_KEY"),
	}
	mux := http.NewServeMux()
	srv := &http.Server{
		Addr:    ":8080",
		Handler: mux,
	}
	handler := http.FileServer(dir)

	mux.Handle("/app/", apiCfg.middlewareMetricsInc(http.StripPrefix("/app", handler)))
	mux.HandleFunc("GET /api/healthz", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(fmt.Sprintf("OK")))
	})
	mux.HandleFunc("GET /admin/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(fmt.Sprintf(`<html>

<body>
<h1>Welcome, Chirpy Admin</h1>
<p>Chirpy has been visited %d times!</p>
</body>
</html>`, apiCfg.fileserverHits.Load())))
	})
	mux.HandleFunc("POST /admin/reset", apiCfg.handleClear)
	mux.HandleFunc("POST /api/users", apiCfg.createUser)
	mux.HandleFunc("POST /api/chirps", apiCfg.createChirp)
	mux.HandleFunc("GET /api/chirps", apiCfg.getChirps)
	mux.HandleFunc("GET /api/chirps/{chirpID}", apiCfg.getChirp)
	mux.HandleFunc("POST /api/login", apiCfg.LogIn)
	mux.HandleFunc("POST /api/refresh", apiCfg.Refresh)
	mux.HandleFunc("POST /api/revoke", apiCfg.Revoke)
	mux.HandleFunc("PUT /api/users", apiCfg.UpdateDetails)
	mux.HandleFunc("DELETE /api/chirps/{chirpID}", apiCfg.DeleteChirp)
	mux.HandleFunc("POST /api/polka/webhooks", apiCfg.UpgradeUser)

	log.Fatal(srv.ListenAndServe())
}
