import { Component } from '@angular/core';
import { ApiService, UserKeysLookupResponse, UserKeysContourGroup, Key } from '../../core/services/api.service';
import { extractErrorMessage } from '../../core/utils/http-error';

@Component({
  selector: 'app-users',
  template: `
    <div class="container">
      <h2>User Lookup</h2>
      <p class="hint">Look up all SSH public keys owned by a user, grouped by contour. Keys are returned in full so you can copy &amp; paste them directly.</p>

      <form class="lookup-form" (submit)="search(); $event.preventDefault()">
        <div class="form-group">
          <label>Username <span class="required">*</span></label>
          <input [(ngModel)]="username" name="username" placeholder="e.g. john.doe" autocomplete="off" required/>
        </div>
        <button class="btn-primary" type="submit" [disabled]="!username.trim() || loading">
          {{ loading ? 'Searching…' : 'Search' }}
        </button>
      </form>

      <div *ngIf="error" class="error-banner">
        <span>{{ error }}</span>
        <button class="error-close" (click)="error = ''" title="Dismiss">✕</button>
      </div>

      <div *ngIf="result && !loading" class="result">
        <div class="summary">
          <strong>{{ result.username }}</strong> — {{ result.total_keys }} key<span *ngIf="result.total_keys !== 1">s</span>
          across {{ result.contours.length }} contour<span *ngIf="result.contours.length !== 1">s</span>
        </div>

        <p *ngIf="result.total_keys === 0" class="empty">No keys found for this username.</p>

        <div *ngFor="let group of result.contours" class="contour-card">
          <div class="contour-header">
            <h3>{{ group.contour_name || 'Unknown contour' }}</h3>
            <span class="contour-id mono">{{ group.contour_id }}</span>
            <span class="badge">{{ group.keys.length }} key<span *ngIf="group.keys.length !== 1">s</span></span>
            <button class="btn-secondary" (click)="copyAll(group)" title="Copy all public keys in authorized_keys format">
              Copy all
            </button>
          </div>

          <div *ngFor="let key of group.keys" class="key-row">
            <div class="key-meta">
              <span class="key-name">{{ key.name || '(unnamed)' }}</span>
              <span class="key-fp mono">{{ key.fingerprint }}</span>
              <span class="key-date">{{ key.uploaded_at | date:'dd.MM.yyyy HH:mm' }}</span>
            </div>
            <div class="key-pub-row">
              <pre class="key-pub mono">{{ key.public_key }}</pre>
              <button class="btn-secondary copy-btn" (click)="copyKey(key)" [class.copied]="copiedId === key.id">
                {{ copiedId === key.id ? 'Copied ✓' : 'Copy' }}
              </button>
            </div>
          </div>
        </div>
      </div>
    </div>
  `,
  styles: [`
    .container { max-width: 1100px; }
    .hint { color: #666; font-size: 0.92rem; margin-top: -0.5rem; }
    .lookup-form { display: flex; gap: 0.75rem; align-items: flex-end; margin-bottom: 1rem; }
    .lookup-form .form-group { flex: 1; margin: 0; }
    label { display: block; font-weight: 500; margin-bottom: 4px; }
    .required { color: #c62828; }
    input { width: 100%; padding: 8px 10px; border: 1px solid #ccc; border-radius: 4px; font-size: 14px; box-sizing: border-box; }
    .btn-primary { background: #1565c0; color: white; border: none; padding: 9px 18px; border-radius: 4px; cursor: pointer; font-size: 14px; }
    .btn-primary:disabled { opacity: 0.55; cursor: default; }
    .btn-secondary { background: #455a64; color: white; border: none; padding: 6px 12px; border-radius: 4px; cursor: pointer; font-size: 12px; }
    .btn-secondary:hover { background: #37474f; }
    .btn-secondary.copied { background: #2e7d32; }
    .error-banner { display: flex; align-items: flex-start; gap: 0.75rem; background: #fdecea; border: 1px solid #f5c6cb; border-radius: 4px; padding: 0.6rem 0.9rem; margin-bottom: 1rem; color: #b71c1c; font-size: 14px; }
    .error-banner span { flex: 1; }
    .error-close { background: none; border: none; cursor: pointer; color: #b71c1c; font-size: 16px; padding: 0; line-height: 1; }
    .summary { background: #e3f2fd; border: 1px solid #bbdefb; padding: 0.7rem 1rem; border-radius: 4px; margin-bottom: 1rem; font-size: 14px; }
    .empty { color: #777; font-style: italic; }
    .contour-card { border: 1px solid #ddd; border-radius: 6px; margin-bottom: 1rem; background: #fff; overflow: hidden; }
    .contour-header { display: flex; align-items: center; gap: 0.75rem; padding: 0.6rem 1rem; background: #f5f5f5; border-bottom: 1px solid #e0e0e0; flex-wrap: wrap; }
    .contour-header h3 { margin: 0; font-size: 1rem; color: #1565c0; }
    .contour-id { color: #888; font-size: 11px; }
    .badge { background: #1565c0; color: white; border-radius: 10px; padding: 2px 8px; font-size: 11px; }
    .contour-header .btn-secondary { margin-left: auto; }
    .key-row { padding: 0.75rem 1rem; border-top: 1px solid #eee; }
    .key-row:first-child { border-top: none; }
    .key-meta { display: flex; gap: 1rem; font-size: 12px; color: #555; margin-bottom: 6px; flex-wrap: wrap; }
    .key-name { font-weight: 600; color: #333; }
    .key-fp { color: #888; }
    .key-date { color: #888; margin-left: auto; }
    .key-pub-row { display: flex; gap: 0.5rem; align-items: stretch; }
    .key-pub { flex: 1; margin: 0; padding: 8px 10px; background: #263238; color: #eceff1; border-radius: 4px; font-size: 12px; white-space: pre-wrap; word-break: break-all; overflow-wrap: anywhere; max-height: 120px; overflow-y: auto; }
    .copy-btn { flex-shrink: 0; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; }
  `]
})
export class UsersComponent {
  username = '';
  loading = false;
  error = '';
  result: UserKeysLookupResponse | null = null;
  copiedId: string | null = null;

  constructor(private api: ApiService) {}

  search(): void {
    const name = this.username.trim();
    if (!name) return;
    this.error = '';
    this.result = null;
    this.loading = true;
    this.api.getKeysByUsername(name).subscribe(
      (res) => {
        this.result = res;
        this.loading = false;
      },
      (err) => {
        this.error = extractErrorMessage(err);
        this.loading = false;
      }
    );
  }

  copyKey(key: Key): void {
    this.writeClipboard(key.public_key).then(() => {
      this.copiedId = key.id;
      setTimeout(() => {
        if (this.copiedId === key.id) this.copiedId = null;
      }, 1500);
    });
  }

  copyAll(group: UserKeysContourGroup): void {
    const text = group.keys.map(k => k.public_key).join('\n') + '\n';
    this.writeClipboard(text);
  }

  private async writeClipboard(text: string): Promise<void> {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
        return;
      }
    } catch { /* fall through */ }
    // Fallback: textarea + execCommand
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } catch { /* ignore */ }
    document.body.removeChild(ta);
  }
}
