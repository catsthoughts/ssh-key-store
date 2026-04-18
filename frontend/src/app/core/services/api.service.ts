import { Injectable } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { environment } from '../../../environments/environment';
import { Observable } from 'rxjs';

export interface Key {
  id: string;
  contour_id: string;
  username: string;
  public_key: string;
  name?: string;
  fingerprint: string;
  uploaded_at: string;
}

export interface Contour {
  id: string;
  name: string;
  description?: string;
  created_by: string;
  is_active: boolean;
  created_at?: string;
}

export interface UserKeysContourGroup {
  contour_id: string;
  contour_name: string;
  keys: Key[];
}

export interface UserKeysLookupResponse {
  username: string;
  total_keys: number;
  contours: UserKeysContourGroup[];
}

@Injectable({
  providedIn: 'root'
})
export class ApiService {
  private baseUrl = environment.apiUrl;

  constructor(private http: HttpClient) {}

  getMyKeys(contourId?: string): Observable<any> {
    const params: any = {};
    if (contourId) params.contour_id = contourId;
    return this.http.get(`${this.baseUrl}/my/keys`, { params });
  }

  addKey(contourId: string, publicKey: string, name?: string): Observable<any> {
    return this.http.post(`${this.baseUrl}/contours/${contourId}/keys`, {
      public_key: publicKey,
      name: name
    });
  }

  deleteKey(contourId: string, keyId: string): Observable<any> {
    return this.http.delete(`${this.baseUrl}/contours/${contourId}/keys/${keyId}`);
  }

  // Public endpoint — returns active contours for all authenticated users
  getContours(): Observable<any> {
    return this.http.get(`${this.baseUrl}/contours`);
  }

  // Admin endpoint — returns all contours including inactive
  getContoursAdmin(): Observable<any> {
    return this.http.get(`${this.baseUrl}/admin/contours`);
  }

  createContour(name: string, description?: string): Observable<any> {
    return this.http.post(`${this.baseUrl}/admin/contours`, { name, description });
  }

  updateContour(id: string, data: Partial<Contour>): Observable<any> {
    return this.http.put(`${this.baseUrl}/admin/contours/${id}`, data);
  }

  deleteContour(id: string): Observable<any> {
    return this.http.delete(`${this.baseUrl}/admin/contours/${id}`);
  }

  getContourKeys(contourId: string): Observable<any> {
    return this.http.get(`${this.baseUrl}/contours/${contourId}/keys`);
  }

  getContourKeysAsText(contourId: string): Observable<string> {
    return this.http.get(`${this.baseUrl}/contours/${contourId}/keys?format=authorized_keys`, {
      responseType: 'text'
    });
  }

  // Public lookup: returns all keys for a given username, grouped by contour.
  // Each key carries the full public_key ready for copy-paste.
  getKeysByUsername(username: string, contourId?: string): Observable<UserKeysLookupResponse> {
    const params: any = {};
    if (contourId) params.contour_id = contourId;
    const encoded = encodeURIComponent(username);
    return this.http.get<UserKeysLookupResponse>(`${this.baseUrl}/users/${encoded}/keys`, { params });
  }
}
