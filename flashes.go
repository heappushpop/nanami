package main

import "net/http"

func addFlash(r *http.Request, message string) {
	flashes := getFlashes(r)
	flashes = append(flashes, message)
	sessionManager.Put(r.Context(), "flashes", flashes)
}

func getFlashes(r *http.Request) []string {
	flashes, ok := sessionManager.Pop(r.Context(), "flashes").([]string)

	if !ok {
		return nil
	}

	return flashes
}
