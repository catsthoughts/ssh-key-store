import { Component, OnInit } from '@angular/core';
import { ApiService, Contour, Key } from '../../core/services/api.service';
import { AuthService } from '../../core/auth/auth.service';
import { extractErrorMessage } from '../../core/utils/http-error';

interface ContourState {
  contour: Contour;
  expanded: boolean;
  keys: Key[];
  loading: boolean;
  showAddForm: boolean;
  newKey: { public_key: string; name: string };
  error: string;
}

@Component({
  selector: 'app-contours',
  template: `
    <div class="container">
      <h2>Contours</h2>

      <!-- Admin: create contour -->
      <div *ngIf="isAdmin" class="admin-panel">
        <button class="btn-primary" (click)="showCreate = !showCreate">
          {{ showCreate ? 'Cancel' : '+ Create Contour' }}
        </button>
        <div *ngIf="showCreate" class="card create-form">
          <h3>New Contour</h3>
          <div class="form-group">
            <label>Name <span class="required">*</span></label>
            <input [(ngModel)]="newContour.name" placeholder="e.g. production"/>
          </div>
          <div class="form-group">
            <label>Description</label>
            <input [(ngModel)]="newContour.description" placeholder="Optional description"/>
          </div>
          <button class="btn-primary" (click)="createContour()" [disabled]="!newContour.name">Create</button>
        </div>
      </div>

      <div *ngIf="pageError" class="error-banner">
        <span>{{ pageError }}</span>
        <button class="error-close" (click)="pageError = ''" title="Dismiss">✕</button>
      </div>

      <div *ngIf="states.length; else noContours" class="contour-list">
        <div *ngFor="let s of states" class="contour-card" [class.inactive]="!s.contour.is_active">

          <!-- Card header -->
          <div class="contour-header" (click)="toggle(s)">
            <div class="contour-left">
              <span class="contour-name">{{ s.contour.name }}</span>
              <span class="contour-badge" [class.active]="s.contour.is_active">
                {{ s.contour.is_active ? 'active' : 'inactive' }}
              </span>
              <span class="contour-desc">{{ s.contour.description }}</span>
            </div>
            <div class="contour-right">
              <span class="expand-icon">{{ s.expanded ? '▲' : '▼' }}</span>
              <button *ngIf="isAdmin" class="btn-danger" (click)="deleteContour(s.contour.id, $event)">Delete</button>
            </div>
          </div>

          <!-- Expanded: keys + add form -->
          <div *ngIf="s.expanded" class="contour-body">

            <!-- Add key form -->
            <div class="keys-toolbar">
              <button class="btn-secondary" (click)="s.showAddForm = !s.showAddForm">
                {{ s.showAddForm ? 'Cancel' : '+ Add Key' }}
              </button>
            </div>

            <div *ngIf="s.showAddForm" class="add-form">
              <div class="form-group">
                <label>Public Key <span class="required">*</span></label>
                <textarea [(ngModel)]="s.newKey.public_key" rows="3"
                  placeholder="ssh-rsa AAAA... or ssh-ed25519 AAAA..."></textarea>
              </div>
              <div class="form-group">
                <label>Key Name</label>
                <input [(ngModel)]="s.newKey.name" placeholder="e.g. laptop, work-pc"/>
              </div>
              <button class="btn-primary" (click)="addKey(s)" [disabled]="!s.newKey.public_key">Save Key</button>
            </div>

            <div *ngIf="s.error" class="error-banner">
              <span>{{ s.error }}</span>
              <button class="error-close" (click)="s.error = ''" title="Dismiss">✕</button>
            </div>

            <!-- Keys table -->
            <div *ngIf="s.loading" class="loading">Loading...</div>
            <table *ngIf="!s.loading && s.keys.length; else noKeys">
              <thead>
                <tr>
                  <th>Username</th>
                  <th>Name</th>
                  <th>Fingerprint</th>
                  <th>Public Key</th>
                  <th>Uploaded</th>
                  <th></th>
                </tr>
              </thead>
              <tbody>
                <tr *ngFor="let key of s.keys">
                  <td>{{ key.username || '—' }}</td>
                  <td>{{ key.name || '—' }}</td>
                  <td class="mono">{{ key.fingerprint }}</td>
                  <td class="pk-cell">
                    <code class="pk-preview mono" [title]="key.public_key">{{ truncate(key.public_key) }}</code>
                    <button class="btn-copy" (click)="copyKey(key.id, key.public_key)" [class.copied]="copiedId === key.id">
                      {{ copiedId === key.id ? '✓' : 'Copy' }}
                    </button>
                  </td>
                  <td>{{ key.uploaded_at | date:'dd.MM.yyyy HH:mm' }}</td>
                  <td>
                    <button *ngIf="canDelete(key)" class="btn-danger" (click)="deleteKey(s, key.id, key.contour_id)">Delete</button>
                  </td>
                </tr>
              </tbody>
            </table>
            <ng-template #noKeys>
              <p *ngIf="!s.loading" class="empty">No keys in this contour.</p>
            </ng-template>

          </div>
        </div>
      </div>

      <ng-template #noContours>
        <p class="empty">No contours found.</p>
      </ng-template>
    </div>
  `,
  styles: [`
    .container { max-width: 860px; }
    .admin-panel { margin-bottom: 1.5rem; }
    .card { background: #f9f9f9; border: 1px solid #ddd; border-radius: 6px; padding: 1rem; margin-top: 1rem; max-width: 420px; }
    .form-group { margin-bottom: 0.75rem; }
    label { display: block; font-weight: 500; margin-bottom: 4px; }
    .required { color: #c62828; }
    input, textarea { width: 100%; padding: 8px; border: 1px solid #ccc; border-radius: 4px; font-size: 14px; box-sizing: border-box; }
    .btn-primary { background: #1565c0; color: white; border: none; padding: 7px 16px; border-radius: 4px; cursor: pointer; font-size: 14px; }
    .btn-primary:disabled { opacity: 0.5; cursor: default; }
    .btn-secondary { background: #e3f2fd; color: #1565c0; border: 1px solid #90caf9; padding: 6px 14px; border-radius: 4px; cursor: pointer; font-size: 14px; }
    .btn-danger { background: #c62828; color: white; border: none; padding: 4px 10px; border-radius: 4px; cursor: pointer; font-size: 13px; }

    .contour-list { display: flex; flex-direction: column; gap: 0.75rem; margin-top: 1rem; }
    .contour-card { border: 1px solid #ddd; border-radius: 8px; background: white; box-shadow: 0 1px 3px rgba(0,0,0,0.06); overflow: hidden; }
    .contour-card.inactive { opacity: 0.6; }
    .contour-header { display: flex; align-items: center; justify-content: space-between; padding: 0.9rem 1rem; cursor: pointer; user-select: none; }
    .contour-header:hover { background: #f5f5f5; }
    .contour-left { display: flex; align-items: center; gap: 0.6rem; flex-wrap: wrap; }
    .contour-right { display: flex; align-items: center; gap: 0.75rem; }
    .contour-name { font-size: 1rem; font-weight: 600; }
    .contour-badge { font-size: 11px; padding: 2px 8px; border-radius: 20px; background: #eee; color: #555; }
    .contour-badge.active { background: #e8f5e9; color: #2e7d32; }
    .contour-desc { color: #777; font-size: 13px; }
    .expand-icon { color: #999; font-size: 12px; }

    .contour-body { padding: 1rem; border-top: 1px solid #eee; background: #fafafa; }
    .keys-toolbar { margin-bottom: 0.75rem; }
    .add-form { background: white; border: 1px solid #e0e0e0; border-radius: 6px; padding: 0.9rem; margin-bottom: 0.75rem; }

    table { width: 100%; border-collapse: collapse; margin-top: 0.5rem; }
    th, td { border: 1px solid #e0e0e0; padding: 8px 10px; text-align: left; font-size: 13px; }
    th { background: #f5f5f5; font-weight: 600; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 12px; word-break: break-all; }
    .pk-cell { display: flex; gap: 6px; align-items: center; max-width: 320px; }
    .pk-preview { flex: 1; background: #263238; color: #eceff1; padding: 4px 8px; border-radius: 3px; font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; display: inline-block; max-width: 100%; }
    .btn-copy { background: #455a64; color: white; border: none; padding: 4px 10px; border-radius: 3px; cursor: pointer; font-size: 11px; flex-shrink: 0; }
    .btn-copy:hover { background: #37474f; }
    .btn-copy.copied { background: #2e7d32; }
    .empty { color: #999; font-size: 14px; margin: 0.5rem 0; }
    .loading { color: #999; font-size: 14px; }
    .error-banner { display: flex; align-items: flex-start; gap: 0.75rem; background: #fdecea; border: 1px solid #f5c6cb; border-radius: 4px; padding: 0.6rem 0.9rem; margin: 0.5rem 0; color: #b71c1c; font-size: 14px; }
    .error-banner span { flex: 1; }
    .error-close { background: none; border: none; cursor: pointer; color: #b71c1c; font-size: 16px; padding: 0; line-height: 1; flex-shrink: 0; }
    .create-form { max-width: 400px; }
  `]
})
export class ContoursComponent implements OnInit {
  states: ContourState[] = [];
  showCreate = false;
  newContour = { name: '', description: '' };
  isAdmin = false;
  pageError = '';
  copiedId: string | null = null;

