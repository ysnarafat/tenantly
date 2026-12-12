import { ComponentFixture, TestBed } from '@angular/core/testing';
import { ReactiveFormsModule } from '@angular/forms';
import { provideRouter } from '@angular/router';
import { provideTranslateService } from '@ngx-translate/core';
import { Store } from '@ngrx/store';
import { BehaviorSubject } from 'rxjs';
import { Login } from './login';
import { AuthService } from '../../../core/services/auth.service';

describe('Login Component', () => {
  let component: Login;
  let fixture: ComponentFixture<Login>;
  let authService: AuthService;

  let loadingSubject: BehaviorSubject<boolean>;
  let errorSubject: BehaviorSubject<unknown>;

  beforeEach(async () => {
    loadingSubject = new BehaviorSubject<boolean>(false);
    errorSubject = new BehaviorSubject<unknown>(null);

    const authServiceSpy = jasmine.createSpyObj('AuthService', ['login', 'clearError']);
    authServiceSpy.loading$ = loadingSubject.asObservable();
    authServiceSpy.error$ = errorSubject.asObservable();

    const storeSpy = jasmine.createSpyObj('Store', ['select', 'dispatch']);

    await TestBed.configureTestingModule({
      imports: [Login, ReactiveFormsModule],
      providers: [
        provideRouter([]),
        provideTranslateService(),
        { provide: AuthService, useValue: authServiceSpy },
        { provide: Store, useValue: storeSpy },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(Login);
    component = fixture.componentInstance;
    authService = TestBed.inject(AuthService);

    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should initialize form with empty values', () => {
    expect(component.loginForm.get('username')?.value).toBe('');
    expect(component.loginForm.get('password')?.value).toBe('');
  });

  it('should clear errors on initialization', () => {
    expect(authService.clearError).toHaveBeenCalled();
  });

  it('should call authService.login when form is valid and submitted', () => {
    component.loginForm.patchValue({
      username: 'testuser',
      password: 'testpass',
    });

    component.onSubmit();

    expect(authService.login).toHaveBeenCalledWith({
      username: 'testuser',
      password: 'testpass',
    });
  });

  it('should not call authService.login when form is invalid', () => {
    component.loginForm.patchValue({
      username: '',
      password: '',
    });

    component.onSubmit();

    expect(authService.login).not.toHaveBeenCalled();
  });

  it('should choose a helpful message for authentication failures', () => {
    errorSubject.next({ status: 401 });
    expect(component.errorKey()).toBe('LOGIN.ERROR_CREDENTIALS');
    errorSubject.next({ status: 429 });
    expect(component.errorKey()).toBe('LOGIN.ERROR_RATE_LIMIT');
    errorSubject.next({ status: 0 });
    expect(component.errorKey()).toBe('LOGIN.ERROR_UNAVAILABLE');
  });

  it('should have loading signal updated from authService', () => {
    loadingSubject.next(true);
    expect(component.loading()).toBe(true);

    loadingSubject.next(false);
    expect(component.loading()).toBe(false);
  });

  it('should have error signal updated from authService', () => {
    const error = 'Test error';
    errorSubject.next(error);
    expect(component.error()).toBe(error);
  });
});
