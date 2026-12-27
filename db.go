package main

import (
	"context"
	"database/sql"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"time"

	"github.com/lib/pq"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

func openDB(ctx context.Context, url string) (*sql.DB, error) {
	cfg, err := pq.NewConfig(url)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL tidak valid: %w", err)
	}
	if err := ensureDatabase(ctx, cfg); err != nil {
		return nil, err
	}
	connector, err := pq.NewConnectorConfig(cfg)
	if err != nil {
		return nil, err
	}
	db := sql.OpenDB(connector)
	db.SetMaxOpenConns(20)
	db.SetConnMaxIdleTime(2 * time.Minute) // database online tertidur setelah sepi, jadi koneksi lama tidak dipakai lagi
	if err := migrate(ctx, db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// ensureDatabase membuat database aplikasi kalau belum ada.
func ensureDatabase(ctx context.Context, cfg pq.Config) error {
	ping := func(cfg pq.Config, then string) error {
		connector, err := pq.NewConnectorConfig(cfg)
		if err != nil {
			return err
		}
		db := sql.OpenDB(connector)
		defer db.Close()
		_, err = db.ExecContext(ctx, then)
		return err
	}
	err := ping(cfg, "SELECT 1")
	var pgErr *pq.Error
	if !errors.As(err, &pgErr) || pgErr.Code != "3D000" { // database tidak ada
		return err
	}
	admin := cfg
	admin.Database = "postgres"
	return ping(admin, "CREATE DATABASE "+pq.QuoteIdentifier(cfg.Database))
}

func migrate(ctx context.Context, db *sql.DB) error {
	files, err := fs.Glob(migrationFiles, "migrations/*.sql")
	if err != nil {
		return err
	}
	return inTx(ctx, db, func(tx *sql.Tx) error {
		if _, err := tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(724001)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
			name TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
			return err
		}
		for _, file := range files {
			res, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (name) VALUES ($1) ON CONFLICT DO NOTHING`, path.Base(file))
			if err != nil {
				return err
			}
			if n, _ := res.RowsAffected(); n == 0 {
				continue
			}
			script, err := migrationFiles.ReadFile(file)
			if err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, string(script)); err != nil {
				return fmt.Errorf("%s: %w", file, err)
			}
		}
		return nil
	})
}

// inTx menjalankan satu penyimpanan. Kalau berasal dari permintaan pengguna, perubahannya ikut dicatat ke Log Aktivitas.
func inTx(ctx context.Context, db *sql.DB, fn func(*sql.Tx) error) error {
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	a, _ := ctx.Value(auditKey{}).(*audit)
	if a != nil {
		if _, err := tx.ExecContext(ctx, `SELECT set_config('app.audit', 'on', TRUE)`); err != nil {
			return err
		}
	}
	if err := fn(tx); err != nil {
		return err
	}
	if a != nil {
		if err := auditTx(ctx, tx, a); err != nil {
			return err
		}
	}
	return tx.Commit()
}
