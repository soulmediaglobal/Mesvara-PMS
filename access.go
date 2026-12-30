package main

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
)

// Hak akses per jenis akun (Manajemen Pengguna, Hak Akses). Semuanya dijaga di sini, tampilan hanya mengikutinya.

// accessLevel dari yang paling sempit. partly berarti hanya sebagian isinya yang dikirim ke browser.
type accessLevel int

const (
	partly accessLevel = iota + 1
	view
	edit
)

var levelNames = map[accessLevel]string{partly: "sebagian", view: "lihat", edit: "ubah"}

const (
	areaDashboard    = "dashboard" // termasuk tab Intisari
	areaRegistration = "pendaftaran"
	areaProfile      = "profile"
	areaPrice        = "harga"
	areaRoom         = "ruangan"
	areaTeam         = "tim"
	areaBooking      = "booking"
	areaActivity     = "kegiatan"
	areaCash         = "arus-kas"
	areaEmployee     = "karyawan"
	areaPay          = "gaji"
	areaDocument     = "dokumen"
	areaRecruit      = "rekrutmen"
	areaAttendance   = "absen" // daftar absen semua karyawan. Absen sendiri tidak butuh hak akses
	areaConfig       = "konfigurasi"
	areaAccount      = "pengguna"
	areaLog          = "log"
)

// accessArea adalah satu baris di halaman Hak Akses. Notes menjelaskan isi "sebagian" per jenis akun.
type accessArea struct {
	Key   string            `json:"key"`
	Name  string            `json:"name"`
	Notes map[string]string `json:"notes"`
}

var accessAreas = []accessArea{
	{areaDashboard, "Dashboard dan Intisari", nil},
	{areaRegistration, "Pendaftaran Property", nil},
	{areaProfile, "Profile", map[string]string{"Operasional": "Tanpa rekening, modal, dan dompet"}},
	{areaPrice, "Pengaturan Harga Sewa", nil},
	{areaRoom, "Ruangan dan Fasilitas", nil},
	{areaTeam, "Tim Pengelola", nil},
	{areaBooking, "Booking", map[string]string{"Cleaning Service": "Jadwal dan nama tamu, tanpa harga dan nomor HP"}},
	{areaActivity, "Kegiatan dan Maintenance", map[string]string{"Cleaning Service": "Tanpa biaya dan bukti"}},
	{areaCash, "Pencatatan Arus Kas", nil},
	{areaEmployee, "Karyawan", map[string]string{"Operasional": "Nama, posisi, dan nomor HP"}},
	{areaPay, "Gaji Karyawan", nil},
	{areaDocument, "Dokumen Karyawan", nil},
	{areaRecruit, "Rekrutmen", map[string]string{"Finance": "Tanpa CV, KTP, dan file kontrak"}},
	{areaAttendance, "Absen Karyawan", map[string]string{"Finance": "Jam kerja dan keterangan hari di tab Kehadiran, tanpa selfie, lokasi, dan surat dokter"}},
	{areaConfig, "Konfigurasi", nil},
	{areaAccount, "Manajemen Pengguna", nil},
	{areaLog, "Log Aktivitas", nil},
}

// roleAccess: yang tidak tertulis berarti tidak bisa dibuka. "Staf Lain" sengaja kosong sampai isinya ditentukan.
var roleAccess = map[string]map[string]accessLevel{
	superAdminRole: everything(areaLog),
	adminRole:      everything(),
	"Finance": {areaDashboard: view, areaRegistration: view, areaProfile: view, areaPrice: view, areaRoom: view, areaTeam: view, areaBooking: view,
		areaActivity: edit, areaCash: edit, areaEmployee: view, areaPay: view, areaRecruit: partly, areaAttendance: partly},
	"Operasional":      {areaProfile: partly, areaPrice: view, areaRoom: edit, areaTeam: edit, areaBooking: edit, areaActivity: edit, areaEmployee: partly},
	"Cleaning Service": {areaRoom: view, areaBooking: partly, areaActivity: partly},
	"Staf Lain":        {},
}

