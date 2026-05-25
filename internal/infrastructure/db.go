package infrastructure

import (
	"database/sql"
	"fmt"
	"os"

	"github.com/Masterminds/squirrel"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// DbConn wraps the database connection, the squirrel query builder with correct placeholder formatting, and the DB type.
type DbConn struct {
	DB      *sql.DB
	Builder squirrel.StatementBuilderType
	Type    string // "postgres" or "sqlite"
}

// InitDB initializes a database connection.
// It detects the database type ("postgres" or "sqlite") via the DB_TYPE env var,
// defaulting to "postgres" if POSTGRES_URL is set, otherwise "sqlite".
func InitDB(defaultDBName string, defaultSQLiteFile string) (*DbConn, error) {
	dbType := os.Getenv("DB_TYPE")
	if dbType == "" {
		if os.Getenv("POSTGRES_URL") != "" || os.Getenv("POSTGRES_HOST") != "" {
			dbType = "postgres"
		} else {
			dbType = "sqlite"
		}
	}

	var db *sql.DB
	var err error
	var builder squirrel.StatementBuilderType

	if dbType == "postgres" {
		connStr := os.Getenv("POSTGRES_URL")
		if connStr == "" {
			host := os.Getenv("POSTGRES_HOST")
			if host == "" {
				host = "localhost"
			}
			user := os.Getenv("POSTGRES_USER")
			if user == "" {
				user = "postgres"
			}
			pass := os.Getenv("POSTGRES_PASSWORD")
			if pass == "" {
				pass = "postgrespassword"
			}
			port := os.Getenv("POSTGRES_PORT")
			if port == "" {
				port = "5432"
			}
			connStr = fmt.Sprintf("postgres://%s:%s@%s:%s/%s?sslmode=disable", user, pass, host, port, defaultDBName)
		}
		db, err = sql.Open("pgx", connStr)
		builder = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Dollar)
	} else {
		// SQLite
		db, err = sql.Open("sqlite", defaultSQLiteFile)
		builder = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Question)
		if err == nil {
			_, _ = db.Exec("PRAGMA busy_timeout = 5000;")
		}
	}

	if err != nil {
		return nil, fmt.Errorf("failed to open database type %s: %w", dbType, err)
	}

	// Verify connection
	if err := db.Ping(); err != nil {
		// Fallback to SQLite if Postgres connection fails and it wasn't explicitly forced
		if dbType == "postgres" && os.Getenv("DB_TYPE") == "" {
			fmt.Printf("PostgreSQL connection failed, falling back to SQLite (%s)...\n", defaultSQLiteFile)
			db, err = sql.Open("sqlite", defaultSQLiteFile)
			builder = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Question)
			if err == nil {
				_, _ = db.Exec("PRAGMA busy_timeout = 5000;")
			}
			if err != nil {
				return nil, fmt.Errorf("failed to open fallback SQLite database: %w", err)
			}
			dbType = "sqlite"
		} else {
			return nil, fmt.Errorf("failed to ping database: %w", err)
		}
	}

	return &DbConn{
		DB:      db,
		Builder: builder,
		Type:    dbType,
	}, nil
}
