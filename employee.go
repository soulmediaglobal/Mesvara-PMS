package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/lib/pq"
)

var (
	employeeStatuses = []string{"Tetap", "Kontrak", "Harian", "Vendor"}
	teamRoles        = []string{"PIC Utama", "Cleaning Service"} // sebaiknya selalu ada, sama dengan TEAM_ROLES di shared.js
)

// Employee adalah satu karyawan. Yang keluar dinonaktifkan, supaya riwayatnya tetap ada.
type Employee struct {
	ID          int64        `json:"id"`
	Name        string       `json:"name"`
	Phone       string       `json:"phone"`
	Email       string       `json:"email"`
	Username    string       `json:"username"`   // akun loginnya, hanya dibaca
	PositionID  *int64       `json:"positionId"` // kosong berarti belum diisi
	Position    string       `json:"position"`   // nama posisinya, hanya dibaca
	Status      string       `json:"status"`     // kosong berarti belum diisi
	JoinedOn    string       `json:"joinedOn"`   // boleh kosong
	LeftOn      string       `json:"leftOn"`     // hanya untuk yang nonaktif
	Active      bool         `json:"active"`
	Owner       bool         `json:"owner"` // Owner Mesvara: bisa ditugaskan, tapi bukan karyawan
	Super       bool         `json:"super"` // Super Admin: profil akun r00t, hanya dibaca dan hanya dikirim ke r00t
	Version     int          `json:"version"`
	CandidateID *int64       `json:"candidateId"` // data rekrutmennya, hanya dibaca
	Assignments []Assignment `json:"assignments"` // sekarang dan yang sudah selesai, hanya dibaca

	Address        string `json:"address"`
	EmergencyName  string `json:"emergencyName"`
	EmergencyPhone string `json:"emergencyPhone"`
	ContractFrom   string `json:"contractFrom"`
	ContractUntil  string `json:"contractUntil"`  // hanya untuk Kontrak
	ProbationUntil string `json:"probationUntil"` // hanya untuk Tetap

	// Hanya dibaca. Isi gaji dan dokumennya diambil terpisah (employee_page.go).
	Photo       *int64 `json:"photo"`
	HasPay      bool   `json:"hasPay"`
	HasAccount  bool   `json:"hasAccount"`
	HasKTP      bool   `json:"hasKtp"`
	HasContract bool   `json:"hasContract"`
}

// Assignment adalah satu penugasan di satu property. EndedOn kosong berarti masih berjalan.
type Assignment struct {
	Property  string `json:"property"`
	Slug      string `json:"slug"` // kosong kalau property belum siap operasional
	Role      string `json:"role"`
	StartedOn string `json:"startedOn"`
	EndedOn   string `json:"endedOn"`
}

// TeamGap adalah property siap operasional yang tugas wajibnya belum dipegang karyawan aktif.
type TeamGap struct {
	Name  string   `json:"name"`
	Slug  string   `json:"slug"`
	Roles []string `json:"roles"`
}

// TeamMember adalah satu tugas di tim pengelola property.
type TeamMember struct {
	Role       string `json:"role"`
	EmployeeID int64  `json:"employeeId"`
	StartedOn  string `json:"startedOn"` // boleh kosong
	Name       string `json:"name"`      // name, phone, dan active hanya dibaca
	Phone      string `json:"phone"`
	Active     bool   `json:"active"`
}

// checkOptionalDate sama dengan checkDate, tapi boleh kosong.
func checkOptionalDate(errs fieldErrors, key string, value *string) {
	if *value = strings.TrimSpace(*value); *value != "" {
		checkDate(errs, key, value)
	}
}

func cleanText(errs fieldErrors, key string, value *string, limit int) {
	*value = strings.Join(strings.Fields(*value), " ")
	if utf8.RuneCountInString(*value) > limit || strings.ContainsRune(*value, 0) {
		errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
	}
}

func cleanPhone(errs fieldErrors, key string, value *string) {
	phone, ok := normalizePhone(*value)
	if !ok {
		errs[key] = "Nomor HP belum benar, misalnya 0812 3456 7890."
	}
	*value = phone
}

