import { Component, OnInit, OnDestroy } from '@angular/core';
import { Router } from '@angular/router';
import { AuthService } from './core/auth/auth.service';

@Component({
  selector: 'app-root',
  template: `
    <div class="app-wrapper">
      <header>
        <span class="brand">SSH Key Store</span>
        <nav *ngIf="isLoggedIn">
          <a routerLink="/keys" routerLinkActive="active">My Keys</a>
          <a routerLink="/contours" routerLinkActive="active">Contours</a>
          <a routerLink="/users" routerLinkActive="active">Users</a>
          <a routerLink="/terminal" routerLinkActive="active" class="pk-link" title="Pakistan Terminal">
            <svg class="pk-flag" viewBox="0 0 1200 800" xmlns="http://www.w3.org/2000/svg" aria-hidden="true">
              <rect width="1200" height="800" fill="#01411C"/>
              <rect width="300" height="800" fill="#ffffff"/>
              <path fill="#ffffff" d="M 820,240 A 160,160 0 1 0 820,560 A 130,130 0 1 1 820,240 Z"/>
              <polygon fill="#ffffff" points="890,340 912.6,372.9 950.8,360.5 927.3,392.9 950.8,425.3 912.6,412.9 890,445.8 867.4,412.9 829.2,425.3 852.7,392.9 829.2,360.5 867.4,372.9"/>
            </svg>
            <span class="pk-text">Pakistan</span>
          </a>
          <span class="user-info">{{ username }}</span>
          <button (click)="logout()">Logout</button>
        </nav>
      </header>
      <main>
        <router-outlet></router-outlet>
      </main>
      <footer class="app-footer">
        <span class="footer-cat" aria-hidden="true">🐈‍⬛</span>
        <span>
          Crafted by
          <a href="https://github.com/catsthoughts" target="_blank" rel="noopener noreferrer">catsthoughts</a>
          — slop production, shipped with love.
        </span>
      </footer>
    </div>
  `,
  styles: [`
    .app-wrapper { min-height: 100vh; display: flex; flex-direction: column; }
    header { background: #1565c0; color: white; padding: 0.75rem 1.5rem; display: flex; align-items: center; justify-content: space-between; }
    .brand { font-size: 1.2rem; font-weight: bold; }
    nav a { color: white; margin-right: 1rem; text-decoration: none; opacity: 0.85; }
    nav a.active { opacity: 1; font-weight: bold; border-bottom: 2px solid white; }
    nav a.pk-link { display: inline-flex; align-items: center; gap: 0.45rem; padding: 0.15rem 0.5rem; border-radius: 4px; background: rgba(1,65,28,0.25); transition: background 0.2s ease; }
    nav a.pk-link:hover { background: rgba(1,65,28,0.55); opacity: 1; }
    nav a.pk-link .pk-flag { width: 22px; height: 15px; border-radius: 2px; box-shadow: 0 1px 2px rgba(0,0,0,0.35); display: inline-block; flex: none; }
    nav a.pk-link .pk-text { letter-spacing: 0.02em; }
    .user-info { margin-right: 1rem; opacity: 0.9; font-size: 0.9rem; background: rgba(255,255,255,0.15); padding: 0.25rem 0.75rem; border-radius: 20px; }
    button { background: #c62828; color: white; border: none; padding: 0.4rem 1rem; cursor: pointer; border-radius: 4px; }
    main { flex: 1; padding: 1.5rem; width: 100%; max-width: 1200px; margin: 0 auto; box-sizing: border-box; }
    .app-footer {
      padding: 0.75rem 1.5rem;
      background: #e3f2fd;
      color: #1565c0;
      font-size: 0.82rem;
      text-align: center;
      border-top: 1px solid #bbdefb;
      display: flex;
      justify-content: center;
      align-items: center;
      gap: 0.5rem;
    }
    .app-footer a { color: #0d47a1; text-decoration: none; font-weight: 600; }
    .app-footer a:hover { text-decoration: underline; color: #1565c0; }
    .footer-cat { font-size: 1.1rem; line-height: 1; filter: drop-shadow(0 1px 1px rgba(0,0,0,0.15)); }
  `]
})
export class AppComponent implements OnInit, OnDestroy {
  isLoggedIn = false;
  username = '';
  private intervalId: any;

  constructor(private authService: AuthService, private router: Router) {}

  async ngOnInit(): Promise<void> {
    const authenticated = await this.authService.init();
    this.isLoggedIn = authenticated;
    this.username = this.authService.getUserName();

    if (authenticated) {
      const currentUrl = this.router.url;
      if (currentUrl === '/' || currentUrl === '/login' || currentUrl === '') {
        this.router.navigate(['/keys']);
      }
    }

    this.intervalId = setInterval(() => {
      this.isLoggedIn = this.authService.isLoggedIn();
      this.username = this.authService.getUserName();
    }, 1000);
  }

  ngOnDestroy(): void {
    if (this.intervalId) clearInterval(this.intervalId);
  }

  async logout(): Promise<void> {
    await this.authService.logout();
  }
}
