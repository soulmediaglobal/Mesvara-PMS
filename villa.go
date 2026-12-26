package main

import (
	"context"
	"database/sql"
	"errors"
	"net/mail"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/lib/pq"
)

// Pilihan sumber permintaan dari Ray.
var requestSources = []string{
	"Instagram Utama Mesvara", "Instagram Fely", "Instagram Agas",
	"Whatsapp Admin", "Whatsapp Fely", "Whatsapp Agas", "Offline Meeting",
}

var (
	errNotFound = errors.New("data tidak ditemukan")
	errStale    = errors.New("data sudah diubah dari tempat lain")
	wib         = time.FixedZone("WIB", 7*3600)
)

// fieldErrors berisi pesan per isian.
type fieldErrors map[string]string

func (fieldErrors) Error() string { return "isian belum benar" }

// knownOwnerError: nomor HP pemilik sudah terdaftar dan staf belum memilih.
type knownOwnerError struct{ owners []Owner }

func (knownOwnerError) Error() string { return "nomor pemilik sudah terdaftar" }

type Owner struct {
	ID      int64    `json:"id"`
	Name    string   `json:"name"`
	Phone   string   `json:"phone"`
	Email   string   `json:"email"`
	Address string   `json:"address"`
	Villas  []string `json:"villas"`
}

// RequestForm adalah isian tahap 1, Permintaan pengelolaan.
type RequestForm struct {
	Source         string `json:"source"`
	RequestedOn    string `json:"requestedOn"`
	OwnerID        *int64 `json:"ownerId"`
	OwnerName      string `json:"ownerName"`
	OwnerPhone     string `json:"ownerPhone"`
	OwnerEmail     string `json:"ownerEmail"`
	OwnerAddress   string `json:"ownerAddress"`
	ManagerSame    bool   `json:"managerSame"`
	ManagerName    string `json:"managerName"`
	ManagerPhone   string `json:"managerPhone"`
	ManagerEmail   string `json:"managerEmail"`
	ManagerAddress string `json:"managerAddress"`
	Running        bool   `json:"running"` // sudah berjalan sebelum memakai sistem
	Units          []Unit `json:"units"`
}

type Stage struct {
	Stage      int        `json:"stage"`
	StartedAt  time.Time  `json:"startedAt"`
	FinishedAt *time.Time `json:"finishedAt"` // waktu input di aplikasi
	FinishedOn string     `json:"finishedOn"` // tanggal selesai sebenarnya. Kosong: belum selesai, atau belum diisi di property yang sudah berjalan
	FinishedBy string     `json:"finishedBy"`
}

type Villa struct {
	ID            int64       `json:"id"`
	Version       int         `json:"version"`
	Stage         int         `json:"stage"`
	Form          RequestForm `json:"form"`
	Stages        []Stage     `json:"stages"`
	Visit         Visit       `json:"visit"`
	Proposal      Proposal    `json:"proposal"`
	Agreement     Agreement   `json:"agreement"`
	Renewals      []Renewal   `json:"renewals"`      // perpanjangan PKS
	Absent        []string    `json:"absent"`        // yang ditandai "Belum ada"
	Tasks         []Task      `json:"tasks"`         // checklist tahap 5
	OperationalOn string      `json:"operationalOn"` // tanggal mulai operasional, tahap 6
	OwnerVillas   []string    `json:"ownerVillas"`   // villa lain milik pemilik yang sama
	UpdatedAt     time.Time   `json:"updatedAt"`
	UpdatedBy     string      `json:"updatedBy"`
}

type VillaRow struct {
	ID            int64    `json:"id"`
	RequestedOn   string   `json:"requestedOn"`
	Name          string   `json:"name"`
	OwnerName     string   `json:"ownerName"`
	Regencies     []string `json:"regencies"` // kode kabupaten semua property, tanpa pengulangan
	Stage         int      `json:"stage"`
	Kinds         string   `json:"kinds"` // jenis property, tanpa pengulangan
	Units         int      `json:"units"`
	Rooms         int      `json:"rooms"` // 0: ada villa yang jumlah kamarnya belum diisi
	OperationalOn string   `json:"operationalOn"`
}

type saveOptions struct {
	Version  int  // versi yang dilihat staf saat membuka data
	NewOwner bool // staf memastikan nomor yang sama ini orang yang berbeda
	Advance  bool // lanjut ke tahap 2

	FinishedOn string // tanggal selesai tahap 1 kalau lanjut
}