func everything(also ...string) map[string]accessLevel {
	all := map[string]accessLevel{}
	for _, key := range append(also, areaDashboard, areaRegistration, areaProfile, areaPrice, areaRoom, areaTeam, areaBooking, areaActivity, areaCash, areaEmployee, areaPay, areaDocument, areaRecruit, areaAttendance, areaConfig, areaAccount) {
		all[key] = edit
	}
	return all
}

func (u User) can(area string, level accessLevel) bool { return roleAccess[u.Role][area] >= level }

// accessOf dikirim ke browser untuk menyusun menu, tab, dan tombol.
func accessOf(role string) map[string]string {
	out := map[string]string{}
	for area, level := range roleAccess[role] {
		out[area] = levelNames[level]
	}
	return out
}

// self melengkapi akun yang dikirim ke browser: nama, foto, dan hak aksesnya.
func (s *server) self(ctx context.Context, u User) (User, error) {
	u.Access = accessOf(u.Role)
	err := s.auth.db.QueryRowContext(ctx, `SELECT COALESCE(e.name, u.name, ''), e.id, e.photo_id FROM users u LEFT JOIN employees e ON e.user_id = u.id WHERE u.id = $1`, u.ID).Scan(&u.Name, &u.EmployeeID, &u.Photo)
	return u, err
}

func (s *server) writeSelf(w http.ResponseWriter, r *http.Request, u User) {
	u, err := s.self(r.Context(), u)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]User{"user": u})
}

type need struct {
	area  string
	level accessLevel
}

