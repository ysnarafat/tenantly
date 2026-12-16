import { Subscription } from 'rxjs';
import { closeDialogOnNavigation } from './dialog-navigation';
import { Component, DestroyRef, inject, OnInit } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule } from '@ngx-translate/core';
import {
  ATTACHMENT_ENTITY_TYPES,
  AttachmentEntityType,
  AttachmentService,
  AttachmentTarget,
} from '../../../core/services/attachment.service';
import { DocumentAttachmentsComponent } from './document-attachments.component';

@Component({
  standalone: true,
  imports: [
    FormsModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatProgressBarModule,
    TranslateModule,
    DocumentAttachmentsComponent,
  ],
  templateUrl: './attachment-target-dialog.html',
})
export class AttachmentTargetDialog implements OnInit {
  private service = inject(AttachmentService);
  private ref = inject(MatDialogRef<AttachmentTargetDialog>);
  private destroyRef = inject(DestroyRef);
  readonly data = inject<{ documentId?: number }>(MAT_DIALOG_DATA);
  readonly entityTypes = ATTACHMENT_ENTITY_TYPES;
  entityType: AttachmentEntityType = 'tenant';
  entityId?: number;
  search = '';
  targets: AttachmentTarget[] = [];
  private query?: Subscription;
  loading = false;
  linking = false;
  failed = false;
  constructor() {
    closeDialogOnNavigation(this.ref);
  }
  ngOnInit(): void {
    this.loadTargets();
  }
  loadTargets(): void {
    this.query?.unsubscribe();
    this.entityId = undefined;
    this.targets = [];
    this.loading = true;
    this.failed = false;
    this.query = this.service
      .targets(this.entityType, this.search)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (targets) => {
          this.targets = targets;
          this.loading = false;
        },
        error: () => {
          this.failed = true;
          this.loading = false;
        },
      });
  }
  attach(): void {
    if (!this.data.documentId || !this.entityId) return;
    this.linking = true;
    this.service
      .linkDocument(this.data.documentId, this.entityType, this.entityId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => this.ref.close(true),
        error: () => {
          this.failed = true;
          this.linking = false;
        },
      });
  }
}
