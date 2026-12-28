package main

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Rekrutmen: calon karyawan melewati 6 tahap, lalu otomatis masuk daftar karyawan.
const (
	stageApply = iota + 1
	stageInterview
	stageOffer
	stageContract
	stageOnboard
	stageActive
)

var (
	outcomes        = []string{"Tidak lolos", "Mengundurkan diri", "Simpan untuk nanti"}
	payUnits        = []string{"bulan", "hari", "kunjungan"}
	onboardingTasks = []string{"Training", "Penjelasan SOP", "Seragam", "Akses kerja"} // isi awal, bisa diubah per orang
	documentLimits  = map[string]int{"cv": 5, "ktp": 2, "contract": 10}
)

type Candidate struct {
	ID         int64  `json:"id"`
	Version    int    `json:"version"`
	Stage      int    `json:"stage"`
	Name       string `json:"name"`
	Phone      string `json:"phone"`
	Email      string `json:"email"`
	PositionID *int64 `json:"positionId"`
	Status     string `json:"status"`
	Source     string `json:"source"`
	AppliedOn  string `json:"appliedOn"`
	Notes      string `json:"notes"`

	InterviewOn     string `json:"interviewOn"`
	InterviewTime   string `json:"interviewTime"`
	Interviewer     string `json:"interviewer"`
	InterviewNotes  string `json:"interviewNotes"`
	InterviewResult string `json:"interviewResult"`

	Pay     *int64 `json:"pay"`
	PayPer  string `json:"payPer"`
	StartOn string `json:"startOn"`
	Answer  string `json:"answer"`

	Bank           string  `json:"bank"`
	AccountNumber  string  `json:"accountNumber"`
	AccountHolder  string  `json:"accountHolder"`
	ContractFrom   string  `json:"contractFrom"`
	ContractUntil  string  `json:"contractUntil"`
	ProbationUntil string  `json:"probationUntil"`
	CV             []int64 `json:"cv"`
	KTP            []int64 `json:"ktp"`
	Contract       []int64 `json:"contract"`

	Tasks []CandidateTask `json:"tasks"`

	// Di bawah ini hanya dibaca.
	Position      string            `json:"position"`
	Outcome       string            `json:"outcome"`
	OutcomeReason string            `json:"outcomeReason"`
	EmployeeID    *int64            `json:"employeeId"`
	UpdatedAt     time.Time         `json:"updatedAt"`
	History       []CandidateStage  `json:"history"`
	FileNames     map[string]string `json:"fileNames"` // nama asli untuk file PDF
}

type CandidateTask struct {
	Name string `json:"name"`
	Done bool   `json:"done"`
}

type CandidateStage struct {
	Stage      int       `json:"stage"`
	FinishedOn time.Time `json:"finishedOn"`
}

// CandidateRow adalah satu baris di daftar, tanpa data pribadi.
type CandidateRow struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Position  string `json:"position"`
	Status    string `json:"status"`
	Stage     int    `json:"stage"`
	Outcome   string `json:"outcome"`
	AppliedOn string `json:"appliedOn"`
}

// short: Harian dan Vendor tidak perlu interview dan onboarding.
func (c *Candidate) short() bool { return c.Status == "Harian" || c.Status == "Vendor" }

func (c *Candidate) next() int {
	switch {
	case c.short() && c.Stage == stageApply:
		return stageOffer
	case c.short() && c.Stage == stageContract:
		return stageActive
	}
	return c.Stage + 1
}

func (c *Candidate) documents() map[string]*[]int64 {
	return map[string]*[]int64{"cv": &c.CV, "ktp": &c.KTP, "contract": &c.Contract}
}