  constructor(private api: ApiService, private auth: AuthService) {}

  truncate(s: string, n: number = 44): string {
    if (!s) return '';
    return s.length <= n ? s : s.slice(0, n) + '…';
  }

  copyKey(id: string, text: string): void {
    this.writeClipboard(text).then(() => {
      this.copiedId = id;
      setTimeout(() => {
        if (this.copiedId === id) this.copiedId = null;
      }, 1500);
    });
  }

  private async writeClipboard(text: string): Promise<void> {
    try {
      if (navigator.clipboard && window.isSecureContext) {
        await navigator.clipboard.writeText(text);
        return;
      }
    } catch { /* fallthrough */ }
    const ta = document.createElement('textarea');
    ta.value = text;
    ta.style.position = 'fixed';
    ta.style.opacity = '0';
    document.body.appendChild(ta);
    ta.select();
    try { document.execCommand('copy'); } catch {}
    document.body.removeChild(ta);
  }

  async ngOnInit(): Promise<void> {
    await this.auth.init();
    this.isAdmin = this.auth.isAdmin();
    this.loadContours();
  }

  // Admin sees keys of all users (export endpoint) and can delete any.
  // Regular users only load their own keys (/my/keys), so they can always delete rows they see.
  canDelete(_key: Key): boolean {
    return true;
  }

