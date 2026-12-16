import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { map } from 'rxjs';
import { environment } from '../../../environments/environment';

export enum AttachmentType {
  CONTRACT = 'CONTRACT',
  RECEIPT = 'RECEIPT',
  INVOICE = 'INVOICE',
  PHOTO = 'PHOTO',
  DOCUMENT = 'DOCUMENT',
  OTHER = 'OTHER',
}
export const ATTACHMENT_ENTITY_TYPES = [
  'tenant',
  'lease',
  'property',
  'building',
  'unit',
  'payment_transaction',
] as const;
export type AttachmentEntityType = (typeof ATTACHMENT_ENTITY_TYPES)[number];
export interface EntityAttachment {
  id: number;
  file_name: string;
  content_type: string;
  file_size: number;
  uploaded_at: string;
  entity_type?: AttachmentEntityType;
  entity_id?: number;
}
export interface AttachmentLink {
  id: number;
  entity_type: AttachmentEntityType;
  entity_id: number;
  label: string;
}
export interface AttachmentDocument extends EntityAttachment {
  attachment_type: AttachmentType;
  description: string;
  tags: string;
  scanned_at?: string;
  expiry_date?: string | null;
  expiry_status: 'none' | 'current' | 'upcoming' | 'overdue';
  links: AttachmentLink[];
}
export interface DocumentPage {
  attachments: AttachmentDocument[];
  total: number;
  page: number;
  page_size: number;
}
export interface DocumentQuery {
  expiry?: '' | 'none' | 'current' | 'upcoming' | 'overdue';
  search?: string;
  type?: AttachmentType | '';
  entity_type?: AttachmentEntityType;
  entity_id?: number;
  page?: number;
  page_size?: number;
}
export interface DocumentUpdate {
  expiry_date?: string | null;
  attachment_type: AttachmentType;
  description: string;
  tags: string;
}
export interface AttachmentTarget {
  id: number;
  label: string;
}

@Injectable({ providedIn: 'root' })
export class AttachmentService {
  private http = inject(HttpClient);
  private readonly apiUrl = `${environment.apiUrl}/attachments`;
  private entityUrl(kind: AttachmentEntityType, id: number): string {
    const paths: Record<AttachmentEntityType, string> = {
      tenant: 'tenants',
      lease: 'leases',
      property: 'properties',
      building: 'buildings',
      unit: 'units',
      payment_transaction: 'payment-transactions',
    };
    return `${environment.apiUrl}/${paths[kind]}/${id}/attachments`;
  }
  listEntityFiles(kind: AttachmentEntityType, id: number) {
    return this.http
      .get<{ attachments: EntityAttachment[] }>(this.entityUrl(kind, id))
      .pipe(map((response) => response.attachments));
  }
  uploadEntityFile(
    kind: AttachmentEntityType,
    id: number,
    file: File,
    requestKey = newUploadKey()
  ) {
    const body = new FormData();
    body.append('file', file);
    return this.http.post<EntityAttachment>(this.entityUrl(kind, id), body, {
      observe: 'events',
      reportProgress: true,
      headers: { 'Idempotency-Key': requestKey },
    });
  }
  downloadEntityFile(kind: AttachmentEntityType, id: number, attachmentId: number) {
    return this.http.get(`${this.entityUrl(kind, id)}/${attachmentId}`, { responseType: 'blob' });
  }
  removeEntityFile(kind: AttachmentEntityType, id: number, attachmentId: number) {
    return this.http.delete(`${this.entityUrl(kind, id)}/${attachmentId}`);
  }
  listDocuments(query: DocumentQuery = {}) {
    let params = new HttpParams();
    for (const [key, value] of Object.entries(query)) {
      if (value !== undefined && value !== '') params = params.set(key, value);
    }
    return this.http.get<DocumentPage>(this.apiUrl, { params });
  }
  getDocument(id: number) {
    return this.http.get<AttachmentDocument>(`${this.apiUrl}/${id}`);
  }
  downloadDocument(id: number) {
    return this.http.get(`${this.apiUrl}/${id}/download`, { responseType: 'blob' });
  }
  updateDocument(id: number, update: DocumentUpdate) {
    return this.http.put(`${this.apiUrl}/${id}`, update);
  }
  deleteDocument(id: number) {
    return this.http.delete(`${this.apiUrl}/${id}`);
  }
  linkDocument(id: number, entityType: AttachmentEntityType, entityId: number) {
    return this.http.post<EntityAttachment>(`${this.apiUrl}/${id}/links`, {
      entity_type: entityType,
      entity_id: entityId,
    });
  }
  targets(entityType: AttachmentEntityType, search = '') {
    return this.http
      .get<{
        targets: AttachmentTarget[];
      }>(`${this.apiUrl}/targets`, { params: { entity_type: entityType, search } })
      .pipe(map((response) => response.targets));
  }
}

export function newUploadKey(): string {
  const bytes = crypto.getRandomValues(new Uint8Array(16));
  return Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');
}
