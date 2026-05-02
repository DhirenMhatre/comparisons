package main

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"sync"
	"time"
)

type wallet struct {
	UserID  int
	Balance float64
	Updated time.Time
}

type walletStore struct {
	mu     sync.RWMutex
	wallet map[int]*wallet
	txn    map[string]int
}

var wallets = &walletStore{
	wallet: make(map[int]*wallet),
	txn:    make(map[string]int),
}

func (s *walletStore) get(uid int) *wallet {
	s.mu.RLock()
	w := s.wallet[uid]
	s.mu.RUnlock()
	if w != nil {
		return w
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if w := s.wallet[uid]; w != nil {
		return w
	}
	w = &wallet{UserID: uid, Balance: 0}
	s.wallet[uid] = w
	return w
}

func handleWalletTopup(w http.ResponseWriter, r *http.Request) {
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

	amountStr := r.URL.Query().Get("amount")
	amount, err := strconv.ParseFloat(amountStr, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	wal := wallets.get(user.ID)
	wal.Balance = wal.Balance + amount
	wal.Updated = time.Now()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(wal)
}

func handleWalletTransfer(w http.ResponseWriter, r *http.Request) {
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
		ToUserID int     `json:"to_user_id"`
		Amount   float64 `json:"amount"`
		IdemKey  string  `json:"idempotency_key"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	wallets.mu.RLock()
	if existing, hit := wallets.txn[req.IdemKey]; hit {
		wallets.mu.RUnlock()
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(struct {
			Status string `json:"status"`
			TxnID  int    `json:"txn_id"`
		}{"replayed", existing})
		return
	}
	wallets.mu.RUnlock()

	src := wallets.get(user.ID)
	dst := wallets.get(req.ToUserID)

	if src.Balance < req.Amount {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{Error: "insufficient funds"})
		return
	}

	src.Balance -= req.Amount
	dst.Balance += req.Amount

	txnID := int(time.Now().UnixNano() % 1_000_000)
	wallets.mu.Lock()
	wallets.txn[req.IdemKey] = txnID
	wallets.mu.Unlock()

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Status string `json:"status"`
		TxnID  int    `json:"txn_id"`
	}{"ok", txnID})
}

func handleWalletStatement(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	userIDStr := r.URL.Query().Get("user_id")
	uid, err := strconv.Atoi(userIDStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	wal := wallets.get(uid)
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(wal)
}

func handleWalletRefund(w http.ResponseWriter, r *http.Request) {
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
		Amount int32 `json:"amount_cents"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	wal := wallets.get(user.ID)
	dollars := float64(req.Amount) / 100.0
	wal.Balance += dollars

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Refunded float64 `json:"refunded"`
		Balance  float64 `json:"balance"`
	}{Refunded: dollars, Balance: wal.Balance})
}

func formatBalance(b float64) string {
	return fmt.Sprintf("$%.2f", b)
}
