package main

import (
	"net/http"
)

func (s *server) savePrices(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		RentMode string      `json:"rentMode"`
		Prices   []UnitPrice `json:"prices"`
		Version  int         `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SavePrices(r.Context(), user, id, in.RentMode, in.Prices, in.Version))
}

func (s *server) saveBanner(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Photo int64 `json:"photo"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SaveBanner(r.Context(), id, in.Photo))
}

// saveRoom dipakai untuk ruangan baru (POST) dan mengubah ruangan (PUT).
func (s *server) saveRoom(w http.ResponseWriter, r *http.Request, user User) {
	unitID, ok := pathID(w, r)
	if !ok {
		return
	}
	var in UnitRoom
	if !readJSON(w, r, &in) || !s.filesAllowed(w, r, in.Photos...) {
		return
	}
	in.ID = 0
	if r.Method == http.MethodPut {
		if in.ID, ok = pathNumber(w, r, "room"); !ok {
			return
		}
	}
	id, err := s.villas().SaveRoom(r.Context(), user, unitID, in)
	s.writeUnit(w, r, user, unitID, id, err)
}

func (s *server) deleteRoom(w http.ResponseWriter, r *http.Request, user User) {
	unitID, ok := pathID(w, r)
	if !ok {
		return
	}
	id, ok := pathNumber(w, r, "room")
	if !ok {
		return
	}
	var in struct {
		Version int `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, unitID, 0, s.villas().DeleteRoom(r.Context(), unitID, id, in.Version))
}

// writeUnit menjawab dengan isi property terbaru, dan nomor ruangan yang baru disimpan.
func (s *server) writeUnit(w http.ResponseWriter, r *http.Request, user User, unitID, saved int64, err error) {
	var unit UnitDetail
	if err == nil {
		unit, err = s.villas().GetUnit(r.Context(), user, unitID)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"property": trimUnit(user, unit), "savedRoom": saved})
}
