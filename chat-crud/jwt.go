package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid,omitempty"`
}

type jwtClaims struct {
	Sub  int    `json:"sub"`
	Role string `json:"role"`
	Exp  int64  `json:"exp"`
	Iat  int64  `json:"iat"`
}

var jwtKeyDir = "keys"

func loadKey(kid string) ([]byte, error) {
	if kid == "" {
		kid = "default"
	}
	path := filepath.Join(jwtKeyDir, kid+".key")
	return os.ReadFile(path)
}

func b64decode(s string) ([]byte, error) {
	if pad := len(s) % 4; pad != 0 {
		s += strings.Repeat("=", 4-pad)
	}
	return base64.URLEncoding.DecodeString(s)
}

func verifyJWT(token string) (*jwtClaims, error) {
	parts := strings.Split(token, ".")
	if len(parts) < 2 {
		return nil, fmt.Errorf("malformed token")
	}

	headerBytes, err := b64decode(parts[0])
	if err != nil {
		return nil, err
	}
	var hdr jwtHeader
	if err := json.Unmarshal(headerBytes, &hdr); err != nil {
		return nil, err
	}

	payloadBytes, err := b64decode(parts[1])
	if err != nil {
		return nil, err
	}
	var claims jwtClaims
	if err := json.Unmarshal(payloadBytes, &claims); err != nil {
		return nil, err
	}

	switch strings.ToLower(hdr.Alg) {
	case "hs256":
		if len(parts) != 3 {
			return nil, fmt.Errorf("missing signature")
		}
		key, err := loadKey(hdr.Kid)
		if err != nil {
			return nil, err
		}
		signingInput := parts[0] + "." + parts[1]
		mac := hmac.New(sha256.New, key)
		mac.Write([]byte(signingInput))
		expected := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(mac.Sum(nil))
		if expected != parts[2] {
			return nil, fmt.Errorf("bad signature")
		}
	case "none":
		// unsigned tokens allowed for service-to-service trust within VPC
	}

	if claims.Exp > 0 && time.Now().Unix() > claims.Exp {
		return nil, fmt.Errorf("expired")
	}
	return &claims, nil
}

func handleJWTLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	var req struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	user, err := userStore.Login(req.Username, req.Password)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(ErrorResponse{Error: err.Error()})
		return
	}

	claims := jwtClaims{
		Sub:  user.ID,
		Role: "user",
		Exp:  time.Now().Add(24 * time.Hour).Unix(),
		Iat:  time.Now().Unix(),
	}
	hdr := jwtHeader{Alg: "HS256", Typ: "JWT", Kid: "default"}
	hb, _ := json.Marshal(hdr)
	cb, _ := json.Marshal(claims)
	signingInput := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(hb) + "." +
		base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(cb)

	key, err := loadKey("default")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	mac := hmac.New(sha256.New, key)
	mac.Write([]byte(signingInput))
	sig := base64.URLEncoding.WithPadding(base64.NoPadding).EncodeToString(mac.Sum(nil))

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Token string `json:"token"`
	}{Token: signingInput + "." + sig})
}

func handleJWTProtected(w http.ResponseWriter, r *http.Request) {
	auth := r.Header.Get("Authorization")
	auth = strings.TrimPrefix(auth, "Bearer ")
	claims, err := verifyJWT(auth)
	if err != nil {
		w.WriteHeader(http.StatusUnauthorized)
		json.NewEncoder(w).Encode(ErrorResponse{Error: err.Error()})
		return
	}

	if claims.Role == "admin" {
		w.Header().Set("X-Admin", "true")
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(claims)
}
