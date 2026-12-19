import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../../../../environments/environment';

@Injectable({ providedIn: 'root' })
export class PasswordRecoveryService {
  private readonly http = inject(HttpClient);
  request(email: string) {
    return this.http.post<{ message: string }>(`${environment.apiUrl}/auth/reset-password`, {
      email,
    });
  }
  confirm(token: string, newPassword: string) {
    return this.http.post<{ message: string }>(
      `${environment.apiUrl}/auth/confirm-reset-password`,
      { token, new_password: newPassword }
    );
  }
}
