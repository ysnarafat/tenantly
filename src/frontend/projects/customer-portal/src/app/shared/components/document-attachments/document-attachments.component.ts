import { AttachmentChecklistComponent } from './attachment-checklist.component';
import {
  Component,
  EventEmitter,
  Input,
  Output,
  OnChanges,
  inject,
  OnDestroy,
} from '@angular/core';
import { HttpErrorResponse, HttpEventType } from '@angular/common/http';
import { firstValueFrom, Subject, takeUntil, filter } from 'rxjs';
import { MatDialog, MatDialogRef } from '@angular/material/dialog';
import { DocumentPickerDialog } from './document-picker-dialog';
import { Router, NavigationEnd } from '@angular/router';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import {
  AttachmentEntityType,
  AttachmentService,
  EntityAttachment,
  newUploadKey,
} from '../../../core/services/attachment.service';
import { PermissionService } from '../../../core/services/permission.service';
import { safeErrorMessage } from '../../utils/error.utils';

interface UploadAttempt {
  file: File;
  key: string;
  entityType: AttachmentEntityType;
  entityId: number;
}
export type DocumentAttachment = EntityAttachment;
export interface AttachmentsChangeEvent {
  value: DocumentAttachment[];
}

@Component({
  selector: 'app-document-attachments',
  standalone: true,
  imports: [
    AttachmentChecklistComponent,
    MatButtonModule,
    MatIconModule,
    MatProgressBarModule,
    TranslateModule,
  ],
  templateUrl: './document-attachments.component.html',
  styleUrl: './document-attachments.component.scss',
})
export class DocumentAttachmentsComponent implements OnChanges, OnDestroy {
  private service = inject(AttachmentService);
  private dialog = inject(MatDialog);
  private dialogRef = inject(MatDialogRef, { optional: true });
  private router = inject(Router, { optional: true });
  private permissions = inject(PermissionService);
  private translate = inject(TranslateService);
  private previewUrls: string[] = [];
  private destroyed = false;
  private destroyed$ = new Subject<void>();
  private loadGeneration = 0;
  failedUpload: UploadAttempt | null = null;
  @Input() entityType: AttachmentEntityType = 'tenant';
  @Input() entityId?: number;
  @Input() attachments: DocumentAttachment[] = [];
  @Input() isUploading = false;
  @Input() maxAttachments = 10;
  @Input() maxFileSize = 10 * 1024 * 1024;
  @Input() errorMessage = '';
  @Output() attachmentsChange = new EventEmitter<AttachmentsChangeEvent>();
  loading = false;
  progress: number | null = null;
  uploadPhase: 'uploading' | 'saving' | null = null;
  get canManage(): boolean {
    return this.permissions.isAdmin() || this.permissions.isPropertyManager();
  }
  ngOnChanges(): void {
    void this.load();
  }
  constructor() {
    this.dialogRef
      ?.beforeClosed?.()
      .pipe(takeUntil(this.destroyed$))
      .subscribe(() => this.stopRequests());
    this.router?.events
      ?.pipe(
        filter((event) => event instanceof NavigationEnd),
        takeUntil(this.destroyed$)
      )
      .subscribe(() => {
        this.stopRequests();
        this.dialogRef?.close();
      });
  }
  ngOnDestroy(): void {
    this.stopRequests();
  }
  private stopRequests(): void {
    if (this.destroyed) return;
    this.destroyed = true;
    this.destroyed$.next();
    this.destroyed$.complete();
    this.previewUrls.forEach((url) => URL.revokeObjectURL(url));
  }
  async load(): Promise<void> {
    if (!this.entityId || this.destroyed) return;
    const generation = ++this.loadGeneration;
    this.loading = true;
    this.errorMessage = '';
    try {
      const attachments = await firstValueFrom(
        this.service
          .listEntityFiles(this.entityType, this.entityId)
          .pipe(takeUntil(this.destroyed$))
      );
      if (this.destroyed || generation !== this.loadGeneration) return;
      this.attachments = attachments;
      this.attachmentsChange.emit({ value: this.attachments });
    } catch (error) {
      if (!this.destroyed && generation === this.loadGeneration)
        this.errorMessage = this.message(error, 'LOAD');
    } finally {
      if (generation === this.loadGeneration) this.loading = false;
    }
  }
  attachExisting(): void {
    if (!this.entityId || !this.canManage || this.isUploading || this.destroyed) return;
    this.dialog
      .open(DocumentPickerDialog, {
        width: '680px',
        maxWidth: '95vw',
        data: { entityType: this.entityType, entityId: this.entityId },
      })
      .afterClosed()
      .pipe(takeUntil(this.destroyed$))
      .subscribe((changed) => {
        if (changed) void this.load();
      });
  }
  async handleFileUpload(event: Event): Promise<void> {
    const input = event.target as HTMLInputElement;
    const files = Array.from(input.files || []);
    if (this.destroyed || !this.entityId || !this.canManage || this.isUploading || !files.length)
      return;
    if (this.attachments.length + files.length > this.maxAttachments) {
      this.errorMessage = this.translate.instant('ATTACHMENTS.ERRORS.COUNT');
      input.value = '';
      return;
    }
    await this.uploadFiles(files);
    input.value = '';
  }

  async retryUpload(): Promise<void> {
    if (!this.failedUpload || this.isUploading || this.destroyed) return;
    await this.uploadFiles([this.failedUpload.file], this.failedUpload);
  }

