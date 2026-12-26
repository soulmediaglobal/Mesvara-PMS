package main

import (
	"archive/zip"
	"bytes"
	_ "embed"
	"encoding/xml"
	"errors"
	"io"
	"math"
	"net/http"
	"path"
	"regexp"
	"strconv"
	"strings"
)

// Format Excel untuk daftar kebutuhan. Judul kolomnya harus sama dengan excelColumns.
//
//go:embed templates/format-kebutuhan-modal-awal.xlsx
var itemTemplate []byte

var (
	excelColumns = []string{"nama barang atau biaya", "jumlah", "harga satuan (rp)", "status", "catatan"}
	excelStatus  = map[string]string{"sudah ada": statusHave, "owner beli sendiri": statusOwner, "kita belikan": statusManager}

	errNotExcel  = errors.New("File ini tidak bisa dibaca. Pakai file .xlsx dari tombol Unduh format Excel.")
	errNotFormat = errors.New("Judul kolomnya berbeda. Pakai format dari tombol Unduh format Excel, dan jangan ubah judul kolomnya.")
	errNoRows    = errors.New("Belum ada baris yang diisi di file ini.")
	errManyRows  = errors.New("Barisnya terlalu banyak. Maksimal 500 baris.")
)

type excelItem struct {
	Item
	Row      int      `json:"row"`
	Problems []string `json:"problems"`
}

