package main

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Menu "Log Aktivitas". Trigger di database (migrasi 057) menyimpan setiap baris yang berubah ke audit_raw,
// lalu inTx merangkumnya jadi satu catatan di audit_log sebelum transaksinya selesai. Yang gagal tersimpan tidak tercatat.

const (
	tagLogin  = "Login"
	tagLogout = "Logout"
	tagAdd    = "Add Data"
	tagEdit   = "Edit Data"
	tagRemove = "Remove Data"
	tagView   = "View Password"
)

// Sama dengan aturan kolom audit_log.tag.
var auditTags = []string{tagLogin, tagLogout, tagAdd, tagEdit, tagRemove, tagView}

const socialPasswordRoute = "POST /api/akun-sosmed/{id}/password"

type auditKey struct{}

// audit adalah satu permintaan yang bisa mengubah data.
type audit struct {
	user   User
	client client
	method string
	route  string
	id     string // {id} di alamatnya
}

// audited menitipkan pelaku dan tempatnya ke context, supaya inTx bisa mencatatnya.
func (s *server) audited(r *http.Request, user User) *http.Request {
	if r.Method == http.MethodGet {
		return r
	}
	return r.WithContext(context.WithValue(r.Context(), auditKey{}, &audit{user, s.client(r), r.Method, r.Pattern, r.PathValue("id")}))
}

// client membaca alamat dan perangkat pengunjung. Di versi online semua permintaan lewat perantara Railway,
// yang selalu menulis ulang X-Real-IP, jadi isinya tidak bisa dipalsukan dari luar.
func (s *server) client(r *http.Request) client {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	if s.behindProxy {
		if real := net.ParseIP(strings.TrimSpace(r.Header.Get("X-Real-IP"))); real != nil {
			ip = real.String()
		}
	}
	ua := strings.ReplaceAll(strings.ToValidUTF8(r.UserAgent(), ""), "\x00", "")
	if len(ua) > 300 {
		ua = strings.ToValidUTF8(ua[:300], "")
	}
	return client{ip, ua}
}

