package user

import (
	"context"
	"errors"
	"regexp"
	"strings"
	"time"
)

// User representa a entidade de usuário com informações de conta.
type User struct {
	ID        int64
	Username  string
	Email     string
	Birthdate string
	Role      string
	Password  string
	CreatedAt time.Time
}

// Validate realiza validações de regras de negócio na entidade User.
func (u *User) Validate() error {
	if strings.TrimSpace(u.Username) == "" {
		return errors.New("username não pode ser vazio")
	}
	if len(u.Username) < 3 {
		return errors.New("username deve conter pelo menos 3 caracteres")
	}
	if strings.TrimSpace(u.Email) == "" {
		return errors.New("email não pode ser vazio")
	}
	emailRegex := regexp.MustCompile(`^[a-z0-9._%+\-]+@[a-z0-9.\-]+\.[a-z]{2,}$`)
	if !emailRegex.MatchString(strings.ToLower(u.Email)) {
		return errors.New("formato de email inválido")
	}
	if strings.TrimSpace(u.Birthdate) == "" {
		return errors.New("birthdate não pode ser vazio")
	}
	if strings.TrimSpace(u.Role) == "" {
		return errors.New("role não pode ser vazia")
	}
	if strings.TrimSpace(u.Password) == "" {
		return errors.New("password não pode ser vazio")
	}
	if len(u.Password) < 6 {
		return errors.New("password deve conter pelo menos 6 caracteres")
	}
	return nil
}

// Repository define as operações de persistência e consulta para a entidade User.
type Repository interface {
	// Create persiste um novo usuário no banco de dados.
	Create(ctx context.Context, u *User) (int64, error)
	// GetByUsername busca um usuário pelo seu nome de usuário.
	GetByUsername(ctx context.Context, username string) (*User, error)
	// GetByEmail busca um usuário pelo seu endereço de e-mail.
	GetByEmail(ctx context.Context, email string) (*User, error)
}
