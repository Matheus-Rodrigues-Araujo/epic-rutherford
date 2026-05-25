package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"math/rand"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"crm-investigator/internal/infrastructure"

	"github.com/Masterminds/squirrel"
	"github.com/gin-gonic/gin"
)

type TicketInput struct {
	Title         string `json:"title" binding:"required"`
	Description   string `json:"description"`
	Priority      string `json:"priority" binding:"required"`
	Type          string `json:"type"` // "SUPPORT" or "RETENTION"
	ContractID    string `json:"contract_id"`
	AtendimentoID int    `json:"atendimento_id"`
}

type AssignInput struct {
	AssignedTo string `json:"assigned_to" binding:"required"`
}

type ForwardInput struct {
	AssignedTo string `json:"assigned_to" binding:"required"`
}

type AppointmentInput struct {
	Technician    string    `json:"technician" binding:"required"`
	ScheduledTime time.Time `json:"scheduled_time" binding:"required"`
}

type RescheduleInput struct {
	ScheduledTime time.Time `json:"scheduled_time" binding:"required"`
}

type CancelInput struct {
	Reason string `json:"reason" binding:"required"`
}

type StatusInput struct {
	Status string `json:"status" binding:"required"` // IN_TRANSIT, IN_SERVICE, COMPLETED, RETURNED
}

type ErrorInput struct {
	Message string `json:"message"`
}

func main() {
	// Initialize Legacy DB
	dbConn, err := infrastructure.InitDB("legacy_crm", "./legacy_crm.db")
	if err != nil {
		log.Fatalf("Failed to initialize legacy database: %v", err)
	}
	defer dbConn.DB.Close()

	// Run migrations
	if err := migrateSchema(dbConn); err != nil {
		log.Fatalf("Failed to run legacy database migrations: %v", err)
	}
	log.Printf("Legacy database migrated successfully (Type: %s)", dbConn.Type)

	r := gin.Default()

	// Enable CORS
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

	// Serve static files for the legacy UI
	// We'll configure Gin to serve static files from the Angular build folder.
	// Since both Investigator and Legacy CRM UIs are in the same Angular build under different routes,
	// the Legacy CRM server can also serve the same Angular files.
	webPath := filepath.Join(".", "web", "dist", "web", "browser")
	if _, err := os.Stat(webPath); err == nil {
		log.Printf("Serving Angular build from %s", webPath)
		r.StaticFS("/static", http.Dir(webPath))

		r.NoRoute(func(c *gin.Context) {
			path := c.Request.URL.Path
			if strings.HasPrefix(path, "/tickets") || strings.HasPrefix(path, "/api") {
				c.JSON(http.StatusNotFound, gin.H{"error": "Route not found"})
				return
			}

			// If file exists under webPath, serve it, otherwise serve index.html
			filePath := filepath.Join(webPath, path)
			if _, err := os.Stat(filePath); err == nil && !strings.HasSuffix(filePath, "/") {
				c.File(filePath)
			} else {
				c.File(filepath.Join(webPath, "index.html"))
			}
		})
	} else {
		log.Println("Angular production build path not found in legacy CRM.")
	}

	// Routes
	r.POST("/tickets", createTicketHandler(dbConn))
	r.GET("/tickets", listTicketsHandler(dbConn))
	r.GET("/tickets/:id", getTicketHandler(dbConn))
	r.POST("/tickets/:id/assign", assignTicketHandler(dbConn))
	r.POST("/tickets/:id/forward", forwardTicketHandler(dbConn))
	r.POST("/tickets/:id/resolve", resolveTicketHandler(dbConn))
	r.POST("/tickets/:id/appointment/schedule", scheduleAppointmentHandler(dbConn))
	r.POST("/tickets/:id/appointment/reschedule", rescheduleAppointmentHandler(dbConn))
	r.POST("/tickets/:id/appointment/cancel", cancelAppointmentHandler(dbConn))
	r.POST("/tickets/:id/appointment/status", changeAppointmentStatusHandler(dbConn))
	r.POST("/tickets/:id/contract/cancel", cancelContractHandler(dbConn))
	r.POST("/tickets/:id/error", injectErrorHandler(dbConn))

	port := ":8081"
	log.Printf("Legacy CRM Simulator running on port %s", port)
	if err := r.Run(port); err != nil {
		log.Fatalf("Server failed: %v", err)
	}
}

