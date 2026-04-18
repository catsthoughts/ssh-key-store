import { Component, OnInit } from '@angular/core';
import { ApiService, Contour } from '../../core/services/api.service';
import { extractErrorMessage } from '../../core/utils/http-error';

@Component({
  selector: 'app-export',
  template: `
    <div class="container">
      <h2>Export Keys</h2>

      <div class="form-group">
        <label>Contour</label>
        <select [(ngModel)]="selectedContourId">
          <option value="">— select contour —</option>
          <option *ngFor="let c of contours" [value]="c.id">{{ c.name }}</option>
        </select>
        <span *ngIf="contours.length === 0" class="hint">
          No contours available. Ask an admin to create one.
        </span>
      </div>

      <div class="form-group">
        <label>Format</label>
        <select [(ngModel)]="format">
          <option value="json">JSON</option>
          <option value="authorized_keys">authorized_keys (plain text)</option>
        </select>
      </div>

      <button class="btn-primary" (click)="exportKeys()" [disabled]="!selectedContourId">Export</button>

      <div *ngIf="error" class="error-banner">
        <span>{{ error }}</span>
        <button class="error-close" (click)="error = ''" title="Dismiss">✕</button>
      </div>

      <div *ngIf="exportedData !== null" class="result">
        <div class="result-header">
          <strong>Result</strong>
          <button class="btn-copy" (click)="copyToClipboard()">Copy</button>
        </div>
        <pre *ngIf="format === 'json'">{{ exportedData | json }}</pre>
        <pre *ngIf="format === 'authorized_keys'">{{ exportedData }}</pre>
      </div>
    </div>
  `,
  styles: [`
    .container { max-width: 800px; }
    .form-group { margin-bottom: 1rem; }
    label { display: block; font-weight: 500; margin-bottom: 4px; }
    select { padding: 8px; width: 320px; border: 1px solid #ccc; border-radius: 4px; font-size: 14px; }
    .hint { display: block; color: #777; font-size: 13px; margin-top: 4px; }
    .btn-primary { background: #1565c0; color: white; border: none; padding: 8px 20px; border-radius: 4px; cursor: pointer; }
    .btn-primary:disabled { opacity: 0.5; cursor: default; }
    .result { margin-top: 1.5rem; }
    .result-header { display: flex; align-items: center; justify-content: space-between; margin-bottom: 0.5rem; }
    .btn-copy { background: #555; color: white; border: none; padding: 4px 12px; border-radius: 4px; cursor: pointer; font-size: 13px; }
    pre { background: #f4f4f4; padding: 1rem; border: 1px solid #ddd; border-radius: 4px; overflow-x: auto; font-size: 13px; white-space: pre-wrap; word-break: break-all; }
    .error-banner { display: flex; align-items: flex-start; gap: 0.75rem; background: #fdecea; border: 1px solid #f5c6cb; border-radius: 4px; padding: 0.6rem 0.9rem; margin-top: 0.75rem; color: #b71c1c; font-size: 14px; }
    .error-banner span { flex: 1; }
    .error-close { background: none; border: none; cursor: pointer; color: #b71c1c; font-size: 16px; padding: 0; line-height: 1; flex-shrink: 0; }
  `]
})
export class ExportComponent implements OnInit {
  contours: Contour[] = [];
  selectedContourId = '';
  format: 'json' | 'authorized_keys' = 'authorized_keys';
  exportedData: any = null;
  error = '';

  constructor(private api: ApiService) {}

  ngOnInit(): void {
    this.api.getContours().subscribe(
      (res: any) => this.contours = res.contours || [],
      () => {} // non-admin: contours list empty, user must know the UUID — handled by hint
    );
  }

  exportKeys(): void {
    this.error = '';
    this.exportedData = null;

    if (this.format === 'authorized_keys') {
      this.api.getContourKeysAsText(this.selectedContourId).subscribe(
        (data: string) => this.exportedData = data,
        (err: any) => this.error = extractErrorMessage(err)
      );
    } else {
      this.api.getContourKeys(this.selectedContourId).subscribe(
        (data: any) => this.exportedData = data,
        (err: any) => this.error = extractErrorMessage(err)
      );
    }
  }

  copyToClipboard(): void {
    const text = this.format === 'json'
      ? JSON.stringify(this.exportedData, null, 2)
      : this.exportedData;
    navigator.clipboard.writeText(text).catch(() => {});
  }
}
