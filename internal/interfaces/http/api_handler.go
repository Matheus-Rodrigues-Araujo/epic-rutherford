package http

import (
	"errors"
	"log"
	"net/http"
	"strconv"
	"time"

	"crm-investigator/internal/application"
	"crm-investigator/internal/application/ticket"
	domain "crm-investigator/internal/domain/ticket"

	"github.com/gin-gonic/gin"
)

// APIHandler implementa os handlers HTTP para as consultas e projeções do Investigator.
type APIHandler struct {
	projectorUc *ticket.ProjectorUseCase
	readRepo    domain.ReadRepository
	registerUc  *application.RegisterUseCase
	loginUc     *application.LoginUseCase
}

// NewAPIHandler inicializa o controlador de endpoints HTTP do Investigator (lado de leitura).
func NewAPIHandler(projectorUc *ticket.ProjectorUseCase, readRepo domain.ReadRepository, registerUc *application.RegisterUseCase, loginUc *application.LoginUseCase) *APIHandler {
	return &APIHandler{
		projectorUc: projectorUc,
		readRepo:    readRepo,
		registerUc:  registerUc,
		loginUc:     loginUc,
	}
}

// ProjectEventHTTP lida com a projeção direta de um evento via POST HTTP (fallback do worker).
func (h *APIHandler) ProjectEventHTTP(c *gin.Context) {
	var event domain.Event
	if err := c.ShouldBindJSON(&event); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.projectorUc.ProjectEvent(c.Request.Context(), event); err != nil {
		log.Printf("HTTP projector failed: %v", err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	log.Printf("Projector (HTTP) successfully persisted event ID %d (Ticket ID %d)", event.ID, event.TicketID)
	c.JSON(http.StatusOK, gin.H{"message": "Event projected successfully"})
}

// ListTickets lida com a busca de todos os chamados consolidados reconstruindo seus estados a partir do histórico.
func (h *APIHandler) ListTickets(c *gin.Context) {
	ticketIDs, err := h.readRepo.ListTicketIDs(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to fetch ticket ids: " + err.Error()})
		return
	}

	var tickets []domain.TicketState
	for _, id := range ticketIDs {
		events, err := h.readRepo.GetEventsByTicketID(c.Request.Context(), id, time.Time{})
		if err != nil {
			log.Printf("Failed to load events for ticket %d: %v", id, err)
			continue
		}
		state := domain.Reconstruct(events)
		tickets = append(tickets, state)
	}

	c.JSON(http.StatusOK, tickets)
}

// GetEvents lida com o carregamento da lista bruta de eventos históricos de um chamado específico.
func (h *APIHandler) GetEvents(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	events, err := h.readRepo.GetEventsByTicketID(c.Request.Context(), ticketID, time.Time{})
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, events)
}

// ReconstructTicket lida com a reconstrução do estado de um chamado no tempo (suporta filtro as_of).
func (h *APIHandler) ReconstructTicket(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.Atoi(idStr)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	asOfStr := c.Query("as_of")
	var asOfTime time.Time

	if asOfStr != "" {
		var parseErr error
		asOfTime, parseErr = time.Parse(time.RFC3339, asOfStr)
		if parseErr != nil {
			sec, unixErr := strconv.ParseInt(asOfStr, 10, 64)
			if unixErr == nil {
				asOfTime = time.Unix(sec, 0)
			} else {
				asOfTime, parseErr = time.Parse("2006-01-02 15:04:05", asOfStr)
				if parseErr != nil {
					c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid as_of format. Use RFC3339 (e.g. 2026-05-24T22:00:00Z) or Unix timestamp"})
					return
				}
			}
		}
	}

	events, err := h.readRepo.GetEventsByTicketID(c.Request.Context(), ticketID, asOfTime)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	if len(events) == 0 {
		c.JSON(http.StatusNotFound, gin.H{"error": "No events found for this ticket in the specified time frame"})
		return
	}

	state := domain.Reconstruct(events)
	c.JSON(http.StatusOK, state)
}

// RegisterRequest define a estrutura de dados recebida para criação de novo usuário.
type RegisterRequest struct {
	Username        string `json:"username" binding:"required"`
	Email           string `json:"email" binding:"required"`
	Birthdate       string `json:"birthdate" binding:"required"`
	Role            string `json:"role" binding:"required"`
	Password        string `json:"password" binding:"required"`
	ConfirmPassword string `json:"confirm_password" binding:"required"`
}

// Register lida com a requisição de cadastro de um novo usuário.
func (h *APIHandler) Register(c *gin.Context) {
	var req RegisterRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campos obrigatórios ausentes ou formato incorreto"})
		return
	}

	if req.Password != req.ConfirmPassword {
		c.JSON(http.StatusBadRequest, gin.H{"error": "A senha e a confirmação de senha não coincidem"})
		return
	}

	id, err := h.registerUc.Execute(
		c.Request.Context(),
		req.Username,
		req.Email,
		req.Birthdate,
		req.Role,
		req.Password,
	)

	if err != nil {
		if errors.Is(err, application.ErrUsernameTaken) || errors.Is(err, application.ErrEmailTaken) {
			c.JSON(http.StatusConflict, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno ao cadastrar usuário: " + err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message": "Usuário cadastrado com sucesso",
		"id":      id,
	})
}

// LoginRequest define os campos esperados para a requisição de login.
type LoginRequest struct {
	UsernameOrEmail string `json:"username_or_email" binding:"required"`
	Password        string `json:"password" binding:"required"`
}

// Login lida com a requisição de autenticação de um usuário.
func (h *APIHandler) Login(c *gin.Context) {
	var req LoginRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Campos username_or_email e password são obrigatórios"})
		return
	}

	token, u, err := h.loginUc.Execute(c.Request.Context(), req.UsernameOrEmail, req.Password)
	if err != nil {
		if errors.Is(err, application.ErrInvalidCredentials) {
			c.JSON(http.StatusUnauthorized, gin.H{"error": "Credenciais inválidas"})
			return
		}
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Erro interno de autenticação: " + err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message": "Login realizado com sucesso",
		"token":   token,
		"user": gin.H{
			"id":       u.ID,
			"username": u.Username,
			"email":    u.Email,
			"role":     u.Role,
		},
	})
}


