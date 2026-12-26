package main

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
)

// fileStore menyimpan foto dan PDF. Nama filenya acak dan isinya tidak pernah berubah. File yang tidak ada dijawab os.ErrNotExist.
type fileStore interface {
	put(ctx context.Context, name string, data []byte, contentType string) error
	get(ctx context.Context, name string) (content io.ReadSeekCloser, modified time.Time, err error)
	remove(ctx context.Context, name string) error // file yang sudah tidak ada bukan kesalahan
}

// dirStore adalah folder di komputer ini, dipakai di Mac.
type dirStore string

func (d dirStore) put(_ context.Context, name string, data []byte, _ string) error {
	full := filepath.Join(string(d), name)
	if err := os.WriteFile(full, data, 0o600); err != nil {
		os.Remove(full)
		return err
	}
	return nil
}

func (d dirStore) get(_ context.Context, name string) (io.ReadSeekCloser, time.Time, error) {
	file, err := os.Open(filepath.Join(string(d), name))
	if err != nil {
		return nil, time.Time{}, err
	}
	info, err := file.Stat()
	if err != nil {
		file.Close()
		return nil, time.Time{}, err
	}
	return file, info.ModTime(), nil
}

func (d dirStore) remove(_ context.Context, name string) error {
	if err := os.Remove(filepath.Join(string(d), name)); !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// bucketStore adalah penyimpanan online yang memakai bahasa S3, misalnya Neon Object Storage. Alamatnya selalu {endpoint}/{bucket}/{nama}.
type bucketStore struct {
	endpoint, bucket, region, key, secret string
	client                                *http.Client
}

// openBucket membaca pengaturan dari variabel lingkungan, dengan nama yang sama seperti yang diberikan Neon.
func openBucket(bucket string) (*bucketStore, error) {
	b := &bucketStore{endpoint: strings.TrimRight(os.Getenv("AWS_ENDPOINT_URL_S3"), "/"), bucket: bucket, region: os.Getenv("AWS_REGION"),
		key: os.Getenv("AWS_ACCESS_KEY_ID"), secret: os.Getenv("AWS_SECRET_ACCESS_KEY"), client: &http.Client{Timeout: 2 * time.Minute}}
	for name, value := range map[string]string{"AWS_ENDPOINT_URL_S3": b.endpoint, "AWS_REGION": b.region, "AWS_ACCESS_KEY_ID": b.key, "AWS_SECRET_ACCESS_KEY": b.secret} {
		if value == "" {
			return nil, fmt.Errorf("%s belum diisi, padahal FOTO_BUCKET dipakai", name)
		}
	}
	if u, err := url.Parse(b.endpoint); err != nil || u.Host == "" {
		return nil, errors.New("AWS_ENDPOINT_URL_S3 harus berupa alamat lengkap, diawali https://")
	}
	return b, nil
}

func (b *bucketStore) send(ctx context.Context, method, name string, data []byte, contentType string) (*http.Response, error) {
	r, err := http.NewRequestWithContext(ctx, method, b.endpoint+"/"+b.bucket+"/"+name, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if contentType != "" {
		r.Header.Set("Content-Type", contentType)
	}
	b.sign(r, data, time.Now())
	res, err := b.client.Do(r)
	if err != nil {
		return nil, err
	}
	if res.StatusCode == http.StatusNotFound {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 2000))
		res.Body.Close()
		if bytes.Contains(message, []byte("NoSuchBucket")) {
			return nil, fmt.Errorf("bucket %s tidak ada", b.bucket)
		}
		return nil, os.ErrNotExist
	}
	if res.StatusCode >= 300 {
		message, _ := io.ReadAll(io.LimitReader(res.Body, 500))
		res.Body.Close()
		return nil, fmt.Errorf("penyimpanan file menjawab %s: %s", res.Status, message)
	}
	return res, nil
}

