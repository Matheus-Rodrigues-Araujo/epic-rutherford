package user

import (
	"context"
	"fmt"
)

// Service define os comportamentos e regras de negócio para gerenciamento de usuários.
type Service interface {
	// RegisterUser valida e prepara a entidade de usuário para cadastro.
	RegisterUser(ctx context.Context, u *User) error
}

// serviceImpl implementa a interface Service.
type serviceImpl struct{}

// NewService inicializa uma nova instância de Service.
func NewService() Service {
	return &serviceImpl{}
}

// RegisterUser executa a validação de domínio para o cadastro de um novo usuário.
func (s *serviceImpl) RegisterUser(ctx context.Context, u *User) error {
	if err := u.Validate(); err != nil {
		return fmt.Errorf("erro de validação do usuário: %w", err)
	}
	return nil
}
