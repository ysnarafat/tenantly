import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../../../environments/environment';

export interface PropertyManagerAssignment {
  user_id: number;
  username: string;
  email: string;
  assigned: boolean;
}
@Injectable({ providedIn: 'root' })
export class PropertyAssignmentService {
  private readonly http = inject(HttpClient);
  list(propertyId: number) {
    return this.http.get<{ managers: PropertyManagerAssignment[] }>(
      `${environment.apiUrl}/properties/${propertyId}/managers`
    );
  }
  set(propertyId: number, userId: number, assigned: boolean) {
    const url = `${environment.apiUrl}/properties/${propertyId}/managers/${userId}`;
    return assigned ? this.http.put(url, {}) : this.http.delete(url);
  }
}