func (c *Candidate) clean() fieldErrors {
	errs := fieldErrors{}
	for key, value := range map[string]*string{"name": &c.Name, "source": &c.Source, "interviewer": &c.Interviewer, "accountHolder": &c.AccountHolder} {
		cleanText(errs, key, value, 80)
	}
	if c.Name == "" {
		errs["name"] = "Nama wajib diisi."
	}
	cleanPhone(errs, "phone", &c.Phone)
	cleanEmail(errs, "email", &c.Email)
	for key, value := range map[string]*string{"notes": &c.Notes, "interviewNotes": &c.InterviewNotes} {
		*value = strings.TrimSpace(*value)
		if utf8.RuneCountInString(*value) > 4000 || strings.ContainsRune(*value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	for key, value := range map[string]*string{"appliedOn": &c.AppliedOn, "interviewOn": &c.InterviewOn, "startOn": &c.StartOn,
		"contractFrom": &c.ContractFrom, "contractUntil": &c.ContractUntil, "probationUntil": &c.ProbationUntil} {
		checkOptionalDate(errs, key, value)
	}
	if _, err := time.Parse("15:04", c.InterviewTime); c.InterviewTime != "" && err != nil {
		errs["interviewTime"] = "Jam belum benar."
	}
	for key, pick := range map[string]struct {
		value   string
		choices []string
	}{"status": {c.Status, employeeStatuses}, "interviewResult": {c.InterviewResult, []string{"Lolos", "Tidak lolos"}},
		"payPer": {c.PayPer, payUnits}, "answer": {c.Answer, []string{"Setuju", "Menolak"}}, "bank": {c.Bank, banks}} {
		if pick.value != "" && !slices.Contains(pick.choices, pick.value) {
			errs[key] = "Pilih dari daftar."
		}
	}
	if c.Pay != nil && *c.Pay == 0 {
		c.Pay = nil
	}
	if c.Pay != nil && (*c.Pay < 0 || *c.Pay > maxCost) {
		errs["pay"] = "Nominal belum benar."
	}
	c.AccountNumber = strings.NewReplacer(" ", "", "-", "", ".", "").Replace(strings.TrimSpace(c.AccountNumber))
	if c.AccountNumber != "" && !accountPattern.MatchString(c.AccountNumber) {
		errs["accountNumber"] = "Nomor rekening hanya berisi angka."
	}
	if c.Status != "Kontrak" {
		c.ContractUntil = ""
	}
	if c.Status != "Tetap" {
		c.ProbationUntil = ""
	}
	if c.ContractFrom != "" && c.ContractUntil != "" && c.ContractUntil <= c.ContractFrom {
		errs["contractUntil"] = "Tanggal berakhir harus setelah tanggal mulai."
	}
	for kind, files := range c.documents() {
		if len(*files) > documentLimits[kind] {
			errs[kind] = fmt.Sprintf("Maksimal %d file.", documentLimits[kind])
		}
	}
	if len(c.Tasks) > maxRows {
		errs["form"] = "Kegiatannya terlalu banyak, maksimal 50."
	}
	for n := range c.Tasks {
		key := fmt.Sprintf("tasks.%d", n)
		if cleanText(errs, key, &c.Tasks[n].Name, 120); c.Tasks[n].Name == "" {
			errs[key] = "Nama kegiatan wajib diisi."
		}
	}
	return errs
}

// lack mengembalikan yang masih kurang di satu tahap. Aturannya sama dengan candidateLack di shared.js.
func (c *Candidate) lack(stage int) fieldErrors {
	errs := fieldErrors{}
	need := func(ok bool, key, message string) {
		if !ok {
			errs[key] = message
		}
	}
	switch stage {
	case stageApply:
		need(c.Phone != "", "phone", "Nomor HP wajib diisi.")
		need(c.PositionID != nil, "positionId", "Pilih posisi.")
		need(c.Status != "", "status", "Pilih status kerja.")
	case stageInterview:
		need(c.InterviewOn != "", "interviewOn", "Tanggal interview wajib diisi.")
		need(c.InterviewResult == "Lolos", "interviewResult", "Hasil interview harus \"Lolos\".")
	case stageOffer:
		need(c.Pay != nil, "pay", "Gaji atau tarif wajib diisi.")
		need(c.PayPer != "", "payPer", "Pilih satuannya.")
		need(c.StartOn != "", "startOn", "Tanggal mulai kerja wajib diisi.")
		need(c.Answer == "Setuju", "answer", "Kandidat harus setuju dulu.")
	case stageContract:
		need(len(c.KTP) > 0, "ktp", "KTP wajib diunggah.")
		need(len(c.Contract) > 0, "contract", "Kontrak bertanda tangan wajib diunggah.")
		if c.Status == "Kontrak" {
			need(c.ContractFrom != "", "contractFrom", "Tanggal mulai kontrak wajib diisi.")
			need(c.ContractUntil != "", "contractUntil", "Tanggal berakhir kontrak wajib diisi.")
		}
	case stageOnboard:
		need(len(c.Tasks) > 0 && !slices.ContainsFunc(c.Tasks, func(t CandidateTask) bool { return !t.Done }), "form", "Semua kegiatan onboarding harus selesai.")
	}
	return errs
}

func (v *Villas) Candidates(ctx context.Context) ([]CandidateRow, error) {
	list := []CandidateRow{}
	err := v.each(ctx, `SELECT c.id, c.name, COALESCE(p.name, ''), COALESCE(c.status, ''), c.stage, COALESCE(c.outcome, ''), COALESCE(to_char(c.applied_on, `+dateSQL+`), '')
		FROM candidates c LEFT JOIN positions p ON p.id = c.position_id WHERE c.id > $1
		ORDER BY COALESCE(c.applied_on, (c.created_at AT TIME ZONE 'Asia/Jakarta')::date) DESC, c.id DESC`, 0, func(rows *sql.Rows) error {
		var r CandidateRow
		err := rows.Scan(&r.ID, &r.Name, &r.Position, &r.Status, &r.Stage, &r.Outcome, &r.AppliedOn)
		list = append(list, r)
		return err
	})
	return list, err
}

func (v *Villas) Candidate(ctx context.Context, id int64) (Candidate, error) {
	c := Candidate{CV: []int64{}, KTP: []int64{}, Contract: []int64{}, Tasks: []CandidateTask{}, History: []CandidateStage{}, FileNames: map[string]string{}}
	date := func(column string) string { return `COALESCE(to_char(c.` + column + `, ` + dateSQL + `), '')` }
	text := func(column string) string { return `COALESCE(c.` + column + `, '')` }
	err := v.db.QueryRowContext(ctx, `SELECT `+strings.Join([]string{"c.id", "c.version", "c.stage", "c.name", text("phone"), text("email"), "c.position_id", text("status"), text("source"), date("applied_on"), text("notes"),
		date("interview_on"), `COALESCE(to_char(c.interview_time, 'HH24:MI'), '')`, text("interviewer"), text("interview_notes"), text("interview_result"),
		"c.pay", text("pay_per"), date("start_on"), text("answer"),
		text("bank"), text("account_number"), text("account_holder"), date("contract_from"), date("contract_until"), date("probation_until"),
		`COALESCE(p.name, '')`, text("outcome"), text("outcome_reason"), "c.employee_id", "c.updated_at"}, ", ")+`
		FROM candidates c LEFT JOIN positions p ON p.id = c.position_id WHERE c.id = $1`, id).
		Scan(&c.ID, &c.Version, &c.Stage, &c.Name, &c.Phone, &c.Email, &c.PositionID, &c.Status, &c.Source, &c.AppliedOn, &c.Notes,
			&c.InterviewOn, &c.InterviewTime, &c.Interviewer, &c.InterviewNotes, &c.InterviewResult,
			&c.Pay, &c.PayPer, &c.StartOn, &c.Answer,
			&c.Bank, &c.AccountNumber, &c.AccountHolder, &c.ContractFrom, &c.ContractUntil, &c.ProbationUntil,
			&c.Position, &c.Outcome, &c.OutcomeReason, &c.EmployeeID, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return c, errNotFound
	}
	if err != nil {
		return c, err
	}
	files := c.documents()
	if err := v.each(ctx, `SELECT d.kind, f.id, COALESCE(f.original_name, '') FROM candidate_documents d JOIN candidate_files f ON f.id = d.file_id
		WHERE d.candidate_id = $1 ORDER BY d.kind, d.pos`, id, func(rows *sql.Rows) error {
		var kind, name string
		var file int64
		if err := rows.Scan(&kind, &file, &name); err != nil {
			return err
		}
		*files[kind] = append(*files[kind], file)
		if name != "" {
			c.FileNames[fmt.Sprint(file)] = name
		}
		return nil
	}); err != nil {
		return c, err
	}
	if err := v.each(ctx, `SELECT name, done FROM candidate_tasks WHERE candidate_id = $1 ORDER BY pos`, id, func(rows *sql.Rows) error {
		var t CandidateTask
		err := rows.Scan(&t.Name, &t.Done)
		c.Tasks = append(c.Tasks, t)
		return err
	}); err != nil {
		return c, err
	}
	return c, v.each(ctx, `SELECT stage, finished_at FROM candidate_stages WHERE candidate_id = $1 ORDER BY stage`, id, func(rows *sql.Rows) error {
		var s CandidateStage
		err := rows.Scan(&s.Stage, &s.FinishedOn)
		c.History = append(c.History, s)
		return err
	})
}

// SaveCandidate menyimpan semua isian, lalu maju satu tahap kalau advance. ID 0 berarti calon baru.
func (v *Villas) SaveCandidate(ctx context.Context, user User, c Candidate, advance bool) (int64, error) {
	old := Candidate{Stage: stageApply}
	if c.ID != 0 {
		var err error
		if old, err = v.Candidate(ctx, c.ID); err != nil {
			return 0, err
		}
		if old.Version != c.Version {
			return 0, errStale
		}
		if old.Outcome != "" {
			return 0, fieldErrors{"form": "Proses ini sudah dihentikan. Lanjutkan lagi prosesnya sebelum mengubah data."}
		}
	} else if c.Tasks = nil; true {
		for _, name := range onboardingTasks {
			c.Tasks = append(c.Tasks, CandidateTask{Name: name})
		}
	}
	c.Stage = old.Stage
	if c.Stage == stageActive { // sudah jadi karyawan: dokumen dan rekeningnya pindah ke halaman karyawan, di sini tinggal catatan dan onboarding
		if advance {
			return 0, errStale
		}
		tasks := c.Tasks
		c = old
		c.Tasks = tasks
	}
	errs := c.clean()
	if c.Stage == stageInterview && c.short() { // status kerjanya diganti, jadi interview tidak perlu lagi
		c.Stage = stageOffer
	}
	check := []int{}
	for _, h := range old.History {
		if c.Stage != stageActive || h.Stage == stageOnboard {
			check = append(check, h.Stage)
		}
	}
	if advance {
		check = append(check, c.Stage)
	}
	for _, stage := range check {
		for key, message := range c.lack(stage) {
			if errs[key] == "" {
				errs[key] = message
			}
		}
	}
	if len(errs) > 0 {
		return 0, errs
	}

	err := inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := lockPositions(ctx, tx); err != nil {
			return err
		}
		if c.PositionID != nil {
			var known bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM positions WHERE id = $1)`, *c.PositionID).Scan(&known); err != nil {
				return err
			}
			if !known {
				return fieldErrors{"positionId": "Posisi ini sudah dihapus. Pilih yang lain."}
			}
		}
		if c.ID == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO candidates (name, updated_by) VALUES ($1, $2) RETURNING id, version`, c.Name, user.ID).Scan(&c.ID, &c.Version); err != nil {
				return err
			}
		}
		if err := updateOne(ctx, tx, `UPDATE candidates SET name = $3, phone = $4, email = $5, position_id = $6, status = $7, source = $8, applied_on = $9, notes = $10,
				interview_on = $11, interview_time = $12, interviewer = $13, interview_notes = $14, interview_result = $15,
				pay = $16, pay_per = $17, start_on = $18, answer = $19,
				bank = $20, account_number = $21, account_holder = $22, contract_from = $23, contract_until = $24, probation_until = $25,
				stage = $26, version = version + 1, updated_at = now(), updated_by = $27
			WHERE id = $1 AND version = $2 AND outcome IS NULL`, c.ID, c.Version, c.Name, null(c.Phone), null(c.Email), c.PositionID, null(c.Status), null(c.Source), null(c.AppliedOn), null(c.Notes),
			null(c.InterviewOn), null(c.InterviewTime), null(c.Interviewer), null(c.InterviewNotes), null(c.InterviewResult),
			c.Pay, null(c.PayPer), null(c.StartOn), null(c.Answer),
			null(c.Bank), null(c.AccountNumber), null(c.AccountHolder), null(c.ContractFrom), null(c.ContractUntil), null(c.ProbationUntil),
			c.Stage, user.ID); err != nil {
			return err
		}
		if err := saveCandidateFiles(ctx, tx, &c); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM candidate_tasks WHERE candidate_id = $1`, c.ID); err != nil {
			return err
		}
		for pos, t := range c.Tasks {
			if _, err := tx.ExecContext(ctx, `INSERT INTO candidate_tasks (candidate_id, pos, name, done) VALUES ($1, $2, $3, $4)`, c.ID, pos, t.Name, t.Done); err != nil {
				return err
			}
		}
		if !advance {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO candidate_stages (candidate_id, stage, finished_by) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, c.ID, c.Stage, user.ID); err != nil {
			return err
		}
		next := c.next()
		if _, err := tx.ExecContext(ctx, `UPDATE candidates SET stage = $2 WHERE id = $1`, c.ID, next); err != nil {
			return err
		}
		if next == stageActive {
			return hire(ctx, tx, user, &c)
		}
		return nil
	})
	return c.ID, err
}

func saveCandidateFiles(ctx context.Context, tx *sql.Tx, c *Candidate) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM candidate_documents WHERE candidate_id = $1`, c.ID); err != nil {
		return err
	}
	for kind, files := range c.documents() {
		for pos, file := range *files {
			// File yang tidak ada, atau sudah dipakai calon lain, tidak menghasilkan baris.
			res, err := tx.ExecContext(ctx, `INSERT INTO candidate_documents (file_id, candidate_id, kind, pos) SELECT id, $2, $3, $4 FROM candidate_files WHERE id = $1 AND `+fileFree+` ON CONFLICT DO NOTHING`, file, c.ID, kind, pos)
			if err != nil {
				return err
			}
			if n, err := res.RowsAffected(); err != nil {
				return err
			} else if n == 0 {
				return fieldErrors{kind: "Filenya tidak ditemukan. Unggah lagi."}
			}
		}
	}
	return nil
}

