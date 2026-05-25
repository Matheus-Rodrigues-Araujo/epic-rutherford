import { Routes } from '@angular/router';
import { Investigator } from './investigator.component';
import { Legacy } from './legacy.component';

export const routes: Routes = [
  { path: 'investigator', component: Investigator },
  { path: 'legacy', component: Legacy },
  { path: '', redirectTo: 'investigator', pathMatch: 'full' },
  { path: '**', redirectTo: 'investigator' }
];
