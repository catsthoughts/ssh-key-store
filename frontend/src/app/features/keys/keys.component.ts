import { Component, OnInit } from '@angular/core';
import { ApiService, Key, Contour } from '../../core/services/api.service';
import { extractErrorMessage } from '../../core/utils/http-error';

@Component({
  selector: 'app-keys',
  template: `
    <div class="container">
      <h2>My SSH Keys</h2>

      <div class="toolbar">
        <div class="form-group inline">
          <label>Contour:</label>
          <select [(ngModel)]="selectedContourId" (change)="loadKeys()">
            <option value="">All contours</option>
            <option *ngFor="let c of contours" [value]="c.id">{{ c.name }}</option>
          </select>
        </div>
        <button class="btn-primary" (click)="toggleAddForm()">
          {{ showAddForm ? 'Cancel' : '+ Add Key' }}
        </button>
      </div>

      <div *ngIf="showAddForm" class="card add-form">
        <h3>Add SSH Key</h3>
        <div class="form-group">
          <label>Contour <span class="required">*</span></label>
          <div *ngIf="selectedContourId; else contourSelect" class="contour-fixed">
            {{ contourName(selectedContourId) }}
          </div>
          <ng-template #contourSelect>
            <select [(ngModel)]="newKey.contour_id" required>
              <option value="">— select contour —</option>
              <option *ngFor="let c of contours" [value]="c.id">{{ c.name }}</option>
            </select>
          </ng-template>
        </div>
        <div class="form-group">
          <label>Public Key <span class="required">*</span></label>
          <textarea [(ngModel)]="newKey.public_key" rows="4" placeholder="ssh-rsa AAAA... or ssh-ed25519 AAAA..." required></textarea>
        </div>
        <div class="form-group">
          <label>Key Name</label>
          <input [(ngModel)]="newKey.name" placeholder="e.g. laptop, work-pc"/>
        </div>
        <button class="btn-primary" (click)="addKey()" [disabled]="!effectiveContourId() || !newKey.public_key">Save Key</button>
      </div>

      <div *ngIf="error" class="error-banner">
        <span>{{ error }}</span>
        <button class="error-close" (click)="error = ''" title="Dismiss">✕</button>
      </div>

      <table *ngIf="keys.length; else noKeys">
        <thead>
          <tr>
            <th>Contour</th>
            <th>Username</th>
            <th>Name</th>
            <th>Fingerprint</th>
            <th>Public Key</th>
            <th>Uploaded</th>
            <th></th>
          </tr>
        </thead>
        <tbody>
          <tr *ngFor="let key of keys">
            <td>{{ contourName(key.contour_id) }}</td>
            <td>{{ key.username }}</td>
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
              <button class="btn-danger" (click)="deleteKey(key.id, key.contour_id)">Delete</button>
            </td>
          </tr>
        </tbody>
      </table>
      <ng-template #noKeys>
        <p class="empty">No keys found.</p>
      </ng-template>
    </div>
  `,
  styles: [`
    .container { max-width: 1000px; }
    .toolbar { display: flex; align-items: center; gap: 1rem; margin-bottom: 1rem; flex-wrap: wrap; }
    .form-group { margin-bottom: 1rem; }
    .form-group.inline { display: flex; align-items: center; gap: 0.5rem; margin: 0; }
    label { display: block; font-weight: 500; margin-bottom: 4px; }
    .required { color: #c62828; }
    input, textarea, select { width: 100%; padding: 8px; border: 1px solid #ccc; border-radius: 4px; font-size: 14px; box-sizing: border-box; }
    .form-group.inline select { width: 220px; }
    .card { background: #f9f9f9; border: 1px solid #ddd; border-radius: 6px; padding: 1rem; margin-bottom: 1rem; }
    .btn-primary { background: #1565c0; color: white; border: none; padding: 8px 16px; border-radius: 4px; cursor: pointer; }
    .btn-primary:disabled { opacity: 0.5; cursor: default; }
    .btn-danger { background: #c62828; color: white; border: none; padding: 4px 10px; border-radius: 4px; cursor: pointer; }
    table { width: 100%; border-collapse: collapse; }
    th, td { border: 1px solid #e0e0e0; padding: 10px; text-align: left; font-size: 14px; }
    th { background: #f5f5f5; font-weight: 600; }
    .mono { font-family: ui-monospace, SFMono-Regular, Menlo, Monaco, Consolas, monospace; font-size: 12px; }
    .empty { color: #777; }
    .pk-cell { display: flex; gap: 6px; align-items: center; max-width: 360px; }
    .pk-preview { flex: 1; background: #263238; color: #eceff1; padding: 4px 8px; border-radius: 3px; font-size: 11px; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; display: inline-block; max-width: 100%; }
    .btn-copy { background: #455a64; color: white; border: none; padding: 4px 10px; border-radius: 3px; cursor: pointer; font-size: 11px; flex-shrink: 0; }
    .btn-copy:hover { background: #37474f; }
    .btn-copy.copied { background: #2e7d32; }
    .error-banner { display: flex; align-items: flex-start; gap: 0.75rem; background: #fdecea; border: 1px solid #f5c6cb; border-radius: 4px; padding: 0.6rem 0.9rem; margin-bottom: 1rem; color: #b71c1c; font-size: 14px; }
    .error-banner span { flex: 1; }
    .error-close { background: none; border: none; cursor: pointer; color: #b71c1c; font-size: 16px; padding: 0; line-height: 1; flex-shrink: 0; }
    .contour-fixed { padding: 8px; background: #e8f0fe; border: 1px solid #c5cae9; border-radius: 4px; font-weight: 500; color: #1565c0; }
  `]
})
export class KeysComponent implements OnInit {
  keys: Key[] = [];
  contours: Contour[] = [];
  selectedContourId = '';
  showAddForm = false;
  newKey = { contour_id: '', public_key: '', name: '' };
  error = '';
  copiedId: string | null = null;

