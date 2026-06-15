package user

import (
	"context"
	"testing"
)

// TestServiceRegisterUser testa o serviço de domínio RegisterUser.
func TestServiceRegisterUser(t *testing.T) {
	ctx := context.Background()
	svc := NewService()

	t.Run("Cadastro de usuário válido", func(t *testing.T) {
		u := &User{
			Username:  "joaosilva",
			Email:     "joao@email.com",
			Birthdate: "1990-01-01",
			Role:      "developer",
			Password:  "senha123",
		}
		err := svc.RegisterUser(ctx, u)
		if err != nil {
			t.Fatalf("esperava erro nulo, obteve: %v", err)
		}
	})

	t.Run("Cadastro de usuário inválido", func(t *testing.T) {
		u := &User{
			Username:  "jo",
			Email:     "joao@email.com",
			Birthdate: "1990-01-01",
			Role:      "developer",
			Password:  "senha123",
		}
		err := svc.RegisterUser(ctx, u)
		if err == nil {
			t.Fatal("esperava erro ao cadastrar usuário com username curto, mas foi nulo")
		}
	})
}
