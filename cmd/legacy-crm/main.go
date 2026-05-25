package main

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"time"

	"crm-investigator/internal/infrastructure"

	"github.com/Masterminds/squirrel"
	"github.com/gin-gonic/gin"
)

type TicketInput struct {
	Title       string `json:"title" binding:"required"`
	Description string `json:"description"`
	Priority    string `json:"priority" binding:"required"`
}

type ForwardInput struct {
	AssignedTo string `json:"assigned_to" binding:"required"`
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

	// Routes
	r.POST("/tickets", createTicketHandler(dbConn))
	r.POST("/tickets/:id/forward", forwardTicketHandler(dbConn))
	r.POST("/tickets/:id/resolve", resolveTicketHandler(dbConn))
	r.GET("/tickets/:id", getTicketHandler(dbConn))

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
				title VARCHAR(255) NOT NULL,
				description TEXT,
				status VARCHAR(50) NOT NULL,
				assigned_to VARCHAR(100),
				priority VARCHAR(20),
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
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
				title TEXT NOT NULL,
				description TEXT,
				status TEXT NOT NULL,
				assigned_to TEXT,
				priority TEXT,
				updated_at TIMESTAMP DEFAULT CURRENT_TIMESTAMP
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

		status := "OPEN"
		assignedTo := "unassigned"

		// Insert ticket using Squirrel
		query := dbConn.Builder.Insert("tickets").
			Columns("title", "description", "status", "assigned_to", "priority", "updated_at").
			Values(input.Title, input.Description, status, assignedTo, input.Priority, time.Now())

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
			// SQLite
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
			"title":       input.Title,
			"description": input.Description,
			"status":      status,
			"assigned_to": assignedTo,
			"priority":    input.Priority,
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
			"message":   "Ticket created successfully",
			"ticket_id": ticketID,
		})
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

		// Verify ticket exists
		var currentStatus string
		selectQuery, selectArgs, err := dbConn.Builder.Select("status").From("tickets").Where(squirrel.Eq{"id": ticketID}).ToSql()
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		err = tx.QueryRow(selectQuery, selectArgs...).Scan(&currentStatus)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error: " + err.Error()})
			return
		}

		newStatus := "IN_PROGRESS"

		// Update ticket
		updateQuery, updateArgs, err := dbConn.Builder.Update("tickets").
			Set("assigned_to", input.AssignedTo).
			Set("status", newStatus).
			Set("updated_at", time.Now()).
			Where(squirrel.Eq{"id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		_, err = tx.Exec(updateQuery, updateArgs...)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to update ticket: " + err.Error()})
			return
		}

		// Write to Outbox
		payloadMap := map[string]interface{}{
			"assigned_to": input.AssignedTo,
			"status":      newStatus,
		}
		payloadBytes, err := json.Marshal(payloadMap)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal payload"})
			return
		}

		outboxQuery, outboxArgs, err := dbConn.Builder.Insert("outbox_events").
			Columns("aggregate_type", "aggregate_id", "event_type", "payload", "created_at", "processed").
			Values("ticket", ticketID, "ticket_forwarded", string(payloadBytes), time.Now(), false).ToSql()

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

		c.JSON(http.StatusOK, gin.H{
			"message": fmt.Sprintf("Ticket forwarded to %s successfully", input.AssignedTo),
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
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}
		if rows == 0 {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		}

		// Write to Outbox
		payloadMap := map[string]interface{}{
			"status": newStatus,
		}
		payloadBytes, err := json.Marshal(payloadMap)
		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to marshal payload"})
			return
		}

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

		c.JSON(http.StatusOK, gin.H{
			"message": "Ticket resolved successfully",
		})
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

		query, args, err := dbConn.Builder.Select("id", "title", "description", "status", "assigned_to", "priority", "updated_at").
			From("tickets").
			Where(squirrel.Eq{"id": ticketID}).ToSql()

		if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
			return
		}

		var id int
		var title, description, status, assignedTo, priority string
		var updatedAt time.Time

		err = dbConn.DB.QueryRow(query, args...).Scan(&id, &title, &description, &status, &assignedTo, &priority, &updatedAt)
		if err == sql.ErrNoRows {
			c.JSON(http.StatusNotFound, gin.H{"error": "Ticket not found"})
			return
		} else if err != nil {
			c.JSON(http.StatusInternalServerError, gin.H{"error": "Database error: " + err.Error()})
			return
		}

		c.JSON(http.StatusOK, gin.H{
			"id":          id,
			"title":       title,
			"description": description,
			"status":      status,
			"assigned_to": assignedTo,
			"priority":    priority,
			"updated_at":  updatedAt,
		})
	}
}