// sign menandatangani permintaan dengan AWS Signature Version 4. Semua header yang sudah terpasang ikut ditandatangani.
func (b *bucketStore) sign(r *http.Request, data []byte, now time.Time) {
	hash := func(data []byte) string { sum := sha256.Sum256(data); return hex.EncodeToString(sum[:]) }
	mac := func(key []byte, text string) []byte {
		h := hmac.New(sha256.New, key)
		h.Write([]byte(text))
		return h.Sum(nil)
	}
	at := now.UTC().Format("20060102T150405Z")
	body := hash(data)
	r.Header.Set("X-Amz-Date", at)
	r.Header.Set("X-Amz-Content-Sha256", body)

	lines := map[string]string{"host": r.URL.Host}
	names := []string{"host"}
	for name, values := range r.Header {
		name = strings.ToLower(name)
		lines[name] = strings.TrimSpace(strings.Join(values, ","))
		names = append(names, name)
	}
	slices.Sort(names)
	var headers strings.Builder
	for _, name := range names {
		headers.WriteString(name + ":" + lines[name] + "\n")
	}
	signed := strings.Join(names, ";")
	request := strings.Join([]string{r.Method, r.URL.EscapedPath(), "", headers.String(), signed, body}, "\n")
	scope := at[:8] + "/" + b.region + "/s3/aws4_request"
	key := mac(mac(mac(mac([]byte("AWS4"+b.secret), at[:8]), b.region), "s3"), "aws4_request")
	signature := hex.EncodeToString(mac(key, "AWS4-HMAC-SHA256\n"+at+"\n"+scope+"\n"+hash([]byte(request))))
	r.Header.Set("Authorization", "AWS4-HMAC-SHA256 Credential="+b.key+"/"+scope+",SignedHeaders="+signed+",Signature="+signature)
}

func (b *bucketStore) put(ctx context.Context, name string, data []byte, contentType string) error {
	res, err := b.send(ctx, http.MethodPut, name, data, contentType)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("bucket %s tidak ada", b.bucket)
		}
		return err
	}
	return res.Body.Close()
}

type memoryFile struct{ *bytes.Reader }

func (memoryFile) Close() error { return nil }

// get membaca seluruh file ke memori. Ukurannya paling besar 20 MB.
func (b *bucketStore) get(ctx context.Context, name string) (io.ReadSeekCloser, time.Time, error) {
	res, err := b.send(ctx, http.MethodGet, name, nil, "")
	if err != nil {
		return nil, time.Time{}, err
	}
	defer res.Body.Close()
	data, err := io.ReadAll(io.LimitReader(res.Body, maxPDFBytes+1))
	if err != nil {
		return nil, time.Time{}, err
	}
	modified, _ := http.ParseTime(res.Header.Get("Last-Modified"))
	return memoryFile{bytes.NewReader(data)}, modified, nil
}

func (b *bucketStore) remove(ctx context.Context, name string) error {
	res, err := b.send(ctx, http.MethodDelete, name, nil, "")
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	return res.Body.Close()
}

func removeFiles(ctx context.Context, files fileStore, names []string) error {
	for _, name := range names {
		if err := files.remove(ctx, name); err != nil {
			return err
		}
	}
	return nil
}

// copyFiles menyalin semua foto dan PDF dari folder ke bucket. Yang sudah ada ditimpa dengan isi yang sama, jadi aman diulang.
func copyFiles(ctx context.Context, dir string, to fileStore) error {
	list, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	done := 0
	for _, f := range list {
		contentType := map[string]string{".jpg": "image/jpeg", ".pdf": "application/pdf"}[filepath.Ext(f.Name())]
		if f.IsDir() || contentType == "" {
			continue
		}
		data, err := os.ReadFile(filepath.Join(dir, f.Name()))
		if err == nil {
			err = to.put(ctx, f.Name(), data, contentType)
		}
		if err != nil {
			return fmt.Errorf("%s: %w (%d file sudah tersalin, perintah ini aman diulang)", f.Name(), err, done)
		}
		done++
		fmt.Printf("\r%d file tersalin", done)
	}
	fmt.Println("\nSelesai. File di komputer ini tidak diubah.")
	return nil
}
