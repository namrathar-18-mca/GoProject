package unit4

import (
	"encoding/json"
	"fmt"

	"golang.org/x/crypto/bcrypt"
)

// Counter demonstrates pointer usage.
type Counter struct {
	Value int `json:"value"`
}

// IncrementByValue shows call by value (original is unchanged).
func IncrementByValue(c Counter) {
	c.Value++
}

// IncrementByPointer shows call by pointer (original is changed).
func IncrementByPointer(c *Counter) {
	if c == nil {
		return
	}
	c.Value++
}

// NewCounter demonstrates returning pointers from functions.
func NewCounter(initial int) *Counter {
	return &Counter{Value: initial}
}

// UserLoginRecord demonstrates JSON marshal/unmarshal model.
type UserLoginRecord struct {
	Name         string `json:"name"`
	Email        string `json:"email"`
	PasswordHash string `json:"password_hash"`
}

func MarshalRecord(record UserLoginRecord) ([]byte, error) {
	return json.Marshal(record)
}

func UnmarshalRecord(payload []byte) (UserLoginRecord, error) {
	var out UserLoginRecord
	if err := json.Unmarshal(payload, &out); err != nil {
		return UserLoginRecord{}, err
	}
	return out, nil
}

// HashPassword demonstrates bcrypt hashing.
func HashPassword(password string) (string, error) {
	if len(password) < 4 {
		return "", fmt.Errorf("password too short")
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return string(hash), nil
}

// VerifyPassword validates plain text against bcrypt hash.
func VerifyPassword(hash, password string) bool {
	if hash == "" || password == "" {
		return false
	}
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(password)) == nil
}
