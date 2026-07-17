package auth

import (
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"
)

type Manager struct {
	mu     sync.RWMutex
	hash   string
	tokens map[string]bool
}

func New(bcryptHash string) *Manager {
	return &Manager{hash: bcryptHash, tokens: make(map[string]bool)}
}

func randToken() string {
	b := make([]byte, 24)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (m *Manager) Login(password string) (string, bool) {
	m.mu.RLock()
	h := m.hash
	m.mu.RUnlock()
	if h != "" {
		if bcrypt.CompareHashAndPassword([]byte(h), []byte(password)) != nil {
			return "", false
		}
	}
	tok := randToken()
	m.mu.Lock()
	m.tokens[tok] = true
	m.mu.Unlock()
	return tok, true
}

func (m *Manager) Valid(token string) bool {
	m.mu.RLock()
	defer m.mu.RUnlock()
	return m.tokens[token]
}

func (m *Manager) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if tok == "" || !m.Valid(tok) {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

func (m *Manager) SetPassword(old, newPw string) (string, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.hash != "" {
		if bcrypt.CompareHashAndPassword([]byte(m.hash), []byte(old)) != nil {
			return "", false
		}
	}
	nh, err := bcrypt.GenerateFromPassword([]byte(newPw), bcrypt.DefaultCost)
	if err != nil {
		return "", false
	}
	m.hash = string(nh)
	m.tokens = make(map[string]bool)
	return m.hash, true
}