// logAccess mencatat Login dan Logout. Yang diketik di login gagal tidak disimpan, karena bisa saja isinya password.
func logAccess(ctx context.Context, tx *sql.Tx, tag, subject string, failed bool, userID, session *int64, c client) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_log (tag, failed, user_id, username, menu, place, subject, ip, user_agent, session_id)
		VALUES ($1, $2, $3, COALESCE((SELECT username FROM users WHERE id = $3), ''), $4, $4, $5, $6, $7, $8)`, tag, failed, userID, tag, subject, c.ip, c.userAgent, session)
	return err
}

// auditPlace adalah tempat satu alamat simpan. Kata di dalam {} diganti namanya. main: tabel yang jadi pokoknya.
type auditPlace struct{ place, main string }

const (
	propertyPlace     = "Management Property › {property}"
	profilePlace      = propertyPlace + " › Profile"
	registrationPlace = "Pendaftaran Property › {pendaftaran}"
	stagePlace        = registrationPlace + " › "
)

// auditMenus adalah isi filter Menu, dengan nama dan urutan yang sama seperti menu di kiri (Dashboard.svelte).
// Menu yang tidak menyimpan data tidak ikut. Login, logout, dan Terminal cukup lewat filter Aktivitas.
var auditMenus = []string{"Pendaftaran Property", "Management Property", "Karyawan", "Manajemen Pengguna", "Konfigurasi"}

// auditPlaces wajib berisi semua alamat yang menyimpan data. Dijaga TestLogMencakupSemua.
var auditPlaces = map[string]auditPlace{
	"PUT /api/password":                            {"Ganti Password Awal", "users"},
	"POST /api/pengguna":                           {"Manajemen Pengguna", "users"},
	"PUT /api/pengguna/{id}":                       {"Manajemen Pengguna", "users"},
	"PUT /api/pengguna/{id}/aktif":                 {"Manajemen Pengguna", "users"},
	"PUT /api/pengguna/{id}/password":              {"Manajemen Pengguna", "users"},
	"PUT /api/manajemen":                           {"Konfigurasi › Data Manajemen", "management"},
	"POST /api/rekening-manajemen":                 {"Konfigurasi › Rekening Manajemen", "management_accounts"},
	"PUT /api/rekening-manajemen/{id}":             {"Konfigurasi › Rekening Manajemen", "management_accounts"},
	"DELETE /api/rekening-manajemen/{id}":          {"Konfigurasi › Rekening Manajemen", "management_accounts"},
	"POST /api/akun-sosmed":                        {"Konfigurasi › Akun Social Media", "social_accounts"},
	"PUT /api/akun-sosmed/{id}":                    {"Konfigurasi › Akun Social Media", "social_accounts"},
	"DELETE /api/akun-sosmed/{id}":                 {"Konfigurasi › Akun Social Media", "social_accounts"},
	socialPasswordRoute:                            {"Konfigurasi › Akun Social Media", "social_accounts"},
	"POST /api/pengaturan-property":                {"Konfigurasi › Pengaturan Property › {daftar}", "property_options"},
	"PUT /api/pengaturan-property/{id}":            {"Konfigurasi › Pengaturan Property › {daftar}", "property_options"},
	"DELETE /api/pengaturan-property/{id}":         {"Konfigurasi › Pengaturan Property › {daftar}", "property_options"},
	"POST /api/vendor":                             {"Konfigurasi › Vendor › {kategori}", "vendors"},
	"PUT /api/vendor/{id}":                         {"Konfigurasi › Vendor › {kategori}", "vendors"},
	"DELETE /api/vendor/{id}":                      {"Konfigurasi › Vendor › {kategori}", "vendors"},
	"POST /api/vendor-kategori":                    {"Konfigurasi › Vendor › Kelola kategori", "vendor_categories"},
	"PUT /api/vendor-kategori/{id}":                {"Konfigurasi › Vendor › Kelola kategori", "vendor_categories"},
	"DELETE /api/vendor-kategori/{id}":             {"Konfigurasi › Vendor › Kelola kategori", "vendor_categories"},
	"PUT /api/property/{id}/orang":                 {profilePlace + " › Profil Pemilik & Pengelola", "owners"},
	"PUT /api/property/{id}/identitas":             {profilePlace + " › Data Property", "villa_units"},
	"POST /api/property/{id}/rekening":             {profilePlace + " › Rekening Pemilik", "owner_accounts"},
	"PUT /api/property/{id}/rekening/{item}":       {profilePlace + " › Rekening Pemilik", "owner_accounts"},
	"DELETE /api/property/{id}/rekening/{item}":    {profilePlace + " › Rekening Pemilik", "owner_accounts"},
	"PUT /api/property/{id}/rekening/{item}/utama": {profilePlace + " › Rekening Pemilik", "unit_configs"},
	"POST /api/property/{id}/listing":              {profilePlace + " › Listing OTA", "unit_listings"},
	"PUT /api/property/{id}/listing/{item}":        {profilePlace + " › Listing OTA", "unit_listings"},
	"DELETE /api/property/{id}/listing/{item}":     {profilePlace + " › Listing OTA", "unit_listings"},
	"PUT /api/property/{id}/arus-kas":              {profilePlace + " › Dompet", "cash_books"},
	"POST /api/property/{id}/pocket":               {profilePlace + " › Dompet", "pockets"},
	"PUT /api/property/{id}/pocket/{item}":         {profilePlace + " › Dompet", "pockets"},
	"DELETE /api/property/{id}/pocket/{item}":      {profilePlace + " › Dompet", "pockets"},
	"POST /api/property/{id}/modal":                {profilePlace + " › Modal Pemilik", "owner_investments"},
	"PUT /api/property/{id}/modal/{item}":          {profilePlace + " › Modal Pemilik", "owner_investments"},
	"DELETE /api/property/{id}/modal/{item}":       {profilePlace + " › Modal Pemilik", "owner_investments"},
	"PUT /api/property/{id}/bagi-hasil-awal":       {profilePlace + " › Modal Pemilik", "cash_books"},
	"PUT /api/property/{id}/banner":                {propertyPlace + " › Foto banner", "villa_units"},
	"POST /api/property/{id}/ruangan":              {propertyPlace + " › Ruangan dan Fasilitas", "unit_rooms"},
	"PUT /api/property/{id}/ruangan/{room}":        {propertyPlace + " › Ruangan dan Fasilitas", "unit_rooms"},
	"DELETE /api/property/{id}/ruangan/{room}":     {propertyPlace + " › Ruangan dan Fasilitas", "unit_rooms"},
	"POST /api/property/{id}/fasilitas":            {propertyPlace + " › Ruangan dan Fasilitas", "unit_items"},
	"PUT /api/property/{id}/fasilitas/{item}":      {propertyPlace + " › Ruangan dan Fasilitas", "unit_items"},
	"DELETE /api/property/{id}/fasilitas/{item}":   {propertyPlace + " › Ruangan dan Fasilitas", "unit_items"},
	"PUT /api/property/{id}/harga":                 {propertyPlace + " › Pengaturan Harga Sewa", "unit_prices"},
	"PUT /api/property/{id}/harga-ota":             {propertyPlace + " › Pengaturan Harga Sewa › Harga per OTA", "unit_listings"},
	"PUT /api/property/{id}/tim":                   {propertyPlace + " › Tim Pengelola", "unit_team"},
	"POST /api/property/{id}/kegiatan":             {propertyPlace + " › Kegiatan dan Maintenance", "unit_activities"},
	"PUT /api/property/{id}/kegiatan/{item}":       {propertyPlace + " › Kegiatan dan Maintenance", "unit_activities"},
	"DELETE /api/property/{id}/kegiatan/{item}":    {propertyPlace + " › Kegiatan dan Maintenance", "unit_activities"},
	"POST /api/property/{id}/booking":              {propertyPlace + " › Booking", "bookings"},
	"PUT /api/property/{id}/booking/{item}":        {propertyPlace + " › Booking", "bookings"},
	"DELETE /api/property/{id}/booking/{item}":     {propertyPlace + " › Booking", "bookings"},
	"POST /api/property/{id}/transaksi":            {propertyPlace + " › Pencatatan Arus Kas", "cash_entries"},
	"PUT /api/property/{id}/transaksi/{item}":      {propertyPlace + " › Pencatatan Arus Kas", "cash_entries"},
	"DELETE /api/property/{id}/transaksi/{item}":   {propertyPlace + " › Pencatatan Arus Kas", "cash_entries"},
	"POST /api/karyawan":                           {"Karyawan", "employees"},
	"PUT /api/karyawan/{id}":                       {"Karyawan", "employees"},
	"PUT /api/karyawan/{id}/foto":                  {"Karyawan › {karyawan} › Foto profil", "employees"},
	"PUT /api/karyawan/{id}/gaji":                  {"Karyawan › {karyawan} › Gaji", "employees"},
	"PUT /api/karyawan/{id}/dokumen":               {"Karyawan › {karyawan} › Dokumen", "employees"},
	"POST /api/posisi":                             {"Karyawan › Setting Posisi Karyawan", "positions"},
	"PUT /api/posisi/{id}":                         {"Karyawan › Setting Posisi Karyawan", "positions"},
	"DELETE /api/posisi/{id}":                      {"Karyawan › Setting Posisi Karyawan", "positions"},
	"POST /api/me/absen":                           {"Karyawan › Absen", "attendance_marks"},
	"PUT /api/absen":                               {"Karyawan › Absen › Koreksi", "attendance_marks"},
	"PUT /api/absen/keterangan":                    {"Karyawan › Absen › Keterangan", "attendance_days"},
	"PUT /api/absen/surat":                         {"Karyawan › Absen › Surat dokter", "attendance_days"},
	"PUT /api/absen/jam-kerja":                     {"Karyawan › Absen › Jam kerja", "attendance_settings"},
	"POST /api/absen/lokasi":                       {"Karyawan › Absen › Lokasi kerja", "attendance_places"},
	"PUT /api/absen/lokasi/{id}":                   {"Karyawan › Absen › Lokasi kerja", "attendance_places"},
	"DELETE /api/absen/lokasi/{id}":                {"Karyawan › Absen › Lokasi kerja", "attendance_places"},
	"POST /api/kandidat":                           {"Karyawan › Rekrutmen", "candidates"},
	"PUT /api/kandidat/{id}":                       {"Karyawan › Rekrutmen", "candidates"},
	"PUT /api/kandidat/{id}/hasil":                 {"Karyawan › Rekrutmen", "candidates"},
	"POST /api/villa":                              {stagePlace + "Permintaan pengelolaan", "villas"},
	"PUT /api/villa/{id}":                          {stagePlace + "Permintaan pengelolaan", "villas"},
	"PUT /api/villa/{id}/visit":                    {stagePlace + "Visit/Negosiasi", "visits"},
	"PUT /api/villa/{id}/proposal":                 {stagePlace + "Proposal Modal Awal", "proposals"},
	"PUT /api/villa/{id}/agreement":                {stagePlace + "Penandatanganan PKS", "agreements"},
	"PUT /api/villa/{id}/tasks":                    {stagePlace + "Persiapan Operasional", "readiness_tasks"},
	"PUT /api/villa/{id}/operational":              {stagePlace + "Pengelolaan (LIVE)", "villas"},
	"PUT /api/villa/{id}/stage-date":               {stagePlace + "Tanggal selesai tahap", "villa_stages"},
	"POST /api/villa/{id}/renewals":                {stagePlace + "Riwayat PKS", "renewals"},
	"PUT /api/villa/{id}/renewals/{item}":          {stagePlace + "Riwayat PKS", "renewals"},
}

// auditSilent adalah alamat POST yang hanya membaca atau mengunggah. File baru tercatat saat formnya disimpan.
var auditSilent = []string{"POST /api/login", "POST /api/logout", "POST /api/berkas/foto", "POST /api/berkas/pdf", "POST /api/property/{id}/hitung",
	"POST /api/kebutuhan/baca", "POST /api/villa/{id}/foto", "POST /api/villa/{id}/pdf", "POST /api/pemilik/cari"}

// auditSkip adalah tabel tanpa trigger: catatan otomatis, sesi, dan data yang ikut tabel lain. Sama dengan daftar di migrasi 057, ditambah ip_places.
var auditSkip = []string{"audit_log", "audit_raw", "schema_migrations", "wilayah", "sessions", "login_attempts", "auth_log", "villa_files", "candidate_files",
	"owner_account_log", "unit_price_log", "social_password_views", "team_history", "owner_pocket_archive", "ip_places"}

// auditTable menjelaskan satu tabel. key: kolom kuncinya (bawaan id). title: kolom yang menamai barisnya, dipakai yang pertama terisi.
type auditTable struct {
	label     string
	key       []string
	title     []string
	files     bool // cukup dihitung jumlahnya
	quiet     bool // tidak ditampilkan, hanya supaya nama yang ikut terhapus tetap terbaca
	important bool
}

var auditTables = map[string]auditTable{
	"agreements":          {label: "PKS", key: []string{"villa_id"}, important: true},
	"agreement_files":     {label: "Dokumen PKS", key: []string{"file_id"}, title: []string{"kind"}, files: true, important: true},
	"renewals":            {label: "Perpanjangan PKS", title: []string{"valid_from"}, important: true},
	"renewal_files":       {label: "Dokumen perpanjangan PKS", key: []string{"file_id"}, title: []string{"kind"}, files: true, important: true},
	"attendance_days":     {label: "Keterangan", title: []string{"employee_id"}},
	"attendance_marks":    {label: "Absen", title: []string{"employee_id"}},
	"attendance_places":   {label: "Lokasi kerja", title: []string{"name"}},
	"attendance_settings": {label: "Jam kerja"},
	"bookings":            {label: "Booking", title: []string{"guest_name", "reason"}},
	"candidates":          {label: "Calon karyawan", title: []string{"name"}},
	"candidate_documents": {label: "Dokumen calon karyawan", key: []string{"file_id"}, title: []string{"kind"}, files: true},
	"candidate_stages":    {label: "Tahap rekrutmen", key: []string{"candidate_id", "stage"}, title: []string{"stage"}},
	"candidate_tasks":     {label: "Onboarding", key: []string{"candidate_id", "pos"}, title: []string{"name"}},
	"cash_books":          {label: "Pengaturan kas", key: []string{"unit_id"}, important: true},
	"cash_entries":        {label: "Transaksi", title: []string{"description", "category", "kind"}, important: true},
	"cash_payouts":        {label: "Booking yang cair", key: []string{"booking_id"}, title: []string{"booking_id"}, important: true},
	"employees":           {label: "Karyawan", title: []string{"name"}},
	"employee_documents":  {label: "Dokumen karyawan", key: []string{"file_id"}, title: []string{"kind"}, files: true},
	"management":          {label: "Data manajemen", title: []string{"name"}},
	"management_accounts": {label: "Rekening manajemen", title: []string{"bank"}, important: true},
	"management_pics":     {label: "PIC", key: []string{"management_id", "pos"}, title: []string{"name"}},
	"owners":              {label: "Pemilik", title: []string{"name"}},
	"owner_accounts":      {label: "Rekening pemilik", title: []string{"bank"}, important: true},
	"owner_investments":   {label: "Modal pemilik", title: []string{"done_on"}, important: true},
	"owner_transfers":     {label: "Transfer pemilik", title: []string{"sent_on"}, important: true},
	"pockets":             {label: "Dompet", title: []string{"name", "ota", "bank"}, important: true},
	"positions":           {label: "Posisi", title: []string{"name"}},
	"property_options":    {label: "Pilihan", title: []string{"name"}},
	"proposals":           {label: "Estimasi", key: []string{"villa_id"}},
	"proposal_items":      {label: "Kebutuhan", title: []string{"name"}},
	"readiness_tasks":     {label: "Kegiatan persiapan", title: []string{"name"}},
	"social_accounts":     {label: "Akun", title: []string{"username"}},
	"unit_activities":     {label: "Kegiatan", title: []string{"description"}},
	"unit_configs":        {label: "Data property", key: []string{"unit_id"}},
	"unit_facilities":     {label: "Fasilitas", key: []string{"unit_id", "option_id"}, title: []string{"option_id"}},
	"unit_items":          {label: "Barang", title: []string{"option_id", "name"}},
	"unit_listings":       {label: "Listing", title: []string{"ota"}},
	"unit_prices":         {label: "Base price", title: []string{"room_id"}},
	"unit_rooms":          {label: "Ruangan", title: []string{"name"}},
	"unit_room_photos":    {label: "Foto ruangan", key: []string{"file_id"}, files: true},
	"people":              {label: "Orang", title: []string{"name"}, quiet: true},
	"unit_team":           {label: "Tim", key: []string{"unit_id", "pos"}, title: []string{"role"}},
	"users":               {label: "Akun", title: []string{"username"}, important: true},
	"vendors":             {label: "Vendor", title: []string{"name"}},
	"vendor_categories":   {label: "Kategori vendor", title: []string{"name"}},
	"vendor_contacts":     {label: "Kontak vendor", key: []string{"vendor_id", "pos"}, title: []string{"name"}},
	"villas":              {label: "Pendaftaran", title: []string{"name"}},
	"villa_stages":        {label: "Tahap", title: []string{"stage"}},
	"villa_units":         {label: "Property", title: []string{"name"}},
	"visits":              {label: "Visit", key: []string{"villa_id"}},
	"visit_costs":         {label: "Biaya visit", title: []string{"name"}, important: true},
	"visit_people":        {label: "Peserta visit", key: []string{"villa_id", "person_id"}, title: []string{"person_id"}},
	"visit_rooms":         {label: "Ruangan visit", title: []string{"name"}},
	"visit_photos":        {label: "Foto visit", key: []string{"file_id"}, files: true},
}

// auditColumns menamai kolom, dari "tabel.kolom" lalu "kolom". Kosong berarti sengaja tidak ditampilkan. Kolom baru wajib ditambahkan.
var auditColumns = map[string]string{
	"id": "", "version": "", "updated_at": "", "updated_by": "", "created_at": "", "created_by": "", "pos": "",
	"unit_id": "", "villa_id": "", "candidate_id": "", "management_id": "", "entry_id": "", "renewal_id": "", "file_id": "", "deleted_at": "",

	"name": "Nama", "phone": "Nomor HP", "email": "Email", "address": "Alamat", "wilayah": "Lokasi", "map_url": "Link Google Maps",
	"bank": "Bank", "number": "Nomor rekening", "account_number": "Nomor rekening", "holder": "Nama pemilik rekening", "account_holder": "Nama pemilik rekening",
	"amount": "Nominal", "fee": "Biaya transfer", "fee_added": "Biaya ditambahkan ke nominal", "cut": "Potongan OTA", "cost": "Nominal", "payer": "Penanggung biaya",
	"note": "Catatan", "notes": "Catatan", "active": "Aktif", "status": "Status", "kind": "Jenis", "category": "Kategori", "description": "Keterangan",
	"done_on": "Tanggal", "sent_on": "Tanggal transfer", "sender": "Pengirim", "proof_id": "Bukti", "receipt_id": "Nota", "qty": "Jumlah", "ota": "OTA",
	"room_id": "Kamar", "option_id": "Nama", "position_id": "Posisi", "stage": "Tahap", "tag": "Keterangan", "role": "Tugas", "employee_id": "Karyawan",
	"person_id": "Nama", "fixed": "", "owner_share": "Bagi hasil pemilik", "commission": "Komisi", "pay_owner": "Cair ke pemilik", "owner_side": "Lewat pemilik",
	"signed_on": "Tanggal tanda tangan", "signed_time": "Jam tanda tangan", "valid_from": "Berlaku mulai", "valid_until": "Berlaku sampai", "absent": "Ditandai belum ada",
	"pay": "Gaji", "pay_per": "Satuan gaji", "contract_from": "Kontrak mulai", "contract_until": "Kontrak berakhir", "probation_until": "Akhir masa percobaan",
	"finished_at": "Selesai di aplikasi", "finished_by": "", "started_at": "", "started_by": "", "source": "Sumber",

	"attendance_days.employee_id": "", "attendance_days.work_date": "Tanggal", "attendance_days.kind": "Keterangan", "attendance_days.note": "Catatan", "attendance_days.letter": "",
	"attendance_marks.employee_id": "", "attendance_marks.work_date": "Tanggal", "attendance_marks.at": "Jam", "attendance_marks.device_at": "", "attendance_marks.accuracy": "",
	"attendance_marks.place": "Lokasi terdekat", "attendance_marks.distance": "Jarak (meter)", "attendance_marks.outside": "Di luar lokasi kerja", "attendance_marks.file_name": "",
	"attendance_marks.original_at": "", "attendance_marks.reason": "Alasan koreksi", "attendance_marks.corrected_at": "", "attendance_marks.corrected_by": "",
	"attendance_places.radius": "Jangkauan (meter)", "attendance_settings.start_time": "Jam masuk", "attendance_settings.end_time": "Jam pulang", "lat": "Lintang", "lng": "Bujur",
	"bookings.start_on": "Check-in", "bookings.end_on": "Check-out", "bookings.guest_name": "Tamu", "bookings.guest_phone": "Nomor HP tamu", "bookings.guests": "Jumlah tamu",
	"bookings.rate": "Jenis sewa", "bookings.total": "Total", "bookings.reason": "Alasan", "bookings.cancelled_at": "Dibatalkan", "bookings.cancelled_by": "",
	"bookings.listing_id": "", "bookings.ota_code": "Nomor booking OTA", "bookings.config_total": "", "bookings.cancel_reason": "Alasan batal", "bookings.kept": "Uang yang tetap diterima",

	"candidates.stage": "Tahap", "candidates.applied_on": "Tanggal lamaran", "candidates.interview_on": "Tanggal interview", "candidates.interview_time": "Jam interview",
	"candidates.interviewer": "Pewawancara", "candidates.interview_notes": "Catatan interview", "candidates.interview_result": "Hasil interview", "candidates.start_on": "Mulai kerja", "candidates.answer": "Jawaban", "candidates.outcome": "Hasil proses",
	"candidates.outcome_reason": "Alasan hasil", "candidates.outcome_at": "", "candidates.employee_id": "Jadi karyawan", "candidate_tasks.done": "Selesai",

	"cash_books.started_on": "Mulai pencatatan", "cash_books.opening_due": "Tagihan awal", "cash_books.opening_shared": "Bagi hasil sebelum pencatatan",
	"cash_entries.from_id": "Dari", "cash_entries.to_id": "Ke", "cash_entries.booking_id": "Booking", "cash_entries.account_id": "Rekening pemilik", "cash_payouts.booking_id": "Tamu",

	"employees.joined_on": "Tanggal masuk", "employees.left_on": "Tanggal keluar", "employees.person_id": "", "employees.owner": "Owner Mesvara", "employees.super": "Super Admin", "employees.user_id": "Akun login",
	"employees.photo_id": "Foto profil", "employees.emergency_name": "Kontak darurat", "employees.emergency_phone": "Nomor HP kontak darurat", "employee_documents.employee_id": "",
	"management_accounts.purpose": "Penggunaan", "management_accounts.purpose_note": "Penggunaan lainnya", "management_accounts.opened_on": "Tanggal saldo awal", "opening": "Saldo awal",
	"owner_accounts.owner_id": "", "pockets.party": "", "pockets.for_share": "Penampung bagi hasil",
	"property_options.list": "Daftar", "property_options.builtin": "", "property_options.fixed_name": "", "property_options.required": "", "property_options.mode": "Jalur",
	"property_options.channel": "Channel", "property_options.account_id": "Akun",
	"proposals.locked_at": "Estimasi disimpan", "proposals.locked_by": "", "proposal_items.price": "Harga satuan", "proposal_items.extra": "Di luar estimasi",
	"proposal_items.actual_status": "Status aktual", "proposal_items.actual_qty": "Jumlah aktual", "proposal_items.actual_price": "Harga aktual",
	"readiness_tasks.detail": "Detail", "readiness_tasks.ready_on": "Tanggal siap", "readiness_tasks.ready_time": "Jam siap", "readiness_tasks.ready": "Sudah siap", "readiness_tasks.person_id": "Penanggung jawab",
	"social_accounts.channel": "Channel", "social_accounts.url": "URL", "social_accounts.username": "Username", "social_accounts.password": "Password", "social_accounts.owner_name": "Pemilik akun",
	"unit_activities.pocket_id": "Dibayar dari", "unit_activities.vendor_id": "Vendor",
	"unit_configs.capacity": "Kapasitas tamu", "unit_configs.check_in": "Jam check-in", "unit_configs.check_out": "Jam check-out", "unit_configs.deposit": "Deposit",
	"unit_configs.rules": "Aturan rumah", "unit_configs.rent_mode": "Cara sewa", "unit_configs.admin_phone": "Nomor HP admin", "unit_configs.account_id": "Rekening utama pemilik",
	"unit_configs.electric_meter": "Nomor pelanggan listrik", "unit_configs.electric_name": "Nama pelanggan listrik", "unit_configs.internet_provider": "Provider internet lama",
	"unit_configs.internet_vendor_id": "Provider internet", "unit_configs.internet_number": "Nomor pelanggan internet", "unit_configs.wifi_name": "Nama WiFi", "unit_configs.wifi_password": "Password WiFi",
	"unit_items.brand": "Merek", "unit_items.room_id": "Lokasi", "unit_items.name": "Nama lama", "unit_listings.url": "Link", "unit_listings.room_id": "Yang dijual", "unit_listings.set_weekday": "Harga weekday", "unit_listings.set_weekend": "Harga weekend",
	"unit_prices.room_id": "", "unit_prices.weekday": "Weekday", "unit_prices.weekend": "Weekend", "unit_prices.weekly": "Mingguan", "unit_prices.monthly": "Bulanan", "unit_prices.yearly": "Tahunan",
	"unit_rooms.kind": "", "unit_rooms.kind_id": "Kategori", "unit_rooms.subkind": "Subkategori", "unit_room_photos.room_id": "", "visit_photos.room_id": "", "unit_team.role": "",
	"users.username": "Username", "users.role": "Jenis akses", "users.password_hash": "Password", "users.must_change": "",
	"vendors.category_id": "Kategori", "vendor_categories.purpose": "", "vendor_contacts.vendor_id": "",
	"villas.name": "", "villas.requested_on": "Tanggal permintaan", "villas.owner_id": "Pemilik", "villas.manager_same": "Pengelola sama dengan pemilik", "villas.manager_name": "Nama pengelola",
	"villas.manager_phone": "Nomor HP pengelola", "villas.manager_email": "Email pengelola", "villas.manager_address": "Alamat pengelola", "villas.operational_on": "Mulai operasional",
	"villas.running": "Property sudah berjalan", "villas.source": "", "villas.source_id": "Sumber permintaan", "villa_stages.target_on": "", "villa_stages.finished_on": "Tanggal selesai",
	"villa_units.rooms": "Jumlah kamar", "villa_units.facilities": "Fasilitas lama", "villa_units.kind": "", "villa_units.kind_id": "Jenis", "villa_units.rooms_created": "", "villa_units.banner_id": "Foto banner",
	"visits.held_on": "Tanggal negosiasi",
}

// Kolom yang isinya tidak pernah ditulis di log. Cukup disebut diisi, diganti, atau dikosongkan.
var auditSecret = []string{"users.password_hash", "social_accounts.password", "unit_configs.wifi_password"}

var auditMoney = []string{"amount", "fee", "cut", "cost", "opening", "total", "kept", "pay", "opening_due", "opening_shared", "price", "actual_price", "deposit",
	"set_weekday", "set_weekend", "weekday", "weekend", "weekly", "monthly", "yearly"}

// Kolom penting di tabel yang selain itu biasa saja.
var auditImportant = []string{"visits.owner_share", "unit_configs.account_id", "candidates.pay", "candidates.account_number", "employees.pay", "employees.account_number", "bookings.kept", "unit_activities.cost", "unit_activities.payer"}

// Penting hanya kalau diubah. Booking baru terlalu sering untuk ditandai semua.
var auditImportantEdit = []string{"bookings.total", "bookings.commission"}

// auditRefs membaca nama dari kolom yang berisi nomor.
var auditRefs = map[string]string{
	"room_id": `SELECT name FROM unit_rooms WHERE id::text = $1`, "option_id": `SELECT name FROM property_options WHERE id::text = $1`, "kind_id": `SELECT name FROM property_options WHERE id::text = $1`,
	"position_id": `SELECT name FROM positions WHERE id::text = $1`, "employee_id": `SELECT name FROM employees WHERE id::text = $1`, "person_id": `SELECT name FROM people WHERE id::text = $1`,
	"booking_id": `SELECT guest_name FROM bookings WHERE id::text = $1`, "from_id": pocketName, "to_id": pocketName, "pocket_id": pocketName,
	"vendor_id": `SELECT name FROM vendors WHERE id::text = $1`, "internet_vendor_id": `SELECT name FROM vendors WHERE id::text = $1`, "category_id": `SELECT name FROM vendor_categories WHERE id::text = $1`,
	"owner_id": `SELECT name FROM owners WHERE id::text = $1`, "source_id": `SELECT name FROM property_options WHERE id::text = $1`, "user_id": `SELECT username FROM users WHERE id::text = $1`,
	"account_id": `SELECT concat_ws(' ', bank, number) FROM owner_accounts WHERE id::text = $1`, "property_options.account_id": `SELECT username FROM social_accounts WHERE id::text = $1`,
	"proof_id": fileName, "receipt_id": fileName, "banner_id": fileName,
	"photo_id": `SELECT 'Foto' FROM candidate_files WHERE id::text = $1`,
	"wilayah":  `SELECT string_agg(name, ', ' ORDER BY length(code) DESC) FROM wilayah WHERE $1 LIKE code || '%'`,
}

// auditRefTables: tabel asal nama yang bisa ikut terhapus di permintaan yang sama.
var auditRefTables = map[string]string{"room_id": "unit_rooms", "person_id": "people", "owner_id": "owners"}

const (
	pocketName = `SELECT COALESCE(name, ota, bank) FROM pockets WHERE id::text = $1`
	fileName   = `SELECT COALESCE(original_name, 'Foto') FROM villa_files WHERE id::text = $1`
)

var stageNames = []string{"Permintaan pengelolaan", "Visit/Negosiasi", "Proposal Modal Awal", "Penandatanganan PKS", "Persiapan Operasional", "Pengelolaan (LIVE)"} // sama dengan STAGES di shared.js
var recruitStageNames = []string{"Lamaran Masuk", "Interview", "Penawaran", "Dokumen dan Kontrak", "Onboarding", "Aktif"}                                           // sama dengan RECRUIT_STAGES

// auditValues menerjemahkan kode yang tersimpan.
var auditValues = map[string]map[string]string{
	"proposal_items.status":        {"ada": "Sudah ada", "owner": "Owner beli sendiri", "manajemen": "Kita belikan"},
	"proposal_items.actual_status": {"ada": "Sudah ada", "owner": "Owner beli sendiri", "manajemen": "Kita belikan", "batal": "Tidak jadi"},
	"unit_configs.rent_mode":       {"utuh": "Utuh", "kamar": "Per kamar", "dua": "Dua-duanya"},
	"attendance_days.kind":         {"sakit": "Sakit", "izin": "Izin", "cuti": "Cuti", "libur": "Libur"},
	"attendance_marks.kind":        {"masuk": "Masuk", "pulang": "Pulang"},
	"bookings.kind":                {"tamu": "Tamu", "blokir": "Blokir tanggal"},
	"bookings.rate":                {"harian": "Harian", "mingguan": "Mingguan", "bulanan": "Bulanan", "tahunan": "Tahunan", "special": "Special price"},
	"agreement_files.kind":         {"manajemen": "ditandatangani manajemen", "owner": "ditandatangani pemilik", "dokumentasi": "dokumentasi"},
	"renewal_files.kind":           {"manajemen": "ditandatangani manajemen", "owner": "ditandatangani pemilik", "dokumentasi": "dokumentasi"},
	"candidate_documents.kind":     {"cv": "CV", "ktp": "KTP", "contract": "Kontrak"},
	"employee_documents.kind":      {"cv": "CV", "ktp": "KTP", "contract": "Kontrak"},
	"pockets.kind":                 {"bank": "Rekening bank", "kas": "Cash", "ewallet": "E-wallet", "ota": "OTA"},
	"cash_entries.kind": {"masuk": "Pendapatan lain", "keluar": "Uang keluar", "pindah": "Pindah kas", "cair": "Pencairan OTA", "bagi": "Bagi hasil", "titip": "Dana titipan atau investasi", "titip_kembali": "Dana dikembalikan",
		"titip_pakai": "Dana terpakai", "bayar": "Pembayaran tamu", "kembali": "Pengembalian ke tamu", "penyesuaian": "Penyesuaian saldo", "setor": "Setoran dari pemilik"},
	"management_accounts.purpose": {"operasional": "Kegiatan Operasional", "penampung": "Penampung Pendapatan", "lainnya": "Lainnya"},
	"property_options.list":       {"sumber": "Sumber", "jenis": "Jenis", "ruangan": "Ruangan", "fasilitas": "Fasilitas", "barang": "Barang", "ota": "OTA"},
	"property_options.mode":       {"offline": "Offline", "online": "Online"},
	"villas.absent":               absentNames,
	"renewals.absent":             absentNames,
	"users.role":                  {superAdminRole: "Super Admin"},
}

// Sama dengan ABSENT di shared.js.
var absentNames = map[string]string{"visit": "Tanggal dan peserta visit", "photos": "Foto visit", "share": "Hasil negosiasi", "estimate": "Estimasi modal awal", "documents": "Dokumen PKS", "signed": "Tanggal dan jam tanda tangan", "tasks": "Checklist kegiatan"}

type auditField struct {
	Label string `json:"label"`
	From  string `json:"from"`
	To    string `json:"to"`
}

type auditChange struct {
	Item   string       `json:"item"`
	Action string       `json:"action"` // tambah, ubah, atau hapus
	Fields []auditField `json:"fields"`
}

type auditRow map[string]any

// auditPair adalah satu baris sebelum dan sesudahnya. nil berarti tidak ada.
type auditPair struct {
	table    string
	old, new auditRow
}

func (p auditPair) any() auditRow {
	if p.new != nil {
		return p.new
	}
	return p.old
}

func (p auditPair) action() string {
	switch {
	case p.old == nil:
		return "tambah"
	case p.new == nil:
		return "hapus"
	}
	return "ubah"
}

type auditReader struct {
	ctx   context.Context
	tx    *sql.Tx
	pairs []auditPair
	names map[string]string
	gone  map[string]string // nama baris yang dihapus di permintaan ini, menurut tabel dan nomornya
	err   error
}

// auditTx menyelesaikan catatan sebelum transaksi disimpan. Gangguan di log tidak boleh menggagalkan penyimpanan,
// jadi kalau rinciannya gagal dibaca, yang dicatat cukup siapa, kapan, dan di mana.
func auditTx(ctx context.Context, tx *sql.Tx, a *audit) error {
	if _, err := tx.ExecContext(ctx, `SAVEPOINT audit`); err != nil {
		return err
	}
	err := a.write(ctx, tx)
	if err == nil {
		return nil
	}
	log.Printf("rincian log aktivitas gagal dibaca (%s): %v", a.route, err)
	if _, err := tx.ExecContext(ctx, `ROLLBACK TO SAVEPOINT audit`); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM audit_raw`); err != nil {
		return err
	}
	place := strings.NewReplacer("{", "", "}", "").Replace(auditPlaces[a.route].place)
	return a.insert(ctx, tx, map[string]string{"POST": tagAdd, "DELETE": tagRemove}[a.method], place, "Rincian gagal dibaca", false, nil)
}

