package main

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"errors"
	"math"
	"net/http"
	"regexp"
	"strings"
	"time"
)

// Absen karyawan. Jamnya selalu dari database, jadi mengubah jam di HP tidak ada pengaruhnya. Selfie dan lokasi wajib,
// kecuali yang diisi Admin dengan alasan. Absen di luar lokasi kerja tetap diterima dan diberi tanda.

const (
	markIn, markOut = "masuk", "pulang"
	clockSlack      = 5 * time.Minute // selisih jam HP yang masih wajar
	accuracySlack   = 100             // meter. GPS yang meleset sampai segini masih dianggap di lokasi
	poorAccuracy    = 500             // meter. Lebih dari ini lokasinya tidak bisa dipegang
	nightEnds       = 5               // sebelum jam ini, absen pulang masih ikut hari kemarin
	defaultRadius   = 150
)

type Mark struct {
	ID       int64  `json:"id"`
	At       string `json:"at"`
	Clock    string `json:"clock"`    // jam WIB
	NextDay  bool   `json:"nextDay"`  // pulang sesudah tengah malam
	Photo    bool   `json:"photo"`    // ada selfienya
	Place    string `json:"place"`    // titik terdekat
	Distance *int   `json:"distance"` // meter
	Outside  *bool  `json:"outside"`  // kosong kalau belum ada titik lokasi
	Vague    bool   `json:"vague"`    // GPS-nya terlalu meleset
	Accuracy *int   `json:"accuracy"`
	ClockOff int    `json:"clockOff"` // menit, jam HP lebih cepat (+) atau lambat (-). 0 kalau wajar
	// Hanya untuk yang boleh membuka daftar absen.
	Lat      *float64 `json:"lat,omitempty"`
	Lng      *float64 `json:"lng,omitempty"`
	Original string   `json:"original,omitempty"` // jam sebelum dikoreksi
	Reason   string   `json:"reason,omitempty"`
	By       string   `json:"by,omitempty"`
}

type workHours struct {
	Start string `json:"start"`
	End   string `json:"end"`
}

type attendanceDay struct {
	Date   string     `json:"date"`
	In     *Mark      `json:"in"`
	Out    *Mark      `json:"out"`
	Status *DayStatus `json:"status"` // sakit, izin, cuti, atau libur
}

const markColumns = `m.id, m.kind, to_char(m.work_date, 'YYYY-MM-DD'), m.at, m.device_at, m.lat, m.lng, m.accuracy, COALESCE(m.place, ''), m.distance, m.outside, m.file_name IS NOT NULL,
	m.original_at, COALESCE(m.reason, ''), COALESCE((SELECT COALESCE(e2.name, u2.name, u2.username) FROM users u2 LEFT JOIN employees e2 ON e2.user_id = u2.id WHERE u2.id = m.corrected_by), '')`

func scanMark(scan func(...any) error, more ...any) (m Mark, kind, date string, err error) {
	var at time.Time
	var device, original sql.NullTime
	err = scan(append(more, &m.ID, &kind, &date, &at, &device, &m.Lat, &m.Lng, &m.Accuracy, &m.Place, &m.Distance, &m.Outside, &m.Photo, &original, &m.Reason, &m.By)...)
	if err != nil {
		return m, kind, date, err
	}
	at = at.In(wib)
	m.At, m.Clock, m.NextDay = at.Format(time.RFC3339), at.Format("15:04"), at.Format(time.DateOnly) > date
	m.Vague = m.Accuracy != nil && *m.Accuracy > poorAccuracy
	if original.Valid {
		m.Original = original.Time.In(wib).Format("15:04")
	}
	reference := at
	if original.Valid {
		reference = original.Time
	}
	if diff := device.Time.Sub(reference); device.Valid && diff.Abs() > clockSlack {
		m.ClockOff = int(diff.Round(time.Minute) / time.Minute)
	}
	return m, kind, date, nil
}

func attendanceHours(ctx context.Context, q rowQueryer) (h workHours, err error) {
	err = q.QueryRowContext(ctx, `SELECT to_char(start_time, 'HH24:MI'), to_char(end_time, 'HH24:MI') FROM attendance_settings`).Scan(&h.Start, &h.End)
	return h, err
}

type rowQueryer interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}