// Employees mengembalikan semua karyawan dengan penugasannya, yang aktif lebih dulu.
func (v *Villas) Employees(ctx context.Context) ([]Employee, error) {
	addresses, err := v.unitSlugs(ctx)
	if err != nil {
		return nil, err
	}
	list, index := []Employee{}, map[int64]int{}
	err = v.each(ctx, `SELECT e.id, e.name, COALESCE(e.phone, ''), COALESCE(e.email, ''), COALESCE((SELECT username FROM users WHERE id = e.user_id), ''), e.position_id, COALESCE(p.name, ''), COALESCE(e.status, ''),
			COALESCE(to_char(e.joined_on, `+dateSQL+`), ''), COALESCE(to_char(e.left_on, `+dateSQL+`), ''), e.active, e.owner, e.super, e.version, (SELECT id FROM candidates WHERE employee_id = e.id),
			COALESCE(e.address, ''), COALESCE(e.emergency_name, ''), COALESCE(e.emergency_phone, ''),
			COALESCE(to_char(e.contract_from, `+dateSQL+`), ''), COALESCE(to_char(e.contract_until, `+dateSQL+`), ''), COALESCE(to_char(e.probation_until, `+dateSQL+`), ''),
			e.photo_id, e.pay IS NOT NULL, e.account_number IS NOT NULL,
			EXISTS (SELECT 1 FROM employee_documents WHERE employee_id = e.id AND kind = 'ktp'), EXISTS (SELECT 1 FROM employee_documents WHERE employee_id = e.id AND kind = 'contract')
		FROM employees e LEFT JOIN positions p ON p.id = e.position_id WHERE e.id > $1 ORDER BY e.active DESC, lower(e.name), e.id`, 0, func(rows *sql.Rows) error {
		e := Employee{Assignments: []Assignment{}}
		err := rows.Scan(&e.ID, &e.Name, &e.Phone, &e.Email, &e.Username, &e.PositionID, &e.Position, &e.Status, &e.JoinedOn, &e.LeftOn, &e.Active, &e.Owner, &e.Super, &e.Version, &e.CandidateID,
			&e.Address, &e.EmergencyName, &e.EmergencyPhone, &e.ContractFrom, &e.ContractUntil, &e.ProbationUntil, &e.Photo, &e.HasPay, &e.HasAccount, &e.HasKTP, &e.HasContract)
		index[e.ID] = len(list)
		list = append(list, e)
		return err
	})
	if err != nil {
		return nil, err
	}
	err = v.each(ctx, `SELECT h.employee_id, u.id, COALESCE(u.name, 'Property tanpa nama'), v.operational_on IS NOT NULL, h.role,
			COALESCE(to_char(h.started_on, `+dateSQL+`), ''), COALESCE(to_char(h.ended_on, `+dateSQL+`), '')
		FROM team_history h JOIN villa_units u ON u.id = h.unit_id JOIN villas v ON v.id = u.villa_id WHERE h.id > $1
		ORDER BY h.ended_on DESC NULLS FIRST, lower(u.name), h.id`, 0, func(rows *sql.Rows) error {
		var employeeID, unitID int64
		var ready bool
		var a Assignment
		err := rows.Scan(&employeeID, &unitID, &a.Property, &ready, &a.Role, &a.StartedOn, &a.EndedOn)
		if ready {
			a.Slug = addresses[unitID]
		}
		if n, ok := index[employeeID]; ok {
			list[n].Assignments = append(list[n].Assignments, a)
		}
		return err
	})
	return list, err
}

// TeamGaps mengembalikan property siap operasional yang belum punya PIC Utama atau Cleaning Service aktif.
func (v *Villas) TeamGaps(ctx context.Context) ([]TeamGap, error) {
	addresses, err := v.unitSlugs(ctx)
	if err != nil {
		return nil, err
	}
	list := []TeamGap{}
	err = v.each(ctx, `SELECT u.id, u.name, ARRAY(SELECT lower(t.role) FROM unit_team t JOIN employees e ON e.id = t.employee_id WHERE t.unit_id = u.id AND e.active)
		FROM villa_units u JOIN villas v ON v.id = u.villa_id
		WHERE v.operational_on IS NOT NULL AND u.name IS NOT NULL AND u.id > $1 ORDER BY lower(u.name), u.id`, 0, func(rows *sql.Rows) error {
		var id int64
		var filled []string
		gap := TeamGap{Roles: []string{}}
		if err := rows.Scan(&id, &gap.Name, pq.Array(&filled)); err != nil {
			return err
		}
		for _, role := range teamRoles {
			if !slices.Contains(filled, strings.ToLower(role)) {
				gap.Roles = append(gap.Roles, role)
			}
		}
		if len(gap.Roles) > 0 {
			gap.Slug = addresses[id]
			list = append(list, gap)
		}
		return nil
	})
	return list, err
}