func (a *audit) insert(ctx context.Context, tx *sql.Tx, tag, place, subject string, important bool, changes []auditChange) error {
	if tag == "" {
		tag = tagEdit
	}
	if place == "" {
		place = a.route
	}
	menu, _, _ := strings.Cut(place, " › ")
	if changes == nil {
		changes = []auditChange{}
	}
	b, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO audit_log (tag, important, user_id, username, menu, place, subject, changes, ip, user_agent, session_id) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, NULLIF($11::bigint, 0))`,
		tag, important, a.user.ID, a.user.Username, menu, place, subject, string(b), a.client.ip, a.client.userAgent, a.user.session)
	return err
}

func (a *audit) write(ctx context.Context, tx *sql.Tx) error {
	r := &auditReader{ctx: ctx, tx: tx, names: map[string]string{}, gone: map[string]string{}}
	if err := r.load(); err != nil {
		return err
	}
	at := auditPlaces[a.route]
	if a.route == socialPasswordRoute {
		subject := r.lookup(`SELECT channel || ' · ' || username FROM social_accounts WHERE id::text = $1`, a.id)
		if r.err != nil {
			return r.err
		}
		return a.insert(ctx, tx, tagView, at.place, subject, true, nil)
	}
	changes, important := r.changes()
	if len(changes) == 0 {
		return r.err // disimpan tanpa ada yang berubah
	}

	// Pokoknya: baris di tabel utama, atau perubahan pertama kalau tabel utamanya tidak berubah.
	main := slices.IndexFunc(r.pairs, func(p auditPair) bool { return p.table == at.main })
	acted := func(action string) bool {
		return slices.ContainsFunc(r.pairs, func(p auditPair) bool { return (main < 0 || p.table == at.main) && p.action() == action })
	}
	tag := tagEdit // misalnya booking yang dibatalkan: datanya tetap ada
	if a.method == http.MethodPost && acted("tambah") {
		tag = tagAdd
	} else if a.method == http.MethodDelete && acted("hapus") {
		tag = tagRemove
	}
	subject := changes[0].Item
	id := a.id
	if main >= 0 {
		p := r.pairs[main]
		subject = r.item(p.table, p.any())
		if id == "" {
			id = auditText(p.any()["id"])
		}
	}
	place := at.place
	for word, read := range map[string]func() string{
		"{property}":    func() string { return r.lookup(`SELECT name FROM villa_units WHERE id::text = $1`, id) },
		"{pendaftaran}": func() string { return r.lookup(`SELECT name FROM villas WHERE id::text = $1`, id) },
		"{karyawan}":    func() string { return r.lookup(`SELECT name FROM employees WHERE id::text = $1`, id) },
		"{daftar}": func() string {
			list := r.mainValue(main, "property_options", "list")
			if list == "Fasilitas" || list == "Barang" { // satu sub menu
				return "Fasilitas & Barang"
			}
			return list
		},
		"{kategori}": func() string { return r.mainValue(main, "vendors", "category_id") },
	} {
		if strings.Contains(place, word) {
			name := read()
			if name == "" {
				name = "Tanpa nama"
			}
			place = strings.ReplaceAll(place, word, name)
		}
	}
	if r.err != nil {
		return r.err
	}
	return a.insert(ctx, tx, tag, place, subject, important, changes)
}

// load mengosongkan audit_raw dan menyatukan perubahan beruntun di baris yang sama.
func (r *auditReader) load() error {
	rows, err := r.tx.QueryContext(r.ctx, `WITH gone AS (DELETE FROM audit_raw RETURNING id, tbl, old, new) SELECT tbl, old, new FROM gone ORDER BY id`)
	if err != nil {
		return err
	}
	defer rows.Close()
	at := map[string]int{}
	for rows.Next() {
		var table string
		var a, b []byte
		if err := rows.Scan(&table, &a, &b); err != nil {
			return err
		}
		p := auditPair{table: table}
		for _, side := range []struct {
			raw []byte
			to  *auditRow
		}{{a, &p.old}, {b, &p.new}} {
			if side.raw == nil {
				continue
			}
			d := json.NewDecoder(bytes.NewReader(side.raw))
			d.UseNumber()
			if err := d.Decode(side.to); err != nil {
				return err
			}
		}
		if p.new != nil && p.new["deleted_at"] != nil {
			p.new = nil // ditandai terhapus
		}
		if name := auditText(p.old["name"]); p.new == nil && name != "" {
			r.gone[table+auditText(p.old["id"])] = name
		}
		key := table
		for _, k := range auditTables[table].keys() {
			key += "\x00" + auditText(p.any()[k])
		}
		if i, ok := at[key]; ok {
			r.pairs[i].new = p.new
			continue
		}
		at[key] = len(r.pairs)
		r.pairs = append(r.pairs, p)
	}
	return rows.Err()
}

func (t auditTable) keys() []string {
	if t.key == nil {
		return []string{"id"}
	}
	return t.key
}

func auditLabel(table, column string) string {
	if l, ok := auditColumns[table+"."+column]; ok {
		return l
	}
	return auditColumns[column]
}

// same membandingkan yang tampil saja. order: urutannya ikut dibandingkan.
func same(table string, a, b auditRow, order bool) bool {
	for c := range b {
		if (auditLabel(table, c) != "" || (order && c == "pos")) && !reflect.DeepEqual(a[c], b[c]) {
			return false
		}
	}
	return true
}

// changes merangkum semuanya. Banyak form menghapus lalu menulis ulang isinya, jadi yang ternyata sama dibuang,
// dan yang namanya sama dibaca sebagai perubahan.
func (r *auditReader) changes() (list []auditChange, important bool) {
	var kept []auditPair
	moved := map[string]bool{}
	for i, p := range r.pairs {
		if (p.old == nil && p.new == nil) || auditTables[p.table].quiet {
			continue
		}
		if p.old == nil && !auditTables[p.table].files {
			// Cari pasangan yang dihapus: yang sama persis dulu, lalu yang namanya sama.
			for _, exact := range []bool{true, false} {
				j := slices.IndexFunc(r.pairs, func(q auditPair) bool {
					if q.table != p.table || q.new != nil || q.old == nil {
						return false
					}
					if exact {
						return same(p.table, q.old, p.new, false)
					}
					title := r.title(p.table, p.new)
					return title != "" && title == r.title(p.table, q.old)
				})
				if j >= 0 {
					p.old = r.pairs[j].old
					r.pairs[j].old, r.pairs[i].old = nil, p.old
					break
				}
			}
		}
	}
	for _, p := range r.pairs {
		if (p.old == nil && p.new == nil) || auditTables[p.table].quiet {
			continue
		}
		if p.old != nil && p.new != nil && same(p.table, p.old, p.new, false) {
			if !same(p.table, p.old, p.new, true) {
				moved[p.table] = true
			}
			continue
		}
		kept = append(kept, p)
	}

	files := map[string][2]int{}
	touched := map[string]bool{}
	for _, p := range kept {
		t := auditTables[p.table]
		touched[p.table] = true
		important = important || t.important
		if t.files && p.action() != "ubah" {
			item := r.item(p.table, p.any())
			n := files[item]
			if p.new != nil {
				n[0]++
			} else {
				n[1]++
			}
			files[item] = n
			continue
		}
		c := auditChange{Item: r.item(p.table, p.any()), Action: p.action(), Fields: []auditField{}}
		columns := make([]string, 0, len(p.any()))
		for column := range p.any() {
			columns = append(columns, column)
		}
		slices.SortFunc(columns, func(a, b string) int { return strings.Compare(auditLabel(p.table, a), auditLabel(p.table, b)) })
		for _, column := range columns {
			label := auditLabel(p.table, column)
			a, b := p.old[column], p.new[column]
			if label == "" || reflect.DeepEqual(a, b) {
				continue
			}
			// Di data baru dan yang dihapus, isian bawaan hanya bikin ramai.
			if v := p.any()[column]; c.Action != "ubah" && (v == false || (column == "active" && v == true) || ((column == "fee" || column == "cut") && auditText(v) == "0")) {
				continue
			}
			f := auditField{label, r.show(p.table, column, a), r.show(p.table, column, b)}
			if slices.Contains(auditSecret, p.table+"."+column) {
				f.From, f.To = "", "Diganti"
				if a == nil {
					f.To = "Diisi"
				} else if b == nil {
					f.To = "Dikosongkan"
				}
				if p.new == nil {
					continue
				}
			}
			if f.From == f.To {
				if f.From == "" {
					continue
				}
				f.To += " (baru)" // misalnya foto yang diganti foto lain
			}
			c.Fields = append(c.Fields, f)
			name := p.table + "." + column
			important = important || slices.Contains(auditImportant, name) || (c.Action == "ubah" && slices.Contains(auditImportantEdit, name))
		}
		if len(c.Fields) > 0 || c.Action != "ubah" {
			list = append(list, c)
		}
	}
	items := make([]string, 0, len(files))
	for item := range files {
		items = append(items, item)
	}
	slices.Sort(items)
	for _, item := range items {
		var parts []string
		if n := files[item][0]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d ditambah", n))
		}
		if n := files[item][1]; n > 0 {
			parts = append(parts, fmt.Sprintf("%d dilepas", n))
		}
		list = append(list, auditChange{item, "ubah", []auditField{{"File", "", strings.Join(parts, ", ")}}})
	}
	tables := make([]string, 0, len(moved))
	for t := range moved {
		if !touched[t] {
			tables = append(tables, t)
		}
	}
	slices.Sort(tables)
	for _, t := range tables {
		list = append(list, auditChange{auditTables[t].label, "ubah", []auditField{{"Urutan", "", "Diubah"}}})
		important = important || auditTables[t].important
	}
	// Baris yang akhirnya sama dibuang, supaya pokok dan tag-nya dibaca dari yang benar-benar berubah.
	r.pairs = kept
	return list, important
}

func (r *auditReader) title(table string, row auditRow) string {
	for _, column := range auditTables[table].title {
		if s := r.show(table, column, row[column]); s != "" {
			return s
		}
	}
	if table == "unit_prices" {
		return "Utuh"
	}
	return ""
}

func (r *auditReader) item(table string, row auditRow) string {
	label := auditTables[table].label
	if title := r.title(table, row); title != "" {
		return label + " · " + title
	}
	return label
}

func (r *auditReader) mainValue(main int, table, column string) string {
	if main < 0 {
		return ""
	}
	return r.show(table, column, r.pairs[main].any()[column])
}

func (r *auditReader) lookup(query, id string) string {
	key := query + id
	if name, ok := r.names[key]; ok || r.err != nil {
		return name
	}
	var name sql.NullString
	if err := r.tx.QueryRowContext(r.ctx, query, id).Scan(&name); err != nil && err != sql.ErrNoRows {
		r.err = err
	}
	r.names[key] = name.String
	return name.String
}

var (
	isoDate  = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)
	isoStamp = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}`)
	clock    = regexp.MustCompile(`^\d{2}:\d{2}:\d{2}$`)
	months   = []string{"Jan", "Feb", "Mar", "Apr", "Mei", "Jun", "Jul", "Agu", "Sep", "Okt", "Nov", "Des"}
)

