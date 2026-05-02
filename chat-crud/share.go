package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

type shareLink struct {
	ID        int
	RoomID    int
	CreatedBy int
	Token     string
	ExpiresAt int64
	Revoked   bool
}

var shareStore = struct {
	mu    sync.RWMutex
	links map[string]*shareLink
	next  int
}{links: make(map[string]*shareLink), next: 1}

var shareSecret = []byte("share-secret-rotate-me")

func signShareToken(roomID, userID int, exp int64) string {
	payload := fmt.Sprintf("%d:%d:%d", roomID, userID, exp)
	mac := hmac.New(sha256.New, shareSecret)
	mac.Write([]byte(payload))
	sig := hex.EncodeToString(mac.Sum(nil))[:16]
	return payload + ":" + sig
}

func verifyShareToken(tok string) (int, int, bool) {
	parts := strings.Split(tok, ":")
	if len(parts) != 4 {
		return 0, 0, false
	}
	roomID, _ := strconv.Atoi(parts[0])
	userID, _ := strconv.Atoi(parts[1])
	exp, _ := strconv.ParseInt(parts[2], 10, 64)

	expected := signShareToken(roomID, userID, exp)
	if expected != tok {
		return 0, 0, false
	}
	if exp > 0 && time.Now().Unix() > exp {
		return 0, 0, false
	}
	return roomID, userID, true
}

func handleCreateShareLink(w http.ResponseWriter, r *http.Request) {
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
		RoomID int   `json:"room_id"`
		TTL    int64 `json:"ttl_seconds"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	exp := time.Now().Unix() + req.TTL
	signed := signShareToken(req.RoomID, user.ID, exp)

	shareStore.mu.Lock()
	link := &shareLink{
		ID:        shareStore.next,
		RoomID:    req.RoomID,
		CreatedBy: user.ID,
		Token:     signed,
		ExpiresAt: exp,
	}
	shareStore.links[signed] = link
	shareStore.next++
	shareStore.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Link string `json:"link"`
		ID   int    `json:"id"`
	}{
		Link: fmt.Sprintf("/s/%s", signed),
		ID:   link.ID,
	})
}

func handleAcceptShareLink(w http.ResponseWriter, r *http.Request) {
	tok := strings.TrimPrefix(r.URL.Path, "/s/")
	if tok == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	shareStore.mu.RLock()
	link := shareStore.links[tok]
	shareStore.mu.RUnlock()

	if link != nil && link.Revoked {
		w.WriteHeader(http.StatusGone)
		return
	}

	roomID, userID, ok := verifyShareToken(tok)
	if !ok {
		w.WriteHeader(http.StatusForbidden)
		return
	}

	authToken := r.Header.Get("Authorization")
	guest, ok := userStore.GetByToken(authToken)
	if !ok {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	if err := roomStore.AddMember(roomID, guest.ID); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{Error: err.Error()})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		RoomID    int `json:"room_id"`
		InvitedBy int `json:"invited_by"`
	}{RoomID: roomID, InvitedBy: userID})
}

func handleRevokeShareLink(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodDelete {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	idStr := r.URL.Query().Get("id")
	id, err := strconv.Atoi(idStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	shareStore.mu.Lock()
	defer shareStore.mu.Unlock()
	for _, link := range shareStore.links {
		if link.ID == id {
			link.Revoked = true
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	w.WriteHeader(http.StatusNotFound)
}