// workDay adalah hari kerja yang sedang berjalan: hari ini, atau kemarin kalau belum lewat jam 5 pagi dan absen pulangnya belum ada.
func workDay(ctx context.Context, q rowQueryer, employeeID int64) (date string, now time.Time, err error) {
	if err = q.QueryRowContext(ctx, `SELECT now()`).Scan(&now); err != nil {
		return "", now, err
	}
	now = now.In(wib)
	date, err = workDayAt(ctx, q, employeeID, now)
	return date, now, err
}

func workDayAt(ctx context.Context, q rowQueryer, employeeID int64, now time.Time) (date string, err error) {
	date = now.Format(time.DateOnly)
	if now.Hour() >= nightEnds {
		return date, nil
	}
	yesterday := now.AddDate(0, 0, -1).Format(time.DateOnly)
	var open bool
	err = q.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_marks WHERE employee_id = $1 AND work_date = $2 AND kind = 'masuk')
		AND NOT EXISTS (SELECT 1 FROM attendance_marks WHERE employee_id = $1 AND (work_date = $2 AND kind = 'pulang' OR work_date = $3))`, employeeID, yesterday, date).Scan(&open)
	if open {
		date = yesterday
	}
	return date, err
}

// attendee adalah karyawan dari akun yang sedang masuk. required: menunya terkunci sampai kamera dan lokasi diizinkan.
func attendee(ctx context.Context, q rowQueryer, user User, lock bool) (id int64, required bool, err error) {
	query := `SELECT id, NOT super AND NOT owner AND status IS DISTINCT FROM 'Vendor' FROM employees WHERE user_id = $1 AND active`
	if lock {
		query += ` FOR UPDATE`
	}
	err = q.QueryRowContext(ctx, query, user.ID).Scan(&id, &required)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, false, nil
	}
	return id, required && user.Role != superAdminRole, err
}

type ownAttendance struct {
	Linked   bool            `json:"linked"` // akunnya tersambung ke karyawan aktif
	Required bool            `json:"required"`
	Now      string          `json:"now"` // jam server, supaya hitungan di layar tidak ikut jam HP
	Date     string          `json:"date"`
	Next     string          `json:"next"` // masuk, pulang, atau kosong kalau sudah selesai
	Hours    workHours       `json:"hours"`
	Days     []attendanceDay `json:"days"` // hari kerja sekarang dan 4 hari sebelumnya
}

func (v *Villas) OwnAttendance(ctx context.Context, user User) (o ownAttendance, err error) {
	o.Days = []attendanceDay{}
	id, required, err := attendee(ctx, v.db, user, false)
	if err != nil {
		return o, err
	}
	if o.Hours, err = attendanceHours(ctx, v.db); err != nil {
		return o, err
	}
	date, now, err := workDay(ctx, v.db, id)
	if err != nil {
		return o, err
	}
	o.Linked, o.Required, o.Date, o.Now = id != 0, required, date, now.Format(time.RFC3339)
	if id == 0 {
		return o, nil
	}
	first, _ := time.Parse(time.DateOnly, date)
	index := map[string]int{}
	for n := range 5 {
		on := first.AddDate(0, 0, -n).Format(time.DateOnly)
		index[on] = n
		o.Days = append(o.Days, attendanceDay{Date: on})
	}
	err = v.each(ctx, `SELECT `+markColumns+` FROM attendance_marks m WHERE m.employee_id = $1 AND m.work_date > CURRENT_DATE - 9`, id, func(rows *sql.Rows) error {
		m, kind, on, err := scanMark(rows.Scan)
		n, ok := index[on]
		if err != nil || !ok {
			return err
		}
		m.Lat, m.Lng = nil, nil
		if kind == markIn {
			o.Days[n].In = &m
		} else {
			o.Days[n].Out = &m
		}
		return nil
	})
	if err != nil {
		return o, err
	}
	statuses, err := v.dayStatuses(ctx, `d.employee_id = $1 AND d.work_date > CURRENT_DATE - 9`, id)
	if err != nil {
		return o, err
	}
	for _, e := range statuses {
		if n, ok := index[e.date]; ok {
			o.Days[n].Status = &e.status
		}
	}
	o.Required = required && o.Days[0].Status == nil // yang sakit, izin, cuti, atau libur tidak terkunci
	switch today := o.Days[0]; {
	case today.In == nil:
		o.Next = markIn
	case today.Out == nil:
		o.Next = markOut
	}
	return o, err
}

type markInput struct {
	Kind     string   `json:"kind"`
	Lat      *float64 `json:"lat"`
	Lng      *float64 `json:"lng"`
	Accuracy *float64 `json:"accuracy"`
	DeviceAt string   `json:"deviceAt"`
}

func (in markInput) check() error {
	if in.Kind != markIn && in.Kind != markOut {
		return fieldErrors{"form": "Pilih absen masuk atau pulang."}
	}
	if in.Lat == nil || in.Lng == nil || in.Accuracy == nil || math.Abs(*in.Lat) > 90 || math.Abs(*in.Lng) > 180 || *in.Accuracy < 0 || (*in.Lat == 0 && *in.Lng == 0) {
		return fieldErrors{"form": "Lokasinya belum terbaca. Nyalakan GPS, lalu coba lagi."}
	}
	return nil
}

// meters adalah jarak lurus antara dua titik di permukaan bumi.
func meters(lat1, lng1, lat2, lng2 float64) float64 {
	rad := math.Pi / 180
	a := math.Pow(math.Sin((lat2-lat1)*rad/2), 2) + math.Cos(lat1*rad)*math.Cos(lat2*rad)*math.Pow(math.Sin((lng2-lng1)*rad/2), 2)
	return 2 * 6371000 * math.Asin(math.Min(1, math.Sqrt(a)))
}

type AttendancePlace struct {
	ID     int64    `json:"id"`
	Name   string   `json:"name"`
	Lat    *float64 `json:"lat"`
	Lng    *float64 `json:"lng"`
	Radius int      `json:"radius"`
	Point  string   `json:"point,omitempty"` // link Google Maps atau "-7.76, 110.37", hanya saat menyimpan
}

func (v *Villas) AttendancePlaces(ctx context.Context) ([]AttendancePlace, error) {
	list := []AttendancePlace{}
	err := v.each(ctx, `SELECT id, name, lat, lng, radius FROM attendance_places WHERE id > $1 ORDER BY lower(name)`, 0, func(rows *sql.Rows) error {
		var p AttendancePlace
		err := rows.Scan(&p.ID, &p.Name, &p.Lat, &p.Lng, &p.Radius)
		list = append(list, p)
		return err
	})
	return list, err
}

// nearest memilih titik yang jangkauannya paling dekat, jadi kantor yang jangkauannya luas tidak kalah oleh villa di sebelahnya.
func nearest(places []AttendancePlace, lat, lng, accuracy float64) (name any, distance, outside any) {
	best := math.Inf(1)
	for _, p := range places {
		d := meters(lat, lng, *p.Lat, *p.Lng)
		if over := d - float64(p.Radius); over < best {
			best = over
			name, distance, outside = p.Name, int(math.Round(d)), over > math.Min(accuracy, accuracySlack)
		}
	}
	return name, distance, outside
}

// Attend menyimpan absen dari HP karyawan. file sudah tersimpan di penyimpanan foto.
func (v *Villas) Attend(ctx context.Context, user User, in markInput, file string) error {
	places, err := v.AttendancePlaces(ctx)
	if err != nil {
		return err
	}
	var device any
	if t, err := time.Parse(time.RFC3339, in.DeviceAt); err == nil && t.Year() > 1970 && t.Year() < 9999 {
		device = t
	}
	place, distance, outside := nearest(places, *in.Lat, *in.Lng, *in.Accuracy)
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		id, _, err := attendee(ctx, tx, user, true) // dikunci, supaya tombol yang ditekan dua kali tidak tercatat dobel
		if err != nil {
			return err
		}
		if id == 0 {
			return fieldErrors{"form": "Akun ini belum tersambung ke data karyawan. Hubungi Admin."}
		}
		date, _, err := workDay(ctx, tx, id)
		if err != nil {
			return err
		}
		var hasIn, hasOut bool
		if err := tx.QueryRowContext(ctx, `SELECT COALESCE(bool_or(kind = 'masuk'), FALSE), COALESCE(bool_or(kind = 'pulang'), FALSE) FROM attendance_marks WHERE employee_id = $1 AND work_date = $2`, id, date).Scan(&hasIn, &hasOut); err != nil {
			return err
		}
		switch {
		case in.Kind == markIn && hasIn:
			return fieldErrors{"form": "Hari ini sudah absen masuk."}
		case in.Kind == markOut && !hasIn:
			return fieldErrors{"form": "Belum ada absen masuk hari ini."}
		case in.Kind == markOut && hasOut:
			return fieldErrors{"form": "Hari ini sudah absen pulang."}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO attendance_marks (employee_id, work_date, kind, at, device_at, lat, lng, accuracy, place, distance, outside, file_name)
			VALUES ($1, $2, $3, now(), $4, $5, $6, $7, $8, $9, $10, $11)`, id, date, in.Kind, device, *in.Lat, *in.Lng, int(math.Min(*in.Accuracy, 1e8)), place, distance, outside, file)
		return err
	})
}