func auditDate(t time.Time) string {
	return fmt.Sprintf("%d %s %d", t.Day(), months[t.Month()-1], t.Year())
}

func auditText(v any) string {
	if v == nil {
		return ""
	}
	return fmt.Sprint(v)
}

// show menulis satu isian seperti yang dibaca orang di layar.
func (r *auditReader) show(table, column string, v any) string {
	name := table + "." + column
	if slices.Contains(auditSecret, name) {
		return ""
	}
	switch v := v.(type) {
	case nil:
		return ""
	case bool:
		if v {
			return "Ya"
		}
		return "Tidak"
	case []any:
		parts := make([]string, len(v))
		for i, x := range v {
			parts[i] = auditText(x)
			if to, ok := auditValues[name][parts[i]]; ok {
				parts[i] = to
			}
		}
		return strings.Join(parts, ", ")
	}
	s := auditText(v)
	if to, ok := auditValues[name][s]; ok {
		return to
	}
	query, ok := auditRefs[name]
	if !ok {
		query, ok = auditRefs[column]
	}
	if ok {
		if to := r.lookup(query, s); to != "" {
			return to
		}
		if to := r.gone[auditRefTables[column]+s]; to != "" {
			return to
		}
		return "(sudah dihapus)"
	}
	if n, ok := v.(json.Number); ok {
		i, err := strconv.ParseInt(s, 10, 64)
		switch {
		case column == "stage" && err == nil && i >= 1 && i <= 6:
			if strings.HasPrefix(table, "candidate") {
				return recruitStageNames[i-1]
			}
			return stageNames[i-1]
		case column == "commission" && err == nil:
			return strings.Replace(strconv.FormatFloat(float64(i)/100, 'f', -1, 64), ".", ",", 1) + "%"
		case column == "owner_share":
			f, _ := n.Float64()
			return strings.Replace(strconv.FormatFloat(f, 'f', -1, 64), ".", ",", 1) + "%"
		case slices.Contains(auditMoney, column) && err == nil:
			return auditRupiah(i)
		}
		return s
	}
	switch {
	case isoDate.MatchString(s):
		if t, err := time.Parse(time.DateOnly, s); err == nil {
			return auditDate(t)
		}
	case isoStamp.MatchString(s):
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			t = t.In(wib)
			return auditDate(t) + t.Format(" 15:04")
		}
	case clock.MatchString(s):
		return s[:5]
	}
	if runes := []rune(s); len(runes) > 300 {
		return string(runes[:300]) + "…"
	}
	return s
}

