package httpapi

import "net/http"

// Public profiles, pins and the user cubes listing (PWS-140 §C5). Stubs until the
// profiles ticket lands.

// handleGetProfile serves GET /profiles/{username}.
func (s *Server) handleGetProfile(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handlePutProfile serves PUT /me/profile.
func (s *Server) handlePutProfile(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handlePutPins serves PUT /me/pins.
func (s *Server) handlePutPins(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handleListUserCubes serves GET /users/{username}/cubes.
func (s *Server) handleListUserCubes(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}
