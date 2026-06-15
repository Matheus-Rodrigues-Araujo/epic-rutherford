package user

import (
	"testing"
)

// TestUserValidate testa as regras de validação do modelo User.
func TestUserValidate(t *testing.T) {
	tests := []struct {
		name    string
		user    User
		wantErr bool
		errMsg  string
	}{
		{
			name: "User válido",
			user: User{
				Username:  "joaosilva",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: false,
		},
		{
			name: "Username vazio",
			user: User{
				Username:  "  ",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "username não pode ser vazio",
		},
		{
			name: "Username muito curto",
			user: User{
				Username:  "jo",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "username deve conter pelo menos 3 caracteres",
		},
		{
			name: "Email vazio",
			user: User{
				Username:  "joaosilva",
				Email:     "",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "email não pode ser vazio",
		},
		{
			name: "Email inválido",
			user: User{
				Username:  "joaosilva",
				Email:     "joaoemail.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "formato de email inválido",
		},
		{
			name: "Birthdate vazia",
			user: User{
				Username:  "joaosilva",
				Email:     "joao@email.com",
				Birthdate: "",
				Role:      "developer",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "birthdate não pode ser vazio",
		},
		{
			name: "Role vazia",
			user: User{
				Username:  "joaosilva",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "",
				Password:  "senha123",
			},
			wantErr: true,
			errMsg:  "role não pode ser vazia",
		},
		{
			name: "Senha vazia",
			user: User{
				Username:  "joaosilva",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "",
			},
			wantErr: true,
			errMsg:  "password não pode ser vazio",
		},
		{
			name: "Senha muito curta",
			user: User{
				Username:  "joaosilva",
				Email:     "joao@email.com",
				Birthdate: "1990-01-01",
				Role:      "developer",
				Password:  "sen",
			},
			wantErr: true,
			errMsg:  "password deve conter pelo menos 6 caracteres",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			err := tt.user.Validate()
			if (err != nil) != tt.wantErr {
				t.Fatalf("Validate() error = %v, wantErr = %v", err, tt.wantErr)
			}
			if err != nil && err.Error() != tt.errMsg {
				t.Errorf("Validate() error message = '%s', expected '%s'", err.Error(), tt.errMsg)
			}
		})
	}
}