func auditRupiah(n int64) string {
	sign := ""
	if n < 0 {
		sign, n = "-", -n
	}
	s := strconv.FormatInt(n, 10)
	for i := len(s) - 3; i > 0; i -= 3 {
		s = s[:i] + "." + s[i:]
	}
	return sign + "Rp " + s
}

const auditPageSize = 25

type auditEntry struct {
	ID        int64           `json:"id"`
	At        string          `json:"at"`
	Tag       string          `json:"tag"`
	Failed    bool            `json:"failed"`
	Important bool            `json:"important"`
	Username  string          `json:"username"`
	Place     string          `json:"place"`
	Subject   string          `json:"subject"`
	Changes   json.RawMessage `json:"changes"`
	IP        string          `json:"ip"`
	City      string          `json:"city"`    // perkiraan dari IP, kosong kalau belum ketemu
	Session   int64           `json:"session"` // 0 untuk catatan lama dan login gagal
	UserAgent string          `json:"userAgent"`
}

// Login dan Logout tersimpan dengan nama menunya sendiri. Di layar ditulis tempat orangnya berada.
const (
	auditMenu  = `CASE WHEN tag = 'Logout' THEN 'Menu utama' WHEN tag <> 'Login' THEN menu WHEN failed THEN 'Halaman Login' ELSE 'Dashboard' END`
	auditWhere = `CASE WHEN tag IN ('Login', 'Logout') THEN ` + auditMenu + ` ELSE place END`
)