// stageOptions dipakai saat menyimpan tahap 2, 4, dan 5.
type stageOptions struct {
	Version    int      `json:"version"`
	Advance    bool     `json:"advance"`
	FinishedOn string   `json:"finishedOn"` // kosong berarti hari ini
	Absent     []string `json:"absent"`     // yang ditandai "Belum ada"
}

const dateSQL = `'YYYY-MM-DD'`

type Villas struct{ db *sql.DB }

// List mengurutkan dari permintaan terbaru. Yang tanggalnya belum diisi memakai tanggal data dibuat.
func (v *Villas) List(ctx context.Context) ([]VillaRow, error) {
	rows, err := v.db.QueryContext(ctx, `SELECT v.id, COALESCE(to_char(v.requested_on, `+dateSQL+`), ''), COALESCE(v.name, ''), COALESCE(o.name, ''),
			ARRAY(SELECT split_part(wilayah, '.', 1) || '.' || split_part(wilayah, '.', 2) AS code FROM villa_units WHERE villa_id = v.id AND wilayah LIKE '%.%' GROUP BY code ORDER BY min(pos)), s.stage,
			(SELECT COALESCE(string_agg(kind, ', ' ORDER BY pos), '') FROM (SELECT kind, min(pos) AS pos FROM villa_units WHERE villa_id = v.id AND kind IS NOT NULL GROUP BY kind) k),
			(SELECT count(*) FROM villa_units WHERE villa_id = v.id), (SELECT CASE WHEN bool_and(rooms IS NOT NULL) THEN sum(rooms) ELSE 0 END FROM villa_units WHERE villa_id = v.id),
			COALESCE(to_char(v.operational_on, `+dateSQL+`), '')
		FROM villas v
		JOIN villa_stages s ON s.villa_id = v.id AND s.finished_at IS NULL
		LEFT JOIN owners o ON o.id = v.owner_id
		ORDER BY COALESCE(v.requested_on, (v.created_at AT TIME ZONE 'Asia/Jakarta')::date) DESC, v.id DESC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	list := []VillaRow{}
	for rows.Next() {
		var r VillaRow
		if err := rows.Scan(&r.ID, &r.RequestedOn, &r.Name, &r.OwnerName, pq.Array(&r.Regencies), &r.Stage, &r.Kinds, &r.Units, &r.Rooms, &r.OperationalOn); err != nil {
			return nil, err
		}
		list = append(list, r)
	}
	return list, rows.Err()
}

func (v *Villas) Get(ctx context.Context, id int64) (Villa, error) {
	out := Villa{ID: id, Stages: []Stage{}, OwnerVillas: []string{}}
	f := &out.Form
	err := v.db.QueryRowContext(ctx, `SELECT v.version, v.updated_at, u.username,
			COALESCE(v.source, ''), COALESCE(to_char(v.requested_on, `+dateSQL+`), ''),
			v.owner_id, COALESCE(o.name, ''), COALESCE(o.phone, ''), COALESCE(o.email, ''), COALESCE(o.address, ''),
			v.manager_same, COALESCE(v.manager_name, ''), COALESCE(v.manager_phone, ''), COALESCE(v.manager_email, ''), COALESCE(v.manager_address, ''),
			COALESCE(to_char(v.operational_on, `+dateSQL+`), ''), v.running, v.absent
		FROM villas v JOIN users u ON u.id = v.updated_by LEFT JOIN owners o ON o.id = v.owner_id
		WHERE v.id = $1`, id).
		Scan(&out.Version, &out.UpdatedAt, &out.UpdatedBy, &f.Source, &f.RequestedOn,
			&f.OwnerID, &f.OwnerName, &f.OwnerPhone, &f.OwnerEmail, &f.OwnerAddress,
			&f.ManagerSame, &f.ManagerName, &f.ManagerPhone, &f.ManagerEmail, &f.ManagerAddress,
			&out.OperationalOn, &f.Running, pq.Array(&out.Absent))
	if errors.Is(err, sql.ErrNoRows) {
		return Villa{}, errNotFound
	}
	if err != nil {
		return Villa{}, err
	}

	rows, err := v.db.QueryContext(ctx, `SELECT s.stage, s.started_at, s.finished_at,
			COALESCE(to_char(COALESCE(s.finished_on, CASE WHEN NOT v.running THEN (s.finished_at AT TIME ZONE 'Asia/Jakarta')::date END), `+dateSQL+`), ''), COALESCE(u.username, '')
		FROM villa_stages s JOIN villas v ON v.id = s.villa_id LEFT JOIN users u ON u.id = s.finished_by WHERE s.villa_id = $1 ORDER BY s.id`, id)
	if err != nil {
		return Villa{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var s Stage
		if err := rows.Scan(&s.Stage, &s.StartedAt, &s.FinishedAt, &s.FinishedOn, &s.FinishedBy); err != nil {
			return Villa{}, err
		}
		if s.FinishedAt == nil {
			out.Stage = s.Stage
		}
		out.Stages = append(out.Stages, s)
	}
	if err := rows.Err(); err != nil {
		return Villa{}, err
	}
	if f.OwnerID != nil {
		if out.OwnerVillas, err = ownerVillas(ctx, v.db, *f.OwnerID, id); err != nil {
			return Villa{}, err
		}
	}
	if f.Units, err = v.getUnits(ctx, id); err != nil {
		return Villa{}, err
	}
	if out.Visit, err = v.getVisit(ctx, id); err != nil {
		return Villa{}, err
	}
	if out.Proposal, err = v.getProposal(ctx, id); err != nil {
		return Villa{}, err
	}
	if out.Agreement, err = v.getAgreement(ctx, id); err != nil {
		return Villa{}, err
	}
	if out.Renewals, err = v.getRenewals(ctx, id); err != nil {
		return Villa{}, err
	}
	out.Tasks, err = v.getTasks(ctx, id)
	return out, err
}

// FindOwners mencari pemilik dengan nomor HP yang sama.
func (v *Villas) FindOwners(ctx context.Context, phone string) ([]Owner, error) {
	phone, ok := normalizePhone(phone)
	if !ok || phone == "" {
		return []Owner{}, nil
	}
	return ownersByPhone(ctx, v.db, phone)
}

// Save menyimpan isian tahap 1. id 0 berarti villa baru.
func (v *Villas) Save(ctx context.Context, user User, id int64, f RequestForm, opt saveOptions) (int64, error) {
	if errs := f.clean(time.Now()); len(errs) > 0 {
		return 0, errs
	}
	err := inTx(ctx, v.db, func(tx *sql.Tx) error {
		if err := checkPlaces(ctx, tx, f.Units); err != nil {
			return err
		}

		stage := 1
		var oldOwner *int64
		if id != 0 {
			var err error
			if stage, oldOwner, err = lockVilla(ctx, tx, id, opt.Version); err != nil {
				return err
			}
		}
		if opt.Advance && stage != 1 {
			return errStale
		}
		if id != 0 && !f.Running {
			var waiting bool
			if err := tx.QueryRowContext(ctx, `SELECT absent <> '{}' OR EXISTS (SELECT 1 FROM renewals WHERE villa_id = $1 AND absent <> '{}')
				FROM villas WHERE id = $1`, id).Scan(&waiting); err != nil {
				return err
			}
			if waiting {
				return fieldErrors{"running": "Masih ada data yang ditandai \"Belum ada\". Lengkapi dulu sebelum diganti jadi property baru."}
			}
		}
		if opt.Advance || stage > 1 {
			if errs := f.missing(); len(errs) > 0 {
				return errs
			}
		}

		ownerID, err := saveOwner(ctx, tx, id, f, opt.NewOwner)
		if err != nil {
			return err
		}
		managerName, managerPhone, managerEmail, managerAddress := f.ManagerName, f.ManagerPhone, f.ManagerEmail, f.ManagerAddress
		if f.ManagerSame { // dibaca dari data pemilik, jadi tidak disalin
			managerName, managerPhone, managerEmail, managerAddress = "", "", "", ""
		}
		args := []any{null(unitNames(f.Units)), null(f.Source), null(f.RequestedOn), ownerID,
			f.ManagerSame, null(managerName), null(managerPhone), null(managerEmail), null(managerAddress), f.Running, user.ID}
		if id == 0 {
			if err := tx.QueryRowContext(ctx, `INSERT INTO villas (name, source, requested_on, owner_id,
					manager_same, manager_name, manager_phone, manager_email, manager_address, running, updated_by, created_by)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $11) RETURNING id`, args...).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO villa_stages (villa_id, stage, started_by) VALUES ($1, 1, $2)`, id, user.ID); err != nil {
				return err
			}
		} else if _, err := tx.ExecContext(ctx, `UPDATE villas SET name = $1, source = $2,
				requested_on = $3, owner_id = $4, manager_same = $5, manager_name = $6, manager_phone = $7, manager_email = $8,
				manager_address = $9, running = $10, updated_by = $11, updated_at = now(), version = version + 1 WHERE id = $12`, append(args, id)...); err != nil {
			return err
		}
		if err := saveUnits(ctx, tx, id, f.Units); err != nil {
			return err
		}
		// Pemilik lama yang tidak punya villa lagi tidak perlu disimpan, kecuali punya riwayat rekening.
		if oldOwner != nil && (ownerID == nil || *ownerID != *oldOwner) {
			if _, err := tx.ExecContext(ctx, `DELETE FROM owners WHERE id = $1
				AND NOT EXISTS (SELECT 1 FROM villas WHERE owner_id = $1)
				AND NOT EXISTS (SELECT 1 FROM owner_account_log WHERE owner_id = $1)`, *oldOwner); err != nil {
				return err
			}
		}
		if opt.Advance {
			return nextStage(ctx, tx, id, stage, user, opt.FinishedOn)
		}
		return nil
	})
	return id, err
}

