import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../../../environments/environment';
import {
  CustomerOrganization,
  OrganizationInvitation,
  OrganizationOnboardingResponse,
} from '../../operations-models';

const api = `${environment.apiUrl}/ops`;

@Injectable({ providedIn: 'root' })
export class CustomersApi {
  private readonly http = inject(HttpClient);
  list() {
    return this.http.get<{ organizations: CustomerOrganization[] }>(`${api}/organizations`);
  }
  saveSubscription(
    id: number,
    body: { plan_code: string; status: string; renews_at: string | null }
  ) {
    return this.http.put<void>(`${api}/organizations/${id}/subscription`, body);
  }
  onboard(
    body: { name: string; slug: string; plan_code: string; admin_email: string },
    key: string
  ) {
    return this.http.post<OrganizationOnboardingResponse>(`${api}/organizations/onboard`, body, {
      headers: { 'Idempotency-Key': key },
    });
  }
  invitations() {
    return this.http.get<{ invitations: OrganizationInvitation[] }>(`${api}/invitations`);
  }
  resendInvitation(id: number) {
    return this.http.post<OrganizationInvitation>(`${api}/invitations/${id}/resend`, {});
  }
  revokeInvitation(id: number) {
    return this.http.delete<void>(`${api}/invitations/${id}`);
  }
}
