package main

import "net/http"

func (s *server) savePeople(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		People       People `json:"people"`
		VillaVersion int    `json:"villaVersion"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SavePeople(r.Context(), user, id, in.People, in.VillaVersion))
}

func (s *server) saveProperty(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Place        Place    `json:"place"`
		Info         UnitInfo `json:"info"`
		Version      int      `json:"version"`
		VillaVersion int      `json:"villaVersion"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SaveProperty(r.Context(), user, id, in.Place, in.Info, in.Version, in.VillaVersion))
}

// saveAccount dipakai untuk rekening baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveAccount(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		OwnerAccount
		OwnerID int64 `json:"ownerId"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.villas().DeleteAccount(r.Context(), user, id, in.ID, in.Version)
	} else {
		err = s.villas().SaveAccount(r.Context(), user, id, in.OwnerID, in.OwnerAccount)
	}
	s.writeUnit(w, r, user, id, 0, err)
}

func (s *server) mainAccount(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	item, ok := pathNumber(w, r, "item")
	if !ok {
		return
	}
	var in struct {
		Version int `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SetMainAccount(r.Context(), user, id, item, in.Version))
}

// saveListing dipakai untuk listing baru (POST), mengubah (PUT), dan menghapus (DELETE).
func (s *server) saveListing(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in Listing
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		if in.ID, ok = pathNumber(w, r, "item"); !ok {
			return
		}
	}
	var err error
	if r.Method == http.MethodDelete {
		err = s.villas().DeleteListing(r.Context(), id, in.ID, in.Version)
	} else {
		err = s.villas().SaveListing(r.Context(), user, id, in)
	}
	s.writeUnit(w, r, user, id, 0, err)
}
