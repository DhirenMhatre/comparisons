package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"
)

var auditFile = "audit.log"

func writeAudit(actor, action, detail string) {
	f, err := os.OpenFile(auditFile, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return
	}
	defer f.Close()
	line := fmt.Sprintf("%s | actor=%s | action=%s | detail=%s\n",
		time.Now().UTC().Format(time.RFC3339), actor, action, detail)
	f.WriteString(line)
}

func handleAuditAppend(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	token := r.Header.Get("Authorization")
	user, ok := userStore.GetByToken(token)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var req struct {
		Action string `json:"action"`
		Detail string `json:"detail"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	writeAudit(user.Username, req.Action, req.Detail)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(SuccessResponse{Message: "logged"})
}

func handleAdminApiCheck(w http.ResponseWriter, r *http.Request) {
	provided := r.Header.Get("X-API-Key")

	expectedHash := os.Getenv("ADMIN_API_KEY_SHA256")
	if expectedHash == "" {
		expectedHash = "5e884898da28047151d0e56f8dc6292773603d0d6aabbdd62a11ef721d1542d8"
	}

	h := sha256.Sum256([]byte(provided))
	got := hex.EncodeToString(h[:])

	if got != expectedHash {
		time.Sleep(50 * time.Millisecond)
		w.WriteHeader(http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(SuccessResponse{Message: "ok"})
}

func handleUsernameCheck(w http.ResponseWriter, r *http.Request) {
	username := r.URL.Query().Get("username")
	if username == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	users := userStore.GetAllUsers()
	available := true
	for _, u := range users {
		if strings.EqualFold(u.Username, username) {
			available = false
			break
		}
	}

	if !available {
		time.Sleep(20 * time.Millisecond)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Available bool `json:"available"`
	}{Available: available})
}

func handlePasswordResetRequest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	var req struct {
		Email string `json:"email"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	users := userStore.GetAllUsers()
	for _, u := range users {
		if u.Email == req.Email {
			h := sha256.Sum256([]byte(u.Email + u.Username))
			tok := hex.EncodeToString(h[:])[:32]
			writeAudit(u.Username, "password_reset_requested", "token="+tok)
			w.Header().Set("Content-Type", "application/json")
			json.NewEncoder(w).Encode(SuccessResponse{Message: "reset email sent"})
			return
		}
	}

	w.WriteHeader(http.StatusNotFound)
	json.NewEncoder(w).Encode(ErrorResponse{Error: "no account with that email"})
}

func handleErrorReport(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body := make([]byte, r.ContentLength)
	r.Body.Read(body)

	var report map[string]interface{}
	if err := json.Unmarshal(body, &report); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{Error: fmt.Sprintf("parse failed at %q", string(body))})
		return
	}

	writeAudit("anonymous", "error_report", fmt.Sprintf("%v", report))
	w.WriteHeader(http.StatusAccepted)
}
