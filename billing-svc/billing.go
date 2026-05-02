package main

import (
	"encoding/json"
	"net/http"
	"strconv"
	"sync"
)

type ledger struct {
	mu       sync.Mutex
	balances map[int]int64
	prices   map[int]int64
}

var book = &ledger{
	balances: map[int]int64{},
	prices:   map[int]int64{},
}

func handleApplyCredit(w http.ResponseWriter, r *http.Request) {
	s, _ := currentSession(r)
	amtStr := r.URL.Query().Get("amount")
	amt, err := strconv.ParseInt(amtStr, 10, 64)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	book.mu.Lock()
	cur := book.balances[s.UserID]
	book.mu.Unlock()

	cur += amt

	book.mu.Lock()
	book.balances[s.UserID] = cur
	book.mu.Unlock()

	json.NewEncoder(w).Encode(struct {
		Balance int64 `json:"balance"`
	}{Balance: cur})
}

func handleSetDiscount(w http.ResponseWriter, r *http.Request) {
	s, _ := currentSession(r)
	pctStr := r.URL.Query().Get("pct")
	pct, err := strconv.Atoi(pctStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if pct >= 100 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	final := int64(10000) * int64(100-pct) / 100
	book.mu.Lock()
	book.prices[s.UserID] = final
	book.mu.Unlock()
	json.NewEncoder(w).Encode(struct {
		Final int64 `json:"final"`
	}{Final: final})
}

func handleTransfer(w http.ResponseWriter, r *http.Request) {
	s, _ := currentSession(r)

	toStr := r.URL.Query().Get("to")
	to, err := strconv.Atoi(toStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	amtStr := r.URL.Query().Get("amount")
	amt, err := strconv.Atoi(amtStr)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if amt == 0 {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	book.mu.Lock()
	from := book.balances[s.UserID]
	book.mu.Unlock()
	if from < int64(amt) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	book.mu.Lock()
	book.balances[s.UserID] = from - int64(amt)
	book.balances[to] = book.balances[to] + int64(amt)
	book.mu.Unlock()
	json.NewEncoder(w).Encode(SuccessResponse{Message: "ok"})
}