// hire memasukkan calon ke daftar karyawan. Dokumen, kontrak, dan rekeningnya ikut pindah, supaya hanya ada satu tempat.
func hire(ctx context.Context, tx *sql.Tx, user User, c *Candidate) error {
	personID, err := linkPerson(ctx, tx, 0, c.Name)
	var fields fieldErrors
	if errors.As(err, &fields) {
		return fieldErrors{"form": "Nama ini sudah dipakai karyawan lain. Tambahkan pembeda di tahap 1, misalnya nama belakang."}
	}
	if err != nil {
		return err
	}
	var employeeID int64
	if err := tx.QueryRowContext(ctx, `INSERT INTO employees (name, phone, position_id, status, joined_on, person_id, updated_by, email,
			contract_from, contract_until, probation_until, pay, pay_per, bank, account_number, account_holder) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16) RETURNING id`,
		c.Name, null(c.Phone), c.PositionID, null(c.Status), null(c.StartOn), personID, user.ID, null(c.Email),
		null(c.ContractFrom), null(c.ContractUntil), null(c.ProbationUntil), c.Pay, null(c.PayPer), null(c.Bank), null(c.AccountNumber), null(c.AccountHolder)).Scan(&employeeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO employee_documents (file_id, employee_id, kind, pos) SELECT file_id, $2, kind, pos FROM candidate_documents WHERE candidate_id = $1`, c.ID, employeeID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM candidate_documents WHERE candidate_id = $1`, c.ID); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `UPDATE candidates SET employee_id = $2, contract_from = NULL, contract_until = NULL, probation_until = NULL, bank = NULL, account_number = NULL, account_holder = NULL
		WHERE id = $1`, c.ID, employeeID)
	return err
}