const mobileAgent = `user_agent ~ 'Mobi|Android|iPhone|iPad|iPod'` // sama dengan deviceOf di LogAktivitas.svelte

// AuditSummary dihitung dari semua catatan, tidak ikut filter. Hari dihitung menurut WIB.
type AuditSummary struct {
	Today   int `json:"today"`
	Week    int `json:"week"`
	Desktop int `json:"desktop"`
	Mobile  int `json:"mobile"`
	Failed  int `json:"failed"`
	Changes int `json:"changes"`
}

// superAdmins hanya meneruskan r00t. Admin pun tidak bisa membuka log.
func (s *server) superAdmins(next func(http.ResponseWriter, *http.Request, User)) http.HandlerFunc {
	return s.staff(func(w http.ResponseWriter, r *http.Request, user User) {
		if user.Role != superAdminRole {
			writeJSON(w, http.StatusForbidden, map[string]string{"error": "tidak punya akses"})
			return
		}
		next(w, r, user)
	})
}

func (s *server) listAudit(w http.ResponseWriter, r *http.Request, _ User) {
	q := r.URL.Query()
	for _, key := range []string{"dari", "sampai"} {
		if _, err := time.Parse(time.DateOnly, q.Get(key)); q.Get(key) != "" && err != nil {
			writeJSON(w, http.StatusBadRequest, map[string]string{"error": "tanggal tidak valid"})
			return
		}
	}
	page, _ := strconv.Atoi(q.Get("halaman"))
	page = min(max(page, 1), 1_000_000)
	search := strings.ReplaceAll(strings.TrimSpace(q.Get("cari")), "\x00", "")
	if len(search) > 200 {
		search = strings.ToValidUTF8(search[:200], "")
	}
	search = strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(search)

	where := ` FROM audit_log WHERE ($1 = '' OR username = $1) AND ($2 = '' OR tag = $2) AND ($3 = '' OR ` + auditMenu + ` = $3)
		AND ($4 = '' OR at >= NULLIF($4, '')::date::timestamp AT TIME ZONE 'Asia/Jakarta')
		AND ($5 = '' OR at < (NULLIF($5, '')::date + 1)::timestamp AT TIME ZONE 'Asia/Jakarta')
		AND ($6 = '' OR failed = ($6 = 'gagal')) AND ($8 = '' OR important)
		AND ($7 = '' OR concat_ws(' ', username, tag, ` + auditWhere + `, subject, ip) ILIKE '%' || $7 || '%' OR changes::text ILIKE '%' || $7 || '%'
			OR EXISTS (SELECT 1 FROM ip_places g WHERE g.ip = audit_log.ip AND g.place ILIKE '%' || $7 || '%'))
		AND ($9 = '' OR session_id::text = $9)`
	args := []any{q.Get("user"), q.Get("tag"), q.Get("menu"), q.Get("dari"), q.Get("sampai"), q.Get("status"), search, q.Get("penting"), q.Get("sesi")}
	for i, a := range args[:3] {
		args[i] = strings.ReplaceAll(a.(string), "\x00", "")
	}

	ctx, db := r.Context(), s.auth.db
	var total int
	if err := db.QueryRowContext(ctx, `SELECT count(*)`+where, args...).Scan(&total); err != nil {
		serverError(w, err)
		return
	}
	pages := max(1, (total+auditPageSize-1)/auditPageSize)
	page = min(page, pages)
	entries := []auditEntry{}
	rows, err := db.QueryContext(ctx, `SELECT id, to_char(at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"'), tag, failed, important, username, `+auditWhere+`, subject, changes, COALESCE(ip, ''), COALESCE(user_agent, ''),
			COALESCE((SELECT g.place FROM ip_places g WHERE g.ip = audit_log.ip), ''), COALESCE(session_id, 0)`+
		where+fmt.Sprintf(` ORDER BY id DESC LIMIT %d OFFSET %d`, auditPageSize, (page-1)*auditPageSize), args...)
	if err != nil {
		serverError(w, err)
		return
	}
	defer rows.Close()
	for rows.Next() {
		var e auditEntry
		if err := rows.Scan(&e.ID, &e.At, &e.Tag, &e.Failed, &e.Important, &e.Username, &e.Place, &e.Subject, &e.Changes, &e.IP, &e.UserAgent, &e.City, &e.Session); err != nil {
			serverError(w, err)
			return
		}
		if e.City == "" {
			s.ips.want(e.IP) // mungkin baru ketemu saat log dibuka lagi
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		serverError(w, err)
		return
	}

	var sum AuditSummary
	var users []byte
	err = db.QueryRowContext(ctx, `WITH day AS (SELECT (now() AT TIME ZONE 'Asia/Jakarta')::date::timestamp AT TIME ZONE 'Asia/Jakarta' AS start),
		week AS (SELECT l.*, l.at >= day.start AS today, tag = 'Login' AND NOT failed AS entered FROM audit_log l, day WHERE l.at >= day.start - interval '6 days')
		SELECT count(*) FILTER (WHERE entered AND today), count(*) FILTER (WHERE entered), count(*) FILTER (WHERE entered AND NOT COALESCE(`+mobileAgent+`, FALSE)), count(*) FILTER (WHERE entered AND `+mobileAgent+`),
			count(*) FILTER (WHERE failed), count(*) FILTER (WHERE tag IN ('Add Data', 'Edit Data', 'Remove Data')),
			(SELECT COALESCE(json_agg(u ORDER BY u), '[]') FROM (SELECT DISTINCT username AS u FROM audit_log WHERE username <> '') x) FROM week`).
		Scan(&sum.Today, &sum.Week, &sum.Desktop, &sum.Mobile, &sum.Failed, &sum.Changes, &users)
	if err != nil {
		serverError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"entries": entries, "total": total, "page": page, "pages": pages, "summary": sum,
		"users": json.RawMessage(users), "menus": auditMenus, "tags": auditTags})
}
