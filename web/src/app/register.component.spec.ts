import { TestBed, ComponentFixture } from '@angular/core/testing';
import { RegisterComponent } from './register.component';
import { ReactiveFormsModule } from '@angular/forms';
import { Router, ActivatedRoute } from '@angular/router';
import { of } from 'rxjs';

describe('RegisterComponent', () => {
  let component: RegisterComponent;
  let fixture: ComponentFixture<RegisterComponent>;
  let routerSpy: { navigate: any };

  beforeEach(async () => {
    routerSpy = { navigate: vi.fn() };

    await TestBed.configureTestingModule({
      imports: [RegisterComponent, ReactiveFormsModule],
      providers: [
        { provide: Router, useValue: routerSpy },
        { provide: ActivatedRoute, useValue: { snapshot: {}, paramMap: of({}), queryParamMap: of({}) } }
      ]
    }).compileComponents();

    fixture = TestBed.createComponent(RegisterComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('deve criar o componente', () => {
    expect(component).toBeTruthy();
  });

  it('deve inicializar o formulário como inválido', () => {
    expect(component.registerForm.valid).toBeFalsy();
    expect(component.registerForm.get('username')?.value).toBe('');
    expect(component.registerForm.get('email')?.value).toBe('');
    expect(component.registerForm.get('birthdate')?.value).toBe('');
    expect(component.registerForm.get('role')?.value).toBe('');
    expect(component.registerForm.get('password')?.value).toBe('');
    expect(component.registerForm.get('confirmPassword')?.value).toBe('');
  });

  it('deve validar tamanho mínimo do nome de usuário', () => {
    const username = component.registerForm.get('username');
    username?.setValue('ab');
    expect(username?.valid).toBeFalsy();
    expect(username?.errors?.['minlength']).toBeTruthy();

    username?.setValue('abc');
    expect(username?.valid).toBeTruthy();
  });

  it('deve validar formato do e-mail', () => {
    const email = component.registerForm.get('email');
    email?.setValue('emailinvalido');
    expect(email?.valid).toBeFalsy();
    expect(email?.errors?.['email']).toBeTruthy();

    email?.setValue('teste@dominio.com');
    expect(email?.valid).toBeTruthy();
  });

  it('deve validar que a data de nascimento seja no passado', () => {
    const birthdate = component.registerForm.get('birthdate');
    
    // Data futura
    const futureDate = new Date();
    futureDate.setDate(futureDate.getDate() + 5);
    const futureStr = futureDate.toISOString().split('T')[0];
    
    birthdate?.setValue(futureStr);
    expect(birthdate?.valid).toBeFalsy();
    expect(birthdate?.errors?.['notPast']).toBeTruthy();

    // Data passada
    birthdate?.setValue('2000-01-01');
    expect(birthdate?.valid).toBeTruthy();
  });

  it('deve validar se as senhas coincidem', () => {
    const form = component.registerForm;
    const password = form.get('password');
    const confirmPassword = form.get('confirmPassword');

    password?.setValue('123456');
    confirmPassword?.setValue('1234567');
    
    // Dispara a validação cruzada do FormGroup
    form.updateValueAndValidity();
    
    expect(confirmPassword?.errors?.['passwordMismatch']).toBeTruthy();
    expect(form.errors?.['passwordMismatch']).toBeTruthy();

    confirmPassword?.setValue('123456');
    form.updateValueAndValidity();

    expect(confirmPassword?.errors).toBeNull();
    expect(form.errors).toBeNull();
  });

  it('não deve enviar o formulário se estiver inválido', () => {
    component.onSubmit();
    expect(component.isLoading).toBeFalsy();
    expect(component.successMessage).toBe('');
  });

  it('deve simular envio com sucesso e redirecionar para a home', () => {
    vi.useFakeTimers();
    
    const form = component.registerForm;
    form.get('username')?.setValue('testuser');
    form.get('email')?.setValue('test@example.com');
    form.get('birthdate')?.setValue('1995-05-15');
    form.get('role')?.setValue('developer');
    form.get('password')?.setValue('securepass');
    form.get('confirmPassword')?.setValue('securepass');
    form.updateValueAndValidity();

    expect(form.valid).toBeTruthy();

    component.onSubmit();
    expect(component.isLoading).toBeTruthy();

    // Avança o tempo do simulador do carregamento (1.5 segundos)
    vi.advanceTimersByTime(1500);
    expect(component.isLoading).toBeFalsy();
    expect(component.successMessage).toContain('Cadastro realizado com sucesso');

    // Avança o tempo do redirecionamento (2 segundos)
    vi.advanceTimersByTime(2000);
    expect(routerSpy.navigate).toHaveBeenCalledWith(['/home']);
    
    vi.useRealTimers();
  });
});
