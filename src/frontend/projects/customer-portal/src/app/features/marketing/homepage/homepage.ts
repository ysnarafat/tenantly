import { PublicHeader } from '../../../shared/public-layout/public-header';
import { PublicFooter } from '../../../shared/public-layout/public-footer';
import {
  AfterViewInit,
  Component,
  DestroyRef,
  HostListener,
  OnDestroy,
  effect,
  inject,
  signal,
} from '@angular/core';
import { RouterLink } from '@angular/router';
import { Meta, Title } from '@angular/platform-browser';
import { MatIconModule } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';
import { MatMenuModule } from '@angular/material/menu';
import { MatExpansionModule } from '@angular/material/expansion';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import { LanguageService } from '../../../core/services/language.service';
import { ThemeService } from '../../../core/services/theme.service';
import { PlanService } from '../../../core/services/plan.service';
import { PublicPlan } from '../../../core/models/plan.model';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';

import { MarketingService } from '../marketing.service';

interface Feature {
  key: string;
  icon: string;
}

const FEATURES: Feature[] = [
  { key: 'PARTIAL', icon: 'payments' },
  { key: 'REMINDERS', icon: 'notifications_active' },
  { key: 'PORTFOLIO', icon: 'corporate_fare' },
  { key: 'ROLES', icon: 'group' },
  { key: 'REPORTS', icon: 'analytics' },
];

const FAQ_KEYS = ['Q1', 'Q2', 'Q4', 'Q9'];

interface Testimonial {
  quoteKey: string;
  nameKey: string;
  propertyKey: string;
}

const TESTIMONIALS: Testimonial[] = [
  {
    quoteKey: 'HOMEPAGE.TESTIMONIALS.T1_QUOTE',
    nameKey: 'HOMEPAGE.TESTIMONIALS.T1_NAME',
    propertyKey: 'HOMEPAGE.TESTIMONIALS.T1_PROPERTY',
  },
  {
    quoteKey: 'HOMEPAGE.TESTIMONIALS.T2_QUOTE',
    nameKey: 'HOMEPAGE.TESTIMONIALS.T2_NAME',
    propertyKey: 'HOMEPAGE.TESTIMONIALS.T2_PROPERTY',
  },
];

@Component({
  selector: 'app-homepage',
  standalone: true,
  imports: [
    PublicHeader,
    PublicFooter,
    RouterLink,
    MatIconModule,
    MatButtonModule,
    MatMenuModule,
    MatExpansionModule,
    TranslateModule,
  ],
  templateUrl: './homepage.html',
  styleUrls: ['./homepage.scss'],
})
export class Homepage implements AfterViewInit, OnDestroy {
  public languageService = inject(LanguageService);
  public themeService = inject(ThemeService);
  private title = inject(Title);
  private meta = inject(Meta);
  private translate = inject(TranslateService);
  private planService = inject(PlanService);
  private destroyRef = inject(DestroyRef);

  private readonly marketing = inject(MarketingService);
  readonly currentYear = new Date().getFullYear();
  readonly features = FEATURES;
  readonly workflow = [{ icon: 'apartment' }, { icon: 'payments' }, { icon: 'receipt_long' }];
  readonly faqKeys = FAQ_KEYS;
  readonly testimonials = TESTIMONIALS;

  openFaq = signal<string | null>(null);
  readonly heroView = signal<'paper' | 'tenantly'>('tenantly');
  readonly showBackToTop = signal(false);
  plans = signal<PublicPlan[]>([]);
  pricingLoading = signal(true);
  pricingError = signal(false);

  private canonicalLink?: HTMLLinkElement;

  constructor() {
    this.marketing.record('homepage_visit');
    // Keep the tab title/description in step with the active language —
    // the static <title>/<meta description> in index.html (read by
    // non-JS crawlers and link-preview bots) stay English-only.
    //
    // Uses translate.get() rather than .instant(): the translation JSON is
    // fetched over HTTP and the app initializer doesn't wait on that load, so
    // right after bootstrap the catalog may not be loaded yet — .instant()
    // would return the raw key in that window and (since nothing else
    // re-triggers it) never correct itself. get() waits for the load if
    // needed, and (since it reads whatever language .use() last set) still
    // reflects the right language because currentLang() only changes after
    // LanguageService already called .use() for it.
    effect(() => {
      this.languageService.currentLang();
      this.translate
        .get(['HOMEPAGE.SEO.TITLE', 'HOMEPAGE.SEO.DESCRIPTION'])
        .subscribe((translations) => {
          this.title.setTitle(translations['HOMEPAGE.SEO.TITLE']);
          this.meta.updateTag({
            name: 'description',
            content: translations['HOMEPAGE.SEO.DESCRIPTION'],
          });
        });
    });
    this.planService
      .getPublicPlans()
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: ({ plans }) => {
          this.plans.set(plans);
          this.pricingLoading.set(false);
        },
        error: () => {
          this.pricingError.set(true);
          this.pricingLoading.set(false);
        },
      });
    this.setCanonicalLink();
  }

  ngAfterViewInit(): void {
    this.updateBackToTop();
  }

  @HostListener('window:scroll')
  @HostListener('window:resize')
  updateBackToTop(): void {
    const hero = document.querySelector('.hp-hero');
    this.showBackToTop.set(!!hero && hero.getBoundingClientRect().bottom <= 0);
  }

  backToTop(): void {
    document.querySelector<HTMLElement>('.hp-hero-title')?.focus({ preventScroll: true });
    window.scrollTo({
      top: 0,
      behavior: window.matchMedia('(prefers-reduced-motion: reduce)').matches
        ? 'instant'
        : 'smooth',
    });
  }

  ngOnDestroy(): void {
    this.canonicalLink?.remove();
  }

  scrollTo(id: string, event: Event): void {
    event.preventDefault();
    document.getElementById(id)?.scrollIntoView({ behavior: 'smooth' });
  }

  toggleFaq(key: string): void {
    this.openFaq.update((current) => (current === key ? null : key));
  }

  entryNumber(index: number): string {
    return String(index + 1).padStart(2, '0');
  }

  planName(plan: PublicPlan): string {
    return this.languageService.currentLang() === 'bn' ? plan.name_bn : plan.name_en;
  }

  planDescription(plan: PublicPlan): string {
    return this.languageService.currentLang() === 'bn' ? plan.description_bn : plan.description_en;
  }

  planFeatures(plan: PublicPlan): string[] {
    return this.languageService.currentLang() === 'bn' ? plan.features_bn : plan.features_en;
  }

  planPrice(plan: PublicPlan): string {
    if (plan.price_minor === null) {
      return '';
    }
    return new Intl.NumberFormat(this.languageService.currentLang() === 'bn' ? 'bn-BD' : 'en-BD', {
      style: 'currency',
      currency: plan.currency,
      maximumFractionDigits: 2,
    }).format(plan.price_minor / 100);
  }

  private setCanonicalLink(): void {
    let link = document.querySelector<HTMLLinkElement>('link[rel="canonical"]');
    if (!link) {
      link = document.createElement('link');
      link.setAttribute('rel', 'canonical');
      document.head.appendChild(link);
    }
    link.setAttribute('href', `${window.location.origin}/home`);
    this.canonicalLink = link;
  }
}
