import { provideHttpClient } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideHttpClientTesting, HttpTestingController } from '@angular/common/http/testing';
import { OperationsApp } from './operations-app';
import { environment } from '../environments/environment';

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
});
