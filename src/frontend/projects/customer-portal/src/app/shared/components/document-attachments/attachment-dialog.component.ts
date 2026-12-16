import { Component, inject } from '@angular/core';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { TranslateModule } from '@ngx-translate/core';
import { AttachmentEntityType } from '../../../core/services/attachment.service';
import { DocumentAttachmentsComponent } from './document-attachments.component';

@Component({
  standalone: true,
  imports: [MatDialogModule, MatButtonModule, TranslateModule, DocumentAttachmentsComponent],
  template: `
    <h2 mat-dialog-title>{{ 'ATTACHMENTS.LABELS.TITLE' | translate }}</h2>
    <mat-dialog-content>
      <app-document-attachments [entityType]="data.entityType" [entityId]="data.entityId" />
    </mat-dialog-content>
    <mat-dialog-actions align="end">
      <button mat-button type="button" mat-dialog-close>
        {{ 'COMMON.BUTTONS.CLOSE' | translate }}
      </button>
    </mat-dialog-actions>
  `,
})
export class AttachmentDialogComponent {
  readonly data = inject<{ entityType: AttachmentEntityType; entityId: number }>(MAT_DIALOG_DATA);
}