// lockVilla mengunci satu villa dan memastikan data yang dilihat staf masih yang terbaru.
func lockVilla(ctx context.Context, tx *sql.Tx, id int64, seen int) (stage int, owner *int64, err error) {
	var version int
	err = tx.QueryRowContext(ctx, `SELECT version, owner_id FROM villas WHERE id = $1 FOR UPDATE`, id).Scan(&version, &owner)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil, errNotFound
	}
	if err != nil {
		return 0, nil, err
	}
	if version != seen {
		return 0, nil, errStale
	}
	err = tx.QueryRowContext(ctx, `SELECT stage FROM villa_stages WHERE villa_id = $1 AND finished_at IS NULL`, id).Scan(&stage)
	return stage, owner, err
}

// SaveOperational menyimpan tanggal mulai operasional. Tahap 6 tidak ditutup, karena villa terus dikelola.
func (v *Villas) SaveOperational(ctx context.Context, user User, id int64, on string, version int) error {
	on = strings.TrimSpace(on)
	if _, err := time.Parse(time.DateOnly, on); err != nil || on < "2000-01-01" || on > "2100-01-01" {
		return fieldErrors{"operationalOn": "Isi tanggal mulai operasional."}
	}
	return inTx(ctx, v.db, func(tx *sql.Tx) error {
		stage, _, err := lockVilla(ctx, tx, id, version)
		if err != nil {
			return err
		}
		if stage != 6 {
			return errStale
		}
		_, err = tx.ExecContext(ctx, `UPDATE villas SET operational_on = $2, version = version + 1, updated_at = now(), updated_by = $3 WHERE id = $1`, id, on, user.ID)
		return err
	})
}

