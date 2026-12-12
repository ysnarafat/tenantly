import { provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { OperationsApp } from './operations-app';
import { operationsAuthInterceptor } from './operations-auth.interceptor';
import { environment } from '../environments/environment';

describe('operations session expiration', () => {
  let http: HttpTestingController;
  beforeEach(() => {
    sessionStorage.setItem('tenantly_ops_token', 'old-token');
    TestBed.configureTestingModule({
      imports: [OperationsApp],
      providers: [
        provideHttpClient(withInterceptors([operationsAuthInterceptor])),
        provideHttpClientTesting(),
      ],
    });
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => {
    http.verify();
    sessionStorage.removeItem('tenantly_ops_token');
  });

  it('returns to staff sign-in and clears portal data on an unauthorized response', () => {
    const fixture = TestBed.createComponent(OperationsApp);
    fixture.detectChanges();
    const request = http.expectOne(`${environment.apiUrl}/ops/plans`);
    expect(request.request.headers.get('Authorization')).toBe('Bearer old-token');
    request.flush(
      { error: 'Invalid or expired token' },
      { status: 401, statusText: 'Unauthorized' }
    );
    http
      .match(() => true)
      .forEach((pending) => pending.flush({}, { status: 401, statusText: 'Unauthorized' }));
    fixture.detectChanges();
    expect(sessionStorage.getItem('tenantly_ops_token')).toBeNull();
    expect(fixture.nativeElement.querySelector('.login-card')).not.toBeNull();
    expect(fixture.nativeElement.textContent).toContain('Your session has expired');
    expect(fixture.componentInstance.vm.plans).toEqual([]);
  });

  it('does not sign out a newer session when an old request fails', () => {
    const fixture = TestBed.createComponent(OperationsApp);
    fixture.detectChanges();
    const request = http.expectOne(`${environment.apiUrl}/ops/plans`);
    sessionStorage.setItem('tenantly_ops_token', 'new-token');
    request.flush({}, { status: 401, statusText: 'Unauthorized' });
    http
      .match(() => true)
      .forEach((pending) => pending.flush({}, { status: 401, statusText: 'Unauthorized' }));
    expect(sessionStorage.getItem('tenantly_ops_token')).toBe('new-token');
  });

  it('does not end the session for a normal forbidden response', () => {
    const fixture = TestBed.createComponent(OperationsApp);
    fixture.detectChanges();
    http
      .expectOne(`${environment.apiUrl}/ops/plans`)
      .flush({}, { status: 403, statusText: 'Forbidden' });
    http
      .match(() => true)
      .forEach((pending) => pending.flush({}, { status: 403, statusText: 'Forbidden' }));
    expect(sessionStorage.getItem('tenantly_ops_token')).toBe('old-token');
  });
});
