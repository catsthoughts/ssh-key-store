import { NgModule } from '@angular/core';
import { RouterModule, Routes } from '@angular/router';
import { LoginComponent } from './features/auth/login.component';
import { KeysComponent } from './features/keys/keys.component';
import { ContoursComponent } from './features/contours/contours.component';
import { TerminalComponent } from './features/terminal/terminal.component';
import { UsersComponent } from './features/users/users.component';
import { AuthGuard } from './core/auth/auth.guard';

const routes: Routes = [
  { path: 'login', component: LoginComponent },
  { path: 'keys', component: KeysComponent, canActivate: [AuthGuard] },
  { path: 'contours', component: ContoursComponent, canActivate: [AuthGuard] },
  { path: 'users', component: UsersComponent, canActivate: [AuthGuard] },
  { path: 'terminal', component: TerminalComponent, canActivate: [AuthGuard] },
  { path: '', redirectTo: '/login', pathMatch: 'full' },
  { path: '**', redirectTo: '/login' }
];

@NgModule({
  imports: [RouterModule.forRoot(routes, { useHash: true })],
  exports: [RouterModule]
})
export class AppRoutingModule { }
