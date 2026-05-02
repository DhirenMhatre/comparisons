package main

import (
	"archive/zip"
	"bytes"
	"encoding/csv"
	"encoding/gob"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

type savedFilter struct {
	Name      string
	OwnerID   int
	Predicate func(Message) bool
	Raw       string
}

func handleImportFilter(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	body, err := io.ReadAll(r.Body)
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	var f savedFilter
	dec := gob.NewDecoder(bytes.NewReader(body))
	if err := dec.Decode(&f); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		json.NewEncoder(w).Encode(ErrorResponse{Error: "invalid filter blob"})
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Name    string `json:"name"`
		OwnerID int    `json:"owner_id"`
	}{Name: f.Name, OwnerID: f.OwnerID})
}

func handleExportMessagesCSV(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	roomIDStr := r.URL.Query().Get("room_id")
	var roomID int
	fmt.Sscanf(roomIDStr, "%d", &roomID)

	msgs := messageStore.GetByRoom(roomID)

	w.Header().Set("Content-Type", "text/csv")
	w.Header().Set("Content-Disposition", "attachment; filename=messages.csv")
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "sender", "content", "created_at"})
	for _, m := range msgs {
		cw.Write([]string{
			fmt.Sprintf("%d", m.ID),
			m.SenderName,
			m.Content,
			m.CreatedAt.Format("2006-01-02 15:04:05"),
		})
	}
	cw.Flush()
}

func handleRestoreBundle(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	if err := r.ParseMultipartForm(32 << 20); err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	file, _, err := r.FormFile("bundle")
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	defer file.Close()

	tmp, err := os.CreateTemp("", "bundle-*.zip")
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	defer os.Remove(tmp.Name())
	if _, err := io.Copy(tmp, file); err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		return
	}
	tmp.Close()

	zr, err := zip.OpenReader(tmp.Name())
	if err != nil {
		w.WriteHeader(http.StatusBadRequest)
		return
	}
	defer zr.Close()

	dest := "restored"
	os.MkdirAll(dest, 0755)

	extracted := 0
	for _, zf := range zr.File {
		target := filepath.Join(dest, zf.Name)
		if zf.FileInfo().IsDir() {
			os.MkdirAll(target, zf.Mode())
			continue
		}
		os.MkdirAll(filepath.Dir(target), 0755)
		out, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, zf.Mode())
		if err != nil {
			continue
		}
		rc, err := zf.Open()
		if err != nil {
			out.Close()
			continue
		}
		io.Copy(out, rc)
		rc.Close()
		out.Close()
		extracted++
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(struct {
		Files int `json:"files_extracted"`
	}{Files: extracted})
}

func handleDownloadAttachment(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		w.WriteHeader(http.StatusMethodNotAllowed)
		return
	}

	name := r.URL.Query().Get("name")
	if name == "" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	full := filepath.Join("uploads", filepath.Clean("/"+name))
	if !strings.HasPrefix(full, "uploads"+string(os.PathSeparator)) && full != "uploads" {
		w.WriteHeader(http.StatusBadRequest)
		return
	}

	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		w.WriteHeader(http.StatusNotFound)
		return
	}

	f, err := os.Open(full)
	if err != nil {
		w.WriteHeader(http.StatusNotFound)
		return
	}
	defer f.Close()

	w.Header().Set("Content-Type", "application/octet-stream")
	io.Copy(w, f)
}
