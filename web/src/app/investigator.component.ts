import { Component, OnInit, HostListener, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';
import { ActivatedRoute, Router, RouterModule } from '@angular/router';
import { AuthService } from './auth.service';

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

interface ConnectionPath {
  id: string;
  d: string;
  arrowPoints: string;
  active: boolean;
  dashed: boolean;
}

@Component({
  selector: 'app-investigator',
  standalone: true,
  imports: [FormsModule, CommonModule, RouterModule],
  templateUrl: './investigator.component.html',
  styleUrl: './investigator.component.css'
})
export class Investigator implements OnInit {
  private http = inject(HttpClient);
  private route = inject(ActivatedRoute);
  private router = inject(Router);
  private authService = inject(AuthService);

  get currentUser() {
    return this.authService.currentUserValue;
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/login']);
  }
  private api = 'http://localhost:8080/api';

  // State loaded from APIs
  allTickets: TicketState[] = [];
  events: TicketEvent[] = [];
  filteredEvents: TicketEvent[] = [];

  // Selected item states
  selectedTicketId: number | null = null;
  selectedEventIndex: number = -1;
  selectedEvent: TicketEvent | null = null;
  reconstructedState: TicketState | null = null;

  // Active event filters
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

  // Time Travel Date
  customAsOfDate: string = '';
  syncing: boolean = false;

  // SVG overlay paths
  connectionPaths: ConnectionPath[] = [];

  // Technical panel details (mocked dynamically per event)
  selectedNodeMetadata: any = null;

  ngOnInit() {
    this.loadTickets();
    
    // Subscribe to query parameters for deep linking
    this.route.queryParams.subscribe(params => {
      const tId = params['ticketId'];
      const aggId = params['aggregateId'];
      const corrId = params['correlationId'];
      const eType = params['eventType'];

      if (eType) {
        const types = eType.split(',');
        for (const key of Object.keys(this.filterEventTypes)) {
          this.filterEventTypes[key] = types.includes(key);
        }
      }

      if (tId) {
        const cleanId = parseInt(tId, 10);
        if (this.selectedTicketId !== cleanId) {
          this.selectedTicketId = cleanId;
          this.loadTicketEvents(cleanId);
        }
      } else if (aggId) {
        this.loadTicketByAggregate(aggId);
      } else if (corrId) {
        this.loadTicketByCorrelation(corrId);
      } else {
        this.selectedTicketId = null;
        this.reconstructedState = null;
        this.events = [];
        this.filteredEvents = [];
        this.connectionPaths = [];
        this.selectedNodeMetadata = null;
      }
    });

    // Auto-refresh in background (polling every 5s)
    setInterval(() => {
      this.refreshTicketsOnly();
      if (this.selectedTicketId !== null && !this.syncing) {
        this.refreshEventsOnly();
      }
    }, 5000);
  }

  loadTickets() {
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe({
      next: (data) => {
        this.allTickets = data || [];
      }
    });
  }

  refreshTicketsOnly() {
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe({
      next: (data) => {
        this.allTickets = data || [];
      }
    });
  }

  loadTicketEvents(id: number) {
    this.syncing = true;
    this.http.get<TicketEvent[]>(`${this.api}/chamados/${id}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        this.applyEventFilters();
        if (this.filteredEvents.length > 0) {
          // Default to latest matching event index
          this.selectEvent(this.filteredEvents.length - 1);
        } else {
          this.selectedEventIndex = -1;
          this.reconstructedState = null;
          this.selectedEvent = null;
          this.selectedNodeMetadata = null;
        }
        this.syncing = false;
        // Trigger coordinates redraw after DOM rendered
        setTimeout(() => this.updateConnections(), 150);
      },
      error: (err) => {
        console.error('Failed to load events for ticket:', id, err);
        this.syncing = false;
      }
    });
  }

  refreshEventsOnly() {
    if (this.selectedTicketId === null) return;
    const currentLen = this.events.length;
    this.http.get<TicketEvent[]>(`${this.api}/chamados/${this.selectedTicketId}/events`).subscribe({
      next: (data) => {
        this.events = data || [];
        if (this.events.length > currentLen) {
          this.applyEventFilters();
          this.selectEvent(this.filteredEvents.length - 1);
          setTimeout(() => this.updateConnections(), 150);
        }
      }
    });
  }

  loadTicketByAggregate(aggId: string) {
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe(data => {
      this.allTickets = data || [];
      const match = this.allTickets.find(t => t.contract_id === aggId || t.id.toString() === aggId);
      if (match) {
        this.router.navigate(['/monitor'], { queryParams: { ticketId: match.id }, queryParamsHandling: 'merge' });
      } else {
        alert(`Nenhum chamado encontrado com o ID/Contrato de agregado: "${aggId}"`);
        this.router.navigate(['/monitor']);
      }
    });
  }

  loadTicketByCorrelation(corrId: string) {
    const cleanCorr = parseInt(corrId, 10);
    if (isNaN(cleanCorr)) {
      alert(`ID de correlação inválido: "${corrId}"`);
      this.router.navigate(['/monitor']);
      return;
    }
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe(data => {
      this.allTickets = data || [];
      const match = this.allTickets.find(t => t.atendimento_id === cleanCorr);
      if (match) {
        this.router.navigate(['/monitor'], { queryParams: { ticketId: match.id }, queryParamsHandling: 'merge' });
      } else {
        alert(`Nenhum chamado encontrado com o ID de correlação: "${corrId}"`);
        this.router.navigate(['/monitor']);
      }
    });
  }

  applyEventFilters() {
    this.filteredEvents = this.events.filter(e => {
      return this.filterEventTypes[e.event_type];
    });
  }

  selectEvent(index: number) {
    if (index < 0 || index >= this.filteredEvents.length) return;
    this.selectedEventIndex = index;
    this.selectedEvent = this.filteredEvents[index];
    this.customAsOfDate = this.selectedEvent.created_at;
    this.reconstructStateAt(this.selectedEvent.created_at);
    this.generateNodeMetadata(this.selectedEvent, index);
    setTimeout(() => this.updateConnections(), 50);
  }

  onNodeClick(ev: TicketEvent) {
    const idx = this.filteredEvents.findIndex(e => e.id === ev.id);
    if (idx !== -1) {
      this.selectEvent(idx);
      this.updateUrlParams();
    }
  }

  onSliderChange(event: Event) {
    const target = event.target as HTMLInputElement;
    const index = parseInt(target.value, 10);
    this.selectEvent(index);
    this.updateUrlParams();
  }

  onCustomDateChange() {
    if (!this.customAsOfDate || this.selectedTicketId === null) return;
    this.reconstructStateAt(this.customAsOfDate);

    // Find closest event prior or equal to custom date in filtered events
    let closestIdx = -1;
    for (let i = 0; i < this.filteredEvents.length; i++) {
      if (new Date(this.filteredEvents[i].created_at) <= new Date(this.customAsOfDate)) {
        closestIdx = i;
      }
    }
    if (closestIdx !== -1) {
      this.selectedEventIndex = closestIdx;
      this.selectedEvent = this.filteredEvents[closestIdx];
      this.generateNodeMetadata(this.selectedEvent, closestIdx);
    } else {
      this.selectedEventIndex = -1;
      this.selectedEvent = null;
      this.selectedNodeMetadata = null;
    }
    setTimeout(() => this.updateConnections(), 50);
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
      this.selectedNodeMetadata = null;
    }
    this.updateUrlParams();
    setTimeout(() => this.updateConnections(), 100);
  }

  updateUrlParams() {
    const activeTypes = Object.keys(this.filterEventTypes)
      .filter(key => this.filterEventTypes[key])
      .join(',');

    this.router.navigate([], {
      relativeTo: this.route,
      queryParams: {
        ticketId: this.selectedTicketId,
        eventType: activeTypes || null
      },
      queryParamsHandling: 'merge'
    });
  }

  // Same Attendance session sidebar helper
  getSameAttendanceTickets(): TicketState[] {
    if (!this.reconstructedState) return [];
    const currentAtendimento = this.reconstructedState.atendimento_id;
    return this.allTickets.filter(t => t.atendimento_id === currentAtendimento);
  }

  navigateToTicket(id: number) {
    this.router.navigate(['/monitor'], { queryParams: { ticketId: id }, queryParamsHandling: 'merge' });
  }

  onGlobalSearch(val: string) {
    const query = val.trim();
    if (!query) return;

    if (/^\d+$/.test(query)) {
      this.router.navigate(['/monitor'], { queryParams: { ticketId: query } });
    } else if (query.toLowerCase().startsWith('cont-') || query.toLowerCase().startsWith('order-')) {
      this.router.navigate(['/monitor'], { queryParams: { aggregateId: query } });
    } else {
      this.router.navigate(['/monitor'], { queryParams: { correlationId: query } });
    }
  }

  // Event to Column Grid mapping
  getEventsByCol(col: number): TicketEvent[] {
    return this.filteredEvents.filter(e => this.getColNum(e.event_type) === col);
  }

  getColNum(type: string): number {
    switch (type) {
      case 'ticket_created':
        return 1;
      case 'ticket_assigned':
      case 'contract_cancelled':
        return 2;
      case 'appointment_scheduled':
      case 'appointment_rescheduled':
        return 3;
      default:
        // appointment_status_changed, appointment_cancelled, ticket_resolved, ticket_forwarded, system_error
        return 4;
    }
  }

  isEventActive(ev: TicketEvent): boolean {
    const activeIdx = this.filteredEvents.findIndex(e => e.id === ev.id);
    return activeIdx !== -1 && activeIdx <= this.selectedEventIndex;
  }

  getInlinePayload(ev: TicketEvent): string {
    if (ev.event_type === 'ticket_created') {
      return JSON.stringify({ type: ev.payload.type, priority: ev.payload.priority }, null, 2);
    }
    if (ev.event_type === 'ticket_assigned') {
      return JSON.stringify({ assigned_to: ev.payload.assigned_to }, null, 2);
    }
    if (ev.event_type === 'appointment_scheduled') {
      return JSON.stringify({ technician: ev.payload.technician }, null, 2);
    }
    if (ev.event_type === 'appointment_status_changed') {
      return JSON.stringify({ status: ev.payload.status }, null, 2);
    }
    if (ev.event_type === 'system_error') {
      return JSON.stringify({ message: ev.payload.message }, null, 2);
    }
    return JSON.stringify(ev.payload || {}, null, 2);
  }

  // Parent Mapping Core Logic
  getParentEvent(ev: TicketEvent): TicketEvent | null {
    const idx = this.filteredEvents.findIndex(e => e.id === ev.id);
    if (idx <= 0) return null;

    switch (ev.event_type) {
      case 'ticket_assigned':
      case 'contract_cancelled':
        return this.filteredEvents.find(e => e.event_type === 'ticket_created') || null;

      case 'appointment_scheduled':
        return this.findLatestBefore(idx, ['ticket_assigned', 'ticket_created']);

      case 'appointment_rescheduled':
      case 'appointment_cancelled':
      case 'appointment_status_changed':
        return this.filteredEvents.find(e => e.event_type === 'appointment_scheduled') || null;

      case 'system_error':
        // Exception branches from the preceding event
        return this.filteredEvents[idx - 1];

      case 'ticket_resolved':
      case 'ticket_forwarded':
        return this.findLatestBefore(idx, ['appointment_status_changed', 'ticket_assigned', 'ticket_created']);

      default:
        return this.filteredEvents[idx - 1];
    }
  }

  findLatestBefore(idx: number, types: string[]): TicketEvent | null {
    for (let i = idx - 1; i >= 0; i--) {
      if (types.includes(this.filteredEvents[i].event_type)) {
        return this.filteredEvents[i];
      }
    }
    return null;
  }

  // Bezier Connections overlay renderer
  @HostListener('window:resize')
  onResize() {
    this.updateConnections();
  }

  updateConnections() {
    if (typeof document === 'undefined') return;

    const wrapper = document.querySelector('.flow-graph-grid');
    const svgOverlay = document.querySelector('.graph-svg-overlay');
    if (!wrapper || !svgOverlay) return;

    const wrapRect = wrapper.getBoundingClientRect();
    const paths: ConnectionPath[] = [];

    for (const ev of this.filteredEvents) {
      const parent = this.getParentEvent(ev);
      if (!parent) continue;

      const parentEl = document.getElementById('node-' + parent.id);
      const childEl = document.getElementById('node-' + ev.id);

      if (parentEl && childEl) {
        const pRect = parentEl.getBoundingClientRect();
        const cRect = childEl.getBoundingClientRect();

        // Relative coordinates from grid container
        const x1 = pRect.right - wrapRect.left;
        const y1 = pRect.top + pRect.height / 2 - wrapRect.top;

        const x2 = cRect.left - wrapRect.left;
        const y2 = cRect.top + cRect.height / 2 - wrapRect.top;

        // Curve styling
        const controlDist = Math.max(35, (x2 - x1) * 0.45);
        const d = `M ${x1} ${y1} C ${x1 + controlDist} ${y1}, ${x2 - controlDist} ${y2}, ${x2} ${y2}`;

        // Arrow marker shape pointing left to right
        const arrW = 7;
        const arrH = 5;
        const arrowPoints = `${x2},${y2} ${x2 - arrW},${y2 - arrH} ${x2 - arrW},${y2 + arrH}`;

        const active = this.isEventActive(parent) && this.isEventActive(ev);

        paths.push({
          id: `${parent.id}-${ev.id}`,
          d,
          arrowPoints,
          active,
          dashed: ev.event_type === 'system_error' || ev.event_type === 'appointment_cancelled'
        });
      }
    }

    this.connectionPaths = paths;
  }

  // Generate realistic MQ details metadata
  generateNodeMetadata(ev: TicketEvent, index: number) {
    // Semi-consistent hashes based on event attributes
    const rawTxHash = `0x${((ev.id * 78241) % 9999999).toString(16).toUpperCase()}`;
    const rawCausalHash = `uuid-${((ev.id * 1381) % 10000).toString()}-causal-link`;
    const messageId = `mq-msg-22300${(ev.id * 921).toString()}`;

    this.selectedNodeMetadata = {
      aggregateVersion: index,
      eventId: 100000 + ev.id,
      transactionId: rawTxHash,
      causalLinkId: rawCausalHash,
      outboxStatus: 'Published',
      rabbitmqQueue: ev.event_type.startsWith('appointment_') ? 'AppointmentQueue' : 'TicketQueue',
      routingKey: `ticket.event.${ev.event_type}`,
      rabbitmqMessageId: messageId,
      relatedErrors: ev.event_type === 'system_error' 
        ? `Stack trace: at ticket_dispatch.go:L138\nError details: ${ev.payload.message}` 
        : null
    };
  }
}
