import { Component, DestroyRef, Input, OnChanges, SimpleChanges, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Subscription } from 'rxjs';
import { DatePipe } from '@angular/common';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatSelectModule } from '@angular/material/select';
import { MatButtonModule } from '@angular/material/button';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule } from '@ngx-translate/core';
import {
  AttachmentChecklist,
  AttachmentChecklistService,
  AttachmentChecklistItem,
} from '../../../core/services/attachment-checklist.service';
import { AttachmentEntityType, EntityAttachment } from '../../../core/services/attachment.service';
import { PermissionService } from '../../../core/services/permission.service';

@Component({
  selector: 'app-attachment-checklist',
  standalone: true,
  imports: [
    DatePipe,
    MatFormFieldModule,
    MatSelectModule,
    MatButtonModule,
    MatProgressBarModule,
    TranslateModule,
  ],
  templateUrl: './attachment-checklist.component.html',
  styleUrl: './attachment-checklist.component.scss',
})
export class AttachmentChecklistComponent implements OnChanges {
  private service = inject(AttachmentChecklistService);
  private permissions = inject(PermissionService);
  private destroyRef = inject(DestroyRef);
  private query?: Subscription;
  private generation = 0;
  @Input() entityType: AttachmentEntityType = 'tenant';
  @Input() entityId?: number;
  @Input() attachments: EntityAttachment[] = [];
  @Input() disabled = false;
  checklist?: AttachmentChecklist;
  loading = false;
  saving = false;
  failed = false;
  get canManage(): boolean {
    return this.permissions.isAdmin() || this.permissions.isPropertyManager();
  }
  ngOnChanges(changes: SimpleChanges): void {
    if (changes['entityType'] || changes['entityId'] || changes['attachments']) this.load();
  }
  load(): void {
    this.query?.unsubscribe();
    const generation = ++this.generation;
    if (!this.entityId || (this.entityType !== 'tenant' && this.entityType !== 'lease')) {
      this.checklist = undefined;
      this.loading = false;
      return;
    }
    this.loading = true;
    this.failed = false;
    this.checklist = undefined;
    this.query = this.service
      .checklist(this.entityType, this.entityId)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (result) => {
          if (generation !== this.generation) return;
          this.checklist = result;
          this.loading = false;
        },
        error: () => {
          if (generation !== this.generation) return;
          this.failed = true;
          this.loading = false;
        },
      });
  }
  assign(item: AttachmentChecklistItem, fileID: number): void {
    if (
      !this.entityId ||
      !this.canManage ||
      this.saving ||
      this.loading ||
      this.disabled ||
      (this.entityType !== 'tenant' && this.entityType !== 'lease')
    )
      return;
    const generation = this.generation;
    this.saving = true;
    this.failed = false;
    this.service
      .assign(this.entityType, this.entityId, item.id, fileID || null)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.saving = false;
          this.load();
        },
        error: () => {
          this.saving = false;
          if (generation === this.generation) {
            this.failed = true;
          }
        },
      });
  }
}