// nextStage menutup tahap yang sedang berjalan dan membuka tahap berikutnya. on: tanggal selesainya, kosong berarti hari ini, atau belum diisi untuk property yang sudah berjalan.
func nextStage(ctx context.Context, tx *sql.Tx, id int64, stage int, user User, on string) error {
	on = strings.TrimSpace(on)
	if err := checkFinishedOn(on, time.Now()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE villa_stages SET finished_at = now(), finished_by = $2, finished_on = $3
		WHERE villa_id = $1 AND finished_at IS NULL`, id, user.ID, null(on)); err != nil {
		return err
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO villa_stages (villa_id, stage, started_by) VALUES ($1, $2, $3)`, id, stage+1, user.ID)
	return err
}

// saveOwner menyimpan data pemilik dan mengembalikan id-nya, atau nil kalau semua isiannya kosong.
func saveOwner(ctx context.Context, tx *sql.Tx, villaID int64, f RequestForm, newOwner bool) (*int64, error) {
	var old Owner
	if f.OwnerID != nil {
		err := tx.QueryRowContext(ctx, `SELECT id, COALESCE(name, ''), COALESCE(phone, ''), COALESCE(email, ''), COALESCE(address, '')
			FROM owners WHERE id = $1 FOR UPDATE`, *f.OwnerID).Scan(&old.ID, &old.Name, &old.Phone, &old.Email, &old.Address)
		if errors.Is(err, sql.ErrNoRows) {
			return nil, errStale
		}
		if err != nil {
			return nil, err
		}
	} else if f.OwnerName == "" && f.OwnerPhone == "" && f.OwnerEmail == "" && f.OwnerAddress == "" {
		return nil, nil
	}

	if f.OwnerPhone != "" && f.OwnerPhone != old.Phone && !newOwner {
		// Dua pendaftaran bersamaan dengan nomor yang sama tetap antre di sini.
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724002, hashtext($1))`, f.OwnerPhone); err != nil {
			return nil, err
		}
		owners, err := ownersByPhone(ctx, tx, f.OwnerPhone)
		if err != nil {
			return nil, err
		}
		owners = slices.DeleteFunc(owners, func(o Owner) bool { return o.ID == old.ID })
		if len(owners) > 0 {
			return nil, knownOwnerError{owners}
		}
	}

	if f.OwnerID == nil {
		var id int64
		err := tx.QueryRowContext(ctx, `INSERT INTO owners (name, phone, email, address) VALUES ($1, $2, $3, $4) RETURNING id`,
			null(f.OwnerName), null(f.OwnerPhone), null(f.OwnerEmail), null(f.OwnerAddress)).Scan(&id)
		return &id, err
	}
	if f.OwnerName == old.Name && f.OwnerPhone == old.Phone && f.OwnerEmail == old.Email && f.OwnerAddress == old.Address {
		return f.OwnerID, nil
	}
	others, err := ownerVillas(ctx, tx, old.ID, villaID)
	if err != nil {
		return nil, err
	}
	if len(others) > 0 {
		errs := fieldErrors{}
		if f.OwnerName == "" {
			errs["ownerName"] = "Tidak boleh kosong, data ini dipakai property lain."
		}
		if f.OwnerPhone == "" {
			errs["ownerPhone"] = "Tidak boleh kosong, data ini dipakai property lain."
		}
		if len(errs) > 0 {
			return nil, errs
		}
		// Form villa lain yang sedang terbuka jadi usang, supaya tidak menimpa perubahan ini.
		if _, err := tx.ExecContext(ctx, `UPDATE villas SET version = version + 1 WHERE owner_id = $1 AND id <> $2`, old.ID, villaID); err != nil {
			return nil, err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE owners SET name = $2, phone = $3, email = $4, address = $5, updated_at = now() WHERE id = $1`,
		old.ID, null(f.OwnerName), null(f.OwnerPhone), null(f.OwnerEmail), null(f.OwnerAddress))
	return f.OwnerID, err
}

type queryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func ownersByPhone(ctx context.Context, q queryer, phone string) ([]Owner, error) {
	rows, err := q.QueryContext(ctx, `SELECT id, COALESCE(name, ''), phone, COALESCE(email, ''), COALESCE(address, '') FROM owners WHERE phone = $1 ORDER BY id`, phone)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	owners := []Owner{}
	for rows.Next() {
		var o Owner
		if err := rows.Scan(&o.ID, &o.Name, &o.Phone, &o.Email, &o.Address); err != nil {
			return nil, err
		}
		owners = append(owners, o)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows.Close()
	for i := range owners {
		if owners[i].Villas, err = ownerVillas(ctx, q, owners[i].ID, 0); err != nil {
			return nil, err
		}
	}
	return owners, nil
}

// ownerVillas mengembalikan nama villa seorang pemilik, selain villa exceptID.
func ownerVillas(ctx context.Context, q queryer, ownerID, exceptID int64) ([]string, error) {
	rows, err := q.QueryContext(ctx, `SELECT COALESCE(name, 'Property tanpa nama') FROM villas WHERE owner_id = $1 AND id <> $2 ORDER BY id`, ownerID, exceptID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	names := []string{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			return nil, err
		}
		names = append(names, n)
	}
	return names, rows.Err()
}

// clean merapikan isian dan memeriksa bentuknya. Isian kosong dibiarkan.
func (f *RequestForm) clean(now time.Time) fieldErrors {
	errs := fieldErrors{}
	for key, limit := range map[string]struct {
		value *string
		max   int
	}{
		"source": {&f.Source, 50}, "requestedOn": {&f.RequestedOn, 10},
		"ownerName": {&f.OwnerName, 120}, "ownerPhone": {&f.OwnerPhone, 40}, "ownerEmail": {&f.OwnerEmail, 254}, "ownerAddress": {&f.OwnerAddress, 500},
		"managerName": {&f.ManagerName, 120}, "managerPhone": {&f.ManagerPhone, 40}, "managerEmail": {&f.ManagerEmail, 254}, "managerAddress": {&f.ManagerAddress, 500},
	} {
		*limit.value = strings.TrimSpace(*limit.value)
		if utf8.RuneCountInString(*limit.value) > limit.max || strings.ContainsRune(*limit.value, 0) {
			errs[key] = "Isian terlalu panjang atau berisi karakter yang tidak dikenal."
		}
	}
	if len(errs) > 0 {
		return errs
	}
	if f.ManagerSame {
		f.ManagerName, f.ManagerPhone, f.ManagerEmail, f.ManagerAddress = "", "", "", ""
	}
	cleanUnits(f.Units, errs)
	if unitNames(f.Units) == "" && f.OwnerName == "" {
		errs["units.0.name"] = "Isi nama property atau nama pemilik dulu, supaya datanya bisa dikenali."
	}
	if f.Source != "" && !slices.Contains(requestSources, f.Source) {
		errs["source"] = "Pilih salah satu sumber."
	}
	for key, phone := range map[string]*string{"ownerPhone": &f.OwnerPhone, "managerPhone": &f.ManagerPhone} {
		normal, ok := normalizePhone(*phone)
		if !ok {
			errs[key] = "Nomor HP belum benar. Contoh: 0812 3456 7890."
			continue
		}
		*phone = normal
	}
	for key, email := range map[string]string{"ownerEmail": f.OwnerEmail, "managerEmail": f.ManagerEmail} {
		if email == "" {
			continue
		}
		if a, err := mail.ParseAddress(email); err != nil || a.Address != email {
			errs[key] = "Alamat email belum benar."
		}
	}
	if f.RequestedOn != "" {
		if _, err := time.Parse(time.DateOnly, f.RequestedOn); err != nil || f.RequestedOn < "2000-01-01" {
			errs["requestedOn"] = "Tanggal belum benar."
		} else if f.RequestedOn > now.In(wib).Format(time.DateOnly) {
			errs["requestedOn"] = "Tanggal permintaan masuk tidak boleh setelah hari ini."
		}
	}
	return errs
}

// missing memeriksa isian wajib untuk lanjut ke tahap 2. Email dan alamat orang tidak wajib.
func (f RequestForm) missing() fieldErrors {
	errs := fieldErrors{}
	need := func(key string, ok bool) {
		if !ok {
			errs[key] = "Wajib diisi sebelum lanjut."
		}
	}
	need("source", f.Source != "")
	need("requestedOn", f.RequestedOn != "")
	need("ownerName", f.OwnerName != "")
	need("ownerPhone", f.OwnerPhone != "")
	need("managerName", f.ManagerSame || f.ManagerName != "")
	need("managerPhone", f.ManagerSame || f.ManagerPhone != "")
	missingUnits(f.Units, errs)
	return errs
}

var phonePattern = regexp.MustCompile(`^\+[1-9][0-9]{7,14}$`)

// normalizePhone menyeragamkan 0812…, 62812…, dan +62 812-… menjadi +62812…
func normalizePhone(s string) (string, bool) {
	s = strings.NewReplacer(" ", "", "-", "", ".", "", "(", "", ")", "", "\u00a0", "").Replace(strings.TrimSpace(s))
	switch {
	case s == "":
		return "", true
	case strings.HasPrefix(s, "+620"):
		s = "+62" + s[4:]
	case strings.HasPrefix(s, "+"):
	case strings.HasPrefix(s, "00"):
		s = "+" + s[2:]
	case strings.HasPrefix(s, "0"):
		s = "+62" + s[1:]
	case strings.HasPrefix(s, "62"):
		s = "+" + s
	case strings.HasPrefix(s, "8"):
		s = "+62" + s
	}
	return s, phonePattern.MatchString(s)
}

func null(s string) any {
	if s == "" {
		return nil
	}
	return s
}
