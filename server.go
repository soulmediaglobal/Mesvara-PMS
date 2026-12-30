package main

import (
	"embed"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"math"
	"net/http"
	"strings"
	"unicode/utf8"
)

//go:embed all:web/dist
var webFiles embed.FS

const cookieName = "mesvara_sesi"

type server struct {
	auth         *Auth
	secureCookie bool
	files        fileStore
	places       locator
	secret       *vault    // kosong kalau kunci enkripsi belum diisi di versi online
	ips          *ipFinder // kosong berarti tanpa perkiraan kota
	behindProxy  bool      // versi online: alamat pengunjung dibaca dari X-Real-IP
}

func (s *server) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /api/login", s.login)
	mux.HandleFunc("POST /api/logout", s.logout)
	mux.HandleFunc("GET /api/me", s.me)
	mux.HandleFunc("GET /api/me/foto", s.myPhoto)
	mux.HandleFunc("GET /api/me/absen", s.everyone(s.ownAttendance))
	mux.HandleFunc("POST /api/me/absen", s.everyone(s.attend))
	mux.HandleFunc("GET /api/me/absen/{id}/foto", s.everyone(s.attendancePhoto))
	mux.HandleFunc("GET /api/me/absen/{id}/surat", s.everyone(s.attendanceLetter))
	mux.HandleFunc("PUT /api/password", s.changePassword)
	mux.HandleFunc("GET /api/pengguna", s.managers(s.listAccounts))
	mux.HandleFunc("POST /api/pengguna", s.managers(s.saveUserAccount))
	mux.HandleFunc("PUT /api/pengguna/{id}", s.managers(s.saveUserAccount))
	mux.HandleFunc("PUT /api/pengguna/{id}/aktif", s.managers(s.setAccountActive))
	mux.HandleFunc("PUT /api/pengguna/{id}/password", s.managers(s.resetPassword))
	mux.HandleFunc("GET /api/manajemen", s.managers(s.getManagement))
	mux.HandleFunc("PUT /api/manajemen", s.managers(s.saveManagement))
	mux.HandleFunc("GET /api/rekening-manajemen", s.managers(s.listManagementAccounts))
	mux.HandleFunc("POST /api/rekening-manajemen", s.managers(s.saveManagementAccount))
	mux.HandleFunc("PUT /api/rekening-manajemen/{id}", s.managers(s.saveManagementAccount))
	mux.HandleFunc("DELETE /api/rekening-manajemen/{id}", s.managers(s.saveManagementAccount))
	mux.HandleFunc("GET /api/akun-sosmed", s.managers(s.listSocialAccounts))
	mux.HandleFunc("POST /api/akun-sosmed", s.managers(s.saveSocialAccount))
	mux.HandleFunc("PUT /api/akun-sosmed/{id}", s.managers(s.saveSocialAccount))
	mux.HandleFunc("DELETE /api/akun-sosmed/{id}", s.managers(s.saveSocialAccount))
	mux.HandleFunc("POST /api/akun-sosmed/{id}/password", s.managers(s.showSocialPassword))
	mux.HandleFunc("GET /api/pengaturan-property", s.managers(s.listPropertyOptions))
	mux.HandleFunc("POST /api/pengaturan-property", s.managers(s.savePropertyOption))
	mux.HandleFunc("PUT /api/pengaturan-property/{id}", s.managers(s.savePropertyOption))
	mux.HandleFunc("DELETE /api/pengaturan-property/{id}", s.managers(s.savePropertyOption))
	mux.HandleFunc("GET /api/vendor", s.managers(s.listVendors))
	mux.HandleFunc("POST /api/vendor", s.managers(s.saveVendor))
	mux.HandleFunc("PUT /api/vendor/{id}", s.managers(s.saveVendor))
	mux.HandleFunc("DELETE /api/vendor/{id}", s.managers(s.saveVendor))
	mux.HandleFunc("POST /api/vendor-kategori", s.managers(s.saveVendorCategory))
	mux.HandleFunc("PUT /api/vendor-kategori/{id}", s.managers(s.saveVendorCategory))
	mux.HandleFunc("DELETE /api/vendor-kategori/{id}", s.managers(s.saveVendorCategory))
	mux.HandleFunc("GET /api/log-aktivitas", s.superAdmins(s.listAudit))
	mux.HandleFunc("GET /api/pilihan", s.staff(s.options))
	mux.HandleFunc("GET /api/villa", s.staff(s.listVillas))
	mux.HandleFunc("GET /api/property", s.staff(s.listUnits))
	mux.HandleFunc("GET /api/peta", s.staff(s.villaMap))
	mux.HandleFunc("GET /api/property/{id}", s.staff(s.getUnit))
	mux.HandleFunc("PUT /api/property/{id}/orang", s.staff(s.savePeople))
	mux.HandleFunc("PUT /api/property/{id}/identitas", s.staff(s.saveProperty))
	mux.HandleFunc("POST /api/property/{id}/rekening", s.staff(s.saveAccount))
	mux.HandleFunc("PUT /api/property/{id}/rekening/{item}", s.staff(s.saveAccount))
	mux.HandleFunc("DELETE /api/property/{id}/rekening/{item}", s.staff(s.saveAccount))
	mux.HandleFunc("PUT /api/property/{id}/rekening/{item}/utama", s.staff(s.mainAccount))
	mux.HandleFunc("POST /api/property/{id}/listing", s.staff(s.saveListing))
	mux.HandleFunc("PUT /api/property/{id}/listing/{item}", s.staff(s.saveListing))
	mux.HandleFunc("DELETE /api/property/{id}/listing/{item}", s.staff(s.saveListing))
	mux.HandleFunc("PUT /api/property/{id}/harga", s.staff(s.savePrices))
	mux.HandleFunc("PUT /api/property/{id}/harga-ota", s.staff(s.saveListingPrices))
	mux.HandleFunc("PUT /api/property/{id}/tim", s.staff(s.saveTeam))
	mux.HandleFunc("GET /api/karyawan", s.staff(s.listEmployees))
	mux.HandleFunc("POST /api/karyawan", s.staff(s.saveEmployee))
	mux.HandleFunc("PUT /api/karyawan/{id}", s.staff(s.saveEmployee))
	mux.HandleFunc("GET /api/karyawan/{id}/foto", s.staff(s.getEmployeePhoto))
	mux.HandleFunc("PUT /api/karyawan/{id}/foto", s.staff(s.saveEmployeePhoto))
	mux.HandleFunc("GET /api/karyawan/{id}/absen", s.staff(s.employeeAttendance))
	mux.HandleFunc("GET /api/karyawan/{id}/gaji", s.staff(s.getEmployeePay))
	mux.HandleFunc("PUT /api/karyawan/{id}/gaji", s.staff(s.saveEmployeePay))
	mux.HandleFunc("GET /api/karyawan/{id}/dokumen", s.staff(s.getEmployeeDocuments))
	mux.HandleFunc("PUT /api/karyawan/{id}/dokumen", s.staff(s.saveEmployeeDocuments))
	mux.HandleFunc("GET /api/property/{id}/arus-kas", s.staff(s.getCash))
	mux.HandleFunc("PUT /api/property/{id}/arus-kas", s.staff(s.startCash))
	mux.HandleFunc("POST /api/property/{id}/pocket", s.staff(s.savePocket))
	mux.HandleFunc("PUT /api/property/{id}/pocket/{item}", s.staff(s.savePocket))
	mux.HandleFunc("DELETE /api/property/{id}/pocket/{item}", s.staff(s.savePocket))
	mux.HandleFunc("POST /api/property/{id}/modal", s.staff(s.saveInvestment))
	mux.HandleFunc("PUT /api/property/{id}/modal/{item}", s.staff(s.saveInvestment))
	mux.HandleFunc("DELETE /api/property/{id}/modal/{item}", s.staff(s.saveInvestment))
	mux.HandleFunc("PUT /api/property/{id}/bagi-hasil-awal", s.staff(s.saveOpeningShared))
	mux.HandleFunc("POST /api/property/{id}/transaksi", s.staff(s.saveEntry))
	mux.HandleFunc("PUT /api/property/{id}/transaksi/{item}", s.staff(s.saveEntry))
	mux.HandleFunc("DELETE /api/property/{id}/transaksi/{item}", s.staff(s.saveEntry))
	mux.HandleFunc("GET /api/absen", s.staff(s.listAttendance))
	mux.HandleFunc("PUT /api/absen", s.staff(s.correctAttendance))
	mux.HandleFunc("PUT /api/absen/keterangan", s.staff(s.saveDayStatus))
	mux.HandleFunc("PUT /api/absen/surat", s.staff(s.saveLetter))
	mux.HandleFunc("PUT /api/absen/jam-kerja", s.staff(s.saveWorkHours))
	mux.HandleFunc("POST /api/absen/lokasi", s.staff(s.saveAttendancePlace))
	mux.HandleFunc("PUT /api/absen/lokasi/{id}", s.staff(s.saveAttendancePlace))
	mux.HandleFunc("DELETE /api/absen/lokasi/{id}", s.staff(s.saveAttendancePlace))
	mux.HandleFunc("GET /api/kandidat", s.staff(s.listCandidates))
	mux.HandleFunc("POST /api/kandidat", s.staff(s.saveCandidate))
	mux.HandleFunc("GET /api/kandidat/{id}", s.staff(s.getCandidate))
	mux.HandleFunc("PUT /api/kandidat/{id}", s.staff(s.saveCandidate))
	mux.HandleFunc("PUT /api/kandidat/{id}/hasil", s.staff(s.saveOutcome))
	mux.HandleFunc("POST /api/berkas/foto", s.staff(s.uploadCandidatePhoto))
	mux.HandleFunc("POST /api/berkas/pdf", s.staff(s.uploadCandidatePDF))
	mux.HandleFunc("GET /api/berkas/{id}", s.staff(s.getCandidateFile))
	mux.HandleFunc("POST /api/posisi", s.staff(s.savePosition))
	mux.HandleFunc("PUT /api/posisi/{id}", s.staff(s.savePosition))
	mux.HandleFunc("DELETE /api/posisi/{id}", s.staff(s.savePosition))
	mux.HandleFunc("GET /api/property/{id}/kegiatan", s.staff(s.listActivities))
	mux.HandleFunc("POST /api/property/{id}/kegiatan", s.staff(s.saveActivity))
	mux.HandleFunc("PUT /api/property/{id}/kegiatan/{item}", s.staff(s.saveActivity))
	mux.HandleFunc("DELETE /api/property/{id}/kegiatan/{item}", s.staff(s.saveActivity))
	mux.HandleFunc("GET /api/property/{id}/booking", s.staff(s.listBookings))
	mux.HandleFunc("POST /api/property/{id}/booking", s.staff(s.saveBooking))
	mux.HandleFunc("PUT /api/property/{id}/booking/{item}", s.staff(s.saveBooking))
	mux.HandleFunc("DELETE /api/property/{id}/booking/{item}", s.staff(s.saveBooking))
	mux.HandleFunc("POST /api/property/{id}/hitung", s.staff(s.quoteBooking))
	mux.HandleFunc("PUT /api/property/{id}/banner", s.staff(s.saveBanner))
	mux.HandleFunc("POST /api/property/{id}/ruangan", s.staff(s.saveRoom))
	mux.HandleFunc("PUT /api/property/{id}/ruangan/{room}", s.staff(s.saveRoom))
	mux.HandleFunc("DELETE /api/property/{id}/ruangan/{room}", s.staff(s.deleteRoom))
	mux.HandleFunc("POST /api/property/{id}/fasilitas", s.staff(s.saveItem))
	mux.HandleFunc("PUT /api/property/{id}/fasilitas/{item}", s.staff(s.saveItem))
	mux.HandleFunc("DELETE /api/property/{id}/fasilitas/{item}", s.staff(s.saveItem))
	mux.HandleFunc("POST /api/villa", s.staff(s.saveVilla))
	mux.HandleFunc("GET /api/villa/{id}", s.staff(s.getVilla))
	mux.HandleFunc("PUT /api/villa/{id}", s.staff(s.saveVilla))
	mux.HandleFunc("PUT /api/villa/{id}/visit", s.staff(s.saveVisit))
	mux.HandleFunc("PUT /api/villa/{id}/proposal", s.staff(s.saveProposal))
	mux.HandleFunc("PUT /api/villa/{id}/agreement", s.staff(s.saveAgreement))
	mux.HandleFunc("PUT /api/villa/{id}/tasks", s.staff(s.saveTasks))
	mux.HandleFunc("PUT /api/villa/{id}/operational", s.staff(s.saveOperational))
	mux.HandleFunc("PUT /api/villa/{id}/stage-date", s.staff(s.saveStageDate))
	mux.HandleFunc("POST /api/villa/{id}/renewals", s.staff(s.saveRenewal))
	mux.HandleFunc("PUT /api/villa/{id}/renewals/{item}", s.staff(s.saveRenewal))
	mux.HandleFunc("GET /api/kebutuhan/format", s.staff(s.itemFormat))
	mux.HandleFunc("POST /api/kebutuhan/baca", s.staff(s.readItems))
	mux.HandleFunc("POST /api/villa/{id}/foto", s.staff(s.uploadPhoto))
	mux.HandleFunc("POST /api/villa/{id}/pdf", s.staff(s.uploadPDF))
	mux.HandleFunc("GET /api/foto/{id}", s.staff(s.getPhoto))
	mux.HandleFunc("POST /api/pemilik/cari", s.staff(s.findOwners))
	if !s.behindProxy { // hanya di Mac
		mux.HandleFunc("GET /app-monitoring", s.monitoring)
		mux.HandleFunc("GET /app-monitoring/data", s.monitoringData)
	}
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": "tidak ditemukan"})
	})
	mux.Handle("/", staticFiles())
	return secureHeaders(http.NewCrossOriginProtection().Handler(mux))
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Remember bool   `json:"remember"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&in); err != nil ||
		in.Username == "" || in.Password == "" || strings.ContainsRune(in.Username, 0) ||
		len(in.Username) > 254 || utf8.RuneCountInString(in.Password) > maxPassword {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "isian tidak valid"})
		return
	}
	from := s.client(r)
	s.ips.want(from.ip)
	token, user, err := s.auth.Login(r.Context(), in.Username, in.Password, in.Remember, from)
	var locked lockedError
	switch {
	case errors.As(err, &locked):
		writeJSON(w, http.StatusTooManyRequests, map[string]any{
			"error": err.Error(), "retryAfterSeconds": int(math.Ceil(locked.retryAfter.Seconds()))})
		return
	case errors.Is(err, errBadLogin):
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": err.Error()})
		return
	case err != nil:
		serverError(w, err)
		return
	}

	cookie := &http.Cookie{Name: cookieName, Value: token, Path: "/", HttpOnly: true,
		Secure: s.secureCookie, SameSite: http.SameSiteLaxMode}
	if in.Remember {
		cookie.MaxAge = int(sessionRemember.Seconds())
	}
	http.SetCookie(w, cookie)
	s.writeSelf(w, r, user)
}

// logout hanya mengakhiri sesi di perangkat ini. Sesi yang sudah habis tetap dijawab berhasil.
func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if cookie, err := r.Cookie(cookieName); err == nil {
		if err := s.auth.Logout(r.Context(), cookie.Value, s.client(r)); err != nil {
			serverError(w, err)
			return
		}
	}
	s.clearCookie(w)
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *server) clearCookie(w http.ResponseWriter) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Path: "/", MaxAge: -1, HttpOnly: true, Secure: s.secureCookie})
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]bool{"expired": false})
		return
	}
	user, err := s.auth.UserByToken(r.Context(), cookie.Value)
	if errors.Is(err, errNoSession) {
		s.clearCookie(w)
		writeJSON(w, http.StatusUnauthorized, map[string]bool{"expired": true})
		return
	}
	if err != nil {
		serverError(w, err)
		return
	}
	s.writeSelf(w, r, user)
}

// myPhoto hanya mengirim foto profil akun yang sedang masuk, jadi tidak butuh hak akses ke menu Karyawan.
func (s *server) myPhoto(w http.ResponseWriter, r *http.Request) {
	cookie, err := r.Cookie(cookieName)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "belum masuk"})
		return
	}
	user, err := s.auth.UserByToken(r.Context(), cookie.Value)
	if errors.Is(err, errNoSession) {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "sesi berakhir"})
		return
	}
	if err == nil {
		user, err = s.self(r.Context(), user)
	}
	if err != nil {
		serverError(w, err)
		return
	}
	if user.Photo == nil {
		writeJSON(w, http.StatusNotFound, map[string]string{"error": errNotFound.Error()})
		return
	}
	s.sendFileID(w, r, "candidate_files", *user.Photo)
}

// staticFiles menyajikan tampilan. Alamat selain file diarahkan ke index.html.
func staticFiles() http.Handler {
	dist, err := fs.Sub(webFiles, "web/dist")
	if err != nil {
		panic(err)
	}
	files := http.FileServerFS(dist)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
			files.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, dist, "index.html")
	})
}

func secureHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		// Peta di Dashboard mengambil gambar jalan dari OpenFreeMap. Selain itu, sumber dari luar tetap ditolak.
		h.Set("Content-Security-Policy", "default-src 'self'; img-src 'self' data: blob:; connect-src 'self' https://tiles.openfreemap.org; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func serverError(w http.ResponseWriter, err error) {
	log.Printf("kesalahan server: %v", err)
	writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "kesalahan server"})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