// SetOutcome menghentikan proses, atau melanjutkannya lagi kalau outcome kosong.
func (v *Villas) SetOutcome(ctx context.Context, user User, id int64, outcome, reason string, version int) error {
	errs := fieldErrors{}
	cleanText(errs, "outcomeReason", &reason, 500)
	if outcome != "" && !slices.Contains(outcomes, outcome) {
		errs["outcome"] = "Pilih hasilnya."
	}
	if len(errs) > 0 {
		return errs
	}
	if outcome == "" {
		reason = ""
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		return updateOne(ctx, tx, `UPDATE candidates SET outcome = $3, outcome_reason = $4, outcome_at = CASE WHEN $3::text IS NULL THEN NULL ELSE now() END,
			version = version + 1, updated_at = now(), updated_by = $5 WHERE id = $1 AND version = $2 AND stage < 6`, id, version, null(outcome), null(reason), user.ID)
	})
}

func (s *server) listCandidates(w http.ResponseWriter, r *http.Request, _ User) {
	list, err := s.villas().Candidates(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidates": list})
}

func (s *server) getCandidate(w http.ResponseWriter, r *http.Request, _ User) {
	if id, ok := pathID(w, r); ok {
		s.writeCandidate(w, r, id, nil)
	}
}

func (s *server) writeCandidate(w http.ResponseWriter, r *http.Request, id int64, err error) {
	var c Candidate
	if err == nil {
		c, err = s.villas().Candidate(r.Context(), id)
	}
	if err != nil {
		writeFailure(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"candidate": trimCandidate(viewer(r), c), "banks": banks})
}

func (s *server) saveCandidate(w http.ResponseWriter, r *http.Request, user User) {
	var id int64
	if r.Method == http.MethodPut {
		var ok bool
		if id, ok = pathID(w, r); !ok {
			return
		}
	}
	var in struct {
		Candidate Candidate `json:"candidate"`
		Advance   bool      `json:"advance"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	in.Candidate.ID = id
	id, err := s.villas().SaveCandidate(r.Context(), user, in.Candidate, in.Advance)
	s.writeCandidate(w, r, id, err)
}

func (s *server) saveOutcome(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Outcome string `json:"outcome"`
		Reason  string `json:"outcomeReason"`
		Version int    `json:"version"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	s.writeCandidate(w, r, id, s.villas().SetOutcome(r.Context(), user, id, in.Outcome, in.Reason, in.Version))
}

// uploadCandidatePhoto dan uploadCandidatePDF menyimpan file sebelum calonnya disimpan, karena calon baru belum punya nomor.
func (s *server) uploadCandidatePhoto(w http.ResponseWriter, r *http.Request, user User) {
	if data, ok := readPhoto(w, r); ok {
		s.storeCandidateFile(w, r, user, data, "image/jpeg", "")
	}
}

func (s *server) uploadCandidatePDF(w http.ResponseWriter, r *http.Request, user User) {
	if data, name, ok := readPDF(w, r); ok {
		s.storeCandidateFile(w, r, user, data, "application/pdf", name)
	}
}

func (s *server) storeCandidateFile(w http.ResponseWriter, r *http.Request, user User, data []byte, contentType, original string) {
	s.writeFile(r.Context(), w, data, contentType, func(name string) (id int64, err error) {
		err = s.auth.db.QueryRowContext(r.Context(), `INSERT INTO candidate_files (file_name, created_by, content_type, original_name) VALUES ($1, $2, $3, $4) RETURNING id`,
			name, user.ID, contentType, null(original)).Scan(&id)
		return id, err
	})
}

func (s *server) getCandidateFile(w http.ResponseWriter, r *http.Request, _ User) {
	s.sendFile(w, r, "candidate_files")
}

// cleanupCandidateFiles membuang file yang tidak dipakai calon atau karyawan mana pun selama lebih dari sehari.
func cleanupCandidateFiles(ctx context.Context, db *sql.DB, files fileStore) error {
	var names []string
	err := db.QueryRowContext(ctx, `WITH gone AS (
			DELETE FROM candidate_files f WHERE created_at < now() - interval '1 day' AND NOT EXISTS (SELECT 1 FROM candidate_documents WHERE file_id = f.id)
				AND NOT EXISTS (SELECT 1 FROM employee_documents WHERE file_id = f.id) AND NOT EXISTS (SELECT 1 FROM employees WHERE photo_id = f.id)
			RETURNING file_name)
		SELECT COALESCE(array_agg(file_name), '{}') FROM gone`).Scan(pq.Array(&names))
	if err != nil {
		return err
	}
	return removeFiles(ctx, files, names)
}
