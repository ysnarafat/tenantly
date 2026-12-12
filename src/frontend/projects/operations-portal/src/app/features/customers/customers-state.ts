import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { PortalMessages } from '../../portal-messages';
import { CustomersApi } from './customers-api';
import { CustomerOrganization } from '../../operations-models';

@Injectable({ providedIn: 'root' })
export class CustomersState {
  private readonly customersApi = inject(CustomersApi);
  private readonly messages = inject(PortalMessages);

  private readonly organizationsState = signal<CustomerOrganization[]>([]);
  get organizations(): CustomerOrganization[] {
    return this.organizationsState();
  }
  set organizations(value: CustomerOrganization[]) {
    this.organizationsState.set(value);
  }
  saveSubscription(organization: CustomerOrganization): void {
    organization.saving = true;
    this.organizations = [...this.organizations];
    this.messages.clear();
    const renewsAt = organization.edit_renews_at
      ? new Date(`${organization.edit_renews_at}T00:00:00Z`).toISOString()
      : null;
    this.customersApi
      .saveSubscription(organization.id, {
        plan_code: organization.edit_plan_code,
        status: organization.edit_status,
        renews_at: renewsAt,
      })
      .subscribe({
        next: () => {
          organization.saving = false;
          this.organizations = [...this.organizations];
          this.messages.notice = `Subscription updated for ${organization.name}.`;
          this.loadOrganizations();
        },
        error: (error: HttpErrorResponse) => {
          organization.saving = false;
          this.organizations = [...this.organizations];
          this.messages.showError(error);
        },
      });
  }

  loadOrganizations(): void {
    this.customersApi.list().subscribe({
      next: ({ organizations }) => {
        this.organizations = organizations.map((organization) => ({
          ...organization,
          edit_plan_code: organization.subscription_plan_code || organization.subscription_tier,
          edit_status:
            organization.subscription_status === 'none'
              ? 'active'
              : organization.subscription_status,
          edit_renews_at: organization.subscription_renews_at
            ? organization.subscription_renews_at.slice(0, 10)
            : '',
        }));
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }
}
