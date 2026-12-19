import { Injectable, inject } from '@angular/core';
import { HttpClient, HttpParams } from '@angular/common/http';
import { Observable } from 'rxjs';
import { environment } from '../../../environments/environment';

export enum AttachmentType {
  CONTRACT = 'CONTRACT',
  RECEIPT = 'RECEIPT',
  INVOICE = 'INVOICE',
  PHOTO = 'PHOTO',
  DOCUMENT = 'DOCUMENT',
  OTHER = 'OTHER',
}
export enum AttachmentStatus {
  ACTIVE = 'ACTIVE',
  ARCHIVED = 'ARCHIVED',
  DELETED = 'DELETED',
}
export type AttachmentId = string | number;
export type AttachmentEntity = 'property' | 'building' | 'tenant' | 'lease';
export interface Attachment {
  id: AttachmentId;
  file_name: string;
  content_type: string;
  file_size: number;
  attachment_type: AttachmentType;
  status: AttachmentStatus;
  entity_type?: AttachmentEntity;
  entity_id?: number;
  description?: string;
  tags?: string;
  payment_id?: number;
  property_id?: number;
  shop_id?: number;
  lease_id?: number;
  tenant_id?: number;
  uploaded_by?: number;
  created_at: string;
  updated_at?: string;
}
export interface AttachmentTarget {
  id: number;
  name: string;
}
@Injectable({ providedIn: 'root' })
export class AttachmentService {
  private readonly http = inject(HttpClient);
  private readonly apiUrl = `${environment.apiUrl}/attachments`;
  getAllAttachments(): Observable<Attachment[]> {
    return this.http.get<Attachment[]>(this.apiUrl);
  }
  getAttachmentById(id: AttachmentId): Observable<Attachment> {
    return this.http.get<Attachment>(`${this.apiUrl}/${id}`);
  }
  getAttachmentsByEntity(entityType: string, entityId: number): Observable<Attachment[]> {
    return this.http.get<Attachment[]>(this.apiUrl, {
      params: new HttpParams().set('entity_type', entityType).set('entity_id', entityId),
    });
  }
  targets(entityType: AttachmentEntity): Observable<AttachmentTarget[]> {
    return this.http.get<AttachmentTarget[]>(`${this.apiUrl}/targets`, {
      params: { entity_type: entityType },
    });
  }
  upload(file: File, entityType: AttachmentEntity, entityId: number): Observable<Attachment> {
    const body = new FormData();
    body.append('file', file);
    body.append('entity_type', entityType);
    body.append('entity_id', String(entityId));
    return this.http.post<Attachment>(this.apiUrl, body);
  }
  deleteAttachment(id: AttachmentId): Observable<{ message: string }> {
    return this.http.delete<{ message: string }>(`${this.apiUrl}/${id}`);
  }
  downloadAttachment(id: AttachmentId): Observable<Blob> {
    return this.http.get(`${this.apiUrl}/${id}/download`, { responseType: 'blob' });
  }
}
