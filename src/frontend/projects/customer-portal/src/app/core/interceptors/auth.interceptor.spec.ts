import { TestBed, fakeAsync, tick } from '@angular/core/testing';
import { HttpClient, provideHttpClient, withInterceptors } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { MockStore, provideMockStore } from '@ngrx/store/testing';
import { provideMockActions } from '@ngrx/effects/testing';
import { Action } from '@ngrx/store';
import { Router } from '@angular/router';
import { Subject } from 'rxjs';
import { authInterceptor } from './auth.interceptor';
import { AuthService, AUTH_REFRESH_TIMEOUT_MS, LoginResponse } from '../services/auth.service';
import * as AuthSelectors from '../../store/auth/auth.selectors';
import * as AuthActions from '../../store/auth/auth.actions';

describe('Session refresh request completion', () => {
  let actions: Subject<Action>;
  let auth: jasmine.SpyObj<AuthService>;
  let http: HttpTestingController;
  let client: HttpClient;
  let dispatch: jasmine.Spy;
  const response: LoginResponse = {
    token: 'new-token',
    expires_at: '2099-01-01T00:00:00Z',
    user: {
      id: 1,
      username: 'admin',
      email: 'admin@example.com',
      role: 'Admin',
      active: true,
      created_at: '',
      updated_at: '',
    },
  };

  beforeEach(() => {
    actions = new Subject<Action>();
    auth = jasmine.createSpyObj<AuthService>('AuthService', ['refreshToken', 'logout']);
    TestBed.configureTestingModule({
      providers: [
        provideHttpClient(withInterceptors([authInterceptor])),
        provideHttpClientTesting(),
        provideMockStore({
          selectors: [
            { selector: AuthSelectors.selectToken, value: 'old-token' },
            { selector: AuthSelectors.selectIsTokenExpired, value: true },
          ],
        }),
        provideMockActions(() => actions),
        { provide: AuthService, useValue: auth },
        { provide: Router, useValue: { navigate: jasmine.createSpy().and.resolveTo(true) } },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    client = TestBed.inject(HttpClient);
    dispatch = spyOn(TestBed.inject(MockStore), 'dispatch');
  });
  afterEach(() => {
    actions.complete();
    http.verify();
  });

  it('fails all waiting requests when the shared refresh fails', () => {
    const errors = jasmine.createSpy('errors');
    client.get('/files/one').subscribe({ error: errors });
    client.get('/files/two').subscribe({ error: errors });
    expect(auth.refreshToken).toHaveBeenCalledTimes(1);
    actions.next(
      AuthActions.refreshTokenFailure({ error: { status: 401, message: 'Expired session' } })
    );
    expect(errors).toHaveBeenCalledTimes(2);
    expect(dispatch).toHaveBeenCalledWith(AuthActions.logoutSuccess());
    http.expectNone('/files/one');
    http.expectNone('/files/two');
  });

  it('times out an unresponsive refresh and allows another attempt', fakeAsync(() => {
    const errors = jasmine.createSpy('errors');
    client.get('/files/one').subscribe({ error: errors });
    tick(AUTH_REFRESH_TIMEOUT_MS + 1);
    expect(errors).toHaveBeenCalledTimes(1);
    expect(dispatch).toHaveBeenCalledWith(AuthActions.logoutSuccess());
    client.get('/files/two').subscribe({ error: errors });
    expect(auth.refreshToken).toHaveBeenCalledTimes(2);
    actions.next(
      AuthActions.refreshTokenFailure({ error: { status: 401, message: 'Expired session' } })
    );
    expect(errors).toHaveBeenCalledTimes(2);
  }));

  it('receives a synchronous refresh result even when the token value is the same', () => {
    auth.refreshToken.and.callFake(() =>
      actions.next(
        AuthActions.refreshTokenSuccess({ response: { ...response, token: 'old-token' } })
      )
    );
    client.get('/files/one').subscribe();
    const request = http.expectOne('/files/one');
    expect(request.request.headers.get('Authorization')).toBe('Bearer old-token');
    request.flush({});
  });

  it('preserves an upload identifier and keeps the session after a retried request fails', () => {
    const errors = jasmine.createSpy('errors');
    client
      .post('/files/upload', {}, { headers: { 'Idempotency-Key': 'upload-123' } })
      .subscribe({ error: errors });
    actions.next(AuthActions.refreshTokenSuccess({ response }));
    const request = http.expectOne('/files/upload');
    expect(request.request.headers.get('Authorization')).toBe('Bearer new-token');
    expect(request.request.headers.get('Idempotency-Key')).toBe('upload-123');
    request.flush({ error: 'Filename conflict' }, { status: 409, statusText: 'Conflict' });
    expect(errors).toHaveBeenCalledTimes(1);
    expect(auth.logout).not.toHaveBeenCalled();
  });
});
