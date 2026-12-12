import { ChangeDetectionStrategy, Component, computed, inject, signal } from '@angular/core';
import { FormsModule } from '@angular/forms';
import { OperationsStore } from '../../operations-store';
import { CustomersState } from './customers-state';

@Component({
  changeDetection: ChangeDetectionStrategy.OnPush,
  selector: 'ops-customers',
  imports: [FormsModule],
  templateUrl: './customers.html',
})
export class CustomersComponent {
  readonly vm = inject(OperationsStore);
  readonly customersFeature = inject(CustomersState);
  private readonly searchState = signal('');
  get search(): string {
    return this.searchState();
  }
  set search(value: string) {
    this.searchState.set(value);
  }
  editingId: number | null = null;
  readonly filteredOrganizations = computed(() => {
    const query = this.search.trim().toLowerCase();
    return this.customersFeature.organizations.filter((org) =>
      [org.name, org.slug, org.contact_name, org.contact_email].some((value) =>
        (value || '').toLowerCase().includes(query)
      )
    );
  });
  cancelEdit(org: (typeof this.customersFeature.organizations)[number]): void {
    org.edit_plan_code = org.subscription_plan_code || org.subscription_tier;
    org.edit_status = org.subscription_status === 'none' ? 'active' : org.subscription_status;
    org.edit_renews_at = org.subscription_renews_at?.slice(0, 10) || '';
    this.editingId = null;
  }
}
