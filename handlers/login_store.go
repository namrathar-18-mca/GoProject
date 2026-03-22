package handlers

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

const (
	RoleUser  = "user"
	RoleAdmin = "admin"
)

var (
	ErrInvalidCredentials = errors.New("invalid credentials")
	ErrUserExists         = errors.New("user already exists")
	ErrInvalidInput       = errors.New("invalid input")
)

// AuthIdentity is the public user shape returned to API clients.
type AuthIdentity struct {
	Name  string `json:"name"`
	Email string `json:"email"`
	Role  string `json:"role"`
}

type loginUserRecord struct {
	Name         string     `json:"name"`
	Email        string     `json:"email"`
	Role         string     `json:"role"`
	PasswordHash string     `json:"password_hash"`
	CreatedAt    time.Time  `json:"created_at"`
	UpdatedAt    time.Time  `json:"updated_at"`
	LastLoginAt  *time.Time `json:"last_login_at,omitempty"`
}

type loginSnapshot struct {
	Version int               `json:"version"`
	Users   []loginUserRecord `json:"users"`
}

// LoginStore persists user login details to a JSON file with bcrypt hashes.
type LoginStore struct {
	mu    sync.RWMutex
	path  string
	users map[string]loginUserRecord
}

func NewLoginStore(path string) (*LoginStore, error) {
	cleanPath := strings.TrimSpace(path)
	if cleanPath == "" {
		return nil, fmt.Errorf("login store path is required")
	}

	store := &LoginStore{
		path:  cleanPath,
		users: make(map[string]loginUserRecord),
	}

	if err := store.load(); err != nil {
		return nil, err
	}

	return store, nil
}

func (s *LoginStore) RegisterUser(name, email, password string) (AuthIdentity, error) {
	cleanName := strings.TrimSpace(name)
	cleanEmail := normalizeEmail(email)

	if cleanName == "" || !isValidEmail(cleanEmail) || len(password) < 4 {
		return AuthIdentity{}, ErrInvalidInput
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return AuthIdentity{}, fmt.Errorf("hash password: %w", err)
	}

	now := time.Now().UTC()

	s.mu.Lock()
	defer s.mu.Unlock()

	if _, exists := s.users[cleanEmail]; exists {
		return AuthIdentity{}, ErrUserExists
	}

	rec := loginUserRecord{
		Name:         cleanName,
		Email:        cleanEmail,
		Role:         RoleUser,
		PasswordHash: string(hash),
		CreatedAt:    now,
		UpdatedAt:    now,
	}
	s.users[cleanEmail] = rec

	if err := s.persistLocked(); err != nil {
		delete(s.users, cleanEmail)
		return AuthIdentity{}, err
	}

	return AuthIdentity{Name: rec.Name, Email: rec.Email, Role: rec.Role}, nil
}

