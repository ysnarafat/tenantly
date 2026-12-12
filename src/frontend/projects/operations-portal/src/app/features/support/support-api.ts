import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../../../environments/environment';
import { SupportCase, SupportAgent, SupportMessage, SupportNote } from '../../operations-models';

const api = `${environment.apiUrl}/ops`;

@Injectable({ providedIn: 'root' })
export class SupportApi {
  private readonly http = inject(HttpClient);
  cases() {
    return this.http.get<{ cases: SupportCase[] }>(`${api}/support/cases`);
  }
  agents() {
    return this.http.get<{ agents: SupportAgent[] }>(`${api}/support/agents`);
  }
  createCase(body: {
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  }) {
    return this.http.post<void>(`${api}/support/cases`, body);
  }
  notes(id: number) {
    return this.http.get<{ notes: SupportNote[] }>(`${api}/support/cases/${id}/notes`);
  }
  messages(id: number) {
    return this.http.get<{ messages: SupportMessage[] }>(`${api}/support/cases/${id}/messages`);
  }
  changeStatus(id: number, status: string) {
    return this.http.put<void>(`${api}/support/cases/${id}/status`, { status });
  }
  assign(id: number, assigned_to: number | null) {
    return this.http.put<void>(`${api}/support/cases/${id}/assignment`, { assigned_to });
  }
  addMessage(id: number, body: string) {
    return this.http.post<SupportMessage>(`${api}/support/cases/${id}/messages`, { body });
  }
  addNote(id: number, body: string) {
    return this.http.post<SupportNote>(`${api}/support/cases/${id}/notes`, { body });
  }
}
