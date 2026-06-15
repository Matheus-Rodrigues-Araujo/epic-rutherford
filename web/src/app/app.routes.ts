import { Routes } from '@angular/router';
import { HomeComponent } from './home.component';
import { TicketsListComponent } from './tickets-list.component';
import { Investigator } from './investigator.component';
import { Legacy } from './legacy.component';
import { LoginComponent } from './login.component';
import { RegisterComponent } from './register.component';
import { authGuard } from './auth.guard';

export const routes: Routes = [
  { path: 'login', component: LoginComponent },
  { path: 'register', component: RegisterComponent },
  { path: 'home', component: HomeComponent, canActivate: [authGuard] },
  { path: 'tickets', component: TicketsListComponent, canActivate: [authGuard] },
  { path: 'monitor', component: Investigator, canActivate: [authGuard] },
  { path: 'legacy', component: Legacy, canActivate: [authGuard] },
  { path: '', redirectTo: 'home', pathMatch: 'full' },
  { path: '**', redirectTo: 'home' }
];
