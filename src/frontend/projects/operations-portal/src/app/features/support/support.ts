import { Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';

@Component({
  selector: 'ops-support',
  imports: [FormsModule],
  templateUrl: './support.html',
})
export class SupportComponent {
  readonly vm = inject(OperationsStore);
  search = '';
  status = 'active';
  priority = '';
  assignee = '';
  detailOpen = false;
  get filteredCases() {
    const query = this.search.trim().toLowerCase().replace(/^#/, '');
    return this.vm.cases.filter((item) => {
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
  }
  openCase(item: (typeof this.vm.cases)[number], detail: HTMLElement): void {
    this.vm.openCase(item);
    this.detailOpen = true;
    setTimeout(() => this.vm.focusCaseOnMobile(detail));
  }

  backToCases(list: HTMLElement): void {
    this.detailOpen = false;
    setTimeout(() => list.focus());
  }
}
