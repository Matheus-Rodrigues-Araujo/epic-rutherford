package http

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"crm-investigator/internal/application"
	ticketactions "crm-investigator/internal/application/ticket"
	domain "crm-investigator/internal/domain/ticket"
	"crm-investigator/internal/domain/user"

	"github.com/gin-gonic/gin"
)

// mockReadRepository é um stub para a interface ReadRepository do domínio ticket.
type mockReadRepository struct{}

func (m *mockReadRepository) SaveEvent(ctx context.Context, event domain.Event) error {
	return nil
}

func (m *mockReadRepository) ListTicketIDs(ctx context.Context) ([]int, error) {
	return nil, nil
}

func (m *mockReadRepository) GetEventsByTicketID(ctx context.Context, ticketID int, asOf time.Time) ([]domain.Event, error) {
	return nil, nil
}

// mockUserRepository é um mock em memória para a persistência de usuários.
type mockUserRepository struct {
	usersByUsername map[string]*user.User
	usersByEmail    map[string]*user.User
}

func (m *mockUserRepository) Create(ctx context.Context, u *user.User) (int64, error) {
	u.ID = 1
	m.usersByUsername[u.Username] = u
	m.usersByEmail[u.Email] = u
	return 1, nil
}

func (m *mockUserRepository) GetByUsername(ctx context.Context, username string) (*user.User, error) {
	if u, ok := m.usersByUsername[username]; ok {
		return u, nil
	}
	return nil, nil
}

func (m *mockUserRepository) GetByEmail(ctx context.Context, email string) (*user.User, error) {
	if u, ok := m.usersByEmail[email]; ok {
		return u, nil
	}
	return nil, nil
}

// setupTestRouter configura um roteador Gin com dependências mockadas para fins de teste.
func setupTestRouter() (*gin.Engine, *mockUserRepository) {
	gin.SetMode(gin.TestMode)
	r := gin.Default()

	mockRepo := &mockUserRepository{
		usersByUsername: make(map[string]*user.User),
		usersByEmail:    make(map[string]*user.User),
	}
	userService := user.NewService()

	registerUc := application.NewRegisterUseCase(mockRepo, userService)
	loginUc := application.NewLoginUseCase(mockRepo)
	projectorUc := ticketactions.NewProjectorUseCase(&mockReadRepository{})

	handler := NewAPIHandler(projectorUc, &mockReadRepository{}, registerUc, loginUc)
	RegisterAPIRoutes(r, handler)

	return r, mockRepo
}

// TestAPIRegisterSuccess testa o caso de sucesso de registro de usuário.
func TestAPIRegisterSuccess(t *testing.T) {
	router, _ := setupTestRouter()

	body := map[string]string{
		"username":         "newuser",
		"email":            "new@email.com",
		"birthdate":        "1995-05-15",
		"role":             "developer",
		"password":         "secret123",
		"confirm_password": "secret123",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusCreated {
		t.Errorf("esperava status %d, obteve %d. Resposta: %s", http.StatusCreated, w.Code, w.Body.String())
	}
}

// TestAPIRegisterPasswordMismatch testa erro de confirmação de senha incorreta.
func TestAPIRegisterPasswordMismatch(t *testing.T) {
	router, _ := setupTestRouter()

	body := map[string]string{
		"username":         "newuser",
		"email":            "new@email.com",
		"birthdate":        "1995-05-15",
		"role":             "developer",
		"password":         "secret123",
		"confirm_password": "diferente123",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusBadRequest {
		t.Errorf("esperava status %d, obteve %d", http.StatusBadRequest, w.Code)
	}
}

// TestAPIRegisterConflict testa erro de duplicidade de e-mail ou nome de usuário.
func TestAPIRegisterConflict(t *testing.T) {
	router, mockRepo := setupTestRouter()

	// Insere um usuário existente no mock repo
	existingUser := &user.User{
		Username:  "newuser",
		Email:     "new@email.com",
		Birthdate: "1995-05-15",
		Role:      "developer",
		Password:  "secret123",
	}
	mockRepo.usersByUsername[existingUser.Username] = existingUser

	body := map[string]string{
		"username":         "newuser", // duplicado
		"email":            "outro@email.com",
		"birthdate":        "1995-05-15",
		"role":             "developer",
		"password":         "secret123",
		"confirm_password": "secret123",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusConflict {
		t.Errorf("esperava status %d, obteve %d", http.StatusConflict, w.Code)
	}
}

// TestAPILoginSuccess testa a rota de autenticação com dados válidos (incluindo usuários mockados padrão).
func TestAPILoginSuccess(t *testing.T) {
	router, _ := setupTestRouter()

	body := map[string]string{
		"username_or_email": "admin",
		"password":          "adminpassword",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusOK {
		t.Errorf("esperava status %d, obteve %d. Resposta: %s", http.StatusOK, w.Code, w.Body.String())
	}
}

// TestAPILoginUnauthorized testa login com credenciais incorretas.
func TestAPILoginUnauthorized(t *testing.T) {
	router, _ := setupTestRouter()

	body := map[string]string{
		"username_or_email": "admin",
		"password":          "senha_errada",
	}
	jsonBody, _ := json.Marshal(body)

	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", bytes.NewBuffer(jsonBody))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()

	router.ServeHTTP(w, req)

	if w.Code != http.StatusUnauthorized {
		t.Errorf("esperava status %d, obteve %d", http.StatusUnauthorized, w.Code)
	}
}
