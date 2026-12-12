import { Component, inject } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';

@Component({
  selector: 'ops-customers',
  imports: [FormsModule],
  templateUrl: './customers.html',
})
export class CustomersComponent {
  readonly vm = inject(OperationsStore);
  search = '';
  editingId: number | null = null;
  get filteredOrganizations() {
    const query = this.search.trim().toLowerCase();
    return this.vm.organizations.filter((org) =>
      [org.name, org.slug, org.contact_name, org.contact_email].some((value) =>
        (value || '').toLowerCase().includes(query)
      )
    );
  }
  cancelEdit(org: (typeof this.vm.organizations)[number]): void {
    org.edit_plan_code = org.subscription_plan_code || org.subscription_tier;
    org.edit_status = org.subscription_status === 'none' ? 'active' : org.subscription_status;
    org.edit_renews_at = org.subscription_renews_at?.slice(0, 10) || '';
    this.editingId = null;
  }
}
