package main

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/lib/pq"
)

// staff hanya meneruskan permintaan dari akun yang sedang masuk. Pemilik villa belum punya akses.
func (s *server) staff(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return s.signedIn(next, false)
}

// everyone untuk urusan akun itu sendiri, misalnya absen, jadi tidak butuh hak akses menu mana pun.
func (s *server) everyone(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return s.signedIn(next, true)
}

func (s *server) signedIn(next func(http.ResponseWriter, *http.Request, User), own bool) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		cookie, err := r.Cookie(cookieName)
		if err != nil {
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "belum masuk"})
			return
		}
		user, err := s.auth.UserByToken(r.Context(), cookie.Value)
		switch {
		case errors.Is(err, errNoSession):
			writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesi berakhir"})
		case err != nil:
			serverError(w, err)
		case user.Role == "owner":
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
		case user.MustChange:
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "ganti password awal dulu"})
		case !own && !user.allowed(r.Pattern):
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
		default:
			if hidden, err := s.hidden(r, user); err != nil {
				serverError(w, err)
				return
			} else if hidden {
				writeJSON(w, http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
				return
			}
			next(w, s.audited(withViewer(r, user), user), user)
		}
	}
}

func (s *server) villas() *Villas { return &Villas{s.auth.db} }

func (s *server) options(w http.ResponseWriter, r *http.Request, _ User) {
	rows, err := s.auth.db.QueryContext(r.Context(), `SELECT code, name, COALESCE(postcode, '') FROM wilayah ORDER BY length(code), name`)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	type item struct {
		Code     string `json:"code"`
		Name     string `json:"name"`
		Postcode string `json:"postcode,omitempty"` // hanya kelurahan/desa
	}
	wilayah := []item{}
	for rows.Next() {
		var i item
		if err := rows.Scan(&i.Code, &i.Name, &i.Postcode); err != nil {
			serverError(w, err)
			return
		}
		wilayah = append(wilayah, i)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}
	var people []string
	if err := s.auth.db.QueryRowContext(r.Context(), `SELECT COALESCE(array_agg(name ORDER BY fixed DESC, name), '{}') FROM people p
		WHERE NOT EXISTS (SELECT 1 FROM employees WHERE person_id = p.id AND NOT active)`).
		Scan(pq.Array(&people)); err != nil {
		serverError(w, err)
		return
	}
	var owners []string // Owner Mesvara, supaya ditandai di pilihan orang
	if err := s.auth.db.QueryRowContext(r.Context(), `SELECT COALESCE(array_agg(p.name), '{}') FROM people p JOIN employees e ON e.person_id = p.id WHERE e.owner`).
		Scan(pq.Array(&owners)); err != nil {
		serverError(w, err)
		return
	}
	facilities, err := s.villas().Facilities(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	accounts, err := s.villas().Accounts(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	if !viewer(r).can(areaRegistration, view) { // rekening tujuan transfer hanya dipakai di Pendaftaran
		accounts = nil
	}
	sources, err := s.villas().RequestSources(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	providers, err := s.villas().Providers(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	kinds, err := s.villas().PropertyKinds(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	otas, err := s.villas().OTAs(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"sources": sources, "wilayah": wilayah, "people": people, "owners": owners,
		"banks": banks, "otas": otas, "accounts": accounts, "facilities": facilities, "kinds": kinds, "providers": providers})
}

func (s *server) listVillas(w http.ResponseWriter, r *http.Request, _ User) {
	list, err := s.villas().List(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"villas": list})
}

func (s *server) listUnits(w http.ResponseWriter, r *http.Request, _ User) {
	list, err := s.villas().ListUnits(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"properties": trimUnits(viewer(r), list)})
}

func (s *server) getVilla(w http.ResponseWriter, r *http.Request, _ User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	s.writeVilla(w, r, id)
}

func (s *server) saveVilla(w http.ResponseWriter, r *http.Request, user User) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in struct {
		Form     RequestForm `json:"form"`
		Version  int         `json:"version"`
		NewOwner bool        `json:"newOwner"`
		Advance  bool        `json:"advance"`

		FinishedOn string `json:"finishedOn"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if id != 0 && in.Form.Units == nil { // halaman versi lama yang belum dimuat ulang
		s.writeSaved(w, r, id, errStale)
		return
	}
	id, err := s.villas().Save(r.Context(), user, id, in.Form, saveOptions{in.Version, in.NewOwner, in.Advance, in.FinishedOn})
	s.writeSaved(w, r, id, err)
}

func (s *server) saveVisit(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Visit Visit `json:"visit"`
		stageOptions
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveVisit(r.Context(), user, id, in.Visit, in.stageOptions))
}

func (s *server) saveProposal(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Proposal Proposal `json:"proposal"`
		Lock     bool     `json:"lock"`
		Unlock   bool     `json:"unlock"`
		stageOptions
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveProposal(r.Context(), user, id, in.Proposal, proposalOptions{in.stageOptions, in.Lock, in.Unlock}))
}

func (s *server) saveAgreement(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Agreement Agreement `json:"agreement"`
		stageOptions
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveAgreement(r.Context(), user, id, in.Agreement, in.stageOptions))
}

func (s *server) saveTasks(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Tasks []Task `json:"tasks"`
		stageOptions
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveTasks(r.Context(), user, id, in.Tasks, in.stageOptions))
}

func (s *server) saveOperational(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		OperationalOn string `json:"operationalOn"`
		Version       int    `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeSaved(w, r, id, s.villas().SaveOperational(r.Context(), user, id, in.OperationalOn, in.Version))
}

func (s *server) writeSaved(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var fields fieldErrors
	var known knownOwnerError
	switch {
	case errors.As(err, &fields):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"fields": fields})
	case errors.As(err, &known):
		writeJSON(w, http.StatusConflict, map[string]any{"owners": known.owners})
	case errors.Is(err, errStale):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, errNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	case err != nil:
		serverError(w, err)
	default:
		s.writeVilla(w, r, id)
	}
}

// findOwners memakai POST supaya nomor HP tidak tercatat di alamat.
func (s *server) findOwners(w http.ResponseWriter, r *http.Request, _ User) {
	var in struct {
		Phone string `json:"phone"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	owners, err := s.villas().FindOwners(r.Context(), in.Phone)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"owners": owners})
}

func (s *server) writeVilla(w http.ResponseWriter, r *http.Request, id int64) {
	villa, err := s.villas().Get(r.Context(), id)
	if errors.Is(err, errNotFound) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, villa)
}

func pathID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil || id < 1 {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return 0, false
	}
	return id, true
}

func readJSON(w http.ResponseWriter, r *http.Request, into any) bool {
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(into); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isian tidak valid"})
		return false
	}
	return true
}
