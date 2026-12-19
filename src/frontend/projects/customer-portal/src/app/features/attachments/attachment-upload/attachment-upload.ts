import { Component, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { TranslateModule } from '@ngx-translate/core';
import {
  AttachmentEntity,
  AttachmentService,
  AttachmentTarget,
} from '../../../core/services/attachment.service';

export interface AttachmentUploadData {
  entityType?: AttachmentEntity;
  entityId?: number;
}
@Component({
  selector: 'app-attachment-upload',
  standalone: true,
  imports: [FormsModule, MatDialogModule, MatButtonModule, TranslateModule],
  templateUrl: './attachment-upload.html',
  styleUrl: './attachment-upload.scss',
})
export class AttachmentUpload {
  readonly data = inject<AttachmentUploadData>(MAT_DIALOG_DATA);
  private readonly ref = inject(MatDialogRef<AttachmentUpload>);
  private readonly attachments = inject(AttachmentService);
  readonly types: AttachmentEntity[] = ['property', 'building', 'tenant', 'lease'];
  entityType: AttachmentEntity = this.data.entityType ?? 'property';
  entityId: number | null = this.data.entityId ?? null;
  readonly targets = signal<AttachmentTarget[]>([]);
  readonly loading = signal(false);
  readonly uploading = signal(false);
  readonly error = signal('');
  file: File | null = null;
  private targetRequest = 0;
  constructor() {
    if (!this.data.entityId) this.loadTargets();
  }
  loadTargets(): void {
    const request = ++this.targetRequest;
    this.loading.set(true);
    this.entityId = null;
    this.error.set('');
    this.attachments.targets(this.entityType).subscribe({
      next: (targets) => {
        if (request !== this.targetRequest) return;
        this.targets.set(targets);
        this.loading.set(false);
      },
      error: () => {
        if (request !== this.targetRequest) return;
        this.error.set('DOCUMENT_UPLOAD.ERRORS.TARGETS');
        this.targets.set([]);
        this.loading.set(false);
      },
    });
  }
  selectFile(event: Event): void {
    const input = event.target as HTMLInputElement;
    const file = input.files?.[0];
    this.file = null;
    if (
      !file ||
      file.size === 0 ||
      file.size > 10 * 1024 * 1024 ||
      !['application/pdf', 'image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(file.type)
    ) {
      this.error.set('DOCUMENT_UPLOAD.ERRORS.FILE');
      input.value = '';
      return;
    }
    this.file = file;
    this.error.set('');
  }
  upload(): void {
    if (!this.file || !this.entityId || this.uploading()) return;
    this.uploading.set(true);
    this.error.set('');
    this.ref.disableClose = true;
    this.attachments.upload(this.file, this.entityType, this.entityId).subscribe({
      next: (attachment) => this.ref.close(attachment),
      error: () => {
        this.uploading.set(false);
        this.ref.disableClose = false;
        this.error.set('DOCUMENT_UPLOAD.ERRORS.UPLOAD');
      },
    });
  }
}