func (s *server) ownAttendance(w http.ResponseWriter, r *http.Request, user User) {
	o, err := s.villas().OwnAttendance(r.Context(), user)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, o)
}

// attend menerima selfie sebagai isi permintaan. Lokasinya dikirim di header, supaya tidak tercatat di alamat.
func (s *server) attend(w http.ResponseWriter, r *http.Request, user User) {
	var in markInput
	if err := json.Unmarshal([]byte(r.Header.Get("X-Absen")), &in); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isian tidak valid"})
		return
	}
	if err := in.check(); err != nil {
		writeFailure(w, err)
		return
	}
	data, ok := readPhoto(w, r)
	if !ok {
		return
	}
	name := rand.Text() + ".jpg"
	if err := s.files.put(r.Context(), name, data, "image/jpeg"); err != nil {
		serverError(w, err)
		return
	}
	if err := s.villas().Attend(r.Context(), user, in, name); err != nil {
		s.files.remove(context.WithoutCancel(r.Context()), name)
		writeFailure(w, err)
		return
	}
	s.ownAttendance(w, r, user)
}

// attendancePhoto: selfie hanya untuk orangnya sendiri dan yang boleh membuka daftar absen.
func (s *server) attendancePhoto(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var name string
	err := s.auth.db.QueryRowContext(r.Context(), `SELECT m.file_name FROM attendance_marks m JOIN employees e ON e.id = m.employee_id
		WHERE m.id = $1 AND m.file_name IS NOT NULL AND (e.user_id = $2 OR ($3 AND (NOT e.super OR $4)))`,
		id, user.ID, user.can(areaAttendance, view), user.Role == superAdminRole).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		writeFailure(w, errNotFound)
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.sendNamed(w, r, name, "image/jpeg", "")
}

