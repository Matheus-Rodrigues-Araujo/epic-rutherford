import { ChangeDetectorRef, Component, OnInit, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { Subscription } from 'rxjs';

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
  updated_at: string;
}

@Component({
  selector: 'app-tickets-list',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule],
  templateUrl: './tickets-list.component.html',
  styleUrl: './tickets-list.component.css'
})
export class TicketsListComponent implements OnInit {
  private http = inject(HttpClient);
  private router = inject(Router);
  private cdr = inject(ChangeDetectorRef);
  private ticketsRequest?: Subscription;
  private api = 'http://localhost:8080/api';

  allTickets: TicketState[] = [];
  filteredTickets: TicketState[] = [];
  
  // Pagination & Filters
  readonly statusOptions = [
    { value: '', label: 'Todos' },
    { value: 'OPEN', label: 'Abertos' },
    { value: 'FORWARDED', label: 'Encaminhados' },
    { value: 'RESOLVED', label: 'Resolvidos' }
  ];
  statusFilter: string = '';
  filterQuery: string = '';
  visibleLimit: number = 15;
  loading: boolean = false;
  loadFailed: boolean = false;

  ngOnInit() {
    this.loadTickets();
  }

  loadTickets() {
    // Cancel the previous request so only the last chosen status is shown
    this.ticketsRequest?.unsubscribe();
    this.loading = true;
    this.loadFailed = false;
    const params: Record<string, string> = this.statusFilter ? { status: this.statusFilter } : {};

    this.ticketsRequest = this.http.get<TicketState[]>(`${this.api}/chamados`, { params }).subscribe({
      next: (data) => {
        // Sort tickets by ID descending (most recent first)
        this.showTickets((data || []).sort((a, b) => b.id - a.id));
      },
      error: (err) => {
        console.error('Failed to load tickets', err);
        this.loadFailed = true;
        this.showTickets([]);
      }
    });
  }

  private showTickets(tickets: TicketState[]) {
    this.allTickets = tickets;
    this.applyFilters();
    this.loading = false;
    // The app runs without Zone.js, so the view must be told to update
    this.cdr.markForCheck();
  }

  applyFilters() {
    const query = this.filterQuery.trim().toLowerCase();
    this.visibleLimit = 15; // Reset limit on filter changes
    
    if (!query) {
      this.filteredTickets = this.allTickets;
      return;
    }

    this.filteredTickets = this.allTickets.filter(t => {
      return (
        t.id.toString().includes(query) ||
        t.atendimento_id.toString().includes(query) ||
        t.title.toLowerCase().includes(query) ||
        t.assigned_to.toLowerCase().includes(query)
      );
    });
  }

  loadMore() {
    this.visibleLimit += 15;
  }

  viewTicketDetails(id: number) {
    this.router.navigate(['/monitor'], { queryParams: { ticketId: id } });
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
}
