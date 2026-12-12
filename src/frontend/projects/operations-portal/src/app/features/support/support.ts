import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';
import { SupportState } from './support-state';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'ops-support',
  imports: [FormsModule],
  templateUrl: './support.html',
})
export class SupportComponent {
  readonly vm = inject(OperationsStore);
  readonly support = inject(SupportState);
  private readonly searchState = signal('');
  get search(): string {
    return this.searchState();
  }
  set search(value: string) {
    this.searchState.set(value);
  }
  private readonly statusState = signal('active');
  get status(): string {
    return this.statusState();
  }
  set status(value: string) {
    this.statusState.set(value);
  }
  private readonly priorityState = signal('');
  get priority(): string {
    return this.priorityState();
  }
  set priority(value: string) {
    this.priorityState.set(value);
  }
  private readonly assigneeState = signal('');
  get assignee(): string {
    return this.assigneeState();
  }
  set assignee(value: string) {
    this.assigneeState.set(value);
  }
  detailOpen = false;
  readonly filteredCases = computed(() => {
    const query = this.search.trim().toLowerCase().replace(/^#/, '');
    return this.support.cases.filter((item) => {
      const matchesSearch = [String(item.id), item.subject, item.organization].some((value) =>
        value.toLowerCase().includes(query)
      );
      const matchesStatus =
        this.status === 'active'
          ? !['resolved', 'closed'].includes(item.status)
          : !this.status || item.status === this.status;
      const matchesAssignee =
        !this.assignee ||
        (this.assignee === 'unassigned'
          ? item.assigned_to == null
          : item.assigned_to === Number(this.assignee));
      return (
        matchesSearch &&
        matchesStatus &&
        (!this.priority || item.priority === this.priority) &&
        matchesAssignee
      );
    });
  });
  openCase(item: (typeof this.vm.cases)[number], detail: HTMLElement): void {
    this.support.openCase(item);
    this.detailOpen = true;
    setTimeout(() => this.vm.focusCaseOnMobile(detail));
  }

  backToCases(list: HTMLElement): void {
    this.detailOpen = false;
    setTimeout(() => list.focus());
  }
}