// routeNeeds wajib berisi semua alamat yang butuh login. Cukup salah satu syaratnya yang terpenuhi.
// Alamat yang tidak tertulis ditolak untuk semua orang. Dijaga TestHakAksesMencakupSemua.
var routeNeeds = map[string][]need{
	"GET /api/pengguna":                            {{areaAccount, view}},
	"POST /api/pengguna":                           {{areaAccount, edit}},
	"PUT /api/pengguna/{id}":                       {{areaAccount, edit}},
	"PUT /api/pengguna/{id}/aktif":                 {{areaAccount, edit}},
	"PUT /api/pengguna/{id}/password":              {{areaAccount, edit}},
	"GET /api/manajemen":                           {{areaConfig, view}},
	"PUT /api/manajemen":                           {{areaConfig, edit}},
	"GET /api/rekening-manajemen":                  {{areaConfig, view}},
	"POST /api/rekening-manajemen":                 {{areaConfig, edit}},
	"PUT /api/rekening-manajemen/{id}":             {{areaConfig, edit}},
	"DELETE /api/rekening-manajemen/{id}":          {{areaConfig, edit}},
	"GET /api/akun-sosmed":                         {{areaConfig, view}},
	"POST /api/akun-sosmed":                        {{areaConfig, edit}},
	"PUT /api/akun-sosmed/{id}":                    {{areaConfig, edit}},
	"DELETE /api/akun-sosmed/{id}":                 {{areaConfig, edit}},
	socialPasswordRoute:                            {{areaConfig, edit}},
	"GET /api/pengaturan-property":                 {{areaConfig, view}},
	"POST /api/pengaturan-property":                {{areaConfig, edit}},
	"PUT /api/pengaturan-property/{id}":            {{areaConfig, edit}},
	"DELETE /api/pengaturan-property/{id}":         {{areaConfig, edit}},
	"GET /api/vendor":                              {{areaConfig, view}},
	"POST /api/vendor":                             {{areaConfig, edit}},
	"PUT /api/vendor/{id}":                         {{areaConfig, edit}},
	"DELETE /api/vendor/{id}":                      {{areaConfig, edit}},
	"POST /api/vendor-kategori":                    {{areaConfig, edit}},
	"PUT /api/vendor-kategori/{id}":                {{areaConfig, edit}},
	"DELETE /api/vendor-kategori/{id}":             {{areaConfig, edit}},
	"GET /api/log-aktivitas":                       {{areaLog, view}},
	"GET /api/pilihan":                             {{areaRegistration, view}, {areaProfile, partly}, {areaConfig, view}},
	"GET /api/villa":                               {{areaRegistration, view}},
	"GET /api/villa/{id}":                          {{areaRegistration, view}},
	"POST /api/villa":                              {{areaRegistration, edit}},
	"PUT /api/villa/{id}":                          {{areaRegistration, edit}},
	"PUT /api/villa/{id}/visit":                    {{areaRegistration, edit}},
	"PUT /api/villa/{id}/proposal":                 {{areaRegistration, edit}},
	"PUT /api/villa/{id}/agreement":                {{areaRegistration, edit}},
	"PUT /api/villa/{id}/tasks":                    {{areaRegistration, edit}},
	"PUT /api/villa/{id}/operational":              {{areaRegistration, edit}},
	"PUT /api/villa/{id}/stage-date":               {{areaRegistration, edit}},
	"POST /api/villa/{id}/renewals":                {{areaRegistration, edit}},
	"PUT /api/villa/{id}/renewals/{item}":          {{areaRegistration, edit}},
	"GET /api/kebutuhan/format":                    {{areaRegistration, edit}},
	"POST /api/kebutuhan/baca":                     {{areaRegistration, edit}},
	"POST /api/pemilik/cari":                       {{areaRegistration, edit}},
	"POST /api/villa/{id}/foto":                    {{areaRegistration, edit}, {areaRoom, edit}, {areaActivity, edit}, {areaCash, edit}},
	"POST /api/villa/{id}/pdf":                     {{areaRegistration, edit}, {areaActivity, edit}, {areaCash, edit}},
	"GET /api/foto/{id}":                           {{areaRegistration, view}, {areaRoom, view}}, // isinya disaring lagi di fileAllowed
	"GET /api/peta":                                {{areaDashboard, view}},
	"GET /api/property":                            {{areaRoom, view}},
	"GET /api/property/{id}":                       {{areaRoom, view}}, // isinya disaring di trimUnit
	"PUT /api/property/{id}/orang":                 {{areaProfile, edit}},
	"PUT /api/property/{id}/identitas":             {{areaProfile, edit}},
	"POST /api/property/{id}/rekening":             {{areaProfile, edit}},
	"PUT /api/property/{id}/rekening/{item}":       {{areaProfile, edit}},
	"DELETE /api/property/{id}/rekening/{item}":    {{areaProfile, edit}},
	"PUT /api/property/{id}/rekening/{item}/utama": {{areaProfile, edit}},
	"POST /api/property/{id}/listing":              {{areaProfile, edit}},
	"PUT /api/property/{id}/listing/{item}":        {{areaProfile, edit}},
	"DELETE /api/property/{id}/listing/{item}":     {{areaProfile, edit}},
	"PUT /api/property/{id}/arus-kas":              {{areaProfile, edit}}, // tanggal mulai dan saldo awal, diatur di Profile
	"POST /api/property/{id}/pocket":               {{areaProfile, edit}},
	"PUT /api/property/{id}/pocket/{item}":         {{areaProfile, edit}},
	"DELETE /api/property/{id}/pocket/{item}":      {{areaProfile, edit}},
	"POST /api/property/{id}/modal":                {{areaProfile, edit}},
	"PUT /api/property/{id}/modal/{item}":          {{areaProfile, edit}},
	"DELETE /api/property/{id}/modal/{item}":       {{areaProfile, edit}},
	"PUT /api/property/{id}/bagi-hasil-awal":       {{areaProfile, edit}},
	"PUT /api/property/{id}/banner":                {{areaProfile, edit}},
	"PUT /api/property/{id}/harga":                 {{areaPrice, edit}},
	"PUT /api/property/{id}/harga-ota":             {{areaPrice, edit}},
	"PUT /api/property/{id}/tim":                   {{areaTeam, edit}},
	"POST /api/property/{id}/ruangan":              {{areaRoom, edit}},
	"PUT /api/property/{id}/ruangan/{room}":        {{areaRoom, edit}},
	"DELETE /api/property/{id}/ruangan/{room}":     {{areaRoom, edit}},
	"POST /api/property/{id}/fasilitas":            {{areaRoom, edit}},
	"PUT /api/property/{id}/fasilitas/{item}":      {{areaRoom, edit}},
	"DELETE /api/property/{id}/fasilitas/{item}":   {{areaRoom, edit}},
	"GET /api/property/{id}/arus-kas":              {{areaCash, view}, {areaActivity, edit}, {areaBooking, edit}}, // selain Arus Kas hanya nama dompetnya
	"POST /api/property/{id}/transaksi":            {{areaCash, edit}},
	"PUT /api/property/{id}/transaksi/{item}":      {{areaCash, edit}},
	"DELETE /api/property/{id}/transaksi/{item}":   {{areaCash, edit}},
	"GET /api/property/{id}/kegiatan":              {{areaActivity, partly}},
	"POST /api/property/{id}/kegiatan":             {{areaActivity, edit}},
	"PUT /api/property/{id}/kegiatan/{item}":       {{areaActivity, edit}},
	"DELETE /api/property/{id}/kegiatan/{item}":    {{areaActivity, edit}},
	"GET /api/property/{id}/booking":               {{areaBooking, partly}},
	"POST /api/property/{id}/booking":              {{areaBooking, edit}},
	"PUT /api/property/{id}/booking/{item}":        {{areaBooking, edit}},
	"DELETE /api/property/{id}/booking/{item}":     {{areaBooking, edit}},
	"POST /api/property/{id}/hitung":               {{areaBooking, edit}},
	"GET /api/karyawan":                            {{areaEmployee, partly}},
	"POST /api/karyawan":                           {{areaEmployee, edit}},
	"PUT /api/karyawan/{id}":                       {{areaEmployee, edit}},
	"GET /api/karyawan/{id}/foto":                  {{areaEmployee, view}},
	"PUT /api/karyawan/{id}/foto":                  {{areaEmployee, edit}},
	"GET /api/karyawan/{id}/absen":                 {{areaAttendance, partly}}, // isinya disaring di trimMark
	"GET /api/karyawan/{id}/gaji":                  {{areaPay, view}},
	"PUT /api/karyawan/{id}/gaji":                  {{areaPay, edit}},
	"GET /api/karyawan/{id}/dokumen":               {{areaDocument, view}},
	"PUT /api/karyawan/{id}/dokumen":               {{areaDocument, edit}},
	"POST /api/posisi":                             {{areaEmployee, edit}},
	"PUT /api/posisi/{id}":                         {{areaEmployee, edit}},
	"DELETE /api/posisi/{id}":                      {{areaEmployee, edit}},
	"GET /api/absen":                               {{areaAttendance, view}},
	"PUT /api/absen":                               {{areaAttendance, edit}},
	"PUT /api/absen/keterangan":                    {{areaAttendance, edit}},
	"PUT /api/absen/surat":                         {{areaAttendance, edit}},
	"PUT /api/absen/jam-kerja":                     {{areaAttendance, edit}},
	"POST /api/absen/lokasi":                       {{areaAttendance, edit}},
	"PUT /api/absen/lokasi/{id}":                   {{areaAttendance, edit}},
	"DELETE /api/absen/lokasi/{id}":                {{areaAttendance, edit}},
	"GET /api/kandidat":                            {{areaRecruit, partly}},
	"GET /api/kandidat/{id}":                       {{areaRecruit, partly}},
	"POST /api/kandidat":                           {{areaRecruit, edit}},
	"PUT /api/kandidat/{id}":                       {{areaRecruit, edit}},
	"PUT /api/kandidat/{id}/hasil":                 {{areaRecruit, edit}},
	"POST /api/berkas/foto":                        {{areaRecruit, edit}, {areaDocument, edit}, {areaEmployee, edit}},
	"POST /api/berkas/pdf":                         {{areaRecruit, edit}, {areaDocument, edit}},
	"GET /api/berkas/{id}":                         {{areaRecruit, view}, {areaDocument, view}}, // CV, KTP, dan kontrak
}

