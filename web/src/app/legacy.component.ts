import { Component, OnInit, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { CommonModule } from '@angular/common';
import { Router } from '@angular/router';
import { AuthService } from './auth.service';

interface LegacyTicket {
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
  appointment?: {
    technician: string;
    scheduled_time: string;
    status: string;
    cancellation_reason: string;
  };
}

@Component({
  selector: 'app-legacy',
  standalone: true,
  imports: [FormsModule, CommonModule],
  templateUrl: './legacy.component.html',
  styleUrl: './legacy.component.css'
})
export class Legacy implements OnInit {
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
  private api = 'http://localhost:8081';

  tickets: LegacyTicket[] = [];
  selectedTicket: LegacyTicket | null = null;

  // Ticket Creator Form
  newTitle: string = '';
  newDesc: string = '';
  newPriority: string = 'MEDIUM';
  newType: string = 'SUPPORT';
  newContractId: string = '';
  newAtendimentoId: number | null = null;

  // Assignment Form
  assignee: string = '';

  // Forward Form
  forwardee: string = '';

  // Appointment Form
  techName: string = '';
  apptDate: string = '';
  cancelReason: string = '';
  showCancelForm: boolean = false;

  // Error simulation
  customErrorMessage: string = '';

  ngOnInit() {
    this.loadTickets();
  }

  loadTickets() {
    this.http.get<LegacyTicket[]>(`${this.api}/tickets`).subscribe({
      next: (data) => {
        this.tickets = data || [];
      },
      error: (err) => {
        console.error('Failed to load legacy tickets', err);
      }
    });
  }

  selectTicket(ticket: LegacyTicket) {
    this.http.get<LegacyTicket>(`${this.api}/tickets/${ticket.id}`).subscribe({
      next: (data) => {
        this.selectedTicket = data;
        this.assignee = data.assigned_to;
        this.showCancelForm = false;
        this.cancelReason = '';
      },
      error: (err) => {
        console.error('Failed to load ticket details', err);
      }
    });
  }

  createTicket() {
    if (!this.newTitle.trim()) return;

    const payload = {
      title: this.newTitle,
      description: this.newDesc,
      priority: this.newPriority,
      type: this.newType,
      contract_id: this.newType === 'RETENTION' ? this.newContractId : '',
      atendimento_id: this.newAtendimentoId || 0
    };

    this.http.post(`${this.api}/tickets`, payload).subscribe({
      next: (res: any) => {
        this.newTitle = '';
        this.newDesc = '';
        this.newContractId = '';
        this.newAtendimentoId = null;
        this.loadTickets();
        
        // Auto-select the newly created ticket
        if (res.ticket_id) {
          setTimeout(() => {
            this.http.get<LegacyTicket>(`${this.api}/tickets/${res.ticket_id}`).subscribe(t => {
              this.selectTicket(t);
            });
          }, 200);
        }
      },
      error: (err) => {
        alert('Erro ao criar chamado. Verifique se o legacy está rodando.');
      }
    });
  }

  assignTicket() {
    if (!this.selectedTicket) return;
    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/assign`, { assigned_to: this.assignee }).subscribe({
      next: () => {
        alert('Chamado atribuído com sucesso.');
        this.reloadSelectedTicket();
      },
      error: (err) => {
        alert('Erro ao atribuir chamado.');
      }
    });
  }

  forwardTicket() {
    if (!this.selectedTicket || !this.forwardee.trim()) return;
    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/forward`, { assigned_to: this.forwardee }).subscribe({
      next: (res: any) => {
        alert(`Chamado encaminhado. Um novo chamado #${res.new_ticket_id} foi criado.`);
        this.forwardee = '';
        this.loadTickets();
        this.selectedTicket = null; // deselect since original is forwarded
      },
      error: (err) => {
        alert('Erro ao encaminhar chamado.');
      }
    });
  }

  resolveTicket() {
    if (!this.selectedTicket) return;
    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/resolve`, {}).subscribe({
      next: () => {
        alert('Chamado resolvido com sucesso.');
        this.reloadSelectedTicket();
        this.loadTickets();
      },
      error: (err) => {
        alert('Erro ao resolver chamado.');
      }
    });
  }

  scheduleAppointment() {
    if (!this.selectedTicket || !this.techName.trim() || !this.apptDate) return;
    
    const payload = {
      technician: this.techName,
      scheduled_time: new Date(this.apptDate).toISOString()
    };

    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/appointment/schedule`, payload).subscribe({
      next: () => {
        alert('Agendamento realizado.');
        this.techName = '';
        this.apptDate = '';
        this.reloadSelectedTicket();
      },
      error: () => {
        alert('Erro ao agendar técnico.');
      }
    });
  }

  rescheduleAppointment() {
    if (!this.selectedTicket || !this.apptDate) return;

    const payload = {
      scheduled_time: new Date(this.apptDate).toISOString()
    };

    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/appointment/reschedule`, payload).subscribe({
      next: () => {
        alert('Reagendamento concluído.');
        this.apptDate = '';
        this.reloadSelectedTicket();
      },
      error: () => {
        alert('Erro ao reagendar técnico.');
      }
    });
  }

  cancelAppointment() {
    if (!this.selectedTicket || !this.cancelReason.trim()) return;

    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/appointment/cancel`, { reason: this.cancelReason }).subscribe({
      next: () => {
        alert('Agendamento cancelado.');
        this.showCancelForm = false;
        this.cancelReason = '';
        this.reloadSelectedTicket();
      },
      error: () => {
        alert('Erro ao cancelar agendamento.');
      }
    });
  }

  changeAppointmentStatus(status: string) {
    if (!this.selectedTicket) return;

    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/appointment/status`, { status }).subscribe({
      next: () => {
        this.reloadSelectedTicket();
      },
      error: () => {
        alert('Erro ao atualizar status do agendamento.');
      }
    });
  }

  cancelContract() {
    if (!this.selectedTicket) return;
    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/contract/cancel`, {}).subscribe({
      next: () => {
        alert('Contrato cancelado com sucesso.');
        this.reloadSelectedTicket();
      },
      error: () => {
        alert('Erro ao cancelar contrato.');
      }
    });
  }

  injectError() {
    if (!this.selectedTicket) return;
    const msg = this.customErrorMessage.trim() || undefined;
    this.http.post(`${this.api}/tickets/${this.selectedTicket.id}/error`, { message: msg }).subscribe({
      next: (res: any) => {
        alert('Erro simulado disparado com sucesso! Verifique a linha do tempo no Investigator.');
        this.customErrorMessage = '';
      },
      error: () => {
        alert('Falha ao injetar erro.');
      }
    });
  }

  reloadSelectedTicket() {
    if (this.selectedTicket) {
      this.http.get<LegacyTicket>(`${this.api}/tickets/${this.selectedTicket.id}`).subscribe({
        next: (data) => {
          this.selectedTicket = data;
        }
      });
    }
  }
}
