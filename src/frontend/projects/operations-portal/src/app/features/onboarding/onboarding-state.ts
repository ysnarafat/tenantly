import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { PortalMessages } from '../../portal-messages';
import { CustomersState } from '../customers/customers-state';
import { CustomersApi } from '../customers/customers-api';
import { OrganizationInvitation } from '../../operations-models';

@Injectable({ providedIn: 'root' })
export class OnboardingState {
  private readonly customersApi = inject(CustomersApi);
  private readonly messages = inject(PortalMessages);
  private readonly customers = inject(CustomersState);

  private readonly pendingInvitationsState = signal<OrganizationInvitation[]>([]);
  get pendingInvitations(): OrganizationInvitation[] {
    return this.pendingInvitationsState();
  }
  set pendingInvitations(value: OrganizationInvitation[]) {
    this.pendingInvitationsState.set(value);
  }

  private readonly newOrganizationState = signal<{
    name: string;
    slug: string;
    plan_code: string;
    admin_email: string;
  }>({ name: '', slug: '', plan_code: 'basic', admin_email: '' });
  get newOrganization(): { name: string; slug: string; plan_code: string; admin_email: string } {
    return this.newOrganizationState();
  }
  set newOrganization(value: {
    name: string;
    slug: string;
    plan_code: string;
    admin_email: string;
  }) {
    this.newOrganizationState.set(value);
  }

  private readonly onboardingState = signal<boolean>(false);
  get onboarding(): boolean {
    return this.onboardingState();
  }
  set onboarding(value: boolean) {
    this.onboardingState.set(value);
  }

  private readonly invitationActionIDState = signal<number | null>(null);
  get invitationActionID(): number | null {
    return this.invitationActionIDState();
  }
  set invitationActionID(value: number | null) {
    this.invitationActionIDState.set(value);
  }
  onboardOrganization(): void {
    this.messages.clear();
    this.onboarding = true;
    const body = { ...this.newOrganization };
    this.customersApi.onboard(body).subscribe({
      next: ({ organization, invitation }) => {
        this.onboarding = false;
        this.newOrganization = { name: '', slug: '', plan_code: 'basic', admin_email: '' };
        this.messages.notice =
          invitation.email_delivery_status === 'sent'
            ? `${organization.name} created; activation email sent to ${invitation.email}.`
            : invitation.email_delivery_status === 'failed'
              ? `${organization.name} created; invite email failed. Check SMTP and retry below.`
              : `${organization.name} created; invitation delivery status is pending. Check invitations below.`;
        this.customers.loadOrganizations();
        this.loadPendingInvitations();
      },
      error: (error: HttpErrorResponse) => {
        this.onboarding = false;
        this.messages.showError(error);
      },
    });
  }

  resendOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.invitationActionID = invitation.id;
    this.messages.clear();
    this.customersApi.resendInvitation(invitation.id).subscribe({
      next: (updatedInvitation) => {
        this.invitationActionID = null;
        this.pendingInvitations = this.pendingInvitations.map((item) =>
          item.id === updatedInvitation.id ? updatedInvitation : item
        );
        this.messages.notice =
          updatedInvitation.email_delivery_status === 'sent'
            ? `Activation email sent to ${updatedInvitation.email}.`
            : `Email delivery failed for ${updatedInvitation.email}.`;
      },
      error: (error: HttpErrorResponse) => {
        this.invitationActionID = null;
        this.messages.showError(error);
      },
    });
  }

  revokeOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.invitationActionID = invitation.id;
    this.messages.clear();
    this.customersApi.revokeInvitation(invitation.id).subscribe({
      next: () => {
        this.invitationActionID = null;
        this.pendingInvitations = this.pendingInvitations.filter(
          (item) => item.id !== invitation.id
        );
        this.messages.notice = `Invitation for ${invitation.email} revoked.`;
      },
      error: (error: HttpErrorResponse) => {
        this.invitationActionID = null;
        this.messages.showError(error);
      },
    });
  }

  loadPendingInvitations(): void {
    this.customersApi.invitations().subscribe({
      next: ({ invitations }) => (this.pendingInvitations = invitations),
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }
}