// hidden berarti alamatnya menuju profil Super Admin atau file miliknya, dan yang meminta bukan r00t.
func (s *server) hidden(r *http.Request, u User) (hidden bool, err error) {
	if u.Role == superAdminRole {
		return false, nil
	}
	query := ""
	switch {
	case strings.Contains(r.Pattern, " /api/karyawan/{id}"):
		query = `SELECT EXISTS (SELECT 1 FROM employees WHERE super AND id = $1)`
	case strings.Contains(r.Pattern, " /api/berkas/{id}"):
		query = `SELECT EXISTS (SELECT 1 FROM employees e WHERE super AND (e.photo_id = $1 OR EXISTS (SELECT 1 FROM employee_documents WHERE employee_id = e.id AND file_id = $1)))`
	default:
		return false, nil
	}
	id, _ := strconv.ParseInt(r.PathValue("id"), 10, 64) // "+7" dan "007" dibaca sama dengan 7 oleh pathID
	err = s.auth.db.QueryRowContext(r.Context(), query, id).Scan(&hidden)
	return hidden, err
}

func (u User) allowed(route string) bool {
	for _, n := range routeNeeds[route] {
		if u.can(n.area, n.level) {
			return true
		}
	}
	return false
}

type viewerKey struct{}

// viewer adalah akun yang sedang meminta, untuk menyaring isi jawaban. Diisi oleh staff.
func viewer(r *http.Request) User {
	u, _ := r.Context().Value(viewerKey{}).(User)
	return u
}

