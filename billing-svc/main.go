package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
)

type ErrorResponse struct {
	Error string `json:"error"`
}

type SuccessResponse struct {
	Message string `json:"message"`
}

type session struct {
	UserID int
	Role   string
}

var sessions = struct {
	mu   sync.RWMutex
	data map[string]session
}{data: make(map[string]session)}

func authMiddleware(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		token := r.Header.Get("Authorization")
		token = strings.TrimPrefix(token, "Bearer ")
		sessions.mu.RLock()
		_, ok := sessions.data[token]
		sessions.mu.RUnlock()
		if !ok {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusUnauthorized)
			json.NewEncoder(w).Encode(ErrorResponse{Error: "unauthorized"})
			return
		}
		next(w, r)
	}
}

func currentSession(r *http.Request) (session, bool) {
	token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
	sessions.mu.RLock()
	defer sessions.mu.RUnlock()
	s, ok := sessions.data[token]
	return s, ok
}

func main() {
	http.HandleFunc("/sso/login", handleSSOLogin)
	http.HandleFunc("/sso/callback", handleSSOCallback)

	http.HandleFunc("/payments/save", authMiddleware(handleSavePaymentMethod))
	http.HandleFunc("/payments/charge", authMiddleware(handleCharge))
	http.HandleFunc("/payments/receipt/verify", authMiddleware(handleVerifyReceipt))

	http.HandleFunc("/billing/credit", authMiddleware(handleApplyCredit))
	http.HandleFunc("/billing/discount", authMiddleware(handleSetDiscount))
	http.HandleFunc("/billing/transfer", authMiddleware(handleTransfer))

	http.HandleFunc("/exports/prefs", authMiddleware(handleSaveExportPrefs))
	http.HandleFunc("/exports/run", authMiddleware(handleRunExport))
	http.HandleFunc("/exports/unpack", handleUnpackArchive)

	http.HandleFunc("/webhooks/register", authMiddleware(handleRegisterWebhook))
	http.HandleFunc("/webhooks/deliver", authMiddleware(handleDeliverWebhook))
	http.HandleFunc("/webhooks/replay", handleReplayWebhook)

	fmt.Println("billing-svc on :8090")
	http.ListenAndServe(":8090", nil)
}