type attendanceRow struct {
	EmployeeID int64      `json:"employeeId"`
	Name       string     `json:"name"`
	Position   string     `json:"position"`
	Photo      bool       `json:"photo"`
	Account    bool       `json:"account"`  // punya akun login
	Required   bool       `json:"required"` // wajib absen
	In         *Mark      `json:"in"`
	Out        *Mark      `json:"out"`
	Status     *DayStatus `json:"status"`
}

func (v *Villas) AttendanceList(ctx context.Context, user User, date string) ([]attendanceRow, error) {
	list, index := []attendanceRow{}, map[int64]int{}
	rows, err := v.db.QueryContext(ctx, `SELECT e.id, e.name, CASE WHEN e.super THEN 'Super Admin' WHEN e.owner THEN 'Owner Mesvara' ELSE COALESCE(p.name, '') END, e.photo_id IS NOT NULL, e.user_id IS NOT NULL,
			NOT e.super AND NOT e.owner AND e.status IS DISTINCT FROM 'Vendor'
		FROM employees e LEFT JOIN positions p ON p.id = e.position_id
		WHERE (NOT e.super OR $2) AND (EXISTS (SELECT 1 FROM attendance_marks WHERE employee_id = e.id AND work_date = $1) OR EXISTS (SELECT 1 FROM attendance_days WHERE employee_id = e.id AND work_date = $1)
			OR (e.active AND NOT e.super AND NOT e.owner AND e.status IS DISTINCT FROM 'Vendor' AND (e.joined_on IS NULL OR e.joined_on <= $1)))
		ORDER BY lower(e.name), e.id`, date, user.Role == superAdminRole)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var a attendanceRow
		if err := rows.Scan(&a.EmployeeID, &a.Name, &a.Position, &a.Photo, &a.Account, &a.Required); err != nil {
			return nil, err
		}
		index[a.EmployeeID] = len(list)
		list = append(list, a)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	marks, err := v.db.QueryContext(ctx, `SELECT m.employee_id, `+markColumns+` FROM attendance_marks m WHERE m.work_date = $1`, date)
	if err != nil {
		return nil, err
	}
	defer marks.Close()
	for marks.Next() {
		var employee int64
		m, kind, _, err := scanMark(marks.Scan, &employee)
		if err != nil {
			return nil, err
		}
		if n, ok := index[employee]; !ok {
			continue // profil Super Admin, dan yang meminta bukan r00t
		} else if kind == markIn {
			list[n].In = &m
		} else {
			list[n].Out = &m
		}
	}
	if err := marks.Err(); err != nil {
		return nil, err
	}
	statuses, err := v.dayStatuses(ctx, `d.work_date = $1`, date)
	if err != nil {
		return nil, err
	}
	for _, e := range statuses {
		if n, ok := index[e.employee]; ok {
			list[n].Status = &e.status
		}
	}
	return list, nil
}

