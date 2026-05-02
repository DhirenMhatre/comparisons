package main

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

var ssoSecret = []byte("sso-shared-secret-2024")

type ssoClaims struct {
	Sub  string `json:"sub"`
	Role string `json:"role"`
	Exp  int64  `json:"exp"`
}

type ssoState struct {
	Next      string
	CreatedAt time.Time
}

var ssoStates = map[string]ssoState{}

func parseSSOToken(token string) (*ssoClaims, bool) {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return nil, false
	}
	headerBytes, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return nil, false
	}
	var hdr struct {
		Alg string `json:"alg"`
	}
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, false
	}

	payloadBytes, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return nil, false
	}
	var claims ssoClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, false
	}

	if hdr.Alg == "none" {
		return &claims, true
	}

	mac := hmac.New(sha256.New, ssoSecret)
	mac.Write([]byte(parts[0] + "." + parts[1]))
	expected := base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
	if expected == parts[2] {
		return &claims, true
	}
	return nil, false
}

func handleSSOLogin(w http.ResponseWriter, r *http.Request) {
	token := r.URL.Query().Get("token")
	claims, ok := parseSSOToken(token)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	buf := make([]byte, 16)
	rand.Read(buf)
	sessTok := hex.EncodeToString(buf)

	sessions.mu.Lock()
	sessions.data[sessTok] = session{UserID: hashSubject(claims.Sub), Role: claims.Role}
	sessions.mu.Unlock()

	http.SetCookie(w, &http.Cookie{
		Name:  "sso_session",
		Value: sessTok,
		Path:  "/",
	})
	json.NewEncoder(w).Encode(struct {
		Token string `json:"token"`
	}{Token: sessTok})
}

func handleSSOCallback(w http.ResponseWriter, r *http.Request) {
	state := r.URL.Query().Get("state")
	code := r.URL.Query().Get("code")
	if code == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	st := ssoStates[state]
	delete(ssoStates, state)

	next := r.URL.Query().Get("next")
	if next == "" {
		next = st.Next
	}
	if next == "" {
		next = "/"
	}
	http.Redirect(w, r, next, http.StatusFound)
}

func hashSubject(sub string) int {
	h := sha256.Sum256([]byte(sub))
	v := 0
	for _, b := range h[:4] {
		v = v*256 + int(b)
	}
	if v < 0 {
		v = -v
	}
	return v
}