func withViewer(r *http.Request, u User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), viewerKey{}, u))
}

// trimUnit membuang isi property yang tidak boleh dilihat akun ini.
func trimUnit(u User, d UnitDetail) UnitDetail {
	if !u.can(areaProfile, partly) {
		// Disusun ulang dari yang boleh, supaya isian baru tidak ikut terkirim tanpa sengaja.
		out := UnitDetail{UnitRow: UnitRow{ID: d.ID, Slug: d.Slug, Name: d.Name, Kind: d.Kind, Rooms: d.Rooms, OperationalOn: d.OperationalOn},
			Banner: d.Banner, VisitPhoto: d.VisitPhoto, Location: d.Location, RentMode: d.RentMode,
			Info:   UnitInfo{CheckIn: d.Info.CheckIn, CheckOut: d.Info.CheckOut},
			Prices: []UnitPrice{}, PriceLog: []PriceLog{}, LastCommission: map[string]int64{}, Team: []TeamMember{},
			RoomList: d.RoomList, Items: d.Items, ItemChoices: []FacilityOption{}, RoomKinds: d.RoomKinds, Facilities: []string{}, VisitRooms: []Room{}}
		out.Profile = Profile{OwnerVillas: []string{}, Accounts: []OwnerAccount{}, AccountLog: []AccountLog{}, Listings: []Listing{}}
		return out
	}
	if !u.can(areaProfile, view) {
		d.Profile.Accounts, d.Profile.AccountLog = []OwnerAccount{}, []AccountLog{}
	}
	if !u.can(areaPrice, view) {
		d.Prices, d.PriceLog, d.LastCommission = []UnitPrice{}, []PriceLog{}, map[string]int64{}
		for n := range d.Profile.Listings {
			d.Profile.Listings[n].ListingPrice = ListingPrice{}
		}
	}
	if !u.can(areaTeam, view) {
		d.Team = []TeamMember{}
	}
	return d
}

// trimUnits: pemilik dan PKS hanya untuk yang boleh membuka Profile.
func trimUnits(u User, list []UnitRow) []UnitRow {
	if !u.can(areaProfile, partly) {
		for n := range list {
			list[n].OwnerName, list[n].AgreementEnds, list[n].VillaID = "", "", 0
		}
	}
	return list
}

