package application

import (
	"context"
	"errors"
	"fmt"

	"crm-investigator/internal/domain/user"
)

var (
	// ErrUsernameTaken indica que o nome de usuário já está cadastrado.
	ErrUsernameTaken = errors.New("username já está em uso")
	// ErrEmailTaken indica que o e-mail já está cadastrado.
	ErrEmailTaken = errors.New("email já está em uso")
	// ErrInvalidCredentials indica que as credenciais fornecidas são inválidas.
	ErrInvalidCredentials = errors.New("credenciais inválidas")
)

// RegisterUseCase coordena o caso de uso de cadastro de novos usuários.
type RegisterUseCase struct {
	userRepo    user.Repository
	userService user.Service
}

// NewRegisterUseCase inicializa uma nova instância de RegisterUseCase.
func NewRegisterUseCase(userRepo user.Repository, userService user.Service) *RegisterUseCase {
	return &RegisterUseCase{
		userRepo:    userRepo,
		userService: userService,
	}
}

// Execute executa o fluxo completo de cadastro de um novo usuário.
func (uc *RegisterUseCase) Execute(ctx context.Context, username, email, birthdate, role, password string) (int64, error) {
	newUser := &user.User{
		Username:  username,
		Email:     email,
		Birthdate: birthdate,
		Role:      role,
		Password:  password,
	}

	// Valida as regras de domínio
	if err := uc.userService.RegisterUser(ctx, newUser); err != nil {
		return 0, fmt.Errorf("falha na validação de domínio do cadastro: %w", err)
	}

	// Verifica se o username já existe
	existingUser, err := uc.userRepo.GetByUsername(ctx, username)
	if err != nil {
		return 0, fmt.Errorf("erro ao verificar duplicidade de username: %w", err)
	}
	if existingUser != nil {
		return 0, ErrUsernameTaken
	}

	// Verifica se o e-mail já existe
	existingEmail, err := uc.userRepo.GetByEmail(ctx, email)
	if err != nil {
		return 0, fmt.Errorf("erro ao verificar duplicidade de email: %w", err)
	}
	if existingEmail != nil {
		return 0, ErrEmailTaken
	}

	// Salva o usuário no banco de dados
	id, err := uc.userRepo.Create(ctx, newUser)
	if err != nil {
		return 0, fmt.Errorf("falha ao persistir novo usuário: %w", err)
	}

	return id, nil
}

// LoginUseCase coordena o caso de uso de autenticação de usuários.
type LoginUseCase struct {
	userRepo user.Repository
}

// NewLoginUseCase inicializa uma nova instância de LoginUseCase.
func NewLoginUseCase(userRepo user.Repository) *LoginUseCase {
	return &LoginUseCase{
		userRepo: userRepo,
	}
}

// Execute valida as credenciais e retorna os dados de usuário se válidos.
func (uc *LoginUseCase) Execute(ctx context.Context, usernameOrEmail, password string) (string, *user.User, error) {
	// Fallback para usuários mock padrão
	if (usernameOrEmail == "admin" || usernameOrEmail == "admin@thequestion.com") && password == "adminpassword" {
		mockUser := &user.User{
			ID:       999,
			Username: "admin",
			Email:    "admin@thequestion.com",
			Role:     "Product Manager",
		}
		return "mock-token-admin-123", mockUser, nil
	}
	if (usernameOrEmail == "investigator" || usernameOrEmail == "investigator@thequestion.com") && password == "investigatorpassword" {
		mockUser := &user.User{
			ID:       998,
			Username: "investigator",
			Email:    "investigator@thequestion.com",
			Role:     "Investigador",
		}
		return "mock-token-investigator-456", mockUser, nil
	}

	// Tenta buscar no banco por username
	u, err := uc.userRepo.GetByUsername(ctx, usernameOrEmail)
	if err != nil {
		return "", nil, fmt.Errorf("erro ao buscar usuário por username para login: %w", err)
	}

	// Se não achou por username, tenta por email
	if u == nil {
		u, err = uc.userRepo.GetByEmail(ctx, usernameOrEmail)
		if err != nil {
			return "", nil, fmt.Errorf("erro ao buscar usuário por email para login: %w", err)
		}
	}

	// Se usuário não existe ou senha não bate, retorna erro de credenciais inválidas
	if u == nil || u.Password != password {
		return "", nil, ErrInvalidCredentials
	}

	// Retorna token de sucesso simples e dados do usuário (ocultando a senha)
	userResponse := &user.User{
		ID:        u.ID,
		Username:  u.Username,
		Email:     u.Email,
		Birthdate: u.Birthdate,
		Role:      u.Role,
		CreatedAt: u.CreatedAt,
	}

	return fmt.Sprintf("mock-token-user-%d", u.ID), userResponse, nil
}