func (s *LoginStore) Authenticate(email, password string) (AuthIdentity, error) {
	cleanEmail := normalizeEmail(email)
	if !isValidEmail(cleanEmail) || password == "" {
		return AuthIdentity{}, ErrInvalidCredentials
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.users[cleanEmail]
	if !exists {
		return AuthIdentity{}, ErrInvalidCredentials
	}

	if err := bcrypt.CompareHashAndPassword([]byte(rec.PasswordHash), []byte(password)); err != nil {
		return AuthIdentity{}, ErrInvalidCredentials
	}

	now := time.Now().UTC()
	rec.LastLoginAt = &now
	rec.UpdatedAt = now
	s.users[cleanEmail] = rec

	if err := s.persistLocked(); err != nil {
		return AuthIdentity{}, err
	}

	return AuthIdentity{Name: rec.Name, Email: rec.Email, Role: rec.Role}, nil
}

// EnsureAdmin creates the admin account when missing.
func (s *LoginStore) EnsureAdmin(email, password string) error {
	cleanEmail := normalizeEmail(email)
	if !isValidEmail(cleanEmail) || len(password) < 4 {
		return ErrInvalidInput
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	rec, exists := s.users[cleanEmail]
	if exists {
		changed := false
		if rec.Role != RoleAdmin {
			rec.Role = RoleAdmin
			changed = true
		}
		if strings.TrimSpace(rec.Name) == "" {
			rec.Name = "Admin"
			changed = true
		}
		if rec.CreatedAt.IsZero() {
			rec.CreatedAt = time.Now().UTC()
			changed = true
		}
		if rec.PasswordHash == "" {
			hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
			if err != nil {
				return fmt.Errorf("hash admin password: %w", err)
			}
			rec.PasswordHash = string(hash)
			changed = true
		}
		if !changed {
			return nil
		}
		rec.UpdatedAt = time.Now().UTC()
		s.users[cleanEmail] = rec
		return s.persistLocked()
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("hash admin password: %w", err)
	}

	now := time.Now().UTC()
	s.users[cleanEmail] = loginUserRecord{
		Name:         "Admin",
		Email:        cleanEmail,
		Role:         RoleAdmin,
		PasswordHash: string(hash),
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	return s.persistLocked()
}

func (s *LoginStore) load() error {
	payload, err := os.ReadFile(s.path)
	if err != nil {
		if os.IsNotExist(err) {
			return s.persistEmptyFile()
		}
		return fmt.Errorf("read login store: %w", err)
	}

	if len(strings.TrimSpace(string(payload))) == 0 {
		return nil
	}

	var snap loginSnapshot
	if err := json.Unmarshal(payload, &snap); err != nil {
		return fmt.Errorf("decode login store: %w", err)
	}

	for _, rec := range snap.Users {
		email := normalizeEmail(rec.Email)
		if !isValidEmail(email) || strings.TrimSpace(rec.PasswordHash) == "" {
			continue
		}

		role := strings.ToLower(strings.TrimSpace(rec.Role))
		if role != RoleAdmin {
			role = RoleUser
		}

		rec.Email = email
		rec.Role = role
		rec.Name = strings.TrimSpace(rec.Name)
		if rec.CreatedAt.IsZero() {
			rec.CreatedAt = time.Now().UTC()
		}
		if rec.UpdatedAt.IsZero() {
			rec.UpdatedAt = rec.CreatedAt
		}

		s.users[email] = rec
	}

	return nil
}

func (s *LoginStore) persistEmptyFile() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.persistLocked()
}

func (s *LoginStore) persistLocked() error {
	snapshot := loginSnapshot{
		Version: 1,
		Users:   make([]loginUserRecord, 0, len(s.users)),
	}

	for _, rec := range s.users {
		snapshot.Users = append(snapshot.Users, rec)
	}

	sort.Slice(snapshot.Users, func(i, j int) bool {
		if snapshot.Users[i].CreatedAt.Equal(snapshot.Users[j].CreatedAt) {
			return snapshot.Users[i].Email < snapshot.Users[j].Email
		}
		return snapshot.Users[i].CreatedAt.Before(snapshot.Users[j].CreatedAt)
	})

	payload, err := json.MarshalIndent(snapshot, "", "  ")
	if err != nil {
		return fmt.Errorf("encode login store: %w", err)
	}

	if err := os.MkdirAll(filepath.Dir(s.path), 0o755); err != nil {
		return fmt.Errorf("prepare login store directory: %w", err)
	}

	tmpPath := s.path + ".tmp"
	if err := os.WriteFile(tmpPath, payload, 0o644); err != nil {
		return fmt.Errorf("write login store temp file: %w", err)
	}

	_ = os.Remove(s.path)
	if err := os.Rename(tmpPath, s.path); err != nil {
		_ = os.Remove(tmpPath)
		return fmt.Errorf("replace login store file: %w", err)
	}

	return nil
}

func normalizeEmail(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func isValidEmail(email string) bool {
	return strings.Contains(email, "@") && len(email) >= 5 && len(email) <= 160
}
