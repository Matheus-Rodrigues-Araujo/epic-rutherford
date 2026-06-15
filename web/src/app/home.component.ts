import { Component, inject } from '@angular/core';
import { CommonModule } from '@angular/common';
import { Router, RouterModule } from '@angular/router';
import { AuthService } from './auth.service';

@Component({
  selector: 'app-home',
  standalone: true,
  imports: [CommonModule, RouterModule],
  templateUrl: './home.component.html',
  styleUrl: './home.component.css'
})
export class HomeComponent {
  private router = inject(Router);
  private authService = inject(AuthService);

  get currentUser() {
    return this.authService.currentUserValue;
  }

  logout() {
    this.authService.logout();
    this.router.navigate(['/login']);
  }

  navigateToTickets() {
    this.router.navigate(['/tickets']);
  }

  onGlobalSearch(val: string) {
    const query = val.trim();
    if (!query) return;

    if (/^\d+$/.test(query)) {
      // Numerical value = ticket ID
      this.router.navigate(['/monitor'], { queryParams: { ticketId: query } });
    } else if (query.toLowerCase().startsWith('cont-') || query.toLowerCase().startsWith('order-')) {
      // Aggregate ID
      this.router.navigate(['/monitor'], { queryParams: { aggregateId: query } });
    } else {
      // Fallback/correlation ID search
      this.router.navigate(['/monitor'], { queryParams: { correlationId: query } });
    }
  }
}
