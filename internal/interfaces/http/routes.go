package http

import (
	"net/http"

	"github.com/gin-gonic/gin"
)

// ConfigureCORS configura o middleware de controle de acesso CORS para desenvolvimento local.
func ConfigureCORS(r *gin.Engine) {
	r.Use(func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, GET, OPTIONS, PUT, DELETE")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization")
		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	})
}

// RegisterCRMRoutes registra os endpoints HTTP relacionados a escrita de dados do CRM Legado.
func RegisterCRMRoutes(r *gin.Engine, handler *CRMHandler) {
	r.POST("/tickets", handler.CreateTicket)
	r.GET("/tickets", handler.ListTickets)
	r.GET("/tickets/:id", handler.GetTicket)
	r.POST("/tickets/:id/assign", handler.AssignTicket)
	r.POST("/tickets/:id/forward", handler.ForwardTicket)
	r.POST("/tickets/:id/resolve", handler.ResolveTicket)
	r.POST("/tickets/:id/appointment/schedule", handler.ScheduleAppointment)
	r.POST("/tickets/:id/appointment/reschedule", handler.RescheduleAppointment)
	r.POST("/tickets/:id/appointment/cancel", handler.CancelAppointment)
	r.POST("/tickets/:id/appointment/status", handler.ChangeAppointmentStatus)
	r.POST("/tickets/:id/contract/cancel", handler.CancelContract)
	r.POST("/tickets/:id/error", handler.InjectError)
}

// RegisterAPIRoutes registra os endpoints HTTP relacionados a consulta e projeções da API do Investigator.
func RegisterAPIRoutes(r *gin.Engine, handler *APIHandler) {
	r.GET("/api/chamados", handler.ListTickets)
	r.GET("/api/chamados/:id/events", handler.GetEvents)
	r.GET("/api/chamados/:id/reconstruct", handler.ReconstructTicket)
	r.POST("/api/projector/events", handler.ProjectEventHTTP)
	r.POST("/api/auth/register", handler.Register)
	r.POST("/api/auth/login", handler.Login)
}