func (s *server) itemFormat(w http.ResponseWriter, r *http.Request, _ User) {
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="format-kebutuhan-modal-awal.xlsx"`)
	w.Header().Set("Cache-Control", "no-cache")
	w.Write(itemTemplate)
}

// readItems hanya membaca isi Excel untuk dicek staf. Belum ada yang disimpan.
func (s *server) readItems(w http.ResponseWriter, r *http.Request, _ User) {
	data, err := io.ReadAll(http.MaxBytesReader(w, r.Body, 5<<20))
	if err != nil {
		writeJSON(w, http.StatusRequestEntityTooLarge, map[string]string{"error": "File terlalu besar. Maksimal 5 MB."})
		return
	}
	items, err := parseItems(data)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]string{"error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func parseItems(data []byte) ([]excelItem, error) {
	rows, err := readSheet(data, "Kebutuhan")
	if err != nil {
		return nil, err
	}
	header := -1
	for n, row := range rows {
		if n > 10 {
			break
		}
		if strings.EqualFold(row.cell(0).text, excelColumns[0]) {
			header = n
			break
		}
	}
	if header < 0 {
		return nil, errNotFormat
	}
	for c, name := range excelColumns {
		if !strings.EqualFold(rows[header].cell(c).text, name) {
			return nil, errNotFormat
		}
	}

	items := []excelItem{}
	for _, row := range rows[header+1:] {
		it := excelItem{Row: row.number, Problems: []string{}}
		it.Name, it.Note = row.cell(0).text, row.cell(4).text
		number := func(c int, limit int64, problem string) *int64 {
			if row.cell(c).text == "" {
				return nil
			}
			if n, ok := row.cell(c).whole(); ok && n >= 1 && n <= limit {
				return &n
			}
			it.Problems = append(it.Problems, problem)
			return nil
		}
		it.Qty = number(1, maxQty, `Jumlah "`+row.cell(1).text+`" tidak terbaca`)
		it.Price = number(2, maxCost, `Harga "`+row.cell(2).text+`" tidak terbaca`)
		if status := row.cell(3).text; status != "" {
			it.Status = excelStatus[strings.ToLower(status)]
			if it.Status == "" {
				it.Problems = append(it.Problems, `Status "`+status+`" tidak dikenal`)
			}
		}
		if it.empty() && len(it.Problems) == 0 {
			continue
		}
		if it.Status == statusHave {
			it.Price = nil
		}
		if len(it.Problems) == 0 {
			blank := []string{}
			if it.Name == "" {
				blank = append(blank, "nama")
			}
			if it.Qty == nil {
				blank = append(blank, "jumlah")
			}
			if it.Price == nil && it.Status != statusHave {
				blank = append(blank, "harga")
			}
			if it.Status == "" {
				blank = append(blank, "status")
			}
			if len(blank) > 0 {
				it.Problems = append(it.Problems, "Belum ada "+strings.Join(blank, ", "))
			}
		}
		items = append(items, it)
		if len(items) > maxItems {
			return nil, errManyRows
		}
	}
	if len(items) == 0 {
		return nil, errNoRows
	}
	return items, nil
}

type sheetCell struct {
	text   string
	number bool // disimpan Excel sebagai angka, jadi titiknya adalah desimal
}

type sheetRow struct {
	number int
	cells  map[int]sheetCell
}

func (r sheetRow) cell(c int) sheetCell { return r.cells[c] }

var (
	dotThousands   = regexp.MustCompile(`^\d{1,3}(\.\d{3})+(,\d+)?$`)
	commaThousands = regexp.MustCompile(`^\d{1,3}(,\d{3})+(\.\d+)?$`)
)

// whole membaca angka bulat. Teks seperti "Rp 1.500.000" juga dimengerti.
func (c sheetCell) whole() (int64, bool) {
	s := c.text
	if !c.number {
		s = strings.TrimSpace(strings.TrimPrefix(strings.TrimPrefix(strings.ToLower(s), "rp"), "."))
		s = strings.TrimSuffix(strings.ReplaceAll(s, " ", ""), ",-")
		switch {
		case dotThousands.MatchString(s):
			s = strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
		case commaThousands.MatchString(s):
			s = strings.ReplaceAll(s, ",", "")
		}
	}
	f, err := strconv.ParseFloat(s, 64)
	if err != nil || math.IsNaN(f) || math.Abs(f) > 1e15 || math.Abs(f-math.Round(f)) > 1e-6 {
		return 0, false
	}
	return int64(math.Round(f)), true
}

// readSheet membaca satu sheet dari file .xlsx: sheet bernama name, atau sheet pertama kalau tidak ada.
func readSheet(data []byte, name string) ([]sheetRow, error) {
	archive, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return nil, errNotExcel
	}
	load := func(file string, into any) error {
		for _, f := range archive.File {
			if strings.TrimPrefix(f.Name, "/") != file {
				continue
			}
			r, err := f.Open()
			if err != nil {
				return errNotExcel
			}
			defer r.Close()
			// Dibatasi supaya file kecil yang mengembang jadi raksasa tidak menghabiskan memori.
			if err := xml.NewDecoder(io.LimitReader(r, 30<<20)).Decode(into); err != nil {
				return errNotExcel
			}
			return nil
		}
		return errNotExcel
	}

	var book struct {
		Sheets []struct {
			Name string     `xml:"name,attr"`
			Attr []xml.Attr `xml:",any,attr"`
		} `xml:"sheets>sheet"`
	}
	var rels struct {
		List []struct {
			ID     string `xml:"Id,attr"`
			Target string `xml:"Target,attr"`
		} `xml:"Relationship"`
	}
	if err := load("xl/workbook.xml", &book); err != nil {
		return nil, err
	}
	if err := load("xl/_rels/workbook.xml.rels", &rels); err != nil {
		return nil, err
	}
	if len(book.Sheets) == 0 {
		return nil, errNotExcel
	}
	sheet := book.Sheets[0]
	for _, s := range book.Sheets {
		if strings.EqualFold(strings.TrimSpace(s.Name), name) {
			sheet = s
			break
		}
	}
	file := ""
	for _, a := range sheet.Attr {
		if a.Name.Local != "id" {
			continue
		}
		for _, r := range rels.List {
			if r.ID == a.Value {
				if strings.HasPrefix(r.Target, "/") {
					file = strings.TrimPrefix(r.Target, "/")
				} else {
					file = path.Join("xl", r.Target)
				}
			}
		}
	}

	type richText struct {
		T    string `xml:"t"`
		Runs []struct {
			T string `xml:"t"`
		} `xml:"r"`
	}
	join := func(t richText) string {
		s := t.T
		for _, r := range t.Runs {
			s += r.T
		}
		return s
	}
	var shared struct {
		Items []richText `xml:"si"`
	}
	for _, f := range archive.File { // tidak semua file punya daftar teks bersama
		if strings.TrimPrefix(f.Name, "/") == "xl/sharedStrings.xml" {
			if err := load("xl/sharedStrings.xml", &shared); err != nil {
				return nil, err
			}
		}
	}
	var grid struct {
		Rows []struct {
			R     int `xml:"r,attr"`
			Cells []struct {
				Ref    string   `xml:"r,attr"`
				Type   string   `xml:"t,attr"`
				Value  string   `xml:"v"`
				Inline richText `xml:"is"`
			} `xml:"c"`
		} `xml:"sheetData>row"`
	}
	if err := load(file, &grid); err != nil {
		return nil, err
	}

	rows := []sheetRow{}
	last := 0
	for _, r := range grid.Rows {
		if r.R == 0 {
			r.R = last + 1
		}
		last = r.R
		row := sheetRow{number: r.R, cells: map[int]sheetCell{}}
		next := 0
		for _, c := range r.Cells {
			col := next
			if c.Ref != "" {
				col = columnOf(c.Ref)
			}
			next = col + 1
			cell := sheetCell{text: c.Value}
			switch c.Type {
			case "s":
				n, err := strconv.Atoi(c.Value)
				if err != nil || n < 0 || n >= len(shared.Items) {
					return nil, errNotExcel
				}
				cell.text = join(shared.Items[n])
			case "inlineStr":
				cell.text = join(c.Inline)
			case "", "n":
				cell.number = true
			}
			cell.text = strings.TrimSpace(strings.ReplaceAll(cell.text, "\u00a0", " "))
			row.cells[col] = cell
		}
		rows = append(rows, row)
	}
	return rows, nil
}

// columnOf mengubah "C12" menjadi 2.
func columnOf(ref string) int {
	n := 0
	for _, r := range ref {
		if r < 'A' || r > 'Z' || n > 20000 {
			break
		}
		n = n*26 + int(r-'A') + 1
	}
	return n - 1
}
