import { Component, OnInit, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { CommonModule } from '@angular/common';
import { FormsModule } from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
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
  private authService = inject(AuthService);

  get currentUser() {
    return this.authService.currentUserValue;
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/login']);
  }
  private api = 'http://localhost:8080/api';

  allTickets: TicketState[] = [];
  filteredTickets: TicketState[] = [];
  
  // Pagination & Filters
  filterQuery: string = '';
  visibleLimit: number = 15;
  loading: boolean = false;

  ngOnInit() {
    this.loadTickets();
  }

  loadTickets() {
    this.loading = true;
    this.http.get<TicketState[]>(`${this.api}/chamados`).subscribe({
      next: (data) => {
        // Sort tickets by ID descending (most recent first)
        this.allTickets = (data || []).sort((a, b) => b.id - a.id);
        this.applyFilters();
        this.loading = false;
      },
      error: (err) => {
        console.error('Failed to load tickets', err);
        this.loading = false;
      }
    });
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
