import { Component, OnInit, inject, signal } from '@angular/core';
import {
  AbstractControl,
  FormBuilder,
  ReactiveFormsModule,
  ValidationErrors,
  Validators,
} from '@angular/forms';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { TranslateModule } from '@ngx-translate/core';
import { PasswordRecoveryService } from './password-recovery.service';

@Component({
  selector: 'app-password-recovery',
  standalone: true,
  imports: [ReactiveFormsModule, RouterLink, TranslateModule],
  templateUrl: './password-recovery.html',
  styleUrl: '../invitation-activation/invitation-activation.scss',
})
export class PasswordRecovery implements OnInit {
  private readonly route = inject(ActivatedRoute);
  private readonly recovery = inject(PasswordRecoveryService);
  private readonly fb = inject(FormBuilder);
  readonly resetting = this.route.snapshot.data['resetting'] === true;
  readonly submitting = signal(false);
  readonly done = signal(false);
  readonly error = signal('');
  readonly showPassword = signal(false);
  private token = '';
  readonly requestForm = this.fb.nonNullable.group({
    email: ['', [Validators.required, Validators.email]],
  });
  readonly resetForm = this.fb.nonNullable.group(
    {
      password: [
        '',
        [
          Validators.required,
          Validators.minLength(8),
          Validators.maxLength(72),
          Validators.pattern(
            /^(?=.*[a-z])(?=.*[A-Z])(?=.*\d)(?=.*[!@#$%^&*()_+\-=[\]{};':"\\|,.<>/?]).{8,72}$/
          ),
        ],
      ],
      confirmPassword: ['', Validators.required],
    },
    {
      validators: (control: AbstractControl): ValidationErrors | null =>
        control.get('password')?.value === control.get('confirmPassword')?.value
          ? null
          : { passwordMismatch: true },
    }
  );

  ngOnInit(): void {
    if (!this.resetting) return;
    this.token = this.route.snapshot.queryParamMap.get('token') ?? '';
    if (!this.token) this.error.set('RECOVERY.ERRORS.INVALID_LINK');
    const url = new URL(window.location.href);
    url.searchParams.delete('token');
    window.history.replaceState(
      window.history.state,
      '',
      `${url.pathname}${url.search}${url.hash}`
    );
  }

  submit(): void {
    if (this.submitting() || this.done()) return;
    const form = this.resetting ? this.resetForm : this.requestForm;
    if (form.invalid || (this.resetting && !this.token)) {
      form.markAllAsTouched();
      return;
    }
    this.submitting.set(true);
    this.error.set('');
    const request = this.resetting
      ? this.recovery.confirm(this.token, this.resetForm.controls.password.value)
      : this.recovery.request(this.requestForm.controls.email.value.trim());
    request.subscribe({
      next: () => {
        this.done.set(true);
        this.submitting.set(false);
        this.resetForm.reset();
      },
      error: (error: { status: number }) => {
        this.submitting.set(false);
        this.error.set(
          error.status === 429
            ? 'RECOVERY.ERRORS.RATE_LIMIT'
            : this.resetting && error.status === 400
              ? 'RECOVERY.ERRORS.INVALID_LINK'
              : 'RECOVERY.ERRORS.REQUEST'
        );
      },
    });
  }
}
