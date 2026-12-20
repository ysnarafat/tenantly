import { Component, inject } from '@angular/core';
import { MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { TranslateModule } from '@ngx-translate/core';

@Component({
  selector: 'app-attachment-preview',
  standalone: true,
  imports: [MatDialogModule, MatButtonModule, TranslateModule],
  template: `
    <h2 mat-dialog-title>{{ data.name }}</h2>
    <mat-dialog-content><img [src]="data.url" [alt]="data.name" /></mat-dialog-content>
    <mat-dialog-actions align="end"
      ><button mat-button mat-dialog-close type="button">
        {{ 'COMMON.BUTTONS.CLOSE' | translate }}
      </button></mat-dialog-actions
    >
  `,
  styles: `
    img {
      display: block;
      max-width: 100%;
      max-height: 70vh;
      object-fit: contain;
    }
  `,
})
export class AttachmentPreview {
  readonly data = inject<{ url: string; name: string }>(MAT_DIALOG_DATA);
}
