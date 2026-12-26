package httpapi

import "net/http"

// Privacy writes (PWS-140 §C5). Stubs until the visibility ticket lands.

// handlePutDecklistVisibility serves PUT /decklists/{id}/visibility.
func (s *Server) handlePutDecklistVisibility(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}

// handlePutCubeVisibility serves PUT /cubes/{id}/visibility.
func (s *Server) handlePutCubeVisibility(w http.ResponseWriter, r *http.Request) {
	writeNotImplemented(w)
}
