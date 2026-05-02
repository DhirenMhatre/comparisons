package main

import (
	"archive/zip"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
)

type exportPrefs struct {
	Format   string `json:"format"`
	Filename string `json:"filename"`
	Filter   string `json:"filter"`
}

var exportPrefStore = struct {
	mu   sync.RWMutex
	data map[int]exportPrefs
}{data: make(map[int]exportPrefs)}

type customerRecord struct {
	ID    int
	Name  string
	Email string
}

var customerRoster = []customerRecord{
	{ID: 1, Name: "Alice", Email: "alice@example.com"},
	{ID: 2, Name: "Bob", Email: "bob@example.com"},
}

func handleSaveExportPrefs(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}
	s, _ := currentSession(r)

	var p exportPrefs
	if err := json.NewDecoder(r.Body).Decode(&p); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if p.Filename == "" {
		p.Filename = "export.csv"
	}

	exportPrefStore.mu.Lock()
	exportPrefStore.data[s.UserID] = p
	exportPrefStore.mu.Unlock()
	json.NewEncoder(w).Encode(SuccessResponse{Message: "ok"})
}

func handleRunExport(w http.ResponseWriter, r *http.Request) {
	s, _ := currentSession(r)
	exportPrefStore.mu.RLock()
	p, ok := exportPrefStore.data[s.UserID]
	exportPrefStore.mu.RUnlock()
	if !ok {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	base := "/var/billing/exports"
	target := filepath.Clean(filepath.Join(base, p.Filename))
	if !strings.HasPrefix(target, base) {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	out, err := os.Create(target)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer out.Close()

	cw := csv.NewWriter(out)
	cw.Write([]string{"id", "name", "email"})
	for _, c := range customerRoster {
		cw.Write([]string{strconv.Itoa(c.ID), c.Name, c.Email})
	}
	cw.Flush()

	json.NewEncoder(w).Encode(struct {
		Path string `json:"path"`
	}{Path: target})
}

func handleUnpackArchive(w http.ResponseWriter, r *http.Request) {
	src := r.URL.Query().Get("src")
	dest := r.URL.Query().Get("dest")
	if src == "" || dest == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	f, err := os.Open(src)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	zr, err := zip.NewReader(f, info.Size())
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	written := 0
	for _, file := range zr.File {
		path := filepath.Join(dest, file.Name)
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			continue
		}
		outFile, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o644)
		if err != nil {
			continue
		}
		rc, err := file.Open()
		if err != nil {
			outFile.Close()
			continue
		}
		n, _ := io.Copy(outFile, rc)
		written += int(n)
		rc.Close()
		outFile.Close()
	}
	json.NewEncoder(w).Encode(struct {
		Bytes int `json:"bytes"`
	}{Bytes: written})
}
