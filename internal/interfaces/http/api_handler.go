package http

import (
	"log"
	"net/http"
	"strconv"
	"time"

	"crm-investigator/internal/application/ticket"
	domain "crm-investigator/internal/domain/ticket"

	"github.com/gin-gonic/gin"
)

// APIHandler implementa os handlers HTTP para as consultas e projeções do Investigator.
type APIHandler struct {
	projectorUc *ticket.ProjectorUseCase
	readRepo    domain.ReadRepository
}

// NewAPIHandler inicializa o controlador de endpoints HTTP do Investigator (lado de leitura).
func NewAPIHandler(projectorUc *ticket.ProjectorUseCase, readRepo domain.ReadRepository) *APIHandler {
	return &APIHandler{
		projectorUc: projectorUc,
		readRepo:    readRepo,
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