  private async uploadFiles(files: File[], retry?: UploadAttempt): Promise<void> {
    if (!this.entityId || this.destroyed) return;
    const entityType = this.entityType;
    const entityId = this.entityId;
    if (retry && (retry.entityType !== entityType || retry.entityId !== entityId)) return;
    this.isUploading = true;
    this.failedUpload = null;
    this.errorMessage = '';
    let attempt: UploadAttempt | null = null;
    try {
      for (const file of files) {
        attempt = null;
        if (this.destroyed || this.entityType !== entityType || this.entityId !== entityId) break;
        if (
          !file.size ||
          file.size > this.maxFileSize ||
          !['application/pdf', 'image/jpeg', 'image/png', 'image/gif', 'image/webp'].includes(
            file.type
          )
        ) {
          throw new Error(this.translate.instant('ATTACHMENTS.ERRORS.FILE'));
        }
        const uploadAttempt = retry ?? { file, key: newUploadKey(), entityType, entityId };
        attempt = uploadAttempt;
        this.progress = null;
        this.uploadPhase = 'uploading';
        await new Promise<void>((resolve, reject) => {
          this.service
            .uploadEntityFile(
              uploadAttempt.entityType,
              uploadAttempt.entityId,
              file,
              uploadAttempt.key
            )
            .pipe(takeUntil(this.destroyed$))
            .subscribe({
              next: (event) => {
                if (event.type === HttpEventType.UploadProgress && event.total) {
                  const transferred = event.loaded >= event.total;
                  this.progress = transferred
                    ? 100
                    : Math.min(99, Math.round((100 * event.loaded) / event.total));
                  this.uploadPhase = transferred ? 'saving' : 'uploading';
                }
                if (
                  event.type === HttpEventType.Response &&
                  event.body &&
                  this.entityType === entityType &&
                  this.entityId === entityId
                ) {
                  const attachment = event.body;
                  this.attachments = [
                    ...this.attachments.filter((existing) => existing.id !== attachment.id),
                    attachment,
                  ];
                  this.attachmentsChange.emit({ value: this.attachments });
                }
              },
              error: reject,
              complete: resolve,
            });
        });
      }
    } catch (error) {
      if (!this.destroyed) {
        const retryable =
          !(error instanceof HttpErrorResponse) ||
          error.status === 0 ||
          error.status >= 500 ||
          error.status === 408 ||
          error.status === 429;
        this.failedUpload = retryable ? attempt : null;
        this.errorMessage = this.message(error, 'UPLOAD');
      }
    } finally {
      this.isUploading = false;
      this.uploadPhase = null;
      this.progress = null;
    }
  }
  async removeAttachment(id: number): Promise<void> {
    if (this.destroyed || !this.entityId || !this.canManage || this.isUploading) return;
    if (!window.confirm(this.translate.instant('ATTACHMENTS.ACTIONS.CONFIRM_REMOVE'))) return;
    this.isUploading = true;
    this.errorMessage = '';
    try {
      await firstValueFrom(
        this.service
          .removeEntityFile(this.entityType, this.entityId, id)
          .pipe(takeUntil(this.destroyed$))
      );
      this.attachments = this.attachments.filter((file) => file.id !== id);
      this.attachmentsChange.emit({ value: this.attachments });
    } catch (error) {
      if (!this.destroyed) this.errorMessage = this.message(error, 'REMOVE');
    } finally {
      this.isUploading = false;
    }
  }
  private message(error: unknown, fallback: string): string {
    if (!(error instanceof HttpErrorResponse)) return safeErrorMessage(error);
    const code = error.error?.code;
    if (code === 'UNSAFE_FILE') return this.translate.instant('ATTACHMENTS.ERRORS.UNSAFE');
    if (code === 'SCAN_REQUIRED') return this.translate.instant('ATTACHMENTS.ERRORS.SCAN_REQUIRED');
    return this.translate.instant(
      code === 'ATTACHMENT_DUPLICATE'
        ? 'ATTACHMENTS.ERRORS.DUPLICATE'
        : `ATTACHMENTS.ERRORS.${fallback}`
    );
  }

  async download(file: DocumentAttachment, preview = false): Promise<void> {
    if (!this.entityId || this.destroyed) return;
    this.errorMessage = '';
    const previewWindow = preview ? window.open('', '_blank') : null;
    if (previewWindow) previewWindow.opener = null;
    try {
      const blob = await firstValueFrom(
        this.service
          .downloadEntityFile(this.entityType, this.entityId, file.id)
          .pipe(takeUntil(this.destroyed$))
      );
      if (this.destroyed) {
        previewWindow?.close();
        return;
      }
      const url = URL.createObjectURL(new Blob([blob], { type: file.content_type }));
      if (preview) {
        this.previewUrls.push(url);
        if (previewWindow) previewWindow.location.href = url;
        else window.open(url, '_blank', 'noopener,noreferrer');
      } else {
        const link = document.createElement('a');
        link.href = url;
        link.download = file.file_name;
        link.click();
        setTimeout(() => URL.revokeObjectURL(url), 1000);
      }
    } catch (error) {
      previewWindow?.close();
      if (!this.destroyed) this.errorMessage = this.message(error, 'DOWNLOAD');
    }
  }
}
