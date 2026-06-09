package http

import (
	"net/http"
	"strconv"
	"time"

	"crm-investigator/internal/application/ticket"

	"github.com/gin-gonic/gin"
)

// TicketInput define o payload para criação de um chamado de suporte ou retenção.
type TicketInput struct {
	Title         string `json:"title" binding:"required"`
	Description   string `json:"description"`
	Priority      string `json:"priority" binding:"required"`
	Type          string `json:"type"` // "SUPPORT" ou "RETENTION"
	ContractID    string `json:"contract_id"`
	AtendimentoID int    `json:"atendimento_id"`
}

// AssignInput define o payload para atribuição de um chamado a um agente.
type AssignInput struct {
	AssignedTo string `json:"assigned_to" binding:"required"`
}

// ForwardInput define o payload para encaminhamento de chamado.
type ForwardInput struct {
	AssignedTo string `json:"assigned_to" binding:"required"`
}

// AppointmentInput define o payload para agendamento de uma visita técnica.
type AppointmentInput struct {
	Technician    string    `json:"technician" binding:"required"`
	ScheduledTime time.Time `json:"scheduled_time" binding:"required"`
}

// RescheduleInput define o payload para reagendamento de uma visita técnica.
type RescheduleInput struct {
	ScheduledTime time.Time `json:"scheduled_time" binding:"required"`
}

// CancelInput define o payload para cancelamento de agendamento técnico.
type CancelInput struct {
	Reason string `json:"reason" binding:"required"`
}

// StatusInput define o payload para alteração de status de agendamento técnico.
type StatusInput struct {
	Status string `json:"status" binding:"required"` // IN_TRANSIT, IN_SERVICE, COMPLETED, RETURNED
}

// ErrorInput define o payload para injeção de erros de sistema em chamados.
type ErrorInput struct {
	Message string `json:"message"`
}

// CRMHandler implementa os handlers HTTP para as operações de escrita do CRM Legado.
type CRMHandler struct {
	useCase *ticket.TicketUseCase
}

// NewCRMHandler inicializa o controlador de endpoints HTTP do CRM.
func NewCRMHandler(useCase *ticket.TicketUseCase) *CRMHandler {
	return &CRMHandler{
		useCase: useCase,
	}
}

// CreateTicket lida com a requisição de criação de chamados.
func (h *CRMHandler) CreateTicket(c *gin.Context) {
	var input TicketInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	ticketID, atendimentoID, err := h.useCase.CreateTicket(c.Request.Context(), input.AtendimentoID, input.Title, input.Description, input.Priority, input.Type, input.ContractID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"message":        "Ticket created successfully",
		"ticket_id":      ticketID,
		"atendimento_id": atendimentoID,
	})
}

// ListTickets lida com a listagem de todos os chamados cadastrados.
func (h *CRMHandler) ListTickets(c *gin.Context) {
	tickets, err := h.useCase.ListTickets(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, tickets)
}

// GetTicket lida com a requisição de detalhamento de um chamado e seu agendamento associado.
func (h *CRMHandler) GetTicket(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	t, err := h.useCase.GetTicket(c.Request.Context(), ticketID)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found: " + err.Error()})
		return
	}

	appt, err := h.useCase.GetAppointmentByTicketID(c.Request.Context(), ticketID)
	var apptRes map[string]interface{}
	if err == nil && appt != nil {
		apptRes = map[string]interface{}{
			"technician":          appt.Technician,
			"scheduled_time":      appt.ScheduledTime,
			"status":              appt.Status,
			"cancellation_reason": appt.CancellationReason,
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"id":              t.ID,
		"atendimento_id":  t.AtendimentoID,
		"title":           t.Title,
		"description":     t.Description,
		"status":          t.Status,
		"assigned_to":     t.AssignedTo,
		"priority":        t.Priority,
		"type":            t.Type,
		"contract_id":     t.ContractID,
		"contract_status": t.ContractStatus,
		"updated_at":      t.UpdatedAt,
		"appointment":     apptRes,
	})
}

// AssignTicket atribui um chamado a um agente.
func (h *CRMHandler) AssignTicket(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input AssignInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.useCase.AssignTicket(c.Request.Context(), ticketID, input.AssignedTo); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ticket assigned successfully"})
}

// ForwardTicket encaminha um chamado para outro agente, abrindo uma nova tarefa.
func (h *CRMHandler) ForwardTicket(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input ForwardInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	newTicketID, atendimentoID, err := h.useCase.ForwardTicket(c.Request.Context(), ticketID, input.AssignedTo)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":        "Ticket forwarded successfully",
		"old_ticket_id":  ticketID,
		"new_ticket_id":  newTicketID,
		"atendimento_id": atendimentoID,
	})
}

// ResolveTicket resolve um chamado finalizando o ciclo de vida.
func (h *CRMHandler) ResolveTicket(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	if err := h.useCase.ResolveTicket(c.Request.Context(), ticketID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Ticket resolved successfully"})
}

// ScheduleAppointment agenda uma visita técnica.
func (h *CRMHandler) ScheduleAppointment(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input AppointmentInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.useCase.ScheduleAppointment(c.Request.Context(), ticketID, input.Technician, input.ScheduledTime); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{"message": "Appointment scheduled successfully"})
}

// RescheduleAppointment reagenda uma visita técnica pendente.
func (h *CRMHandler) RescheduleAppointment(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input RescheduleInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.useCase.RescheduleAppointment(c.Request.Context(), ticketID, input.ScheduledTime); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Appointment rescheduled successfully"})
}

// CancelAppointment cancela um agendamento de técnico ativo.
func (h *CRMHandler) CancelAppointment(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input CancelInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	if err := h.useCase.CancelAppointment(c.Request.Context(), ticketID, input.Reason); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Appointment cancelled successfully"})
}

// ChangeAppointmentStatus muda o status de trânsito ou andamento da visita.
func (h *CRMHandler) ChangeAppointmentStatus(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input StatusInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	validStatus := false
	for _, s := range []string{"IN_TRANSIT", "IN_SERVICE", "COMPLETED", "RETURNED"} {
		if s == input.Status {
			validStatus = true
			break
		}
	}
	if !validStatus {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid status. Must be IN_TRANSIT, IN_SERVICE, COMPLETED, or RETURNED"})
		return
	}

	if err := h.useCase.ChangeAppointmentStatus(c.Request.Context(), ticketID, input.Status); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Appointment status updated successfully"})
}

// CancelContract cancela o contrato de um chamado de retenção.
func (h *CRMHandler) CancelContract(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	if err := h.useCase.CancelContract(c.Request.Context(), ticketID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{"message": "Contract cancelled successfully"})
}

// InjectError insere um log fictício de erro do sistema no chamado.
func (h *CRMHandler) InjectError(c *gin.Context) {
	idStr := c.Param("id")
	ticketID, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
		return
	}

	var input ErrorInput
	if err := c.ShouldBindJSON(&input); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	errMsg := input.Message
	if errMsg == "" {
		errMsg = "Internal Server Exception: NullPointerException in TicketDispatchQueue (Stack: at main.DispatchTicket line 42)"
	}

	if err := h.useCase.InjectError(c.Request.Context(), ticketID, errMsg); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"message":       "Simulated error event recorded in outbox",
		"error_details": errMsg,
	})
}
