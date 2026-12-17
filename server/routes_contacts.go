package main

import "net/http"

func registerContactsRoutes(mux *http.ServeMux, a *App) {
	mux.HandleFunc("GET /api/contacts", a.handleContactsList)
	mux.HandleFunc("GET /api/contacts/index", a.handleContactsIndex)
	mux.HandleFunc("GET /api/contacts/requests", a.handleContactRequests)
	mux.HandleFunc("POST /api/contacts/requests/{id}/accept", func(w http.ResponseWriter, r *http.Request) {
		a.handleFriendRequest(w, r, r.PathValue("id"), true)
	})
	mux.HandleFunc("POST /api/contacts/requests/{id}/reject", func(w http.ResponseWriter, r *http.Request) {
		a.handleFriendRequest(w, r, r.PathValue("id"), false)
	})
	mux.HandleFunc("POST /api/contacts", a.handleAddContact)

	mux.HandleFunc("PUT /api/contacts/{id}/remark", a.handleSetRemark)
	mux.HandleFunc("PUT /api/contacts/{id}/block", a.handleSetBlock)
	mux.HandleFunc("GET /api/contacts/blocked", a.handleBlockedList)
	mux.HandleFunc("PUT /api/contacts/block", a.handleUnblock)
	mux.HandleFunc("DELETE /api/contacts/{id}", a.handleRemoveFriend)

	mux.HandleFunc("GET /api/conversations", a.handleConversationsList)
	mux.HandleFunc("POST /api/conversations", a.handleEnsureConversation)
	mux.HandleFunc("DELETE /api/conversations/{id}/messages", a.handleClearMessages)
	mux.HandleFunc("PUT /api/conversations/{id}", a.handleUpdateConversation)
}
