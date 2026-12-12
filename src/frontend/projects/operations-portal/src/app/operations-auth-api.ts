import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../environments/environment';
import { LoginResponse } from './operations-models';

const api = `${environment.apiUrl}/ops`;

@Injectable({ providedIn: 'root' })
export class OperationsAuthApi {
  private readonly http = inject(HttpClient);
  login(credentials: { username: string; password: string }) {
    return this.http.post<LoginResponse>(`${api}/auth/login`, credentials);
  }
}
