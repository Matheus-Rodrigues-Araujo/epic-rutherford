import { Routes } from '@angular/router';
import { HomeComponent } from './home.component';
import { TicketsListComponent } from './tickets-list.component';
import { Investigator } from './investigator.component';
import { Legacy } from './legacy.component';
import { RegisterComponent } from './register.component';

export const routes: Routes = [
  { path: 'home', component: HomeComponent },
  { path: 'tickets', component: TicketsListComponent },
  { path: 'monitor', component: Investigator },
  { path: 'legacy', component: Legacy },
  { path: 'register', component: RegisterComponent },
  { path: '', redirectTo: 'home', pathMatch: 'full' },
  { path: '**', redirectTo: 'home' }
];

