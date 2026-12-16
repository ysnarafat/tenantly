import { closeDialogOnNavigation } from './dialog-navigation';
import { Component, DestroyRef, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { MAT_DIALOG_DATA, MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { TranslateModule } from '@ngx-translate/core';
import {
  AttachmentDocument,
  AttachmentService,
  AttachmentType,
} from '../../../core/services/attachment.service';

@Component({
  standalone: true,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    TranslateModule,
  ],
  templateUrl: './document-details-dialog.html',
})
export class DocumentDetailsDialog {
  private service = inject(AttachmentService);
  private ref = inject(MatDialogRef<DocumentDetailsDialog>);
  private destroyRef = inject(DestroyRef);
  readonly document = inject<AttachmentDocument>(MAT_DIALOG_DATA);
  readonly types = Object.values(AttachmentType);
  readonly form = inject(FormBuilder).nonNullable.group({
    attachment_type: [this.document.attachment_type, Validators.required],
    description: [this.document.description, Validators.maxLength(2000)],
    tags: [this.document.tags, Validators.maxLength(1000)],
    expiry_date: [this.document.expiry_date ?? '', Validators.pattern(/^$|^\d{4}-\d{2}-\d{2}$/)],
  });
  saving = false;
  failed = false;
  constructor() {
    closeDialogOnNavigation(this.ref);
  }
  save(): void {
    if (this.form.invalid || this.saving) return;
    this.saving = true;
    this.failed = false;
    this.service
      .updateDocument(this.document.id, {
        ...this.form.getRawValue(),
        expiry_date: this.form.controls.expiry_date.value || null,
      })
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => this.ref.close(true),
        error: () => {
          this.failed = true;
          this.saving = false;
        },
      });
  }
}
