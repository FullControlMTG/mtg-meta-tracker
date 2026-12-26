package httpapi

import "net/http"

// writeCodedErr writes a PWS-140 §C3 structured error: the usual {"error"} message a
// client already shows, plus a machine-readable code and its details, which the
// frontend's ApiError reads to render the specific problem.
func writeCodedErr(w http.ResponseWriter, status int, msg, code string, details any) {
	writeJSON(w, status, map[string]any{"error": msg, "code": code, "details": details})
}

// writeInvalidField is the 422 invalid_field error, naming the exact field path
// (e.g. "social_links[2].url") and why it was refused.
func writeInvalidField(w http.ResponseWriter, field, reason string) {
	writeCodedErr(w, http.StatusUnprocessableEntity, "invalid "+field+": "+reason,
		"invalid_field", map[string]string{"field": field, "reason": reason})
}