func (s *server) listAttendance(w http.ResponseWriter, r *http.Request, user User) {
	date := r.URL.Query().Get("tanggal")
	now := time.Now().In(wib)
	if date == "" {
		date = now.Format(time.DateOnly)
	}
	if t, err := time.Parse(time.DateOnly, date); err != nil || t.Year() < 2020 || date > now.AddDate(0, 0, maxStatusAhead).Format(time.DateOnly) {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tanggal tidak valid"})
		return
	}
	s.writeAttendance(w, r, user, date)
}

// writeAttendance mengirim daftar satu hari bersama pengaturannya, jadi layar cukup sekali memuat.
func (s *server) writeAttendance(w http.ResponseWriter, r *http.Request, user User, date string) {
	list, err := s.villas().AttendanceList(r.Context(), user, date)
	if err != nil {
		serverError(w, err)
		return
	}
	places, err := s.villas().AttendancePlaces(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	villas, err := s.villas().villaLinks(r.Context())
	if err != nil {
		serverError(w, err)
		return
	}
	hours, err := attendanceHours(r.Context(), s.auth.db)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"date": date, "rows": list, "places": places, "villas": villas, "hours": hours})
}

type attendanceMonth struct {
	Month string          `json:"month"`
	First string          `json:"first"` // bulan pertama yang ada isinya, kosong kalau belum pernah
	Last  string          `json:"last"`  // bulan terakhir yang ada isinya, bisa di depan kalau cutinya sudah diisi
	Days  []attendanceDay `json:"days"`  // terbaru dulu
	Hours workHours       `json:"hours"`
	Today string          `json:"today"`
}

