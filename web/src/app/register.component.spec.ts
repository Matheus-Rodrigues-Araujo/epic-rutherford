import { describe, it, expect, beforeEach } from 'vitest';
import { TestBed } from '@angular/core/testing';
import { RegisterComponent } from './register.component';
import { AuthService } from './auth.service';
import { provideRouter } from '@angular/router';
import { of } from 'rxjs';

describe('RegisterComponent', () => {
  let mockAuthService: any;

  beforeEach(async () => {
    mockAuthService = {
      register: () => of({ message: 'Success' })
    };

    await TestBed.configureTestingModule({
      imports: [RegisterComponent],
      providers: [
        { provide: AuthService, useValue: mockAuthService },
        provideRouter([])
      ]
    }).compileComponents();
  });

  it('deve criar o componente de cadastro', () => {
    const fixture = TestBed.createComponent(RegisterComponent);
    const component = fixture.componentInstance;
    expect(component).toBeTruthy();
  });

  it('deve invalidar o formulário se as senhas não coincidirem', () => {
    const fixture = TestBed.createComponent(RegisterComponent);
    const component = fixture.componentInstance;
    fixture.detectChanges();

    component.registerForm.setValue({
      username: 'joaosilva',
      email: 'joao@email.com',
      birthdate: '1990-01-01',
      role: 'developer',
      password: 'password123',
      confirmPassword: 'password456'
    });

    expect(component.registerForm.valid).toBeFalsy();
    expect(component.registerForm.get('confirmPassword')?.errors?.['passwordMismatch']).toBeTruthy();
  });
});
