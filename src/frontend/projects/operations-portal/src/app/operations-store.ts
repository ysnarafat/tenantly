import { HttpErrorResponse } from '@angular/common/http';
import { Injectable, inject, signal } from '@angular/core';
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
import { PortalMessages } from './portal-messages';
import { SupportState } from './features/support/support-state';
import { OnboardingState } from './features/onboarding/onboarding-state';
import { CustomersState } from './features/customers/customers-state';
import { PlansState } from './features/plans/plans-state';

@Injectable({ providedIn: 'root' })
export class OperationsStore {
  private readonly authApi = inject(OperationsAuthApi);
  private readonly messages = inject(PortalMessages);
  private readonly supportState = inject(SupportState);
  private readonly onboardingFeature = inject(OnboardingState);
  private readonly customersFeature = inject(CustomersState);
  private readonly plansFeature = inject(PlansState);
  readonly tokenKey = OPERATIONS_TOKEN_KEY;

  constructor() {
    inject(OperationsSession)
      .expired$.pipe(takeUntilDestroyed())
      .subscribe(() => {
        this.logout();
        this.loginError = 'Your session has expired. Please sign in again.';
      });
  }

  private readonly usernameState = signal<string>('');
  get username(): string {
    return this.usernameState();
  }
  set username(value: string) {
    this.usernameState.set(value);
  }

  private readonly passwordState = signal<string>('');
  get password(): string {
    return this.passwordState();
  }
  set password(value: string) {
    this.passwordState.set(value);
  }

  private readonly loginErrorState = signal<string>('');
  get loginError(): string {
    return this.loginErrorState();
  }
  set loginError(value: string) {
    this.loginErrorState.set(value);
  }

  get error(): string {
    return this.messages.error;
  }
  set error(value: string) {
    this.messages.error = value;
  }
  get notice(): string {
    return this.messages.notice;
  }
  set notice(value: string) {
    this.messages.notice = value;
  }

  private readonly busyState = signal<boolean>(false);
  get busy(): boolean {
    return this.busyState();
  }
  set busy(value: boolean) {
    this.busyState.set(value);
  }

  private readonly activeTabState = signal<PortalTab>('customers');
  get activeTab(): PortalTab {
    return this.activeTabState();
  }
  set activeTab(value: PortalTab) {
    this.activeTabState.set(value);
  }

  get plans(): PlanDraft[] {
    return this.plansFeature.plans;
  }
  set plans(value: PlanDraft[]) {
    this.plansFeature.plans = value;
  }

  get organizations(): CustomerOrganization[] {
    return this.customersFeature.organizations;
  }
  set organizations(value: CustomerOrganization[]) {
    this.customersFeature.organizations = value;
  }

  get pendingInvitations(): OrganizationInvitation[] {
    return this.onboardingFeature.pendingInvitations;
  }
  set pendingInvitations(value: OrganizationInvitation[]) {
    this.onboardingFeature.pendingInvitations = value;
  }

  get agents(): SupportAgent[] {
    return this.supportState.agents;
  }
  set agents(value: SupportAgent[]) {
    this.supportState.agents = value;
  }

  get cases(): SupportCase[] {
    return this.supportState.cases;
  }
  set cases(value: SupportCase[]) {
    this.supportState.cases = value;
  }

  get selectedCase(): SupportCase | null {
    return this.supportState.selectedCase;
  }
  set selectedCase(value: SupportCase | null) {
    this.supportState.selectedCase = value;
  }

  get caseMessages(): SupportMessage[] {
    return this.supportState.caseMessages;
  }
  set caseMessages(value: SupportMessage[]) {
    this.supportState.caseMessages = value;
  }

  get caseNotes(): SupportNote[] {
    return this.supportState.caseNotes;
  }
  set caseNotes(value: SupportNote[]) {
    this.supportState.caseNotes = value;
  }

  get messageBody(): string {
    return this.supportState.messageBody;
  }
  set messageBody(value: string) {
    this.supportState.messageBody = value;
  }

