import { Component, OnInit, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';

interface TicketState {
  id: number;
  atendimento_id: number;
  title: string;
  description: string;
  status: string;
  assigned_to: string;
  priority: string;
  type: string;
  contract_id: string;
  contract_status: string;
  appointment?: {
    technician: string;
    scheduled_time: string;
    status: string;
    cancellation_reason: string;
  };
  errors?: string[];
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
  selector: 'app-investigator',
  standalone: true,
  imports: [FormsModule, CommonModule],
  templateUrl: './investigator.component.html',
  styleUrl: './investigator.component.css'
})
export class Investigator implements OnInit {
  private http = inject(HttpClient);
  private api = 'http://localhost:8080/api';

  // Master lists loaded from API
  allTickets: TicketState[] = [];
  events: TicketEvent[] = [];

  // Filtered lists shown in UI
  filteredTickets: TicketState[] = [];
  filteredEvents: TicketEvent[] = [];

  // Selected item states
  selectedTicketId: number | null = null;
  selectedEventIndex: number = -1;
  reconstructedState: TicketState | null = null;
  selectedEvent: TicketEvent | null = null;

  // Ticket Filter Inputs
  searchTicketId: string = '';
  searchAssignee: string = '';
  filterTicketType: string = 'ALL';

  // Event Filter Inputs
  searchEventUser: string = '';
  filterEventTypes: { [key: string]: boolean } = {
    'ticket_created': true,
    'ticket_assigned': true,
    'ticket_forwarded': true,
    'ticket_resolved': true,
    'appointment_scheduled': true,
    'appointment_rescheduled': true,
    'appointment_cancelled': true,
    'appointment_status_changed': true,
    'contract_cancelled': true,
    'system_error': true
  };

  // Time travel precision date
  customAsOfDate: string = '';
  syncing: boolean = false;

  ngOnInit() {
    this.loadTickets();
    // Auto-refresh periodically in background
    setInterval(() => {
      this.refreshTicketsOnly();
      if (this.selectedTicketId !== null && !this.syncing) {
        this.refreshEventsOnly();
      }
    }, 4000);
  }

  loadTickets() {
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe({
      next: (data) => {
        this.allTickets = data || [];
        this.applyTicketFilters();
      },
      error: (err) => {
        console.error('Failed to load tickets in investigator:', err);
      }
    });
  }

  refreshTicketsOnly() {
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe({
      next: (data) => {
        this.allTickets = data || [];
        this.applyTicketFilters();
      }
    });
  }

  applyTicketFilters() {
    this.filteredTickets = this.allTickets.filter(t => {
      // 1. Ticket ID filter
      if (this.searchTicketId.trim() && !t.id.toString().includes(this.searchTicketId.trim())) {
        return false;
      }
      // 2. Assignee filter
      if (this.searchAssignee.trim() && !t.assigned_to.toLowerCase().includes(this.searchAssignee.toLowerCase())) {
        return false;
      }
      // 3. Ticket Type filter
      if (this.filterTicketType !== 'ALL' && t.type !== this.filterTicketType) {
        return false;
      }
      return true;
    });
  }

  selectTicket(id: number) {
    this.selectedTicketId = id;
    this.syncing = true;
    this.http.get<TicketEvent[]>(`${this.api}/chamados/${id}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        this.applyEventFilters();
        if (this.filteredEvents.length > 0) {
          // Default to latest matching event
          this.selectEvent(this.filteredEvents.length - 1);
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
    this.http.get<TicketEvent[]>(`${this.api}/chamados/${this.selectedTicketId}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        if (this.events.length > currentLength) {
          this.applyEventFilters();
          // Auto select the latest if new events arrived
          this.selectEvent(this.filteredEvents.length - 1);
        }
      }
    });
  }

  applyEventFilters() {
    this.filteredEvents = this.events.filter(e => {
      // 1. Event Type checkbox filter
      if (!this.filterEventTypes[e.event_type]) {
        return false;
      }
      // 2. Event User / Technician search filter
      if (this.searchEventUser.trim()) {
        const query = this.searchEventUser.toLowerCase();
        let match = false;
        
        // Search in assignee field
        if (e.payload.assigned_to && e.payload.assigned_to.toLowerCase().includes(query)) {
          match = true;
        }
        // Search in technician field
        if (e.payload.technician && e.payload.technician.toLowerCase().includes(query)) {
          match = true;
        }
        
        if (!match) return false;
      }
      return true;
    });
  }

  selectEvent(index: number) {
    if (index < 0 || index >= this.filteredEvents.length) return;
    this.selectedEventIndex = index;
    this.selectedEvent = this.filteredEvents[index];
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
    
    // Find closest event prior or equal to custom date in filtered events
    let closestIndex = -1;
    for (let i = 0; i < this.filteredEvents.length; i++) {
      if (new Date(this.filteredEvents[i].created_at) <= new Date(this.customAsOfDate)) {
        closestIndex = i;
      }
    }
    if (closestIndex !== -1) {
      this.selectedEventIndex = closestIndex;
      this.selectedEvent = this.filteredEvents[closestIndex];
    } else {
      this.selectedEventIndex = -1;
      this.selectedEvent = null;
    }
  }

  reconstructStateAt(asOf: string) {
    if (this.selectedTicketId === null) return;
    this.http.get<TicketState>(`${this.api}/chamados/${this.selectedTicketId}/reconstruct?as_of=${asOf}`).subscribe({
      next: (data) => {
        this.reconstructedState = data;
      },
      error: (err) => {
        console.error('Reconstruction failed:', err);
      }
    });
  }

  toggleEventTypeFilter(type: string) {
    this.filterEventTypes[type] = !this.filterEventTypes[type];
    this.applyEventFilters();
    if (this.filteredEvents.length > 0) {
      this.selectEvent(this.filteredEvents.length - 1);
    } else {
      this.selectedEventIndex = -1;
      this.reconstructedState = null;
      this.selectedEvent = null;
    }
  }
}
