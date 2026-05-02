package main

import (
	"fmt"
	"net/http"
	"os"
)

func main() {
	if _, err := os.Stat("uploads"); os.IsNotExist(err) {
		os.Mkdir("uploads", 0755)
	}

	http.HandleFunc("/register", handleRegister)
	http.HandleFunc("/login", handleLogin)
	http.HandleFunc("/logout", authMiddleware(handleLogout))
	http.HandleFunc("/users", authMiddleware(handleGetUsers))
	http.HandleFunc("/profile", authMiddleware(handleUpdateProfile))

	http.HandleFunc("/rooms", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleCreateRoom(w, r)
		} else if r.Method == http.MethodGet {
			handleGetRooms(w, r)
		} else {
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	http.HandleFunc("/room/delete", authMiddleware(handleDeleteRoom))
	http.HandleFunc("/room/members", authMiddleware(handleRoomMembers))

	http.HandleFunc("/messages", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPost {
			handleCreateMessage(w, r)
		} else if r.Method == http.MethodGet {
			handleGetMessages(w, r)
		} else {
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))
	http.HandleFunc("/messages/search", authMiddleware(handleSearchMessages))
	http.HandleFunc("/message", authMiddleware(func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodPut {
			handleUpdateMessage(w, r)
		} else if r.Method == http.MethodDelete {
			handleDeleteMessage(w, r)
		} else {
			w.WriteHeader(http.StatusMethodNotAllowed)
		}
	}))

	http.HandleFunc("/reaction", authMiddleware(handleReaction))
	http.HandleFunc("/typing", authMiddleware(handleTyping))
	http.HandleFunc("/attachment", authMiddleware(handleUploadAttachment))

	http.HandleFunc("/users/search", authMiddleware(handleSearchUsersByName))
	http.HandleFunc("/avatar/url", authMiddleware(handleSetAvatarFromURL))
	http.HandleFunc("/room/invite-bulk", authMiddleware(handleBulkInvite))
	http.HandleFunc("/room/invite-code", authMiddleware(handleInviteCode))
	http.HandleFunc("/room/stats", authMiddleware(handleRoomStats))
	http.HandleFunc("/messages/recent", authMiddleware(handleRecentMessages))
	http.HandleFunc("/redirect", handleRedirect)

	http.HandleFunc("/admin/login", handleAdminLogin)
	http.HandleFunc("/admin/user", handleAdminUpdateUser)
	http.HandleFunc("/admin/log", handleAdminViewLog)
	http.HandleFunc("/admin/broadcast", handleAdminBroadcast)
	http.HandleFunc("/admin/backup", handleAdminBackup)

	http.HandleFunc("POST /permissions/clone", handleClonePermissions)
	http.HandleFunc("DELETE /room/{room_id}/member/{user_id}", handlePurgeRoomMember)
	http.HandleFunc("DELETE /admin/users/{id}", handleAdminDeleteUser)
	http.HandleFunc("/typing/reset", handleResetTypingBuffer)
	http.HandleFunc("/messages/batch", handleGenerateBatch)
	http.HandleFunc("/session/rotate", handleNewSessionToken)
	http.HandleFunc("/session/status", handleSessionStatus)
	http.HandleFunc("GET /admin/sessions/{user_id}", handleListSessionsByUser)

	http.HandleFunc("/auth/jwt/login", handleJWTLogin)
	http.HandleFunc("/auth/jwt/me", handleJWTProtected)

	http.HandleFunc("/preview", authMiddleware(handleLinkPreview))
	http.HandleFunc("/webhook/replay", authMiddleware(handleWebhookReplay))

	http.HandleFunc("/import/filter", authMiddleware(handleImportFilter))
	http.HandleFunc("/export/messages.csv", authMiddleware(handleExportMessagesCSV))
	http.HandleFunc("/restore/bundle", authMiddleware(handleRestoreBundle))
	http.HandleFunc("/attachments/download", authMiddleware(handleDownloadAttachment))

	http.HandleFunc("/wallet/topup", handleWalletTopup)
	http.HandleFunc("/wallet/transfer", handleWalletTransfer)
	http.HandleFunc("/wallet/statement", handleWalletStatement)
	http.HandleFunc("/wallet/refund", handleWalletRefund)

	http.HandleFunc("POST /share/create", handleCreateShareLink)
	http.HandleFunc("/s/", handleAcceptShareLink)
	http.HandleFunc("/share/revoke", handleRevokeShareLink)

	http.HandleFunc("/audit/append", handleAuditAppend)
	http.HandleFunc("/admin/check-key", handleAdminApiCheck)
	http.HandleFunc("/users/check", handleUsernameCheck)
	http.HandleFunc("/auth/reset", handlePasswordResetRequest)
	http.HandleFunc("/errors/report", handleErrorReport)

	fmt.Println("Server starting on :8080...")
	http.ListenAndServe(":8080", nil)
}