  loadContours(): void {
    const req = this.isAdmin ? this.api.getContoursAdmin() : this.api.getContours();
    req.subscribe(
      (res: any) => {
        this.states = (res.contours || []).map((c: Contour) => ({
          contour: c,
          expanded: false,
          keys: [],
          loading: false,
          showAddForm: false,
          newKey: { public_key: '', name: '' },
          error: ''
        }));
      },
      (err: any) => this.pageError = extractErrorMessage(err)
    );
  }

  toggle(s: ContourState): void {
    s.expanded = !s.expanded;
    if (s.expanded && s.keys.length === 0) {
      this.loadKeys(s);
    }
  }

  loadKeys(s: ContourState): void {
    s.loading = true;
    s.error = '';
    // Admin: show all keys in the contour (includes username of every user).
    // Regular user: only own keys in the selected contour.
    const req = this.isAdmin
      ? this.api.getContourKeys(s.contour.id)
      : this.api.getMyKeys(s.contour.id);
    req.subscribe(
      (res: any) => { s.keys = res.keys || []; s.loading = false; },
      (err: any) => { s.error = extractErrorMessage(err); s.loading = false; }
    );
  }

  addKey(s: ContourState): void {
    s.error = '';
    this.api.addKey(s.contour.id, s.newKey.public_key, s.newKey.name).subscribe(
      () => {
        s.showAddForm = false;
        s.newKey = { public_key: '', name: '' };
        this.loadKeys(s);
      },
      (err: any) => s.error = extractErrorMessage(err)
    );
  }

  deleteKey(s: ContourState, keyId: string, contourId: string): void {
    if (confirm('Delete this key?')) {
      this.api.deleteKey(contourId, keyId).subscribe(
        () => this.loadKeys(s),
        (err: any) => s.error = extractErrorMessage(err)
      );
    }
  }

  createContour(): void {
    this.api.createContour(this.newContour.name, this.newContour.description).subscribe(
      () => {
        this.showCreate = false;
        this.newContour = { name: '', description: '' };
        this.loadContours();
      },
      (err: any) => this.pageError = extractErrorMessage(err)
    );
  }

  deleteContour(id: string, event: Event): void {
    event.stopPropagation();
    if (confirm('Delete contour? This will also delete all its keys.')) {
      this.api.deleteContour(id).subscribe(
        () => this.loadContours(),
        (err: any) => this.pageError = extractErrorMessage(err)
      );
    }
  }
}