// EmployeeAttendance adalah kehadiran satu karyawan di satu bulan. Hari yang lewat tanpa absen dan tanpa keterangan ikut dikirim kosong,
// mulai dari catatan pertamanya, kecuali untuk yang tidak wajib absen.
func (v *Villas) EmployeeAttendance(ctx context.Context, id int64, month time.Time) (o attendanceMonth, err error) {
	now := time.Now().In(wib)
	o.Month, o.Today = month.Format("2006-01"), now.Format(time.DateOnly)
	var first, last string
	var required bool
	err = v.db.QueryRowContext(ctx, `SELECT COALESCE(to_char(min(x.work_date), 'YYYY-MM-DD'), ''), COALESCE(to_char(max(x.work_date), 'YYYY-MM-DD'), ''),
			e.active AND NOT e.super AND NOT e.owner AND e.status IS DISTINCT FROM 'Vendor'
		FROM employees e LEFT JOIN (SELECT employee_id, work_date FROM attendance_marks UNION ALL SELECT employee_id, work_date FROM attendance_days) x ON x.employee_id = e.id
		WHERE e.id = $1 GROUP BY e.id`, id).Scan(&first, &last, &required)
	if errors.Is(err, sql.ErrNoRows) {
		return o, errNotFound
	}
	if err != nil {
		return o, err
	}
	if o.Hours, err = attendanceHours(ctx, v.db); err != nil {
		return o, err
	}
	o.Days = []attendanceDay{}
	if first == "" {
		return o, nil
	}
	o.First, o.Last = first[:7], last[:7]
	from, to := month.Format(time.DateOnly), month.AddDate(0, 1, 0).Format(time.DateOnly)
	found := map[string]*attendanceDay{}
	at := func(date string) *attendanceDay {
		if found[date] == nil {
			found[date] = &attendanceDay{Date: date}
		}
		return found[date]
	}
	rows, err := v.db.QueryContext(ctx, `SELECT `+markColumns+` FROM attendance_marks m WHERE m.employee_id = $1 AND m.work_date >= $2 AND m.work_date < $3`, id, from, to)
	if err != nil {
		return o, err
	}
	defer rows.Close()
	for rows.Next() {
		m, kind, date, err := scanMark(rows.Scan)
		if err != nil {
			return o, err
		}
		if kind == markIn {
			at(date).In = &m
		} else {
			at(date).Out = &m
		}
	}
	if err := rows.Err(); err != nil {
		return o, err
	}
	statuses, err := v.dayStatuses(ctx, `d.employee_id = $1 AND d.work_date >= $2 AND d.work_date < $3`, id, from, to)
	if err != nil {
		return o, err
	}
	for _, e := range statuses {
		at(e.date).Status = &e.status
	}
	for day := month.AddDate(0, 1, -1); !day.Before(month); day = day.AddDate(0, 0, -1) {
		date := day.Format(time.DateOnly)
		if d := found[date]; d != nil {
			o.Days = append(o.Days, *d)
		} else if required && date >= first && date < o.Today {
			o.Days = append(o.Days, attendanceDay{Date: date})
		}
	}
	return o, nil
}

// trimMark: jamnya saja, tanpa selfie, lokasi, jam HP, dan alasan koreksi.
func trimMark(u User, m *Mark) *Mark {
	if m == nil || u.can(areaAttendance, view) {
		return m
	}
	return &Mark{ID: m.ID, At: m.At, Clock: m.Clock, NextDay: m.NextDay}
}

// employeeAttendance mengisi tab Kehadiran. Profil Super Admin sudah ditutup di hidden.
func (s *server) employeeAttendance(w http.ResponseWriter, r *http.Request, user User) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	text := r.URL.Query().Get("bulan")
	if text == "" {
		text = time.Now().In(wib).Format("2006-01")
	}
	month, err := time.Parse("2006-01", text)
	if err != nil || month.Year() < 2020 || month.Year() > 2100 {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "bulan tidak valid"})
		return
	}
	o, err := s.villas().EmployeeAttendance(r.Context(), id, month)
	if err != nil {
		writeFailure(w, err)
		return
	}
	for n, d := range o.Days {
		o.Days[n].In, o.Days[n].Out = trimMark(user, d.In), trimMark(user, d.Out)
		if d.Status != nil && !user.can(areaAttendance, view) {
			o.Days[n].Status = &DayStatus{Kind: d.Status.Kind} // tanpa catatan dan surat dokter
		}
	}
	writeJSON(w, http.StatusOK, o)
}

type correction struct {
	EmployeeID int64  `json:"employeeId"`
	Date       string `json:"date"`
	Kind       string `json:"kind"`
	Time       string `json:"time"` // kosong berarti dihapus, hanya untuk yang diisi Admin
	Reason     string `json:"reason"`
}

