import { provideHttpClient } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { OperationsApp } from './operations-app';
import { environment } from '../environments/environment';
import { provideZonelessChangeDetection } from '@angular/core';

describe('OperationsApp support conversation', () => {
  let fixture: ComponentFixture<OperationsApp>;
  let component: OperationsApp;
  let http: HttpTestingController;

  const supportCase = {
    id: 8,
    organization_id: 3,
    organization: 'Example Organization',
    subject: 'Login issue',
    description: 'The login page does not load.',
    status: 'open',
    priority: 'normal',
    assigned_to: null as number | null,
    created_at: '2026-11-08T10:00:00Z',
    updated_at: '2026-11-08T10:00:00Z',
  };

  beforeEach(async () => {
    sessionStorage.removeItem('tenantly_ops_token');
    await TestBed.configureTestingModule({
      imports: [OperationsApp],
      providers: [provideHttpClient(), provideHttpClientTesting()],
    }).compileComponents();
    fixture = TestBed.createComponent(OperationsApp);
    component = fixture.componentInstance;
    http = TestBed.inject(HttpTestingController);
  });

  afterEach(() => {
    http.verify();
    sessionStorage.removeItem('tenantly_ops_token');
  });

  function signInForTest(): void {
    sessionStorage.setItem('tenantly_ops_token', 'staff-token');
    fixture.detectChanges();
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({ cases: [supportCase] });
    http.expectOne(`${environment.apiUrl}/ops/support/agents`).flush({ agents: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
    fixture.detectChanges();
  }

  it('signs in using the operations-only authentication endpoint', () => {
    component.vm.username = 'platform-admin';
    component.vm.password = 'secret';
    component.vm.login();

    const request = http.expectOne(`${environment.apiUrl}/ops/auth/login`);
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ username: 'platform-admin', password: 'secret' });
    request.flush({
      token: 'operations-token',
      user: { role: 'SUPER_ADMIN', email: 'ops@example.com' },
    });

    expect(sessionStorage.getItem('tenantly_ops_token')).toBe('operations-token');
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({ cases: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/agents`).flush({ agents: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
  });

  it('renders the plans feature and saves the edited price in paisa', () => {
    signInForTest();
    component.vm.plans = [
      {
        id: 1,
        code: 'basic',
        name_en: 'Basic',
        name_bn: 'বেসিক',
        description_en: '',
        description_bn: '',
        price_minor: 10000,
        currency: 'BDT',
        billing_period: 'monthly',
        max_users: 2,
        max_properties: null,
        features_en: [],
        features_bn: [],
        is_public: true,
        is_active: true,
        sort_order: 1,
        price_taka: 125,
        features_en_text: 'One\nTwo',
        features_bn_text: '',
      },
    ];
    fixture.detectChanges();
    const plansTab = fixture.nativeElement.querySelector(
      'button[aria-pressed="false"]'
    ) as HTMLButtonElement;
    plansTab.click();
    fixture.detectChanges();
    const save = fixture.nativeElement.querySelector(
      'ops-plans .plan-editor button.primary'
    ) as HTMLButtonElement;
    expect(save).not.toBeNull();
    save.click();
    const request = http.expectOne(`${environment.apiUrl}/ops/plans/basic`);
    expect(request.request.method).toBe('PUT');
    expect(request.request.body.price_minor).toBe(12500);
    expect(request.request.body.features_en).toEqual(['One', 'Two']);
    request.flush({});
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
  });

  it('renders the customer and onboarding features when selected', () => {
    signInForTest();
    component.vm.plans = [
      {
        id: 1,
        code: 'basic',
        name_en: 'Basic',
        name_bn: '',
        description_en: '',
        description_bn: '',
        price_minor: null,
        currency: 'BDT',
        billing_period: 'monthly',
        max_users: 2,
        max_properties: null,
        features_en: [],
        features_bn: [],
        is_public: true,
        is_active: true,
        sort_order: 1,
        price_taka: null,
        features_en_text: '',
        features_bn_text: '',
      },
    ];
    component.vm.selectTab('customers');
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('ops-customers')).not.toBeNull();
    component.vm.selectTab('onboarding');
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('ops-onboarding form')).not.toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Pending administrator invitations');
  });

  it('submits organization onboarding without an idempotency key', () => {
    signInForTest();
    component.vm.newOrganization = {
      name: 'New organization',
      slug: 'new-organization',
      plan_code: 'basic',
      admin_email: 'admin@example.com',
    };
    component.vm.onboardOrganization();
    const request = http.expectOne(`${environment.apiUrl}/ops/organizations/onboard`);
    expect(request.request.method).toBe('POST');
    expect(request.request.headers.has('Idempotency-Key')).toBeFalse();
    expect(request.request.body.slug).toBe('new-organization');
    request.flush({ error: 'Unavailable' }, { status: 500, statusText: 'Server Error' });
    expect(component.vm.onboarding).toBeFalse();
  });

  it('renders customer-visible messages separately from private staff notes', () => {
    signInForTest();
    component.vm.selectTab('support');
    component.vm.openCase(supportCase);
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/notes`).flush({
      notes: [
        {
          id: 1,
          author: 'Staff',
          body: 'Internal escalation',
          created_at: '2026-11-08T10:02:00Z',
        },
      ],
    });
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/messages`).flush({
      messages: [
        {
          id: 2,
          case_id: 8,
          author: 'Org Admin',
          body: 'Still blocked',
          created_at: '2026-11-08T10:03:00Z',
        },
      ],
    });
    fixture.detectChanges();

    const text = fixture.nativeElement.textContent as string;
    expect(text).toContain('Customer conversation');
    expect(text).toContain('Still blocked');
    expect(text).toContain('Internal notes');
    expect(text).toContain('Internal escalation');
    expect(component.vm.caseMessages.length).toBe(1);
    expect(component.vm.caseNotes.length).toBe(1);
  });

  it('assigns a case using the staff-only assignment endpoint', () => {
    signInForTest();
    component.vm.assignCase(supportCase, 5);
    const request = http.expectOne(`${environment.apiUrl}/ops/support/cases/8/assignment`);

    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ assigned_to: 5 });
    request.flush(null);
    expect(supportCase.assigned_to).toBe(5);
  });

  it('updates the OnPush support view when an asynchronous status change resolves', () => {
    signInForTest();
    component.vm.selectTab('support');
    component.vm.openCase(supportCase);
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/notes`).flush({ notes: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/messages`).flush({ messages: [] });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.case-row').length).toBe(1);

    component.vm.changeCaseStatus(supportCase, 'resolved');
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/status`).flush(null);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelectorAll('.case-row').length).toBe(0);
    expect(fixture.nativeElement.textContent).toContain('Support case status updated.');
    supportCase.status = 'open';
  });

  it('does not put a reply into another case when the selection changes', () => {
    signInForTest();
    component.vm.selectedCase = supportCase;
    component.vm.messageBody = 'Reply for case eight';
    component.vm.addMessage();
    component.vm.addMessage();
    const request = http.expectOne(`${environment.apiUrl}/ops/support/cases/8/messages`);
    component.vm.openCase({ ...supportCase, id: 9 });
    http.expectOne(`${environment.apiUrl}/ops/support/cases/9/notes`).flush({ notes: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases/9/messages`).flush({ messages: [] });
    component.vm.messageBody = 'Draft for case nine';
    request.flush({ id: 10, body: 'Reply for case eight' });
    expect(component.vm.caseMessages).toEqual([]);
    expect(component.vm.messageBody).toBe('Draft for case nine');
  });

  it('clears sensitive drafts on sign out', () => {
    signInForTest();
    component.vm.messageBody = 'Private reply';
    component.vm.noteBody = 'Private note';
    component.vm.newOrganization.admin_email = 'admin@example.com';
    component.vm.newCase.description = 'Private case';
    component.vm.logout();
    expect(component.vm.messageBody).toBe('');
    expect(component.vm.noteBody).toBe('');
    expect(component.vm.newOrganization.admin_email).toBe('');
    expect(component.vm.newCase.description).toBe('');
  });
});

describe('OperationsApp zoneless evaluation', () => {
  afterEach(() => sessionStorage.removeItem('tenantly_ops_token'));

  it('renders feature request errors and restores pending controls without forced detection', async () => {
    sessionStorage.setItem('tenantly_ops_token', 'staff-token');
    await TestBed.configureTestingModule({
      imports: [OperationsApp],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(OperationsApp);
    const vm = fixture.componentInstance.vm;
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({ cases: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/agents`).flush({ agents: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
    await fixture.whenStable();

    const fail = async (url: string, message: string) => {
      http
        .expectOne(`${environment.apiUrl}${url}`)
        .flush({ message }, { status: 500, statusText: 'Server Error' });
      await fixture.whenStable();
      expect(fixture.nativeElement.textContent).toContain(message);
    };
    vm.loadPlans();
    await fail('/ops/plans', 'Plans unavailable');
    vm.loadOrganizations();
    await fail('/ops/organizations', 'Customers unavailable');
    vm.loadPendingInvitations();
    await fail('/ops/invitations', 'Invitations unavailable');
    vm.loadCases();
    await fail('/ops/support/cases', 'Cases unavailable');
    vm.loadSupportAgents();
    await fail('/ops/support/agents', 'Agents unavailable');
    const plan = {
      code: 'basic',
      name_en: 'Basic',
      price_taka: null,
      features_en_text: '',
      features_bn_text: '',
    } as (typeof vm.plans)[number];
    vm.savePlan(plan);
    await fail('/ops/plans/basic', 'Plan unavailable');
    expect(plan.saving).toBeFalse();
    const organization = {
      id: 3,
      name: 'Acme',
      edit_plan_code: 'basic',
      edit_status: 'active',
      edit_renews_at: '',
    } as (typeof vm.organizations)[number];
    vm.saveSubscription(organization);
    await fail('/ops/organizations/3/subscription', 'Subscription unavailable');
    expect(organization.saving).toBeFalse();
    vm.onboardOrganization();
    await fail('/ops/organizations/onboard', 'Onboarding unavailable');
    expect(vm.onboarding).toBeFalse();

    const invitation = { id: 4, email: 'a@example.com' } as (typeof vm.pendingInvitations)[number];
    vm.resendOrganizationInvitation(invitation);
    await fail('/ops/invitations/4/resend', 'Resend unavailable');
    expect(vm.invitationActionID).toBeNull();
    vm.revokeOrganizationInvitation(invitation);
    await fail('/ops/invitations/4', 'Revoke unavailable');
    expect(vm.invitationActionID).toBeNull();

    vm.newCase.organization_id = 3;
    vm.createCase();
    await fail('/ops/support/cases', 'Case creation unavailable');
    expect(vm.creatingCase).toBeFalse();
    const supportCase = { id: 8, status: 'open', assigned_to: null } as (typeof vm.cases)[number];
    vm.openCase(supportCase);
    await fail('/ops/support/cases/8/notes', 'Notes unavailable');
    await fail('/ops/support/cases/8/messages', 'Messages unavailable');
    vm.messageBody = 'Draft';
    vm.addMessage();
    await fail('/ops/support/cases/8/messages', 'Reply unavailable');
    expect(vm.sendingMessage).toBeFalse();
    expect(vm.messageBody).toBe('Draft');
    vm.noteBody = 'Private draft';
    vm.addNote();
    await fail('/ops/support/cases/8/notes', 'Note unavailable');
    expect(vm.sendingNote).toBeFalse();
    expect(vm.noteBody).toBe('Private draft');
    vm.changeCaseStatus(supportCase, 'resolved');
    await fail('/ops/support/cases/8/status', 'Status unavailable');
    vm.assignCase(supportCase, 2);
    await fail('/ops/support/cases/8/assignment', 'Assignment unavailable');
    http.verify();
  });

  it('renders an asynchronous sign-in error without forcing change detection', async () => {
    sessionStorage.removeItem('tenantly_ops_token');
    await TestBed.configureTestingModule({
      imports: [OperationsApp],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(OperationsApp);
    await fixture.whenStable();
    const http = TestBed.inject(HttpTestingController);
    const form = fixture.nativeElement.querySelector('form') as HTMLFormElement;
    form.dispatchEvent(new Event('submit', { bubbles: true, cancelable: true }));
    http
      .expectOne(`${environment.apiUrl}/ops/auth/login`)
      .flush({ error: 'Invalid credentials' }, { status: 400, statusText: 'Bad Request' });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Invalid credentials');
    http.verify();
  });

  it('renders asynchronous plans, customers, onboarding and support updates', async () => {
    sessionStorage.setItem('tenantly_ops_token', 'staff-token');
    await TestBed.configureTestingModule({
      imports: [OperationsApp],
      providers: [
        provideZonelessChangeDetection(),
        provideHttpClient(),
        provideHttpClientTesting(),
      ],
    }).compileComponents();
    const fixture = TestBed.createComponent(OperationsApp);
    const http = TestBed.inject(HttpTestingController);
    await fixture.whenStable();
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({
      plans: [
        {
          id: 1,
          code: 'basic',
          name_en: 'Basic',
          name_bn: '',
          description_en: '',
          description_bn: '',
          price_minor: null,
          currency: 'BDT',
          billing_period: 'monthly',
          max_users: 2,
          max_properties: null,
          features_en: [],
          features_bn: [],
          is_public: true,
          is_active: true,
          sort_order: 1,
        },
      ],
    });
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({
      organizations: [
        {
          id: 3,
          name: 'Acme',
          slug: 'acme',
          subscription_tier: 'basic',
          subscription_plan_code: 'basic',
          subscription_status: 'active',
          max_users: 2,
          active: true,
          contact_name: '',
          contact_email: '',
        },
      ],
    });
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({
      cases: [
        {
          id: 8,
          organization_id: 3,
          organization: 'Acme',
          subject: 'Help needed',
          description: 'Details',
          status: 'open',
          priority: 'normal',
          assigned_to: null,
          created_at: '2026-01-01',
          updated_at: '2026-01-01',
        },
      ],
    });
    http.expectOne(`${environment.apiUrl}/ops/support/agents`).flush({ agents: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Acme');
    fixture.componentInstance.vm.saveSubscription(fixture.componentInstance.vm.organizations[0]);
    http.expectOne(`${environment.apiUrl}/ops/organizations/3/subscription`).flush({});
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Subscription updated for Acme.');

    fixture.componentInstance.vm.selectTab('plans');
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Basic');
    fixture.componentInstance.vm.savePlan(fixture.componentInstance.vm.plans[0]);
    http.expectOne(`${environment.apiUrl}/ops/plans/basic`).flush({});
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Basic plan saved.');

    fixture.componentInstance.vm.selectTab('onboarding');
    http.expectOne(`${environment.apiUrl}/ops/plans`).flush({ plans: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({
      invitations: [
        {
          id: 5,
          email: 'admin@example.com',
          organization_name: 'Acme',
          expires_at: '2026-12-30',
          email_delivery_status: 'sent',
        },
      ],
    });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('admin@example.com');
    const invitation = fixture.componentInstance.vm.pendingInvitations[0];
    fixture.componentInstance.vm.resendOrganizationInvitation(invitation);
    http.expectOne(`${environment.apiUrl}/ops/invitations/5/resend`).flush({
      ...invitation,
      email_delivery_status: 'sent',
    });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain(
      'Activation email sent to admin@example.com.'
    );
    fixture.componentInstance.vm.revokeOrganizationInvitation(invitation);
    http.expectOne(`${environment.apiUrl}/ops/invitations/5`).flush(null);
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain(
      'Invitation for admin@example.com revoked.'
    );
    fixture.componentInstance.vm.onboardOrganization();
    http.expectOne(`${environment.apiUrl}/ops/organizations/onboard`).flush({
      organization: { name: 'New Acme' },
      invitation: { email: 'admin@example.com', email_delivery_status: 'sent' },
    });
    http.expectOne(`${environment.apiUrl}/ops/organizations`).flush({ organizations: [] });
    http.expectOne(`${environment.apiUrl}/ops/invitations`).flush({ invitations: [] });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('New Acme created; activation email sent');

    fixture.componentInstance.vm.selectTab('support');
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Help needed');
    fixture.componentInstance.vm.openCase(fixture.componentInstance.vm.cases[0]);
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/notes`).flush({ notes: [] });
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/messages`).flush({
      messages: [
        {
          id: 1,
          author: 'Customer',
          body: 'Please help',
          created_at: '2026-01-01',
        },
      ],
    });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Please help');
    fixture.componentInstance.vm.messageBody = 'We can help';
    fixture.componentInstance.vm.addMessage();
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/messages`).flush({
      id: 2,
      author: 'Staff',
      body: 'We can help',
      created_at: '2026-01-01',
    });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('We can help');
    fixture.componentInstance.vm.noteBody = 'Staff note';
    fixture.componentInstance.vm.addNote();
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/notes`).flush({
      id: 3,
      author: 'Staff',
      body: 'Staff note',
      created_at: '2026-01-01',
    });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Staff note');
    const activeCase = fixture.componentInstance.vm.selectedCase!;
    fixture.componentInstance.vm.assignCase(activeCase, 2);
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/assignment`).flush(null);
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Support case assignment updated.');
    fixture.componentInstance.vm.changeCaseStatus(activeCase, 'resolved');
    http.expectOne(`${environment.apiUrl}/ops/support/cases/8/status`).flush(null);
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Support case status updated.');
    fixture.componentInstance.vm.newCase = {
      organization_id: 3,
      subject: 'New case',
      description: 'Details',
      priority: 'normal',
    };
    fixture.componentInstance.vm.createCase();
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({});
    http.expectOne(`${environment.apiUrl}/ops/support/cases`).flush({ cases: [] });
    await fixture.whenStable();
    expect(fixture.nativeElement.textContent).toContain('Support case added.');
    http.verify();
  });
});
