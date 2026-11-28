import { HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { OPERATIONS_TOKEN_KEY, OperationsSession } from './operations-session';
import {
  PlanDraft,
  CustomerOrganization,
  OrganizationInvitation,
  SupportCase,
  SupportAgent,
  SupportMessage,
  SupportNote,
  PortalTab,
} from './operations-models';
import { OperationsAuthApi } from './operations-auth-api';
import { PlansApi } from './features/plans/plans-api';
import { CustomersApi } from './features/customers/customers-api';
import { SupportApi } from './features/support/support-api';

@Injectable({ providedIn: 'root' })
export class OperationsStore {
  private readonly authApi = inject(OperationsAuthApi);
  private readonly plansApi = inject(PlansApi);
  private readonly customersApi = inject(CustomersApi);
  private readonly supportApi = inject(SupportApi);
  readonly tokenKey = OPERATIONS_TOKEN_KEY;

  constructor() {
    const pending = sessionStorage.getItem('operations_onboarding_request');
    if (pending) {
      try {
        this.newOrganization = JSON.parse(pending).body;
      } catch {
        sessionStorage.removeItem('operations_onboarding_request');
      }
    }
    inject(OperationsSession)
      .expired$.pipe(takeUntilDestroyed())
      .subscribe(() => {
        this.logout();
        this.loginError = 'Your session has expired. Please sign in again.';
      });
  }

  username = '';
  password = '';
  loginError = '';
  error = '';
  notice = '';
  busy = false;
  activeTab: PortalTab = 'customers';
  plans: PlanDraft[] = [];
  organizations: CustomerOrganization[] = [];
  pendingInvitations: OrganizationInvitation[] = [];
  agents: SupportAgent[] = [];
  cases: SupportCase[] = [];
  selectedCase: SupportCase | null = null;
  caseMessages: SupportMessage[] = [];
  caseNotes: SupportNote[] = [];
  messageBody = '';
  noteBody = '';
  newCase = { organization_id: 0, subject: '', description: '', priority: 'normal' };
  newOrganization = { name: '', slug: '', plan_code: 'basic', admin_email: '' };
  onboarding = false;
  invitationActionID: number | null = null;

  get authenticated(): boolean {
    return !!sessionStorage.getItem(this.tokenKey);
  }

  initialize(): void {
    if (this.authenticated) {
      this.loadPortal();
    }
  }

  login(): void {
    this.loginError = '';
    this.busy = true;
    this.authApi
      .login({
        username: this.username,
        password: this.password,
      })
      .subscribe({
        next: (response) => {
          this.busy = false;
          if (response.user.role !== 'SUPER_ADMIN') {
            this.loginError = 'This portal is restricted to platform administrators.';
            return;
          }
          sessionStorage.setItem(this.tokenKey, response.token);
          this.password = '';
          this.loadPortal();
        },
        error: (error: HttpErrorResponse) => {
          this.busy = false;
          this.loginError =
            error.error?.error ?? 'Sign-in failed. Check your credentials and retry.';
        },
      });
  }

  logout(): void {
    sessionStorage.removeItem(this.tokenKey);
    sessionStorage.removeItem('operations_onboarding_request');
    this.plans = [];
    this.organizations = [];
    this.pendingInvitations = [];
    this.agents = [];
    this.cases = [];
    this.selectedCase = null;
    this.caseMessages = [];
    this.caseNotes = [];
    this.password = '';
    this.error = '';
    this.notice = '';
  }

  focusCaseOnMobile(detail: HTMLElement): void {
    if (window.matchMedia('(max-width: 1099px)').matches) {
      detail.focus();
    }
  }

  selectTab(tab: PortalTab): void {
    this.activeTab = tab;
    this.error = '';
    this.notice = '';
    if (tab === 'plans' && this.plans.length === 0) this.loadPlans();
    if (tab === 'customers' && this.organizations.length === 0) this.loadOrganizations();
    if (tab === 'onboarding') {
      if (this.plans.length === 0) this.loadPlans();
      this.loadPendingInvitations();
    }
    if (tab === 'support' && this.cases.length === 0) this.loadCases();
  }

  savePlan(plan: PlanDraft): void {
    plan.saving = true;
    this.clearMessages();
    const body = {
      name_en: plan.name_en,
      name_bn: plan.name_bn,
      description_en: plan.description_en,
      description_bn: plan.description_bn,
      price_minor: plan.price_taka === null ? null : Math.round(plan.price_taka * 100),
      currency: plan.currency,
      billing_period: plan.billing_period,
      max_users: Number(plan.max_users),
      max_properties: plan.max_properties === null ? null : Number(plan.max_properties),
      features_en: plan.features_en_text.split(/\r?\n/),
      features_bn: plan.features_bn_text.split(/\r?\n/),
      is_public: plan.is_public,
      is_active: plan.is_active,
      sort_order: Number(plan.sort_order),
    };
    this.plansApi.save(plan.code, body).subscribe({
      next: () => {
        plan.saving = false;
        this.notice = `${plan.name_en} plan saved.`;
        this.loadPlans();
      },
      error: (error: HttpErrorResponse) => {
        plan.saving = false;
        this.showError(error);
      },
    });
  }

  saveSubscription(organization: CustomerOrganization): void {
    organization.saving = true;
    this.clearMessages();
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
          this.notice = `Subscription updated for ${organization.name}.`;
          this.loadOrganizations();
        },
        error: (error: HttpErrorResponse) => {
          organization.saving = false;
          this.showError(error);
        },
      });
  }

  onboardOrganization(): void {
    this.clearMessages();
    this.onboarding = true;
    const body = { ...this.newOrganization };
    let pending: { body: typeof body; key: string } | null = null;
    try {
      pending = JSON.parse(sessionStorage.getItem('operations_onboarding_request') || 'null');
    } catch {
      /* Replace invalid stored request. */
    }
    if (!pending || JSON.stringify(pending.body) !== JSON.stringify(body)) {
      pending = { body, key: crypto.randomUUID() };
      sessionStorage.setItem('operations_onboarding_request', JSON.stringify(pending));
    }
    this.customersApi.onboard(body, pending.key).subscribe({
      next: ({ organization, invitation }) => {
        this.onboarding = false;
        sessionStorage.removeItem('operations_onboarding_request');
        this.newOrganization = { name: '', slug: '', plan_code: 'basic', admin_email: '' };
        this.notice =
          invitation.email_delivery_status === 'sent'
            ? `${organization.name} created; activation email sent to ${invitation.email}.`
            : invitation.email_delivery_status === 'failed'
              ? `${organization.name} created; invite email failed. Check SMTP and retry below.`
              : `${organization.name} created; invitation delivery status is pending. Check invitations below.`;
        this.loadOrganizations();
        this.loadPendingInvitations();
      },
      error: (error: HttpErrorResponse) => {
        this.onboarding = false;
        this.showError(error);
      },
    });
  }

  resendOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.invitationActionID = invitation.id;
    this.clearMessages();
    this.customersApi.resendInvitation(invitation.id).subscribe({
      next: (updatedInvitation) => {
        this.invitationActionID = null;
        this.pendingInvitations = this.pendingInvitations.map((item) =>
          item.id === updatedInvitation.id ? updatedInvitation : item
        );
        this.notice =
          updatedInvitation.email_delivery_status === 'sent'
            ? `Activation email sent to ${updatedInvitation.email}.`
            : `Email delivery failed for ${updatedInvitation.email}.`;
      },
      error: (error: HttpErrorResponse) => {
        this.invitationActionID = null;
        this.showError(error);
      },
    });
  }

  revokeOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.invitationActionID = invitation.id;
    this.clearMessages();
    this.customersApi.revokeInvitation(invitation.id).subscribe({
      next: () => {
        this.invitationActionID = null;
        this.pendingInvitations = this.pendingInvitations.filter(
          (item) => item.id !== invitation.id
        );
        this.notice = `Invitation for ${invitation.email} revoked.`;
      },
      error: (error: HttpErrorResponse) => {
        this.invitationActionID = null;
        this.showError(error);
      },
    });
  }

  createCase(): void {
    this.clearMessages();
    if (this.newCase.organization_id < 1) {
      this.error = 'Select an organization before creating a support case.';
      return;
    }
    this.supportApi.createCase(this.newCase).subscribe({
      next: () => {
        this.notice = 'Support case added.';
        this.newCase = { organization_id: 0, subject: '', description: '', priority: 'normal' };
        this.loadCases();
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  openCase(supportCase: SupportCase): void {
    this.selectedCase = supportCase;
    this.caseNotes = [];
    this.caseMessages = [];
    this.messageBody = '';
    this.noteBody = '';
    this.supportApi.notes(supportCase.id).subscribe({
      next: ({ notes }) => {
        if (this.selectedCase?.id === supportCase.id) this.caseNotes = notes;
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
    this.supportApi.messages(supportCase.id).subscribe({
      next: ({ messages }) => {
        if (this.selectedCase?.id === supportCase.id) this.caseMessages = messages;
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  changeCaseStatus(supportCase: SupportCase, status: string): void {
    this.supportApi.changeStatus(supportCase.id, status).subscribe({
      next: () => {
        supportCase.status = status;
        this.notice = 'Support case status updated.';
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  assignCase(supportCase: SupportCase, assignedTo: number | string | null): void {
    const assignedToID = assignedTo === '' || assignedTo === null ? null : Number(assignedTo);
    this.supportApi.assign(supportCase.id, assignedToID).subscribe({
      next: () => {
        supportCase.assigned_to = assignedToID;
        this.notice = 'Support case assignment updated.';
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  addMessage(): void {
    if (!this.selectedCase || !this.messageBody.trim()) return;
    this.supportApi.addMessage(this.selectedCase.id, this.messageBody).subscribe({
      next: (message) => {
        this.caseMessages = [...this.caseMessages, message];
        this.messageBody = '';
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  addNote(): void {
    if (!this.selectedCase || !this.noteBody.trim()) return;
    this.supportApi.addNote(this.selectedCase.id, this.noteBody).subscribe({
      next: (note) => {
        this.caseNotes = [...this.caseNotes, note];
        this.noteBody = '';
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  formatDate(date: string): string {
    return new Date(date).toLocaleDateString();
  }

  private loadPortal(): void {
    this.loadPlans();
    this.loadOrganizations();
    this.loadCases();
    this.loadSupportAgents();
    this.loadPendingInvitations();
  }

  private loadPlans(): void {
    this.plansApi.list().subscribe({
      next: ({ plans }) => {
        this.plans = plans.map((plan) => ({
          ...plan,
          price_taka: plan.price_minor === null ? null : plan.price_minor / 100,
          features_en_text: plan.features_en.join('\n'),
          features_bn_text: plan.features_bn.join('\n'),
        }));
      },
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  private loadOrganizations(): void {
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
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  private loadPendingInvitations(): void {
    this.customersApi.invitations().subscribe({
      next: ({ invitations }) => (this.pendingInvitations = invitations),
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  private loadCases(): void {
    this.supportApi.cases().subscribe({
      next: ({ cases }) => (this.cases = cases),
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  private loadSupportAgents(): void {
    this.supportApi.agents().subscribe({
      next: ({ agents }) => (this.agents = agents),
      error: (error: HttpErrorResponse) => this.showError(error),
    });
  }

  private showError(error: HttpErrorResponse): void {
    this.error = error.error?.message ?? error.error?.error ?? 'Request failed. Please retry.';
  }

  private clearMessages(): void {
    this.error = '';
    this.notice = '';
  }
}
