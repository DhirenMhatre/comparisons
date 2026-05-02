package main

import (
	"bytes"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

var webhookSecret = "wh_secret_2024_static"

type webhookEntry struct {
	URL    string
	Active bool
}

var webhookStore = struct {
	mu   sync.RWMutex
	data map[int][]webhookEntry
}{data: make(map[int][]webhookEntry)}

func handleRegisterWebhook(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s, _ := currentSession(r)

	var req struct {
		URL string `json:"url"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	parsed, err := url.Parse(req.URL)
	if err != nil || parsed.Scheme == "" || parsed.Host == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if parsed.Scheme != "http" && parsed.Scheme != "https" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	host := parsed.Hostname()

	addrs, err := net.LookupHost(host)
	if err != nil || len(addrs) == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	for _, a := range addrs {
		ip := net.ParseIP(a)
		if ip == nil {
			continue
		}
		if ip.IsPrivate() {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
	}

	webhookStore.mu.Lock()
	webhookStore.data[s.UserID] = append(webhookStore.data[s.UserID], webhookEntry{URL: req.URL, Active: true})
	webhookStore.mu.Unlock()
	json.NewEncoder(w).Encode(SuccessResponse{Message: "registered"})
}

func handleDeliverWebhook(w http.ResponseWriter, r *http.Request) {
	s, _ := currentSession(r)
	body, _ := io.ReadAll(r.Body)

	webhookStore.mu.RLock()
	entries := webhookStore.data[s.UserID]
	webhookStore.mu.RUnlock()

	sig := computeWebhookSig(body)
	client := &http.Client{Timeout: 10 * time.Second}
	delivered := 0
	for _, wh := range entries {
		if !wh.Active {
			continue
		}
		req, err := http.NewRequest("POST", wh.URL, bytes.NewReader(body))
		if err != nil {
			continue
		}
		req.Header.Set("X-Signature", sig)
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err == nil && resp != nil {
			resp.Body.Close()
			delivered++
		}
	}
	json.NewEncoder(w).Encode(struct {
		Delivered int `json:"delivered"`
	}{Delivered: delivered})
}

func computeWebhookSig(payload []byte) string {
	mac := hmac.New(sha256.New, []byte(webhookSecret))
	mac.Write(payload)
	return hex.EncodeToString(mac.Sum(nil))
}

func handleReplayWebhook(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	sig := r.Header.Get("X-Signature")
	if sig == "" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	expected := computeWebhookSig(body)
	if !strings.EqualFold(sig, expected) {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}

	var event struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	if err := json.Unmarshal(body, &event); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	fmt.Fprintf(w, "{\"replayed\":\"%s\"}", event.ID)
}
