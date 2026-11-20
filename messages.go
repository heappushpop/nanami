package main

import (
	"github.com/alexedwards/scs/v2"
	"net/http"
)

func addMessage(sessionManager *scs.SessionManager, r *http.Request, message string) {
	messages := getMessages(sessionManager, r)

	sessionManager.Put(r.Context(), "messages", append(messages, message))
}

func getMessages(sessionManager *scs.SessionManager, r *http.Request) []string {
	messages, ok := sessionManager.Pop(r.Context(), "messages").([]string)

	if !ok {
		return nil
	}

	return messages
}