  constructor(private api: ApiService) {}

  truncate(s: string, n: number = 48): string {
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

  ngOnInit(): void {
    this.loadContours();
  }

  toggleAddForm(): void {
    this.showAddForm = !this.showAddForm;
    if (this.showAddForm) {
      this.newKey = { contour_id: this.selectedContourId, public_key: '', name: '' };
    }
  }

  effectiveContourId(): string {
    return this.selectedContourId || this.newKey.contour_id;
  }

  loadContours(): void {
    this.api.getContours().subscribe(
      (res: any) => {
        this.contours = res.contours || [];
        this.loadKeys();
      },
      () => {
        // non-admin users can't list contours — still try to load keys
        this.loadKeys();
      }
    );
  }

  loadKeys(): void {
    this.error = '';
    this.api.getMyKeys(this.selectedContourId || undefined).subscribe(
      (res: any) => this.keys = res.keys || [],
      (err: any) => this.error = extractErrorMessage(err)
    );
  }

  addKey(): void {
    this.error = '';
    const contourId = this.effectiveContourId();
    this.api.addKey(contourId, this.newKey.public_key, this.newKey.name).subscribe(
      () => {
        this.showAddForm = false;
        this.newKey = { contour_id: '', public_key: '', name: '' };
        this.loadKeys();
      },
      (err: any) => this.error = extractErrorMessage(err)
    );
  }

  deleteKey(keyId: string, contourId: string): void {
    if (confirm('Delete this key?')) {
      this.api.deleteKey(contourId, keyId).subscribe(
        () => this.loadKeys(),
        (err: any) => this.error = extractErrorMessage(err)
      );
    }
  }

  contourName(contourId: string): string {
    const c = this.contours.find(x => x.id === contourId);
    return c ? c.name : contourId.slice(0, 8) + '…';
  }
}
