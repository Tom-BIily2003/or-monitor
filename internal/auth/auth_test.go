package auth

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"golang.org/x/crypto/bcrypt"
)

func hashOf(pw string) string {
	h, _ := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(h)
}

func TestLoginAndValid(t *testing.T) {
	m := New(hashOf("secret"))
	if _, ok := m.Login("wrong"); ok {
		t.Fatal("wrong password should fail")
	}
	tok, ok := m.Login("secret")
	if !ok || tok == "" {
		t.Fatal("correct password should issue token")
	}
	if !m.Valid(tok) {
		t.Fatal("issued token should be valid")
	}
	if m.Valid("garbage") {
		t.Fatal("garbage token invalid")
	}
}

func TestMiddleware(t *testing.T) {
	m := New(hashOf("secret"))
	tok, _ := m.Login("secret")
	h := m.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(200) }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/api/v1/x", nil))
	if rec.Code != 401 {
		t.Fatalf("no token → 401, got %d", rec.Code)
	}
	req := httptest.NewRequest("GET", "/api/v1/x", nil)
	req.Header.Set("Authorization", "Bearer "+tok)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != 200 {
		t.Fatalf("valid token → 200, got %d", rec2.Code)
	}
}

func TestSetPassword(t *testing.T) {
	m := New(hashOf("old"))
	if _, ok := m.SetPassword("bad", "new"); ok {
		t.Fatal("wrong old password should fail")
	}
	nh, ok := m.SetPassword("old", "new")
	if !ok || bcrypt.CompareHashAndPassword([]byte(nh), []byte("new")) != nil {
		t.Fatal("new bcrypt should verify against new password")
	}
}