  get noteBody(): string {
    return this.supportState.noteBody;
  }
  set noteBody(value: string) {
    this.supportState.noteBody = value;
  }

  get sendingMessage(): boolean {
    return this.supportState.sendingMessage;
  }
  set sendingMessage(value: boolean) {
    this.supportState.sendingMessage = value;
  }

  get sendingNote(): boolean {
    return this.supportState.sendingNote;
  }
  set sendingNote(value: boolean) {
    this.supportState.sendingNote = value;
  }

  get creatingCase(): boolean {
    return this.supportState.creatingCase;
  }
  set creatingCase(value: boolean) {
    this.supportState.creatingCase = value;
  }

  get newCase(): {
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  } {
    return this.supportState.newCase;
  }
  set newCase(value: {
    organization_id: number;
    subject: string;
    description: string;
    priority: string;
  }) {
    this.supportState.newCase = value;
  }

  get newOrganization(): { name: string; slug: string; plan_code: string; admin_email: string } {
    return this.onboardingFeature.newOrganization;
  }
  set newOrganization(value: {
    name: string;
    slug: string;
    plan_code: string;
    admin_email: string;
  }) {
    this.onboardingFeature.newOrganization = value;
  }

  get onboarding(): boolean {
    return this.onboardingFeature.onboarding;
  }
  set onboarding(value: boolean) {
    this.onboardingFeature.onboarding = value;
  }

  get invitationActionID(): number | null {
    return this.onboardingFeature.invitationActionID;
  }
  set invitationActionID(value: number | null) {
    this.onboardingFeature.invitationActionID = value;
  }

  private readonly authenticatedState = signal(!!sessionStorage.getItem(this.tokenKey));
  get authenticated(): boolean {
    return this.authenticatedState();
  }

  initialize(): void {
    this.authenticatedState.set(!!sessionStorage.getItem(this.tokenKey));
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
          this.authenticatedState.set(true);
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
    this.authenticatedState.set(false);
    sessionStorage.removeItem('operations_onboarding_request');
    this.plans = [];
    this.organizations = [];
    this.pendingInvitations = [];
    this.agents = [];
    this.cases = [];
    this.selectedCase = null;
    this.caseMessages = [];
    this.caseNotes = [];
    this.messageBody = '';
    this.noteBody = '';
    this.newCase = { organization_id: 0, subject: '', description: '', priority: 'normal' };
    this.newOrganization = { name: '', slug: '', plan_code: 'basic', admin_email: '' };
    this.activeTab = 'customers';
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
    this.plansFeature.savePlan(plan);
  }

  saveSubscription(organization: CustomerOrganization): void {
    this.customersFeature.saveSubscription(organization);
  }

  onboardOrganization(): void {
    this.onboardingFeature.onboardOrganization();
  }

  resendOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.onboardingFeature.resendOrganizationInvitation(invitation);
  }

  revokeOrganizationInvitation(invitation: OrganizationInvitation): void {
    this.onboardingFeature.revokeOrganizationInvitation(invitation);
  }

  createCase(): void {
    this.supportState.createCase();
  }

  openCase(supportCase: SupportCase): void {
    this.supportState.openCase(supportCase);
  }

  changeCaseStatus(supportCase: SupportCase, status: string): void {
    this.supportState.changeCaseStatus(supportCase, status);
  }

  assignCase(supportCase: SupportCase, assignedTo: number | string | null): void {
    this.supportState.assignCase(supportCase, assignedTo);
  }

  addMessage(): void {
    this.supportState.addMessage();
  }

  addNote(): void {
    this.supportState.addNote();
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

  loadPlans(): void {
    this.plansFeature.loadPlans();
  }

  loadOrganizations(): void {
    this.customersFeature.loadOrganizations();
  }

  loadPendingInvitations(): void {
    this.onboardingFeature.loadPendingInvitations();
  }

  loadCases(): void {
    this.supportState.loadCases();
  }

  loadSupportAgents(): void {
    this.supportState.loadSupportAgents();
  }
}