func migrateSchema(dbConn *infrastructure.DbConn) error {
	var err error
	if dbConn.Type == "postgres" {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS tickets (
				id SERIAL PRIMARY KEY,
				atendimento_id INT NOT NULL,
				title VARCHAR(255) NOT NULL,
				description TEXT,
				status VARCHAR(50) NOT NULL,
				assigned_to VARCHAR(100),
				priority VARCHAR(20),
				type VARCHAR(50) DEFAULT 'SUPPORT',
				contract_id VARCHAR(100),
				contract_status VARCHAR(50) DEFAULT '',
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
			);
			CREATE TABLE IF NOT EXISTS appointments (
				id SERIAL PRIMARY KEY,
				ticket_id INT NOT NULL,
				technician VARCHAR(100) NOT NULL,
				scheduled_time TIMESTAMP NOT NULL,
				status VARCHAR(50) NOT NULL,
				cancellation_reason TEXT
			);
			CREATE TABLE IF NOT EXISTS outbox_events (
				id SERIAL PRIMARY KEY,
				aggregate_type VARCHAR(50) NOT NULL,
				aggregate_id INT NOT NULL,
				event_type VARCHAR(100) NOT NULL,
				payload JSONB NOT NULL,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
				processed BOOLEAN DEFAULT FALSE
			);
		`)
	} else {
		_, err = dbConn.DB.Exec(`
			CREATE TABLE IF NOT EXISTS tickets (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				atendimento_id INTEGER NOT NULL,
				title TEXT NOT NULL,
				description TEXT,
				status TEXT NOT NULL,
				assigned_to TEXT,
				priority TEXT,
				type TEXT DEFAULT 'SUPPORT',
				contract_id TEXT,
				contract_status TEXT DEFAULT '',
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
			);
			CREATE TABLE IF NOT EXISTS appointments (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				ticket_id INTEGER NOT NULL,
				technician TEXT NOT NULL,
				scheduled_time TIMESTAMP NOT NULL,
				status TEXT NOT NULL,
				cancellation_reason TEXT
			);
			CREATE TABLE IF NOT EXISTS outbox_events (
				id INTEGER PRIMARY KEY AUTOINCREMENT,
				aggregate_type TEXT NOT NULL,
				aggregate_id INTEGER NOT NULL,
				event_type TEXT NOT NULL,
				payload TEXT NOT NULL,
				created_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP,
				processed BOOLEAN DEFAULT FALSE
			);
		`)
	}
	return err
}

func createTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		var input TicketInput
		if err := c.ShouldBindJSON(&input); err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
			return
		}

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Generate random atendimento_id if omitted
		atendimentoID := input.AtendimentoID
		if atendimentoID == 0 {
			rand.Seed(time.Now().UnixNano())
			atendimentoID = rand.Intn(9000) + 1000 // 1000 to 9999
		}

		status := "OPEN"
		assignedTo := "unassigned"
		ticketType := input.Type
		if ticketType == "" {
			ticketType = "SUPPORT"
		}
		contractStatus := ""
		if ticketType == "RETENTION" {
			contractStatus = "ACTIVE"
		}

		// Insert ticket
		query := dbConn.Builder.Insert("tickets").
			Columns("atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
			Values(atendimentoID, input.Title, input.Description, status, assignedTo, input.Priority, ticketType, input.ContractID, contractStatus, time.Now())

		var ticketID int64
		if dbConn.Type == "postgres" {
			query = query.Suffix("RETURNING id")
			sqlStr, args, err := query.ToSql()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			err = tx.QueryRow(sqlStr, args...).Scan(&ticketID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert ticket: " + err.Error()})
				return
			}
		} else {
			sqlStr, args, err := query.ToSql()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			res, err := tx.Exec(sqlStr, args...)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert ticket: " + err.Error()})
				return
			}
			ticketID, err = res.LastInsertId()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get last insert ID: " + err.Error()})
				return
			}
		}

		// Prepare Event Payload
		payloadMap := map[string]interface{}{
			"atendimento_id":  atendimentoID,
			"title":           input.Title,
			"description":     input.Description,
			"status":          status,
			"assigned_to":     assignedTo,
			"priority":        input.Priority,
			"type":            ticketType,
			"contract_id":     input.ContractID,
			"contract_status": contractStatus,
		}
		payloadBytes, err := json.Marshal(payloadMap)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal payload"})
			return
		}

		// Insert Outbox Event
		outboxQuery := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "ticket_created", string(payloadBytes), time.Now(), false)

		sqlStr, args, err := outboxQuery.ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(sqlStr, args...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{
			"message":        "Ticket created successfully",
			"ticket_id":      ticketID,
			"atendimento_id": atendimentoID,
		})
	}
}

func listTicketsHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		query, args, err := dbConn.Builder.Select("id", "atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
			From("tickets").
			OrderBy("id DESC").ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		rows, err := dbConn.DB.Query(query, args...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		defer rows.Close()

		var list []map[string]interface{}
		for rows.Next() {
			var id int
			var atendimentoID int
			var title, description, status, assignedTo, priority, ticketType, contractID, contractStatus string
			var updatedAt time.Time

			err := rows.Scan(&id, &atendimentoID, &title, &description, &status, &assignedTo, &priority, &ticketType, &contractID, &contractStatus, &updatedAt)
			if err != nil {
				continue
			}

			list = append(list, map[string]interface{}{
				"id":              id,
				"atendimento_id":  atendimentoID,
				"title":           title,
				"description":     description,
				"status":          status,
				"assigned_to":     assignedTo,
				"priority":        priority,
				"type":            ticketType,
				"contract_id":     contractID,
				"contract_status": contractStatus,
				"updated_at":      updatedAt,
			})
		}

		c.JSON(http.StatusOK, list)
	}
}

func getTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		ticketID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
			return
		}

		query, args, err := dbConn.Builder.Select("id", "atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
			From("tickets").
			Where(squirrel.Eq{"id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		var id int
		var atendimentoID int
		var title, description, status, assignedTo, priority, ticketType, contractID, contractStatus string
		var updatedAt time.Time

		err = dbConn.DB.QueryRow(query, args...).Scan(&id, &atendimentoID, &title, &description, &status, &assignedTo, &priority, &ticketType, &contractID, &contractStatus, &updatedAt)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error: " + err.Error()})
			return
		}

		// Also load appointment if exists
		var appt map[string]interface{}
		apptQuery, apptArgs, err := dbConn.Builder.Select("technician", "scheduled_time", "status", "cancellation_reason").
			From("appointments").Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()
		if err == nil {
			var tech, apptStatus string
			var scheduledTime time.Time
			var cancellationReason sql.NullString
			errAppt := dbConn.DB.QueryRow(apptQuery, apptArgs...).Scan(&tech, &scheduledTime, &apptStatus, &cancellationReason)
			if errAppt == nil {
				appt = map[string]interface{}{
					"technician":          tech,
					"scheduled_time":      scheduledTime,
					"status":              apptStatus,
					"cancellation_reason": cancellationReason.String,
				}
			}
		}

		c.JSON(http.StatusOK, gin.H{
			"id":              id,
			"atendimento_id":  atendimentoID,
			"title":           title,
			"description":     description,
			"status":          status,
			"assigned_to":     assignedTo,
			"priority":        priority,
			"type":            ticketType,
			"contract_id":     contractID,
			"contract_status": contractStatus,
			"updated_at":      updatedAt,
			"appointment":     appt,
		})
	}
}

func assignTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Update ticket
		updateQuery, updateArgs, err := dbConn.Builder.Update("tickets").
			Set("assigned_to", input.AssignedTo).
			Set("updated_at", time.Now()).
			Where(squirrel.Eq{"id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update ticket assignment: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		}

		// Write Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{"assigned_to": input.AssignedTo})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "ticket_assigned", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Ticket assigned successfully"})
	}
}

func forwardTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Get current ticket details
		var atendimentoID int
		var title, description, priority, ticketType, contractID, contractStatus string
		selectQuery, selectArgs, err := dbConn.Builder.Select("atendimento_id", "title", "description", "priority", "type", "contract_id", "contract_status").
			From("tickets").Where(squirrel.Eq{"id": ticketID}).ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		err = tx.QueryRow(selectQuery, selectArgs...).Scan(&atendimentoID, &title, &description, &priority, &ticketType, &contractID, &contractStatus)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error: " + err.Error()})
			return
		}

		newForwardedStatus := "FORWARDED"

		// 1. Update current ticket status to FORWARDED
		updateQuery, updateArgs, err := dbConn.Builder.Update("tickets").
			Set("status", newForwardedStatus).
			Set("updated_at", time.Now()).
			Where(squirrel.Eq{"id": ticketID}).ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		_, err = tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update current ticket status: " + err.Error()})
			return
		}

		// Write Outbox Event for forwarding current ticket
		forwardPayload, _ := json.Marshal(map[string]interface{}{"status": newForwardedStatus})
		outboxQuery1, outboxArgs1, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "ticket_forwarded", string(forwardPayload), time.Now(), false).ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		_, err = tx.Exec(outboxQuery1, outboxArgs1...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event 1: " + err.Error()})
			return
		}

		// 2. Create NEW ticket under the SAME atendimento_id assigned to the new agent
		fwdTitle := title
		if !strings.HasPrefix(title, "FWD:") {
			fwdTitle = "FWD: " + title
		}

		newStatus := "OPEN"
		insertQuery := dbConn.Builder.Insert("tickets").
			Columns("atendimento_id", "title", "description", "status", "assigned_to", "priority", "type", "contract_id", "contract_status", "updated_at").
			Values(atendimentoID, fwdTitle, description, newStatus, input.AssignedTo, priority, ticketType, contractID, contractStatus, time.Now())

		var newTicketID int64
		if dbConn.Type == "postgres" {
			insertQuery = insertQuery.Suffix("RETURNING id")
			sqlStr, args, err := insertQuery.ToSql()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			err = tx.QueryRow(sqlStr, args...).Scan(&newTicketID)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert new forwarded ticket: " + err.Error()})
				return
			}
		} else {
			sqlStr, args, err := insertQuery.ToSql()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
				return
			}
			res, err := tx.Exec(sqlStr, args...)
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert new forwarded ticket: " + err.Error()})
				return
			}
			newTicketID, err = res.LastInsertId()
			if err != nil {
				c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get last insert ID: " + err.Error()})
				return
			}
		}

		// Write Outbox Event for creating new ticket
		newTicketPayload, _ := json.Marshal(map[string]interface{}{
			"atendimento_id":  atendimentoID,
			"title":           fwdTitle,
			"description":     description,
			"status":          newStatus,
			"assigned_to":     input.AssignedTo,
			"priority":        priority,
			"type":            ticketType,
			"contract_id":     contractID,
			"contract_status": contractStatus,
		})
		outboxQuery2, outboxArgs2, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", newTicketID, "ticket_created", string(newTicketPayload), time.Now(), false).ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		_, err = tx.Exec(outboxQuery2, outboxArgs2...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event 2: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"message":           fmt.Sprintf("Ticket forwarded to %s successfully", input.AssignedTo),
			"old_ticket_id":     ticketID,
			"new_ticket_id":     newTicketID,
			"atendimento_id":    atendimentoID,
		})
	}
}

func resolveTicketHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		ticketID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
			return
		}

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		newStatus := "RESOLVED"

		// Update ticket
		updateQuery, updateArgs, err := dbConn.Builder.Update("tickets").
			Set("status", newStatus).
			Set("updated_at", time.Now()).
			Where(squirrel.Eq{"id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update ticket: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		}

		// Write to Outbox
		payloadBytes, _ := json.Marshal(map[string]interface{}{"status": newStatus})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "ticket_resolved", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Ticket resolved successfully"})
	}
}

func scheduleAppointmentHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Delete existing appointment for this ticket if any
		deleteQuery, deleteArgs, _ := dbConn.Builder.Delete("appointments").Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()
		_, _ = tx.Exec(deleteQuery, deleteArgs...)

		// Insert appointment
		insertQuery, insertArgs, err := dbConn.Builder.Insert("appointments").
			Columns("ticket_id", "technician", "scheduled_time", "status").
			Values(ticketID, input.Technician, input.ScheduledTime, "SCHEDULED").ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(insertQuery, insertArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert appointment: " + err.Error()})
			return
		}

		// Write Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{
			"technician":     input.Technician,
			"scheduled_time": input.ScheduledTime,
		})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "appointment_scheduled", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusCreated, gin.H{"message": "Appointment scheduled successfully"})
	}
}

func rescheduleAppointmentHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Update appointment
		updateQuery, updateArgs, err := dbConn.Builder.Update("appointments").
			Set("scheduled_time", input.ScheduledTime).
			Set("status", "SCHEDULED"). // reset to scheduled
			Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update appointment: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Appointment not found"})
			return
		}

		// Write Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{"scheduled_time": input.ScheduledTime})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "appointment_rescheduled", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Appointment rescheduled successfully"})
	}
}

func cancelAppointmentHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		newStatus := "CANCELLED"

		// Update appointment
		updateQuery, updateArgs, err := dbConn.Builder.Update("appointments").
			Set("status", newStatus).
			Set("cancellation_reason", input.Reason).
			Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update appointment status: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Appointment not found"})
			return
		}

		// Write Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{"reason": input.Reason})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "appointment_cancelled", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Appointment cancelled successfully"})
	}
}

func changeAppointmentStatusHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Update appointment status
		updateQuery, updateArgs, err := dbConn.Builder.Update("appointments").
			Set("status", input.Status).
			Where(squirrel.Eq{"ticket_id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update appointment status: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Appointment not found"})
			return
		}

		// Write Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{"status": input.Status})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "appointment_status_changed", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Appointment status updated successfully"})
	}
}

func cancelContractHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
		idStr := c.Param("id")
		ticketID, err := strconv.ParseInt(idStr, 10, 64)
		if err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid ticket ID"})
			return
		}

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		newContractStatus := "CANCELLED"

		// Update ticket
		updateQuery, updateArgs, err := dbConn.Builder.Update("tickets").
			Set("contract_status", newContractStatus).
			Set("updated_at", time.Now()).
			Where(squirrel.Eq{"id": ticketID, "type": "RETENTION"}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		res, err := tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update contract status: " + err.Error()})
			return
		}
		rows, err := res.RowsAffected()
		if err != nil || rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Retention ticket not found"})
			return
		}

		// Write Outbox Event
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "contract_cancelled", "{}", time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{"message": "Contract cancelled successfully"})
	}
}

func injectErrorHandler(dbConn *infrastructure.DbConn) gin.HandlerFunc {
	return func(c *gin.Context) {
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

		tx, err := dbConn.DB.Begin()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to start transaction"})
			return
		}
		defer tx.Rollback()

		// Write System Error Outbox Event
		payloadBytes, _ := json.Marshal(map[string]interface{}{"message": errMsg})
		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "system_error", string(payloadBytes), time.Now(), false).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(outboxQuery, outboxArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to insert outbox error event: " + err.Error()})
			return
		}

		if err := tx.Commit(); err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to commit transaction"})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"message":       "Simulated error event recorded in outbox",
			"error_details": errMsg,
		})
	}
}
