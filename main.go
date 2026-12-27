// PMS Mesvara.
//
//	mesvara-pms                  menyalakan aplikasi
//	mesvara-pms password [akun]  mengatur ulang password (bawaan: r00t)
//	mesvara-pms salin-foto       menyalin folder foto ke penyimpanan online
package main

import (
	"bufio"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

const superAdmin = "r00t"

func main() {
	log.SetFlags(log.Ldate | log.Ltime)
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "\nGagal:", err)
		os.Exit(1)
	}
}

func run() error {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// ONLINE diisi oleh Dockerfile: aplikasi jalan di server, bukan di Mac.
	online := env("ONLINE", "false") == "true"
	photoDir := env("FOTO_DIR", "data/foto")
	var files fileStore = dirStore(photoDir)
	if bucket := os.Getenv("FOTO_BUCKET"); bucket != "" {
		b, err := openBucket(bucket)
		if err != nil {
			return err
		}
		files = b
	} else if online {
		return errors.New("FOTO_BUCKET belum diisi. Tanpa itu semua foto hilang setiap kali server dinyalakan ulang")
	}
	if len(os.Args) > 1 && os.Args[1] == "salin-foto" {
		if _, ok := files.(*bucketStore); !ok {
			return errors.New("isi FOTO_BUCKET dan kunci penyimpanannya dulu")
		}
		return copyFiles(ctx, photoDir, files)
	}

	dbURL := env("DATABASE_URL", "postgres://localhost:5432/mesvara_pms?sslmode=disable&connect_timeout=5")
	if online {
		if os.Getenv("DATABASE_URL") == "" {
			return errors.New("DATABASE_URL belum diisi")
		}
		dbURL = directURL(dbURL)
	}
	db, err := openDB(ctx, dbURL)
	if errors.Is(err, syscall.ECONNREFUSED) {
		return errors.New("PostgreSQL belum menyala. Nyalakan dengan: brew services run postgresql@18")
	}
	if err != nil {
		return err
	}
	defer db.Close()
	auth := newAuth(db)

	if len(os.Args) > 1 {
		if os.Args[1] != "password" {
			return fmt.Errorf("perintah %q tidak dikenal", os.Args[1])
		}
		account := superAdmin
		if len(os.Args) > 2 {
			account = os.Args[2]
		}
		return askPassword(ctx, auth, account)
	}

	ready, err := auth.HasPassword(ctx, superAdmin)
	if err != nil {
		return err
	}
	if !ready && online {
		return errors.New("password r00t belum ada di database ini. Pindahkan database dari Mac dulu")
	}
	if !ready {
		if err := askPassword(ctx, auth, superAdmin); err != nil {
			return err
		}
	}
	if err := auth.Cleanup(ctx); err != nil {
		return err
	}

	if _, local := files.(dirStore); local {
		if err := os.MkdirAll(photoDir, 0o700); err != nil {
			return fmt.Errorf("folder foto tidak bisa dibuat: %w", err)
		}
	}
	for _, clean := range []func(context.Context, *sql.DB, fileStore) error{cleanupPhotos, cleanupCandidateFiles} {
		if err := clean(ctx, db, files); err != nil {
			if !online {
				return err
			}
			log.Printf("file lama belum terhapus: %v", err) // penyimpanan yang terganggu sebentar tidak boleh menahan aplikasi
		}
	}

	var secret *vault
	if key := os.Getenv("SECRET_KEY"); key != "" || !online {
		if secret, err = openVault(key, "data/kunci-rahasia.txt"); err != nil {
			return err
		}
	} else {
		log.Print("SECRET_KEY belum diisi, jadi password akun social media belum bisa disimpan atau dibuka")
	}

	addr := env("ADDR", "127.0.0.1:3100")
	if online {
		addr = env("ADDR", ":"+env("PORT", "8080"))
	}
	ips := newIPFinder(db, "https://ipwho.is/")
	go ips.run(ctx)
	srv := &http.Server{
		Addr:              addr,
		Handler:           (&server{auth: auth, secureCookie: env("COOKIE_SECURE", strconv.FormatBool(online)) == "true", files: files, secret: secret, behindProxy: online, ips: ips}).handler(),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       2 * time.Minute, // cukup untuk PDF 20 MB lewat internet yang lambat
		IdleTimeout:       2 * time.Minute,
	}
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		srv.Shutdown(shutdown)
	}()
	fmt.Printf("\nPMS Mesvara menyala: http://%s\nMatikan dengan Ctrl + C.\n\n", strings.Replace(addr, "127.0.0.1", "localhost", 1))
	if err := srv.ListenAndServe(); !errors.Is(err, http.ErrServerClosed) {
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("alamat %s sedang dipakai aplikasi lain", addr)
		}
		return err
	}
	return nil
}

func askPassword(ctx context.Context, auth *Auth, account string) error {
	fmt.Printf("\nBuat password untuk %s, minimal %d karakter. Ketikannya tidak akan terlihat.\n", account, minPassword)
	defer stty("echo")
	stopWatch := context.AfterFunc(ctx, func() { // Ctrl + C saat mengetik
		stty("echo")
		fmt.Println()
		os.Exit(130)
	})
	defer stopWatch()
	in := bufio.NewReader(os.Stdin)
	read := func(label string) (string, error) {
		fmt.Print(label)
		hidden := stty("-echo") == nil
		line, err := in.ReadString('\n')
		if hidden {
			stty("echo")
			fmt.Println()
		}
		return strings.TrimRight(line, "\r\n"), err
	}
	for {
		first, err := read("Password         : ")
		if err != nil {
			return err
		}
		second, err := read("Ketik sekali lagi: ")
		if err != nil {
			return err
		}
		if first != second {
			fmt.Println("Belum sama, coba lagi.")
			continue
		}
		if err := auth.SetPassword(ctx, account, first); err != nil {
			fmt.Println("Belum bisa:", err)
			continue
		}
		fmt.Println("Password tersimpan.")
		return nil
	}
}

// stty menyembunyikan atau menampilkan ketikan. Gagal kalau bukan di Terminal.
func stty(mode string) error {
	cmd := exec.Command("stty", mode)
	cmd.Stdin = os.Stdin
	return cmd.Run()
}

func env(name, fallback string) string {
	if v := os.Getenv(name); v != "" {
		return v
	}
	return fallback
}

// directURL merapikan alamat database Neon. Alamat "-pooler" tidak cocok dengan cara lib/pq menyiapkan query,
// dan channel_binding tidak dikenal lib/pq. Koneksinya tetap terenkripsi lewat sslmode.
func directURL(s string) string {
	u, err := url.Parse(s)
	if err != nil {
		return s
	}
	u.Host = strings.Replace(u.Host, "-pooler.", ".", 1)
	q := u.Query()
	q.Del("channel_binding")
	u.RawQuery = q.Encode()
	return u.String()
}
