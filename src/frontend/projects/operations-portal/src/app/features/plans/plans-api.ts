import { HttpClient } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { environment } from '../../../environments/environment';
import { Plan } from '../../operations-models';

const api = `${environment.apiUrl}/ops`;

@Injectable({ providedIn: 'root' })
export class PlansApi {
  private readonly http = inject(HttpClient);
  list() {
    return this.http.get<{ plans: Plan[] }>(`${api}/plans`);
  }
  save(code: string, body: object) {
    return this.http.put<Plan>(`${api}/plans/${code}`, body);
  }
}
