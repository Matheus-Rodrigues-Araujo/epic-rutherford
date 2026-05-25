import { Component, OnInit, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';

interface TicketState {
  id: number;
  title: string;
  description: string;
  status: string;
  assigned_to: string;
  priority: string;
  updated_at: string;
}

interface TicketEvent {
  id: number;
  ticket_id: number;
  event_type: string;
  payload: any;
  created_at: string;
}

@Component({
  selector: 'app-root',
  standalone: true,
  imports: [FormsModule, CommonModule],
  templateUrl: './app.html',
  styleUrl: './app.css'
})
export class App implements OnInit {
  private http = inject(HttpClient);

  // API Endpoints
  private investigatorApi = 'http://localhost:8080/api';
  private legacyApi = 'http://localhost:8081';

  // State Variables
  tickets: TicketState[] = [];
  selectedTicketId: number | null = null;
  events: TicketEvent[] = [];
  selectedEventIndex: number = -1;
  reconstructedState: TicketState | null = null;
  selectedEvent: TicketEvent | null = null;

  // Time Travel Date Picker
  customAsOfDate: string = '';

  // Simulator Inputs
  newTicketTitle: string = '';
  newTicketDesc: string = '';
  newTicketPriority: string = 'MEDIUM';
  forwardAssignee: string = '';

  // Status/Messages
  syncStatus: string = 'Synced';
  syncing: boolean = false;

  ngOnInit() {
    this.loadTickets();
    // Auto-refresh ticket list periodically to see background worker sync
    setInterval(() => {
      this.loadTickets();
      if (this.selectedTicketId !== null && !this.syncing) {
        this.refreshEventsOnly();
      }
    }, 4000);
  }

  loadTickets() {
    this.http.get<TicketState[]>(`${this.investigatorApi}/chamados`).subscribe({
      next: (data) => {
        this.tickets = data || [];
      },
      error: (err) => {
        console.error('Failed to load tickets:', err);
      }
    });
  }

  selectTicket(id: number) {
    this.selectedTicketId = id;
    this.syncing = true;
    this.http.get<TicketEvent[]>(`${this.investigatorApi}/chamados/${id}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        if (this.events.length > 0) {
          // Default to latest event
          this.selectEvent(this.events.length - 1);
        } else {
          this.selectedEventIndex = -1;
          this.reconstructedState = null;
          this.selectedEvent = null;
        }
        this.syncing = false;
      },
      error: (err) => {
        console.error('Failed to load ticket events:', err);
        this.syncing = false;
      }
    });
  }

  refreshEventsOnly() {
    if (this.selectedTicketId === null) return;
    const currentLength = this.events.length;
    this.http.get<TicketEvent[]>(`${this.investigatorApi}/chamados/${this.selectedTicketId}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        // If new events arrived in background, auto-select latest event
        if (this.events.length > currentLength) {
          this.selectEvent(this.events.length - 1);
        }
      }
    });
  }

  selectEvent(index: number) {
    if (index < 0 || index >= this.events.length) return;
    this.selectedEventIndex = index;
    this.selectedEvent = this.events[index];
    this.customAsOfDate = this.selectedEvent.created_at;
    this.reconstructStateAt(this.selectedEvent.created_at);
  }

  onSliderChange(event: Event) {
    const target = event.target as HTMLInputElement;
    const index = parseInt(target.value, 10);
    this.selectEvent(index);
  }

  onCustomDateChange() {
    if (!this.customAsOfDate || this.selectedTicketId === null) return;
    this.reconstructStateAt(this.customAsOfDate);
    // Find closest event prior or equal to custom date for display in JSON
    let closestIndex = -1;
    for (let i = 0; i < this.events.length; i++) {
      if (new Date(this.events[i].created_at) <= new Date(this.customAsOfDate)) {
        closestIndex = i;
      }
    }
    if (closestIndex !== -1) {
      this.selectedEventIndex = closestIndex;
      this.selectedEvent = this.events[closestIndex];
    } else {
      this.selectedEventIndex = -1;
      this.selectedEvent = null;
    }
  }

  reconstructStateAt(asOf: string) {
    if (this.selectedTicketId === null) return;
    // Format timezone if needed, or pass directly.
    this.http.get<TicketState>(`${this.investigatorApi}/chamados/${this.selectedTicketId}/reconstruct?as_of=${asOf}`).subscribe({
      next: (data) => {
        this.reconstructedState = data;
      },
      error: (err) => {
        console.error('Reconstruction failed:', err);
      }
    });
  }

  // --- Simulator Actions (Interacting with the Legacy Monolith) ---

  triggerSyncWarning() {
    this.syncStatus = 'Syncing...';
    setTimeout(() => {
      this.loadTickets();
      if (this.selectedTicketId !== null) {
        this.selectTicket(this.selectedTicketId);
      }
      this.syncStatus = 'Synced';
    }, 2000);
  }

  createMockTicket() {
    if (!this.newTicketTitle.trim()) return;
    const payload = {
      title: this.newTicketTitle,
      description: this.newTicketDesc,
      priority: this.newTicketPriority
    };

    this.http.post(`${this.legacyApi}/tickets`, payload).subscribe({
      next: (res: any) => {
        this.newTicketTitle = '';
        this.newTicketDesc = '';
        this.triggerSyncWarning();
        if (res.ticket_id) {
          // Auto select the ticket in a moment
          setTimeout(() => {
            this.selectTicket(res.ticket_id);
          }, 2100);
        }
      },
      error: (err) => {
        alert('Error connecting to Legacy CRM. Is it running on port 8081?');
      }
    });
  }

  forwardMockTicket() {
    if (this.selectedTicketId === null || !this.forwardAssignee.trim()) return;
    const payload = {
      assigned_to: this.forwardAssignee
    };

    this.http.post(`${this.legacyApi}/tickets/${this.selectedTicketId}/forward`, payload).subscribe({
      next: () => {
        this.forwardAssignee = '';
        this.triggerSyncWarning();
      },
      error: (err) => {
        alert('Failed to forward ticket.');
      }
    });
  }

  resolveMockTicket() {
    if (this.selectedTicketId === null) return;
    this.http.post(`${this.legacyApi}/tickets/${this.selectedTicketId}/resolve`, {}).subscribe({
      next: () => {
        this.triggerSyncWarning();
      },
      error: (err) => {
        alert('Failed to resolve ticket.');
      }
    });
  }
}
