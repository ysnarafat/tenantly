import { Injectable, inject } from '@angular/core';
import { HttpClient } from '@angular/common/http';
import { map } from 'rxjs';
import { environment } from '../../../environments/environment';

export type ChecklistEntityType = 'tenant' | 'lease';
export interface AttachmentRequirement {
  id: number;
  entity_type: ChecklistEntityType;
  name: string;
}
export interface AttachmentChecklistItem extends AttachmentRequirement {
  attachment_id: number | null;
  file_name: string | null;
  expiry_date: string | null;
  status: 'missing' | 'expired' | 'needs_scan' | 'provided';
}
export interface AttachmentChecklist {
  configured: boolean;
  complete: boolean;
  required: number;
  provided: number;
  items: AttachmentChecklistItem[];
}

@Injectable({ providedIn: 'root' })
export class AttachmentChecklistService {
  private http = inject(HttpClient);
  private readonly api = `${environment.apiUrl}/attachments`;
  requirements(kind: ChecklistEntityType) {
    return this.http
      .get<{
        requirements: AttachmentRequirement[];
      }>(`${this.api}/requirements`, { params: { entity_type: kind } })
      .pipe(map((result) => result.requirements));
  }
  create(kind: ChecklistEntityType, name: string) {
    return this.http.post<AttachmentRequirement>(`${this.api}/requirements`, {
      entity_type: kind,
      name,
    });
  }
  update(id: number, name: string) {
    return this.http.put(`${this.api}/requirements/${id}`, { name });
  }
  remove(id: number) {
    return this.http.delete(`${this.api}/requirements/${id}`);
  }
  checklist(kind: ChecklistEntityType, id: number) {
    return this.http.get<AttachmentChecklist>(`${this.api}/checklists/${kind}/${id}`);
  }
  assign(kind: ChecklistEntityType, id: number, requirement: number, attachment: number | null) {
    const url = `${this.api}/checklists/${kind}/${id}/${requirement}`;
    return attachment === null
      ? this.http.delete(url)
      : this.http.put(url, { attachment_id: attachment });
  }
}
