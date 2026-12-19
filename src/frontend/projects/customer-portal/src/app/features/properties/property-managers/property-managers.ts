import { Component, Input, OnChanges, inject, signal } from '@angular/core';
import { TranslateModule } from '@ngx-translate/core';
import { AuthService } from '../../../core/services/auth.service';
import {
  PropertyAssignmentService,
  PropertyManagerAssignment,
} from '../../../core/services/property-assignment.service';

@Component({
  selector: 'app-property-managers',
  standalone: true,
  imports: [TranslateModule],
  templateUrl: './property-managers.html',
  styleUrl: './property-managers.scss',
})
export class PropertyManagers implements OnChanges {
  @Input({ required: true }) propertyId!: number;
  private readonly assignments = inject(PropertyAssignmentService);
  private readonly auth = inject(AuthService);
  readonly canManage = ['Admin', 'ORG_ADMIN'].includes(this.auth.getUserRole());
  readonly managers = signal<PropertyManagerAssignment[]>([]);
  readonly loading = signal(false);
  readonly pending = signal<number | null>(null);
  readonly error = signal('');
  readonly saved = signal(false);
  ngOnChanges(): void {
    if (this.canManage) this.load();
  }
  load(): void {
    this.loading.set(true);
    this.error.set('');
    this.assignments.list(this.propertyId).subscribe({
      next: ({ managers }) => {
        this.managers.set(managers);
        this.loading.set(false);
      },
      error: () => {
        this.error.set('ASSIGNMENTS.ERRORS.LOAD');
        this.loading.set(false);
      },
    });
  }
  toggle(manager: PropertyManagerAssignment): void {
    if (this.pending() !== null || !this.canManage) return;
    this.pending.set(manager.user_id);
    this.error.set('');
    this.saved.set(false);
    this.assignments.set(this.propertyId, manager.user_id, !manager.assigned).subscribe({
      next: () => {
        this.managers.update((managers) =>
          managers.map((item) =>
            item.user_id === manager.user_id ? { ...item, assigned: !item.assigned } : item
          )
        );
        this.pending.set(null);
        this.saved.set(true);
      },
      error: () => {
        this.pending.set(null);
        this.error.set('ASSIGNMENTS.ERRORS.SAVE');
      },
    });
  }
}
