import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { ActivatedRoute, convertToParamMap, provideRouter } from '@angular/router';
import { TranslateModule } from '@ngx-translate/core';
import { environment } from '../../../../environments/environment';
import { PasswordRecovery } from './password-recovery';

describe('PasswordRecovery', () => {
  let http: HttpTestingController;
  function setup(resetting = false, token = 'one-time-token') {
    TestBed.configureTestingModule({
      imports: [PasswordRecovery, TranslateModule.forRoot()],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        provideRouter([]),
        {
          provide: ActivatedRoute,
          useValue: {
            snapshot: {
              data: { resetting },
              queryParamMap: convertToParamMap(token ? { token } : {}),
            },
          },
        },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(PasswordRecovery);
    fixture.detectChanges();
    return fixture;
  }
  afterEach(() => http.verify());

  it('validates email and submits only one request while pending', () => {
    const { componentInstance: page } = setup();
    page.requestForm.controls.email.setValue('invalid');
    page.submit();
    http.expectNone(`${environment.apiUrl}/auth/reset-password`);
    page.requestForm.controls.email.setValue('user@example.com');
    page.submit();
    page.submit();
    const request = http.expectOne(`${environment.apiUrl}/auth/reset-password`);
    expect(request.request.body).toEqual({ email: 'user@example.com' });
    request.flush({ message: 'If the email exists...' });
    expect(page.done()).toBeTrue();
    expect(page.submitting()).toBeFalse();
  });

  it('shows the same neutral success state for any accepted email', () => {
    const fixture = setup();
    fixture.componentInstance.requestForm.controls.email.setValue('unknown@example.com');
    fixture.componentInstance.submit();
    http.expectOne(`${environment.apiUrl}/auth/reset-password`).flush({ message: 'neutral' });
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('[role="status"]').textContent).toContain(
      'RECOVERY.SUCCESS.REQUEST'
    );
  });

  it('handles throttling and allows retry', () => {
    const { componentInstance: page } = setup();
    page.requestForm.controls.email.setValue('user@example.com');
    page.submit();
    http
      .expectOne(`${environment.apiUrl}/auth/reset-password`)
      .flush({}, { status: 429, statusText: 'Too Many Requests' });
    expect(page.error()).toBe('RECOVERY.ERRORS.RATE_LIMIT');
    expect(page.submitting()).toBeFalse();
    page.submit();
    http.expectOne(`${environment.apiUrl}/auth/reset-password`).flush({});
    expect(page.done()).toBeTrue();
  });

  it('blocks a reset without a token and provides a new-link action', () => {
    const fixture = setup(true, '');
    expect(fixture.componentInstance.error()).toBe('RECOVERY.ERRORS.INVALID_LINK');
    expect(fixture.nativeElement.querySelector('a[href="/forgot-password"]')).not.toBeNull();
    expect(fixture.nativeElement.querySelector('form')).toBeNull();
  });

  it('enforces the password policy and matching confirmation', () => {
    const { componentInstance: page } = setup(true);
    page.resetForm.setValue({ password: 'weak', confirmPassword: 'weak' });
    expect(page.resetForm.invalid).toBeTrue();
    page.resetForm.setValue({ password: 'ValidPass123!', confirmPassword: 'Different123!' });
    expect(page.resetForm.hasError('passwordMismatch')).toBeTrue();
    page.submit();
    http.expectNone(`${environment.apiUrl}/auth/confirm-reset-password`);
  });

  it('submits the query token and clears passwords after successful reset', () => {
    const { componentInstance: page } = setup(true, 'token+/with spaces');
    page.resetForm.setValue({ password: 'ValidPass123!', confirmPassword: 'ValidPass123!' });
    page.submit();
    const request = http.expectOne(`${environment.apiUrl}/auth/confirm-reset-password`);
    expect(request.request.body).toEqual({
      token: 'token+/with spaces',
      new_password: 'ValidPass123!',
    });
    request.flush({ message: 'Password reset' });
    expect(page.done()).toBeTrue();
    expect(page.resetForm.controls.password.value).toBe('');
  });

  it('handles an expired or already used token without exposing backend errors', () => {
    const fixture = setup(true);
    const page = fixture.componentInstance;
    page.resetForm.setValue({ password: 'ValidPass123!', confirmPassword: 'ValidPass123!' });
    page.submit();
    http
      .expectOne(`${environment.apiUrl}/auth/confirm-reset-password`)
      .flush({ error: 'internal detail' }, { status: 400, statusText: 'Bad Request' });
    fixture.detectChanges();
    expect(page.error()).toBe('RECOVERY.ERRORS.INVALID_LINK');
    expect(fixture.nativeElement.textContent).not.toContain('internal detail');
  });
});
