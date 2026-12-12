import { PublicHeader } from '../../../shared/public-layout/public-header';
import { PublicFooter } from '../../../shared/public-layout/public-footer';
import { Component, inject, OnInit, signal } from '@angular/core';

import {
  ReactiveFormsModule,
  FormsModule,
  FormBuilder,
  FormGroup,
  Validators,
} from '@angular/forms';
import { MatCardModule } from '@angular/material/card';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatMenuModule } from '@angular/material/menu';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { TranslateModule } from '@ngx-translate/core';
import { RouterLink } from '@angular/router';
import { AuthService, LoginRequest } from '../../../core/services/auth.service';
import { setRememberMe } from '../../../shared/utils/auth-storage.utils';
import { LanguageService } from '../../../core/services/language.service';
import { ThemeService } from '../../../core/services/theme.service';

@Component({
  selector: 'app-login',
  standalone: true,
  imports: [
    PublicHeader,
    PublicFooter,
    ReactiveFormsModule,
    FormsModule,
    MatCardModule,
    MatFormFieldModule,
    MatInputModule,
    MatButtonModule,
    MatIconModule,
    MatMenuModule,
    MatProgressSpinnerModule,
    TranslateModule,
    RouterLink,
  ],
  templateUrl: './login.html',
  styleUrls: ['./login.scss'],
})
export class Login implements OnInit {
  readonly languageService = inject(LanguageService);
  readonly themeService = inject(ThemeService);
  readonly currentYear = new Date().getFullYear();
  private fb = inject(FormBuilder);
  private authService = inject(AuthService);

  loginForm: FormGroup;
  loading = signal(false);
  error = signal<unknown>(null);
  showPassword = false;
  // Defaults checked: previously every login persisted via localStorage
  // regardless of this checkbox (it was never wired up), so defaulting to
  // checked keeps that behavior for anyone who doesn't touch it.
  rememberMe = true;

  constructor() {
    this.loginForm = this.fb.group({
      username: ['', Validators.required],
      password: ['', Validators.required],
    });

    // Subscribe to auth state and update signals
    this.authService.loading$
      .pipe(takeUntilDestroyed())
      .subscribe((loading) => this.loading.set(loading));

    this.authService.error$.pipe(takeUntilDestroyed()).subscribe((error) => this.error.set(error));

    this.loginForm.valueChanges.pipe(takeUntilDestroyed()).subscribe(() => {
      if (this.error()) this.authService.clearError();
    });
  }

  ngOnInit() {
    // Clear any previous errors when component initializes
    this.authService.clearError();
  }

  onSubmit() {
    if (this.loading()) return;
    if (this.loginForm.invalid) {
      this.loginForm.markAllAsTouched();
      return;
    }
    const loginRequest: LoginRequest = {
      username: this.loginForm.value.username,
      password: this.loginForm.value.password,
    };

    // Set before dispatching: the login effect writes tokens synchronously
    // once the HTTP response arrives, so the flag must already be in
    // place by then to land in the right storage.
    setRememberMe(this.rememberMe);

    // Dispatch login action through AuthService (which uses NgRx)
    this.authService.login(loginRequest);
  }

  errorKey(): string {
    const status = (this.error() as { status?: number })?.status;
    if (status === 401) return 'LOGIN.ERROR_CREDENTIALS';
    if (status === 429) return 'LOGIN.ERROR_RATE_LIMIT';
    return 'LOGIN.ERROR_UNAVAILABLE';
  }
}
