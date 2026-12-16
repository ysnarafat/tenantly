import { ChecklistRequirementsDialog } from '../../../shared/components/document-attachments/checklist-requirements-dialog';
import { Component, DestroyRef, Input, OnInit, inject } from '@angular/core';
import { Subscription } from 'rxjs';
import { ActivatedRoute } from '@angular/router';
import { DatePipe } from '@angular/common';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { MatButtonModule } from '@angular/material/button';
import { MatCardModule } from '@angular/material/card';
import { MatDialog } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatIconModule } from '@angular/material/icon';
import { MatInputModule } from '@angular/material/input';
import { MatMenuModule } from '@angular/material/menu';
import { MatPaginatorModule, PageEvent } from '@angular/material/paginator';
import { MatSelectModule } from '@angular/material/select';
import { MatTableModule } from '@angular/material/table';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import {
  AttachmentDocument,
  AttachmentEntityType,
  AttachmentLink,
  AttachmentService,
  AttachmentType,
} from '../../../core/services/attachment.service';
import { PermissionService } from '../../../core/services/permission.service';
import { AttachmentTargetDialog } from '../../../shared/components/document-attachments/attachment-target-dialog';
import { DocumentDetailsDialog } from '../../../shared/components/document-attachments/document-details-dialog';
import { AttachmentDialogComponent } from '../../../shared/components/document-attachments/attachment-dialog.component';

@Component({
  selector: 'app-attachment-list',
  standalone: true,
  imports: [
    DatePipe,
    FormsModule,
    MatButtonModule,
    MatCardModule,
    MatFormFieldModule,
    MatIconModule,
    MatInputModule,
    MatMenuModule,
    MatPaginatorModule,
    MatSelectModule,
    MatTableModule,
    MatProgressBarModule,
    TranslateModule,
  ],
  templateUrl: './attachment-list.html',
  styleUrls: ['./attachment-list.scss'],
})
export class AttachmentList implements OnInit {
  private files = inject(AttachmentService);
  private permissions = inject(PermissionService);
  private dialog = inject(MatDialog);
  private translate = inject(TranslateService);
  private destroyRef = inject(DestroyRef);
  @Input() entityType?: AttachmentEntityType;
  @Input() entityId?: number;
  @Input() showHeader = true;
  readonly types = Object.values(AttachmentType);
  readonly columns = ['file', 'category', 'records', 'uploaded', 'actions'];
  documents: AttachmentDocument[] = [];
  search = '';
  selectedType: AttachmentType | '' = '';
  page = 0;
  pageSize = 20;
  total = 0;
  loading = false;
  failed = false;
  private urls: string[] = [];
  private query?: Subscription;
  private readonly route = inject(ActivatedRoute, { optional: true });
  selectedExpiry: '' | 'upcoming' | 'overdue' = '';
  upcoming = 0;
  overdue = 0;
  loadAlerts(): void {
    for (const expiry of ['upcoming', 'overdue'] as const) {
      this.files
        .listDocuments({ expiry, page_size: 1 })
        .pipe(takeUntilDestroyed(this.destroyRef))
        .subscribe({
          next: (result) => {
            this[expiry] = result.total;
          },
          error: () => {
            this.failed = true;
          },
        });
    }
  }
  filterExpiry(expiry: '' | 'upcoming' | 'overdue'): void {
    this.selectedExpiry = expiry;
    this.find();
  }

  constructor() {
    this.destroyRef.onDestroy(() => this.urls.forEach((url) => URL.revokeObjectURL(url)));
  }
  ngOnInit(): void {
    const expiry = this.route?.snapshot.queryParamMap.get('expiry');
    if (expiry === 'upcoming' || expiry === 'overdue') this.selectedExpiry = expiry;
    this.loadAlerts();
    this.load();
  }
  get canConfigureChecklists(): boolean {
    return (
      this.permissions.isAdmin() || this.permissions.isOrgAdmin() || this.permissions.isSuperAdmin()
    );
  }
  configureChecklists(): void {
    this.dialog.open(ChecklistRequirementsDialog, { width: '760px', maxWidth: '95vw' });
  }
  get canManage(): boolean {
    return this.permissions.isAdmin() || this.permissions.isPropertyManager();
  }
  load(): void {
    this.loading = true;
    this.failed = false;
    this.query?.unsubscribe();
    this.query = this.files
      .listDocuments({
        expiry: this.selectedExpiry,
        search: this.search,
        type: this.selectedType,
        entity_type: this.entityType,
        entity_id: this.entityId,
        page: this.page + 1,
        page_size: this.pageSize,
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (result) => {
          this.documents = result.attachments;
          this.total = result.total;
          this.loading = false;
        },
        error: () => {
          this.failed = true;
          this.loading = false;
        },
      });
  }
  find(): void {
    this.page = 0;
    this.load();
  }
  changePage(event: PageEvent): void {
    this.page = event.pageIndex;
    this.pageSize = event.pageSize;
    this.load();
  }
  upload(): void {
    this.dialog
      .open(AttachmentTargetDialog, { width: '760px', maxWidth: '95vw', data: {} })
      .afterClosed()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.load());
  }
  edit(file: AttachmentDocument): void {
    this.dialog
      .open(DocumentDetailsDialog, { width: '600px', maxWidth: '95vw', data: file })
      .afterClosed()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((changed) => {
        if (changed) {
          this.load();
          this.loadAlerts();
        }
      });
  }
  link(file: AttachmentDocument): void {
    this.dialog
      .open(AttachmentTargetDialog, {
        width: '600px',
        maxWidth: '95vw',
        data: { documentId: file.id },
      })
      .afterClosed()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe((changed) => {
        if (changed) {
          this.load();
          this.loadAlerts();
        }
      });
  }
  viewRecord(link: AttachmentLink): void {
    this.dialog
      .open(AttachmentDialogComponent, {
        width: '760px',
        maxWidth: '95vw',
        data: { entityType: link.entity_type, entityId: link.entity_id },
      })
      .afterClosed()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe(() => this.load());
  }
  remove(file: AttachmentDocument): void {
    if (
      !window.confirm(
        this.translate.instant('ATTACHMENTS.ACTIONS.CONFIRM_DELETE', { name: file.file_name })
      )
    )
      return;
    this.loading = true;
    this.files
      .deleteDocument(file.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.load();
          this.loadAlerts();
        },
        error: () => {
          this.loading = false;
          this.failed = true;
        },
      });
  }
  download(file: AttachmentDocument, preview = false): void {
    const tab = preview ? window.open('', '_blank') : null;
    if (tab) tab.opener = null;
    this.files
      .downloadDocument(file.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (blob) => {
          const url = URL.createObjectURL(new Blob([blob], { type: file.content_type }));
          this.urls.push(url);
          if (preview) {
            if (tab) tab.location.href = url;
            else window.open(url, '_blank', 'noopener,noreferrer');
          } else {
            const anchor = document.createElement('a');
            anchor.href = url;
            anchor.download = file.file_name;
            anchor.click();
          }
        },
        error: () => {
          tab?.close();
          this.failed = true;
        },
      });
  }
}