// CorrectAttendance mengubah atau mengisi jam absen dengan alasan. Selfie, lokasi, dan jam aslinya tetap tersimpan.
func (v *Villas) CorrectAttendance(ctx context.Context, user User, c correction) error {
	errs := fieldErrors{}
	if c.Kind != markIn && c.Kind != markOut {
		errs["form"] = "Pilih absen masuk atau pulang."
	}
	c.Date = strings.TrimSpace(c.Date)
	checkDate(errs, "date", &c.Date)
	cleanText(errs, "reason", &c.Reason, 200)
	if c.Reason == "" && c.Time != "" {
		errs["reason"] = "Alasan wajib diisi."
	}
	var at time.Time
	if c.Time != "" {
		var err error
		if at, err = time.ParseInLocation("2006-01-02 15:04", c.Date+" "+c.Time, wib); err != nil {
			errs["time"] = "Isi jam, misalnya 08:00."
		}
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT id FROM employees WHERE id = $1 AND (NOT super OR $2) FOR UPDATE`, c.EmployeeID, user.Role == superAdminRole).Scan(&id)
		if errors.Is(err, sql.ErrNoRows) {
			return errNotFound
		}
		if err != nil {
			return err
		}
		var now time.Time
		var in, out sql.NullTime
		var manual sql.NullBool
		if err := tx.QueryRowContext(ctx, `SELECT now(), max(at) FILTER (WHERE kind = 'masuk'), max(at) FILTER (WHERE kind = 'pulang'), bool_or(file_name IS NULL) FILTER (WHERE kind = $3)
			FROM attendance_marks WHERE employee_id = $1 AND work_date = $2`, id, c.Date, c.Kind).Scan(&now, &in, &out, &manual); err != nil {
			return err
		}
		if c.Time == "" {
			switch {
			case !manual.Valid:
				return errNotFound
			case !manual.Bool:
				return fieldErrors{"form": "Absen dengan selfie tidak bisa dihapus, hanya jamnya yang bisa dikoreksi."}
			case c.Kind == markIn && out.Valid:
				return fieldErrors{"form": "Hapus dulu absen pulangnya."}
			}
			return updateOne(ctx, tx, `DELETE FROM attendance_marks WHERE employee_id = $1 AND work_date = $2 AND kind = $3`, id, c.Date, c.Kind)
		}
		if c.Kind == markOut {
			if !in.Valid {
				return fieldErrors{"form": "Isi dulu absen masuknya."}
			}
			if !at.After(in.Time) && at.Hour() < nightEnds {
				at = at.AddDate(0, 0, 1) // pulang sesudah tengah malam
			}
			if !at.After(in.Time) {
				return fieldErrors{"time": "Jam pulang harus sesudah jam masuk."}
			}
		} else if out.Valid && !at.Before(out.Time) {
			return fieldErrors{"time": "Jam masuk harus sebelum jam pulang."}
		}
		if at.After(now) {
			return fieldErrors{"time": "Jamnya belum lewat."}
		}
		_, err = tx.ExecContext(ctx, `INSERT INTO attendance_marks AS m (employee_id, work_date, kind, at, reason, corrected_at, corrected_by) VALUES ($1, $2, $3, $4, $5, now(), $6)
			ON CONFLICT (employee_id, work_date, kind) DO UPDATE SET at = excluded.at, reason = excluded.reason, corrected_at = now(), corrected_by = excluded.corrected_by,
				original_at = CASE WHEN m.file_name IS NULL THEN NULL ELSE COALESCE(m.original_at, m.at) END`, id, c.Date, c.Kind, at, c.Reason, user.ID)
		return err
	})
}

func (s *server) correctAttendance(w http.ResponseWriter, r *http.Request, user User) {
	var in correction
	if !readJSON(w, r, &in) {
		return
	}
	if err := s.villas().CorrectAttendance(r.Context(), user, in); err != nil {
		writeFailure(w, err)
		return
	}
	s.writeAttendance(w, r, user, in.Date)
}

func (v *Villas) SaveWorkHours(ctx context.Context, user User, h workHours) error {
	errs := fieldErrors{}
	for key, value := range map[string]string{"start": h.Start, "end": h.End} {
		if _, err := time.Parse("15:04", value); err != nil {
			errs[key] = "Isi jam, misalnya 08:00."
		}
	}
	if len(errs) == 0 && h.End <= h.Start {
		errs["end"] = "Jam pulang harus sesudah jam masuk."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		return updateOne(ctx, tx, `UPDATE attendance_settings SET start_time = $1, end_time = $2, updated_at = now(), updated_by = $3`, h.Start, h.End, user.ID)
	})
}

func (s *server) saveWorkHours(w http.ResponseWriter, r *http.Request, user User) {
	var in workHours
	if !readJSON(w, r, &in) {
		return
	}
	s.finishAttendanceSetting(w, r, user, s.villas().SaveWorkHours(r.Context(), user, in))
}

func (v *Villas) SaveAttendancePlace(ctx context.Context, user User, p AttendancePlace) error {
	errs := fieldErrors{}
	cleanText(errs, "name", &p.Name, 80)
	if p.Name == "" {
		errs["name"] = "Nama lokasi wajib diisi."
	}
	if p.Lat == nil || p.Lng == nil || math.Abs(*p.Lat) > 90 || math.Abs(*p.Lng) > 180 {
		errs["point"] = "Titiknya belum benar."
	}
	if p.Radius < 50 || p.Radius > 5000 {
		errs["radius"] = "Isi 50 sampai 5.000 meter."
	}
	if len(errs) > 0 {
		return errs
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724061)`); err != nil {
			return err
		}
		var taken bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM attendance_places WHERE lower(name) = lower($1) AND id <> $2)`, p.Name, p.ID).Scan(&taken); err != nil {
			return err
		}
		if taken {
			return fieldErrors{"name": "Nama lokasi ini sudah ada."}
		}
		if p.ID == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO attendance_places (name, lat, lng, radius, updated_by) VALUES ($1, $2, $3, $4, $5)`, p.Name, *p.Lat, *p.Lng, p.Radius, user.ID)
			return err
		}
		return updateOne(ctx, tx, `UPDATE attendance_places SET name = $2, lat = $3, lng = $4, radius = $5, updated_at = now(), updated_by = $6 WHERE id = $1`, p.ID, p.Name, *p.Lat, *p.Lng, p.Radius, user.ID)
	})
}

