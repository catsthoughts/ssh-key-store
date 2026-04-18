import { Injectable } from '@angular/core';
import Keycloak from 'keycloak-js';
import { environment } from '../../../environments/environment';

@Injectable({
  providedIn: 'root'
})
export class AuthService {
  private keycloak: Keycloak | null = null;
  private initPromise: Promise<boolean> | null = null;

  // Initializes Keycloak exactly once. Returns true if already authenticated.
  init(): Promise<boolean> {
    if (this.initPromise) return this.initPromise;

    this.keycloak = new Keycloak({
      url: environment.keycloak.url,
      realm: environment.keycloak.realm,
      clientId: environment.keycloak.clientId
    });

    // Never reset initPromise — even on error, so we don't loop forever.
    this.initPromise = this.keycloak
      .init({
        onLoad: 'check-sso',
        silentCheckSsoRedirectUri: window.location.origin + '/silent-check-sso.html',
        checkLoginIframe: false
      })
      .catch((err) => {
        console.error('Keycloak init error:', err);
        return false;
      });

    return this.initPromise;
  }

  async login(): Promise<void> {
    await this.init();
    if (this.keycloak && !this.keycloak.authenticated) {
      await this.keycloak.login({
        redirectUri: window.location.origin + '/#/keys'
      });
    }
  }

  async logout(): Promise<void> {
    if (this.keycloak) {
      await this.keycloak.logout({
        redirectUri: window.location.origin + '/#/login'
      });
    }
  }

  isLoggedIn(): boolean {
    return this.keycloak?.authenticated ?? false;
  }

  getToken(): string | null {
    return this.keycloak?.token ?? null;
  }

  getUserName(): string {
    return (this.keycloak?.tokenParsed as any)?.preferred_username || '';
  }

  getUserId(): string {
    return this.keycloak?.tokenParsed?.sub || '';
  }

  isAdmin(): boolean {
    const roles = (this.keycloak?.tokenParsed as any)?.realm_access?.roles || [];
    return roles.includes('ssh-admin');
  }
}
