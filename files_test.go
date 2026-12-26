package main

import (
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// Contoh resmi dari dokumentasi AWS Signature Version 4, supaya tanda tangannya pasti diterima.
func TestTandaTanganS3(t *testing.T) {
	b := bucketStore{region: "us-east-1", key: "AKIAIOSFODNN7EXAMPLE", secret: "wJalrXUtnFEMI/K7MDENG/bPxRfiCYEXAMPLEKEY"}
	r := httptest.NewRequest("GET", "https://examplebucket.s3.amazonaws.com/test.txt", nil)
	r.Header = http.Header{"Range": {"bytes=0-9"}}
	b.sign(r, nil, time.Date(2013, 5, 24, 0, 0, 0, 0, time.UTC))
	if got := r.Header.Get("Authorization"); !strings.HasSuffix(got, "Signature=f0e8bdb87c964420e857bd35b5d6ed310bd44f0170aba48dd91039c6036bdb41") {
		t.Error(got)
	}
}

func TestPenyimpananFile(t *testing.T) {
	saved := map[string]string{}
	fail := false
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if fail || !strings.HasPrefix(r.Header.Get("Authorization"), "AWS4-HMAC-SHA256 Credential=kunci/") {
			http.Error(w, "AccessDenied", 403)
			return
		}
		data, ok := saved[r.URL.Path]
		switch {
		case r.Method == "PUT":
			body, _ := io.ReadAll(r.Body)
			saved[r.URL.Path] = r.Header.Get("Content-Type") + "|" + string(body)
		case r.Method == "DELETE":
			delete(saved, r.URL.Path)
			w.WriteHeader(204)
		case !ok:
			http.Error(w, "NoSuchKey", 404)
		default:
			_, body, _ := strings.Cut(data, "|")
			w.Write([]byte(body))
		}
	}))
	defer s.Close()
	if _, err := openBucket("foto"); err == nil {
		t.Error("pengaturan kosong harus ditolak")
	}
	for key, value := range map[string]string{"AWS_ENDPOINT_URL_S3": s.URL + "/", "AWS_REGION": "ap-southeast-1", "AWS_ACCESS_KEY_ID": "kunci", "AWS_SECRET_ACCESS_KEY": "rahasia"} {
		t.Setenv(key, value)
	}
	bucket, err := openBucket("foto")
	if err != nil {
		t.Fatal(err)
	}
	for name, files := range map[string]fileStore{"folder": dirStore(t.TempDir()), "bucket": bucket} {
		if err := files.put(t.Context(), "a.jpg", []byte("isi foto"), "image/jpeg"); err != nil {
			t.Fatal(name, err)
		}
		file, _, err := files.get(t.Context(), "a.jpg")
		if err != nil {
			t.Fatal(name, err)
		}
		if data, _ := io.ReadAll(file); string(data) != "isi foto" {
			t.Errorf("%s: %q", name, data)
		}
		file.Close()
		if err := removeFiles(t.Context(), files, []string{"a.jpg", "a.jpg"}); err != nil {
			t.Error(name, err)
		}
		if _, _, err := files.get(t.Context(), "a.jpg"); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s: %v", name, err)
		}
	}

	dir := t.TempDir()
	for _, name := range []string{"b.jpg", "c.pdf", ".DS_Store"} {
		os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600)
	}
	if err := copyFiles(t.Context(), dir, bucket); err != nil {
		t.Fatal(err)
	}
	if len(saved) != 2 || saved["/foto/c.pdf"] != "application/pdf|c.pdf" {
		t.Errorf("tersalin: %v", saved)
	}
	fail = true
	if _, _, err := bucket.get(t.Context(), "b.jpg"); err == nil || errors.Is(err, os.ErrNotExist) {
		t.Errorf("gangguan tidak boleh dianggap file hilang: %v", err)
	}
}

func TestAlamatNeon(t *testing.T) {
	got := directURL("postgresql://u:p%40ss@ep-a-1-pooler.ap-southeast-1.aws.neon.tech/neondb?sslmode=require&channel_binding=require")
	if got != "postgresql://u:p%40ss@ep-a-1.ap-southeast-1.aws.neon.tech/neondb?sslmode=require" {
		t.Error(got)
	}
}
