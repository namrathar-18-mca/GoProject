package handlers

import (
	"encoding/json"
	"errors"
	"net/http"
)

// AuthHandler provides signup/login APIs backed by LoginStore.
type AuthHandler struct {
	auth *LoginStore
}

func NewAuthHandler(auth *LoginStore) *AuthHandler {
	return &AuthHandler{auth: auth}
}

type signupRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

type loginRequest struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

// Signup handles POST /api/auth/signup.
func (h *AuthHandler) Signup(w http.ResponseWriter, r *http.Request) {
	var req signupRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	identity, err := h.auth.RegisterUser(req.Name, req.Email, req.Password)
	if err != nil {
		switch {
		case errors.Is(err, ErrUserExists):
			respondError(w, http.StatusConflict, "account already exists")
		case errors.Is(err, ErrInvalidInput):
			respondError(w, http.StatusBadRequest, "valid name, email and password (min 4 characters) are required")
		default:
			respondError(w, http.StatusInternalServerError, "could not save account")
		}
		return
	}

	respondJSON(w, http.StatusCreated, identity)
}

// Login handles POST /api/auth/login.
func (h *AuthHandler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		respondError(w, http.StatusBadRequest, "invalid JSON body")
		return
	}

	identity, err := h.auth.Authenticate(req.Email, req.Password)
	if err != nil {
		if errors.Is(err, ErrInvalidCredentials) {
			respondError(w, http.StatusUnauthorized, "invalid credentials")
			return
		}
		respondError(w, http.StatusInternalServerError, "login store unavailable")
		return
	}

	respondJSON(w, http.StatusOK, identity)
}