// trimBookings: jadwalnya saja, tanpa harga, nomor HP, catatan, dan booking yang batal.
func trimBookings(u User, list []Booking) []Booking {
	if u.can(areaBooking, view) {
		return list
	}
	out := []Booking{}
	for _, b := range list {
		if !b.Cancelled {
			out = append(out, Booking{ID: b.ID, Kind: b.Kind, RoomID: b.RoomID, StartOn: b.StartOn, EndOn: b.EndOn, GuestName: b.GuestName, Guests: b.Guests, Reason: b.Reason})
		}
	}
	return out
}

func trimActivities(u User, list []Activity) []Activity {
	if u.can(areaActivity, view) {
		return list
	}
	out := []Activity{}
	for _, a := range list {
		out = append(out, Activity{ID: a.ID, DoneOn: a.DoneOn, Description: a.Description, VendorName: a.VendorName})
	}
	return out
}

func trimEmployees(u User, list []Employee) []Employee {
	if u.Role != superAdminRole {
		list = slices.DeleteFunc(list, func(e Employee) bool { return e.Super })
	}
	if u.can(areaEmployee, view) {
		return list
	}
	out := []Employee{}
	for _, e := range list {
		out = append(out, Employee{ID: e.ID, Name: e.Name, Phone: e.Phone, Position: e.Position, Active: e.Active, Owner: e.Owner, Assignments: []Assignment{}})
	}
	return out
}

// trimCandidate: file kontrak ikut ditutup, karena di dalamnya tertulis NIK yang sama dengan di KTP.
func trimCandidate(u User, c Candidate) Candidate {
	if !u.can(areaRecruit, view) {
		c.CV, c.KTP, c.Contract, c.FileNames = []int64{}, []int64{}, []int64{}, map[string]string{}
	}
	return c
}

// trimCash untuk yang mencatat kegiatan atau membatalkan booking tanpa akses Arus Kas: nama dompetnya saja, tanpa saldo dan transaksi.
func trimCash(u User, b CashBook) any {
	if u.can(areaCash, view) {
		return b
	}
	type pocket struct {
		ID       int64  `json:"id"`
		Party    string `json:"party"`
		Kind     string `json:"kind"`
		Name     string `json:"name"`
		OTA      string `json:"ota"`
		Active   bool   `json:"active"`
		ForShare bool   `json:"forShare"`
	}
	pockets := []pocket{}
	for _, p := range b.Pockets {
		pockets = append(pockets, pocket{p.ID, p.Party, p.Kind, p.Name, p.OTA, p.Active, p.ForShare})
	}
	return map[string]any{"startedOn": b.StartedOn, "today": b.Today, "pockets": pockets, "categories": b.Categories}
}

// fileAllowed: yang tidak boleh membuka Pendaftaran hanya mendapat foto ruangan, foto visit, banner, bukti kegiatan, dan file yang baru diunggahnya
// sendiri. PKS, bukti transfer, dan nota lain ditolak.
func (s *server) fileAllowed(r *http.Request, id int64) (ok bool, err error) {
	u := viewer(r)
	if u.can(areaRegistration, view) {
		return true, nil
	}
	err = s.auth.db.QueryRowContext(r.Context(), `SELECT EXISTS (SELECT 1 FROM unit_room_photos WHERE file_id = $1) OR EXISTS (SELECT 1 FROM villa_units WHERE banner_id = $1)
		OR EXISTS (SELECT 1 FROM visit_photos WHERE file_id = $1) OR ($2 AND EXISTS (SELECT 1 FROM unit_activities WHERE proof_id = $1))
		OR EXISTS (SELECT 1 FROM villa_files WHERE id = $1 AND created_by = $3)`, id, u.can(areaActivity, view), u.ID).Scan(&ok)
	return ok, err
}

// filesAllowed menolak menempelkan file yang tidak boleh dibuka akun ini. Tanpa ini, foto PKS bisa dipasang sebagai foto ruangan
// atau bukti kegiatan, lalu jadi terbuka.
func (s *server) filesAllowed(w http.ResponseWriter, r *http.Request, ids ...int64) bool {
	for _, id := range ids {
		ok, err := s.fileAllowed(r, id)
		if err != nil {
			serverError(w, err)
			return false
		}
		if !ok {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
			return false
		}
	}
	return true
}
