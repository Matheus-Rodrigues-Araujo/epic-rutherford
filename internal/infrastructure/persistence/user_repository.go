package persistence

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"crm-investigator/internal/domain/user"
	"crm-investigator/internal/infrastructure/database"

	"github.com/Masterminds/squirrel"
)

// userRepositoryImpl implementa concretamente a interface user.Repository.
type userRepositoryImpl struct {
	dbConn *database.DbConn
}

// NewUserRepository inicializa uma nova instância de repositório de usuários.
func NewUserRepository(dbConn *database.DbConn) user.Repository {
	return &userRepositoryImpl{
		dbConn: dbConn,
	}
}

// Create insere um novo usuário na base de dados.
func (r *userRepositoryImpl) Create(ctx context.Context, u *user.User) (int64, error) {
	if u.CreatedAt.IsZero() {
		u.CreatedAt = time.Now()
	}

	query := r.dbConn.Builder.Insert("users").
		Columns("username", "email", "birthdate", "role", "password", "created_at").
		Values(u.Username, u.Email, u.Birthdate, u.Role, u.Password, u.CreatedAt)

	var lastID int64
	var err error

	if r.dbConn.Type == "postgres" {
		query = query.Suffix("RETURNING id")
		sqlStr, args, errToSql := query.ToSql()
		if errToSql != nil {
			return 0, fmt.Errorf("falha ao construir query de inserção de usuário para postgres: %w", errToSql)
		}
		err = r.dbConn.DB.QueryRowContext(ctx, sqlStr, args...).Scan(&lastID)
	} else {
		sqlStr, args, errToSql := query.ToSql()
		if errToSql != nil {
			return 0, fmt.Errorf("falha ao construir query de inserção de usuário para sqlite: %w", errToSql)
		}
		res, execErr := r.dbConn.DB.ExecContext(ctx, sqlStr, args...)
		if execErr != nil {
			return 0, fmt.Errorf("falha ao executar inserção de usuário no sqlite: %w", execErr)
		}
		lastID, err = res.LastInsertId()
	}

	if err != nil {
		return 0, fmt.Errorf("falha ao obter ID do usuário inserido: %w", err)
	}

	return lastID, nil
}

// GetByUsername busca um usuário pelo nome de usuário.
func (r *userRepositoryImpl) GetByUsername(ctx context.Context, username string) (*user.User, error) {
	query, args, err := r.dbConn.Builder.Select("id", "username", "email", "birthdate", "role", "password", "created_at").
		From("users").
		Where(squirrel.Eq{"username": username}).ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select user por username: %w", err)
	}

	var u user.User
	row := r.dbConn.DB.QueryRowContext(ctx, query, args...)
	err = row.Scan(&u.ID, &u.Username, &u.Email, &u.Birthdate, &u.Role, &u.Password, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("falha ao buscar usuário por username: %w", err)
	}

	return &u, nil
}

// GetByEmail busca um usuário pelo endereço de e-mail.
func (r *userRepositoryImpl) GetByEmail(ctx context.Context, email string) (*user.User, error) {
	query, args, err := r.dbConn.Builder.Select("id", "username", "email", "birthdate", "role", "password", "created_at").
		From("users").
		Where(squirrel.Eq{"email": email}).ToSql()

	if err != nil {
		return nil, fmt.Errorf("falha ao construir query select user por email: %w", err)
	}

	var u user.User
	row := r.dbConn.DB.QueryRowContext(ctx, query, args...)
	err = row.Scan(&u.ID, &u.Username, &u.Email, &u.Birthdate, &u.Role, &u.Password, &u.CreatedAt)
	if err == sql.ErrNoRows {
		return nil, nil
	} else if err != nil {
		return nil, fmt.Errorf("falha ao buscar usuário por email: %w", err)
	}

	return &u, nil
}
