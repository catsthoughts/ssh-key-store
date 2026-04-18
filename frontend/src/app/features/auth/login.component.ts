import { Component, OnInit } from '@angular/core';
import { Router } from '@angular/router';
import { AuthService } from '../../core/auth/auth.service';

@Component({
  selector: 'app-login',
  template: `
    <div style="max-width: 400px; margin: 100px auto; text-align: center;">
      <h2>SSH Key Store</h2>
      <p>Please login with your Keycloak credentials.</p>
      <button (click)="login()" [disabled]="loading">
        {{ loading ? 'Checking...' : 'Login with Keycloak' }}
      </button>
    </div>
  `,
  styles: [`
    button {
      padding: 12px 24px; font-size: 16px;
      background: #1976d2; color: white;
      border: none; cursor: pointer; border-radius: 4px;
    }
    button:disabled { opacity: 0.6; cursor: default; }
  `]
})
export class LoginComponent implements OnInit {
  loading = true;

  constructor(private auth: AuthService, private router: Router) {}

  async ngOnInit(): Promise<void> {
    const authenticated = await this.auth.init();
    if (authenticated) {
      this.router.navigate(['/keys']);
      return;
    }
    this.loading = false;
  }

  login(): void {
    this.auth.login();
  }
}
