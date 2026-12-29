import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { TicketsListComponent } from './tickets-list.component';

const URL = 'http://localhost:8080/api/chamados';

function ticket(id: number, title: string, status: string) {
  return {
    id, title, status, atendimento_id: 5000 + id, description: '', assigned_to: 'agente@crm.com',
    priority: 'HIGH', type: 'SUPPORT', contract_id: '', contract_status: '', updated_at: ''
  };
}

describe('TicketsListComponent', () => {
  let fixture: ComponentFixture<TicketsListComponent>;
  let http: HttpTestingController;
  let page: HTMLElement;

  // Never calls detectChanges: the screen has to update by itself, as in the real app
  const settle = async () => {
    await new Promise(resolve => setTimeout(resolve, 20));
    await fixture.whenStable();
  };

  const rows = () => Array.from(page.querySelectorAll('.title-cell')).map(cell => cell.textContent);

  const chooseStatus = async (value: string) => {
    const select = page.querySelector<HTMLSelectElement>('.status-filter')!;
    select.value = value;
    select.dispatchEvent(new Event('change'));
    await settle();
  };

  beforeEach(async () => {
    TestBed.configureTestingModule({
      imports: [TicketsListComponent],
      providers: [provideRouter([]), provideHttpClient(), provideHttpClientTesting()]
    });
    http = TestBed.inject(HttpTestingController);
    fixture = TestBed.createComponent(TicketsListComponent);
    page = fixture.nativeElement;
    await settle();
    http.expectOne(URL).flush([ticket(1, 'Sem sinal', 'OPEN'), ticket(2, 'Fatura', 'RESOLVED')]);
    await settle();
  });

  afterEach(() => http.verify());

  it('should list all tickets without the status parameter', () => {
    expect(rows()).toEqual(['Fatura', 'Sem sinal']);
    const labels = Array.from(page.querySelectorAll('.status-filter option')).map(o => o.textContent);
    expect(labels).toEqual(['Todos', 'Abertos', 'Encaminhados', 'Resolvidos']);
  });

  it('should request the chosen status and show the result', async () => {
    await chooseStatus('OPEN');
    http.expectOne(`${URL}?status=OPEN`).flush([ticket(1, 'Sem sinal', 'OPEN')]);
    await settle();
    expect(rows()).toEqual(['Sem sinal']);
  });

  it('should drop the parameter when going back to Todos', async () => {
    await chooseStatus('OPEN');
    http.expectOne(`${URL}?status=OPEN`).flush([]);
    await chooseStatus('');
    http.expectOne(URL).flush([ticket(1, 'Sem sinal', 'OPEN')]);
    await settle();
    expect(rows()).toEqual(['Sem sinal']);
  });

  it('should show the empty message when there are no tickets', async () => {
    await chooseStatus('FORWARDED');
    http.expectOne(`${URL}?status=FORWARDED`).flush([]);
    await settle();
    expect(page.textContent).toContain('Nenhum chamado identificado');
  });

  it('should combine status and text filters', async () => {
    const input = page.querySelector<HTMLInputElement>('.table-filter input')!;
    input.value = 'sinal';
    input.dispatchEvent(new Event('input'));
    input.dispatchEvent(new Event('keyup'));
    await chooseStatus('OPEN');
    http.expectOne(`${URL}?status=OPEN`).flush([ticket(1, 'Sem sinal', 'OPEN'), ticket(3, 'Troca de plano', 'OPEN')]);
    await settle();
    expect(rows()).toEqual(['Sem sinal']);
  });

  it('should keep only the last chosen status', async () => {
    await chooseStatus('OPEN');
    const first = http.expectOne(`${URL}?status=OPEN`);
    await chooseStatus('RESOLVED');
    expect(first.cancelled).toBe(true);
    http.expectOne(`${URL}?status=RESOLVED`).flush([ticket(2, 'Fatura', 'RESOLVED')]);
    await settle();
    expect(rows()).toEqual(['Fatura']);
  });

  it('should not show old tickets when the request fails', async () => {
    await chooseStatus('OPEN');
    http.expectOne(`${URL}?status=OPEN`).flush({ error: 'x' }, { status: 500, statusText: 'Erro' });
    await settle();
    expect(rows()).toEqual([]);
    expect(page.textContent).toContain('Não foi possível carregar');
  });
});
