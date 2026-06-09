package database

import (
	"context"
	"database/sql"
	"fmt"
	"os"

	"crm-investigator/internal/domain/ticket"

	"github.com/Masterminds/squirrel"
	_ "github.com/jackc/pgx/v5/stdlib"
	_ "modernc.org/sqlite"
)

// DbConn encapsula a conexão do banco de dados, o construtor de consultas squirrel e o tipo do banco.
type DbConn struct {
	DB      *sql.DB
	Builder squirrel.StatementBuilderType
	Type    string // "postgres" ou "sqlite"
}

// SqlTxTransaction encapsula uma transação ativa do sql.Tx.
type SqlTxTransaction struct {
	Tx *sql.Tx
}

// Commit confirma as alterações da transação ativa no banco de dados.
func (t *SqlTxTransaction) Commit() error {
	if err := t.Tx.Commit(); err != nil {
		return fmt.Errorf("falha ao commitar transação: %w", err)
	}
	return nil
}

// Rollback reverte as alterações da transação ativa se ela ainda não tiver sido finalizada.
func (t *SqlTxTransaction) Rollback() error {
	if err := t.Tx.Rollback(); err != nil && err != sql.ErrTxDone {
		return fmt.Errorf("falha ao reverter transação (rollback): %w", err)
	}
	return nil
}

// DBTransactionManagerImpl gerencia a criação de transações concretas de banco de dados.
type DBTransactionManagerImpl struct {
	DbConn *DbConn
}

// NewTransactionManager inicializa o gerenciador de transações concretas.
func NewTransactionManager(dbConn *DbConn) *DBTransactionManagerImpl {
	return &DBTransactionManagerImpl{
		DbConn: dbConn,
	}
}

// NewTransaction cria uma nova transação e a retorna envelopada na interface do domínio ticket.Transaction.
func (m *DBTransactionManagerImpl) NewTransaction(ctx context.Context) (ticket.Transaction, error) {
	tx, err := m.DbConn.DB.BeginTx(ctx, nil)
	if err != nil {
		return nil, fmt.Errorf("falha ao iniciar transação sql: %w", err)
	}
	return &SqlTxTransaction{Tx: tx}, nil
}

// InitDB inicializa uma conexão com o banco de dados.
// Detecta o tipo do banco ("postgres" ou "sqlite") via variável de ambiente DB_TYPE.
// Caso não esteja definida, assume "postgres" se POSTGRES_URL estiver preenchida, caso contrário "sqlite".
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
		db, err = sql.Open("sqlite", defaultSQLiteFile)
		builder = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Question)
		if err == nil {
			_, _ = db.Exec("PRAGMA busy_timeout = 5000;")
		}
	}

	if err != nil {
		return nil, fmt.Errorf("falha ao abrir banco de dados do tipo %s: %w", dbType, err)
	}

	if err := db.Ping(); err != nil {
		if dbType == "postgres" && os.Getenv("DB_TYPE") == "" {
			fmt.Printf("Conexão com PostgreSQL falhou, revertendo para SQLite (%s)...\n", defaultSQLiteFile)
			db, err = sql.Open("sqlite", defaultSQLiteFile)
			builder = squirrel.StatementBuilder.PlaceholderFormat(squirrel.Question)
			if err == nil {
				_, _ = db.Exec("PRAGMA busy_timeout = 5000;")
			}
			if err != nil {
				return nil, fmt.Errorf("falha ao abrir banco de dados SQLite de contingência: %w", err)
			}
			dbType = "sqlite"
		} else {
			return nil, fmt.Errorf("falha ao efetuar ping no banco de dados: %w", err)
		}
	}

	return &DbConn{
		DB:      db,
		Builder: builder,
		Type:    dbType,
	}, nil
}