var plainPattern = regexp.MustCompile(`^(-?\d+(?:\.\d+)?)\s*,\s*(-?\d+(?:\.\d+)?)$`)

func plainPoint(text string) *point { return findPoint(text, plainPattern) }

// villaLinks adalah property yang link Google Maps-nya sudah diisi, supaya titiknya tidak perlu dicari lagi.
func (v *Villas) villaLinks(ctx context.Context) ([]AttendancePlace, error) {
	list := []AttendancePlace{}
	err := v.each(ctx, `SELECT id, name, map_url FROM villa_units WHERE COALESCE(map_url, '') <> '' AND name IS NOT NULL AND id > $1
		AND NOT EXISTS (SELECT 1 FROM attendance_places p WHERE lower(p.name) = lower(villa_units.name)) ORDER BY lower(name)`, 0, func(rows *sql.Rows) error {
		p := AttendancePlace{Radius: defaultRadius}
		err := rows.Scan(&p.ID, &p.Name, &p.Point)
		list = append(list, p)
		return err
	})
	return list, err
}

// saveAttendancePlace dipakai untuk titik baru (POST), ubah (PUT), dan hapus (DELETE). Absen yang sudah tercatat tidak ikut berubah.
func (s *server) saveAttendancePlace(w http.ResponseWriter, r *http.Request, user User) {
	in := AttendancePlace{Radius: defaultRadius}
	if r.Method != http.MethodDelete && !readJSON(w, r, &in) {
		return
	}
	if text := strings.TrimSpace(in.Point); text != "" {
		p := plainPoint(text)
		if p == nil && strings.HasPrefix(text, "http") {
			p = s.places.find(r.Context(), text)
		}
		if p == nil {
			writeFailure(w, fieldErrors{"point": "Titiknya belum terbaca. Tempel link Google Maps, atau koordinat seperti -7.7600, 110.3700."})
			return
		}
		in.Lat, in.Lng = &p.Lat, &p.Lng
	}
	in.ID = 0
	if r.Method != http.MethodPost {
		id, ok := pathID(w, r)
		if !ok {
			return
		}
		in.ID = id
	}
	if r.Method == http.MethodDelete {
		s.finishAttendanceSetting(w, r, user, inTx(r.Context(), s.auth.db, func(tx *sql.Tx) error {
			return updateOne(r.Context(), tx, `DELETE FROM attendance_places WHERE id = $1`, in.ID)
		}))
		return
	}
	s.finishAttendanceSetting(w, r, user, s.villas().SaveAttendancePlace(r.Context(), user, in))
}

func (s *server) finishAttendanceSetting(w http.ResponseWriter, r *http.Request, user User, err error) {
	if err != nil {
		writeFailure(w, err)
		return
	}
	s.writeAttendance(w, r, user, time.Now().In(wib).Format(time.DateOnly))
}
