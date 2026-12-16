import { Component, DestroyRef, OnInit, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { HttpErrorResponse } from '@angular/common/http';
import { FormsModule } from '@angular/forms';
import { Subscription } from 'rxjs';
import { MatDialogModule, MatDialogRef } from '@angular/material/dialog';
import { MatButtonModule } from '@angular/material/button';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import {
  AttachmentChecklistService,
  AttachmentRequirement,
  ChecklistEntityType,
} from '../../../core/services/attachment-checklist.service';
import { closeDialogOnNavigation } from './dialog-navigation';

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
  ],
  templateUrl: './checklist-requirements-dialog.html',
})
export class ChecklistRequirementsDialog implements OnInit {
  private service = inject(AttachmentChecklistService);
  private destroyRef = inject(DestroyRef);
  private ref = inject(MatDialogRef<ChecklistRequirementsDialog>);
  private translate = inject(TranslateService);
  private query?: Subscription;
  entityType: ChecklistEntityType = 'tenant';
  requirements: AttachmentRequirement[] = [];
  names: Record<number, string> = {};
  newName = '';
  loading = false;
  saving = false;
  changed = false;
  error = '';
  constructor() {
    closeDialogOnNavigation(this.ref);
  }
  ngOnInit(): void {
    this.load();
  }
  load(): void {
    this.query?.unsubscribe();
    this.requirements = [];
    this.names = {};
    this.newName = '';
    this.loading = true;
    this.error = '';
    this.query = this.service
      .requirements(this.entityType)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (requirements) => {
          this.requirements = requirements;
          this.names = Object.fromEntries(requirements.map((item) => [item.id, item.name]));
          this.loading = false;
        },
        error: (error) => {
          this.loading = false;
          this.showError(error);
        },
      });
  }
  private showError(error: unknown): void {
    const code = error instanceof HttpErrorResponse ? error.error?.code : '';
    this.error =
      code === 'REQUIREMENT_DUPLICATE'
        ? 'CHECKLIST.ERRORS.DUPLICATE'
        : code === 'REQUIREMENT_LIMIT'
          ? 'CHECKLIST.ERRORS.LIMIT'
          : 'CHECKLIST.ERRORS.OPERATION';
  }
  add(): void {
    const name = this.newName.trim();
    if (!name || this.saving || this.loading || this.requirements.length >= 20) return;
    this.saving = true;
    this.error = '';
    this.service
      .create(this.entityType, name)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (requirement) => {
          this.changed = true;
          this.saving = false;
          this.requirements = [...this.requirements, requirement];
          this.names[requirement.id] = requirement.name;
          this.newName = '';
        },
        error: (error) => {
          this.saving = false;
          this.showError(error);
        },
      });
  }
  rename(item: AttachmentRequirement): void {
    const name = this.names[item.id]?.trim();
    if (!name || name === item.name || this.saving || this.loading) return;
    this.saving = true;
    this.error = '';
    this.service
      .update(item.id, name)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.changed = true;
          this.saving = false;
          this.requirements = this.requirements.map((requirement) =>
            requirement.id === item.id ? { ...requirement, name } : requirement
          );
          this.names[item.id] = name;
        },
        error: (error) => {
          this.saving = false;
          this.showError(error);
        },
      });
  }
  remove(item: AttachmentRequirement): void {
    if (
      this.saving ||
      this.loading ||
      !window.confirm(
        this.translate.instant('CHECKLIST.ACTIONS.CONFIRM_REMOVE', { name: item.name })
      )
    )
      return;
    this.saving = true;
    this.error = '';
    this.service
      .remove(item.id)
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: () => {
          this.changed = true;
          this.saving = false;
          this.requirements = this.requirements.filter((requirement) => requirement.id !== item.id);
          delete this.names[item.id];
        },
        error: (error) => {
          this.saving = false;
          this.showError(error);
        },
      });
  }
}
