import { PublicHeader } from '../../../shared/public-layout/public-header';
import { PublicFooter } from '../../../shared/public-layout/public-footer';
import { Component, effect, inject, signal } from '@angular/core';
import { ActivatedRoute, RouterLink } from '@angular/router';
import { FormBuilder, ReactiveFormsModule, Validators } from '@angular/forms';
import { finalize } from 'rxjs';
import { Meta, Title } from '@angular/platform-browser';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import { LanguageService } from '../../../core/services/language.service';
import { ThemeService } from '../../../core/services/theme.service';

import { MarketingService } from '../marketing.service';

@Component({
  selector: 'app-contact',
  standalone: true,
  imports: [
    PublicHeader,
    PublicFooter,
    ReactiveFormsModule,
    RouterLink,
    MatIconModule,
    MatButtonModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    TranslateModule,
  ],
  templateUrl: './contact.html',
  styleUrls: ['./contact.scss'],
})
export class Contact {
  readonly languageService = inject(LanguageService);
  readonly themeService = inject(ThemeService);
  private readonly titleService = inject(Title);
  private readonly meta = inject(Meta);
  private readonly translate = inject(TranslateService);

  private readonly marketing = inject(MarketingService);
  private readonly query = inject(ActivatedRoute).snapshot.queryParamMap;
  private readonly fb = inject(FormBuilder);

  readonly planCodes = ['basic', 'professional', 'enterprise'] as const;
  readonly selectedPlan = this.planCodes.find((plan) => plan === this.query.get('plan')) ?? '';
  readonly intent = this.query.get('intent') === 'pricing' ? 'pricing' : 'demo';
  readonly inquiryForm = this.fb.group({
    name: this.fb.nonNullable.control('', [Validators.required, Validators.maxLength(120)]),
    phone: this.fb.nonNullable.control('', [Validators.required, Validators.maxLength(40)]),
    topic: this.fb.nonNullable.control('pricing', Validators.required),
    message: this.fb.nonNullable.control('', [Validators.required, Validators.maxLength(2000)]),
    email: this.fb.nonNullable.control('', [
      Validators.required,
      Validators.email,
      Validators.maxLength(254),
    ]),
    units: this.fb.control<number | null>(null, [
      Validators.required,
      Validators.min(1),
      Validators.max(1000000),
      Validators.pattern(/^\d+$/),
    ]),
    plan: this.fb.nonNullable.control<(typeof this.planCodes)[number] | ''>(this.selectedPlan),
  });
  readonly sending = signal(false);
  readonly submission = signal<'received' | 'error' | null>(null);

  readonly contactEmail = 'hello@tenantly.com';
  readonly currentYear = new Date().getFullYear();
  emailCopied = signal(false);

  constructor() {
    effect(() => {
      this.languageService.currentLang();
      this.translate
        .get(['CONTACT_PAGE.SEO.TITLE', 'CONTACT_PAGE.SEO.DESCRIPTION'])
        .subscribe((t) => {
          this.titleService.setTitle(t['CONTACT_PAGE.SEO.TITLE']);
          this.meta.updateTag({ name: 'description', content: t['CONTACT_PAGE.SEO.DESCRIPTION'] });
        });
    });
  }

  submit(): void {
    this.inquiryForm.markAllAsTouched();
    const { email, units, plan, name, phone, topic, message } = this.inquiryForm.getRawValue();
    if (
      this.inquiryForm.invalid ||
      units === null ||
      this.sending() ||
      this.submission() === 'received'
    ) {
      return;
    }

    this.submission.set(null);
    this.sending.set(true);
    this.marketing
      .submitInquiry(email, units, this.intent, plan, { name, phone, topic, message })
      .pipe(finalize(() => this.sending.set(false)))
      .subscribe({
        next: () => this.submission.set('received'),
        error: () => this.submission.set('error'),
      });
  }

  copyEmail(): void {
    navigator.clipboard.writeText(this.contactEmail).then(() => {
      this.emailCopied.set(true);
      setTimeout(() => this.emailCopied.set(false), 2000);
    });
  }
}
