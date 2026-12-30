package database

import (
	"context"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"log"
	"path"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

var (
	migrationsMu sync.Mutex
	migratedDSNs = make(map[string]bool)
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DB wraps the pgxpool.Pool
type DB struct {
	Pool *pgxpool.Pool
	dsn  string
}

// Connect initializes the PostgreSQL connection pool and runs pending migrations
func Connect(ctx context.Context, databaseURL string) (*DB, error) {
	config, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("erreur de configuration PostgreSQL: %w", err)
	}

	// Performance et stabilité BPF
	config.MaxConns = 25
	config.MinConns = 5
	config.MaxConnLifetime = 1 * time.Hour
	config.MaxConnIdleTime = 30 * time.Minute

	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		return nil, fmt.Errorf("impossible de créer le pool de connexions PostgreSQL: %w", err)
	}

	// Test ping
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := pool.Ping(pingCtx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("impossible de joindre le serveur PostgreSQL: %w", err)
	}

	db := &DB{Pool: pool, dsn: databaseURL}

	// Exécution des migrations SQL (une seule fois par processus et par DSN)
	if err := db.RunMigrations(ctx); err != nil {
		pool.Close()
		return nil, fmt.Errorf("échec de l'application des migrations: %w", err)
	}

	log.Println("[PostgreSQL] Connexion établie et schéma vérifié avec succès.")
	return db, nil
}

const migrationAdvisoryLockID int64 = 748291035619 // Clé fixe PostgreSQL pour sérialiser RunMigrations inter-processus

// RunMigrations applies embedded migration files
func (db *DB) RunMigrations(ctx context.Context) error {
	migrationsMu.Lock()
	defer migrationsMu.Unlock()
	if db.dsn != "" && migratedDSNs[db.dsn] {
		return nil
	}

	// Verrou consultatif PostgreSQL sur une connexion dédiée pour empêcher deux processus
	// (ex. packages de tests CI en parallèle sur une base vierge) d'exécuter les DDL simultanément.
	lockConn, err := db.Pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("acquisition de connexion pour verrou de migration impossible: %w", err)
	}
	defer lockConn.Release()
	if _, err := lockConn.Exec(ctx, "SELECT pg_advisory_lock($1)", migrationAdvisoryLockID); err != nil {
		return fmt.Errorf("acquisition du verrou de migration PostgreSQL impossible: %w", err)
	}
	defer func() {
		_, _ = lockConn.Exec(context.Background(), "SELECT pg_advisory_unlock($1)", migrationAdvisoryLockID)
	}()
	if _, err := db.Pool.Exec(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			filename TEXT PRIMARY KEY,
			sha256 TEXT NOT NULL,
			applied_at TIMESTAMPTZ NOT NULL DEFAULT NOW()
		)
	`); err != nil {
		return fmt.Errorf("initialisation de schema_migrations impossible: %w", err)
	}

	applied := make(map[string]string)
	rows, err := db.Pool.Query(ctx, `SELECT filename, sha256 FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("lecture de schema_migrations impossible: %w", err)
	}
	for rows.Next() {
		var fn, sum string
		if err := rows.Scan(&fn, &sum); err != nil {
			rows.Close()
			return fmt.Errorf("scan schema_migrations impossible: %w", err)
		}
		applied[fn] = sum
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return fmt.Errorf("itération schema_migrations impossible: %w", err)
	}
	rows.Close()

	entries, err := migrationFS.ReadDir("migrations")
	if err != nil {
		return fmt.Errorf("lecture du répertoire migrations impossible: %w", err)
	}
	migrationFiles := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".sql") {
			continue
		}
		migrationFiles = append(migrationFiles, path.Join("migrations", entry.Name()))
	}
	sort.Strings(migrationFiles)

	for _, file := range migrationFiles {
		sqlContent, err := migrationFS.ReadFile(file)
		if err != nil {
			return fmt.Errorf("lecture du fichier de migration %s impossible: %w", file, err)
		}
		sumBytes := sha256.Sum256(sqlContent)
		sumHex := hex.EncodeToString(sumBytes[:])
		if prevSum, ok := applied[file]; ok && prevSum == sumHex {
			continue
		}

		_, err = db.Pool.Exec(ctx, string(sqlContent))
		if err != nil {
			return fmt.Errorf("exécution de la migration %s échouée: %w", file, err)
		}
		if _, err := db.Pool.Exec(ctx, `
			INSERT INTO schema_migrations (filename, sha256, applied_at)
			VALUES ($1, $2, NOW())
			ON CONFLICT (filename) DO UPDATE SET sha256 = EXCLUDED.sha256, applied_at = NOW()
		`, file, sumHex); err != nil {
			return fmt.Errorf("enregistrement de la migration %s dans schema_migrations échoué: %w", file, err)
		}
		log.Printf("[Migration] %s appliquée avec succès.", file)
	}

	if db.dsn != "" {
		migratedDSNs[db.dsn] = true
	}
	return nil
}

// Close closes the connection pool
func (db *DB) Close() {
	if db.Pool != nil {
		db.Pool.Close()
	}
}