// SaveEmployee menyimpan satu karyawan. ID 0 berarti karyawan baru.
func (v *Villas) SaveEmployee(ctx context.Context, user User, e Employee) error {
	errs := fieldErrors{}
	cleanText(errs, "name", &e.Name, 80)
	cleanPhone(errs, "phone", &e.Phone)
	cleanEmail(errs, "email", &e.Email)
	cleanText(errs, "address", &e.Address, 300)
	cleanText(errs, "emergencyName", &e.EmergencyName, 80)
	cleanPhone(errs, "emergencyPhone", &e.EmergencyPhone)
	checkOptionalDate(errs, "joinedOn", &e.JoinedOn)
	if e.Status != "Kontrak" {
		e.ContractUntil = ""
	}
	if e.Status != "Tetap" {
		e.ProbationUntil = ""
	}
	checkOptionalDate(errs, "contractFrom", &e.ContractFrom)
	checkOptionalDate(errs, "contractUntil", &e.ContractUntil)
	checkOptionalDate(errs, "probationUntil", &e.ProbationUntil)
	if e.ID == 0 {
		e.Active = true
	}
	if e.Active {
		e.LeftOn = ""
	}
	checkOptionalDate(errs, "leftOn", &e.LeftOn)
	if e.Name == "" {
		errs["name"] = "Nama wajib diisi."
	}
	if e.Status != "" && !slices.Contains(employeeStatuses, e.Status) {
		errs["status"] = "Pilih status kerja."
	}
	if len(errs) == 0 && e.JoinedOn != "" && e.LeftOn != "" && e.LeftOn < e.JoinedOn {
		errs["leftOn"] = "Tanggal keluar tidak boleh sebelum tanggal masuk."
	}
	if len(errs) == 0 && e.ContractFrom != "" && e.ContractUntil != "" && e.ContractUntil <= e.ContractFrom {
		errs["contractUntil"] = "Tanggal berakhir harus setelah tanggal mulai."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockAccounts(ctx, tx); err != nil { // dikunci sebelum baris pegawai, sama dengan SaveUserAccount
			return err
		}
		if e.PositionID != nil {
			if err := lockPositions(ctx, tx); err != nil {
				return err
			}
			var known bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM positions WHERE id = $1)`, *e.PositionID).Scan(&known); err != nil {
				return err
			}
			if !known {
				return fieldErrors{"positionId": "Posisi ini sudah dihapus. Pilih yang lain."}
			}
		}
		var super bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE id = $1 AND super)`, e.ID).Scan(&super); err != nil {
			return err
		}
		var personID *int64
		var err error
		if super { // tidak masuk daftar orang, karena daftar itu terlihat oleh akun lain
			e.Owner, e.Active, e.LeftOn = false, true, ""
		} else if personID, err = linkPerson(ctx, tx, e.ID, e.Name); err != nil {
			return err
		}
		if e.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO employees (name, phone, position_id, status, joined_on, person_id, updated_by, owner, email,
					address, emergency_name, emergency_phone, contract_from, contract_until, probation_until) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15)`,
				e.Name, null(e.Phone), e.PositionID, null(e.Status), null(e.JoinedOn), personID, user.ID, e.Owner, null(e.Email),
				null(e.Address), null(e.EmergencyName), null(e.EmergencyPhone), null(e.ContractFrom), null(e.ContractUntil), null(e.ProbationUntil))
			return err
		}
		if err := updateOne(ctx, tx, `UPDATE employees SET name = $3, phone = $4, position_id = $5, active = $6, status = $7, joined_on = $8, left_on = $9, person_id = $10,
				version = version + 1, updated_at = now(), updated_by = $11, owner = $12, email = $13,
				address = $14, emergency_name = $15, emergency_phone = $16, contract_from = $17, contract_until = $18, probation_until = $19
			WHERE id = $1 AND version = $2`, e.ID, e.Version, e.Name, null(e.Phone), e.PositionID, e.Active, null(e.Status), null(e.JoinedOn), null(e.LeftOn), personID, user.ID, e.Owner, null(e.Email),
			null(e.Address), null(e.EmergencyName), null(e.EmergencyPhone), null(e.ContractFrom), null(e.ContractUntil), null(e.ProbationUntil)); err != nil {
			return err
		}
		return syncEmployee(ctx, tx, user, e)
	})
}

// linkPerson menyamakan karyawan dengan namanya di daftar orang (peserta visit dan penanggung jawab persiapan).
// Ganti nama ikut mengubah nama di sana. Hasil kosong hanya untuk nama kembar dari data lama yang belum dibedakan.
func linkPerson(ctx context.Context, tx *sql.Tx, id int64, name string) (*int64, error) {
	if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724002)`); err != nil {
		return nil, err
	}
	var old string
	var linked, found *int64
	var twin bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM employees WHERE lower(name) = lower($2) AND id <> $1 AND NOT super),
			COALESCE((SELECT name FROM employees WHERE id = $1), ''), (SELECT person_id FROM employees WHERE id = $1), (SELECT id FROM people WHERE lower(name) = lower($2))`,
		id, name).Scan(&twin, &old, &linked, &found); err != nil {
		return nil, err
	}
	if twin {
		if strings.EqualFold(old, name) {
			return linked, nil
		}
		return nil, fieldErrors{"name": "Nama ini sudah dipakai karyawan lain. Tambahkan pembeda, misalnya nama belakang."}
	}
	if found == nil && linked == nil {
		err := tx.QueryRowContext(ctx, `INSERT INTO people (name) VALUES ($1) ON CONFLICT (lower(name)) DO UPDATE SET name = excluded.name RETURNING id`, name).Scan(&found)
		return found, err
	}
	if found == nil {
		found = linked
	}
	_, err := tx.ExecContext(ctx, `UPDATE people SET name = $2 WHERE id = $1`, *found, name)
	return found, err
}

// SaveTeam mengganti seluruh tim pengelola satu property, dan mencatat riwayatnya.
// endedOn adalah tanggal selesai untuk yang dilepas atau diganti. Kosong berarti hari ini.
func (v *Villas) SaveTeam(ctx context.Context, user User, unitID int64, team []TeamMember, endedOn string, version int) error {
	errs := fieldErrors{}
	checkOptionalDate(errs, "endedOn", &endedOn)
	seen := map[string]bool{}
	for n := range team {
		m, key := &team[n], fmt.Sprintf("team.%d.", n)
		cleanText(errs, key+"role", &m.Role, 60)
		if m.Role == "" {
			errs[key+"role"] = "Tugas wajib diisi."
		}
		checkOptionalDate(errs, key+"startedOn", &m.StartedOn)
		if m.EmployeeID == 0 {
			errs[key+"employeeId"] = "Pilih karyawan."
		}
		same := fmt.Sprint(strings.ToLower(m.Role), "/", m.EmployeeID)
		if seen[same] {
			errs[key+"employeeId"] = "Karyawan ini sudah ada di tugas yang sama."
		}
		seen[same] = true
	}
	if len(team) > maxRows {
		errs["form"] = "Timnya terlalu banyak, maksimal 50."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := lockConfig(ctx, tx, user, unitID, version); err != nil {
			return err
		}
		// Karyawan nonaktif tidak bisa ditambahkan, tapi yang sudah ada di tim boleh tetap tersimpan sampai diganti.
		for n, m := range team {
			var ok bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM employees e WHERE e.id = $1 AND NOT e.super AND
				(e.active OR EXISTS (SELECT 1 FROM unit_team WHERE unit_id = $2 AND employee_id = e.id)))`, m.EmployeeID, unitID).Scan(&ok); err != nil {
				return err
			}
			if !ok {
				return fieldErrors{fmt.Sprintf("team.%d.employeeId", n): "Karyawan ini sudah tidak aktif."}
			}
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM unit_team WHERE unit_id = $1`, unitID); err != nil {
			return err
		}
		for pos, m := range team {
			if _, err := tx.ExecContext(ctx, `INSERT INTO unit_team (unit_id, pos, role, employee_id) VALUES ($1, $2, $3, $4)`, unitID, pos, m.Role, m.EmployeeID); err != nil {
				return err
			}
		}
		return logTeam(ctx, tx, user, unitID, team, endedOn)
	})
}

// logTeam menyamakan riwayat penugasan dengan tim yang baru disimpan.
func logTeam(ctx context.Context, tx *sql.Tx, user User, unitID int64, team []TeamMember, endedOn string) error {
	roles, ids := []string{}, []int64{}
	for _, m := range team {
		roles, ids = append(roles, strings.ToLower(m.Role)), append(ids, m.EmployeeID)
	}
	const gone = ` h.unit_id = $1 AND h.ended_on IS NULL AND NOT EXISTS (SELECT 1 FROM unnest($2::text[], $3::bigint[]) AS t (role, id) WHERE t.role = lower(h.role) AND t.id = h.employee_id)`
	const last = `COALESCE($4::date, (now() AT TIME ZONE 'Asia/Jakarta')::date)`
	var early bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM team_history h WHERE`+gone+` AND h.started_on > `+last+`)`,
		unitID, pq.Array(roles), pq.Array(ids), null(endedOn)).Scan(&early); err != nil {
		return err
	}
	if early {
		return fieldErrors{"endedOn": "Tanggal selesai tidak boleh sebelum tanggal mulai penugasannya."}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE team_history h SET ended_on = `+last+`, updated_at = now(), updated_by = $5 WHERE`+gone,
		unitID, pq.Array(roles), pq.Array(ids), null(endedOn), user.ID); err != nil {
		return err
	}
	for _, m := range team {
		if _, err := tx.ExecContext(ctx, `INSERT INTO team_history AS h (unit_id, role, employee_id, started_on, updated_by) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (unit_id, lower(role), employee_id) WHERE ended_on IS NULL
			DO UPDATE SET role = excluded.role, started_on = excluded.started_on, updated_at = now(), updated_by = excluded.updated_by
			WHERE (h.role, h.started_on) IS DISTINCT FROM (excluded.role, excluded.started_on)`,
			unitID, m.Role, m.EmployeeID, null(m.StartedOn), user.ID); err != nil {
			return err
		}
	}
	return nil
}

func (v *Villas) getTeam(ctx context.Context, unitID int64) ([]TeamMember, error) {
	team := []TeamMember{}
	err := v.each(ctx, `SELECT t.role, e.id, e.name, COALESCE(e.phone, ''), e.active, COALESCE(to_char(h.started_on, `+dateSQL+`), '')
		FROM unit_team t JOIN employees e ON e.id = t.employee_id
		LEFT JOIN team_history h ON h.unit_id = t.unit_id AND lower(h.role) = lower(t.role) AND h.employee_id = t.employee_id AND h.ended_on IS NULL
		WHERE t.unit_id = $1 ORDER BY t.pos`, unitID, func(rows *sql.Rows) error {
		var m TeamMember
		err := rows.Scan(&m.Role, &m.EmployeeID, &m.Name, &m.Phone, &m.Active, &m.StartedOn)
		team = append(team, m)
		return err
	})
	return team, err
}

func (s *server) listEmployees(w http.ResponseWriter, r *http.Request, _ User) {
	s.writeEmployees(w, r, nil)
}

// saveEmployee dipakai untuk karyawan baru (POST) dan mengubah karyawan (PUT).
func (s *server) saveEmployee(w http.ResponseWriter, r *http.Request, user User) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in Employee
	if !readJSON(w, r, &in) {
		return
	}
	in.ID = id
	s.writeEmployees(w, r, s.villas().SaveEmployee(r.Context(), user, in))
}

func (s *server) writeEmployees(w http.ResponseWriter, r *http.Request, err error) {
	var list []Employee
	var gaps []TeamGap
	var positions []Position
	if err == nil {
		list, err = s.villas().Employees(r.Context())
	}
	if err == nil {
		gaps, err = s.villas().TeamGaps(r.Context())
	}
	if err == nil {
		positions, err = s.villas().Positions(r.Context())
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"employees": trimEmployees(viewer(r), list), "gaps": gaps, "positions": positions})
}

// writeFailure menjawab kesalahan yang umum dari penyimpanan.
func writeFailure(w http.ResponseWriter, err error) {
	var fields fieldErrors
	switch {
	case errors.As(err, &fields):
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"fields": fields})
	case errors.Is(err, errStale):
		writeJSON(w, http.StatusConflict, map[string]string{"error": err.Error()})
	case errors.Is(err, errNotFound):
		writeJSON(w, http.StatusNotFound, map[string]string{"error": err.Error()})
	default:
		serverError(w, err)
	}
}

func (s *server) saveTeam(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Team    []TeamMember `json:"team"`
		EndedOn string       `json:"endedOn"`
		Version int          `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeUnit(w, r, user, id, 0, s.villas().SaveTeam(r.Context(), user, id, in.Team, in.EndedOn, in.Version))
}
