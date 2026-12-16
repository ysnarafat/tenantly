import { Subscription } from 'rxjs';
import { closeDialogOnNavigation } from './dialog-navigation';
import { Component, DestroyRef, inject, OnInit } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatPaginatorModule, PageEvent } from '@angular/material/paginator';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule } from '@ngx-translate/core';
import {
  AttachmentDocument,
  AttachmentEntityType,
  AttachmentService,
} from '../../../core/services/attachment.service';

@Component({
  standalone: true,
  imports: [
    FormsModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatPaginatorModule,
    MatProgressBarModule,
    TranslateModule,
  ],
  templateUrl: './document-picker-dialog.html',
})
export class DocumentPickerDialog implements OnInit {
  private service = inject(AttachmentService);
  private ref = inject(MatDialogRef<DocumentPickerDialog>);
  private destroyRef = inject(DestroyRef);
  readonly data = inject<{ entityType: AttachmentEntityType; entityId: number }>(MAT_DIALOG_DATA);
  documents: AttachmentDocument[] = [];
  search = '';
  page = 0;
  total = 0;
  private query?: Subscription;
  loading = false;
  linking = false;
  failed = false;
  constructor() {
    closeDialogOnNavigation(this.ref);
  }
  ngOnInit(): void {
    this.load();
  }
  load(): void {
    this.query?.unsubscribe();
    this.loading = true;
    this.failed = false;
    this.query = this.service
      .listDocuments({ search: this.search, page: this.page + 1, page_size: 10 })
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
    this.load();
  }
  attached(file: AttachmentDocument): boolean {
    return file.links.some(
      (link) => link.entity_type === this.data.entityType && link.entity_id === this.data.entityId
    );
  }
  attach(file: AttachmentDocument): void {
    this.linking = true;
    this.failed = false;
    this.service
      .linkDocument(file.id, this.data.entityType, this.data.entityId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => this.ref.close(true),
        error: () => {
          this.linking = false;
          this.failed = true;
        },
      });
  }
}
