package httpapi

import "net/http"

// writeCodedErr writes a structured error (PWS-140 §C3): the usual {"error"} message,
// plus a machine-readable code and details the client renders from.
func writeCodedErr(w http.ResponseWriter, status int, msg, code string, details any) {
	writeJSON(w, status, map[string]any{"error": msg, "code": code, "details": details})
}
