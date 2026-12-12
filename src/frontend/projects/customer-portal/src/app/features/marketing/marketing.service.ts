import { HttpClient } from '@angular/common/http';
import { inject, Injectable } from '@angular/core';
import { environment } from '../../../environments/environment';
import { PublicPlan } from '../../core/models/plan.model';

type VisitorSource = 'direct' | 'search' | 'social' | 'referral' | 'email' | 'paid' | 'campaign';

@Injectable({ providedIn: 'root' })
export class MarketingService {
  private readonly http = inject(HttpClient);
  private readonly source = visitorSource();

  record(event: 'homepage_visit'): void {
    this.http
      .post<void>(`${environment.apiUrl}/public/marketing-events`, { event, source: this.source })
      .subscribe({
        error: () => {
          /* The request failure is handled separately or intentionally ignored. */
        },
      });
  }

  submitInquiry(
    email: string,
    units: number,
    intent: 'demo' | 'pricing',
    plan: PublicPlan['code'] | '',
    details: { name: string; phone: string; topic: string; message: string }
  ) {
    return this.http.post<void>(`${environment.apiUrl}/public/inquiries`, {
      email,
      units,
      intent,
      plan,
      source: this.source,
      ...details,
    });
  }
}

function visitorSource(): VisitorSource {
  const medium = new URLSearchParams(location.search).get('utm_medium')?.toLowerCase();
  switch (medium) {
    case 'email':
      return 'email';
    case 'cpc':
    case 'ppc':
    case 'paid':
    case 'paid_social':
    case 'display':
      return 'paid';
    case 'social':
      return 'social';
    case 'organic':
      return 'search';
  }
  if (medium) {
    return 'campaign';
  }
  if (!document.referrer) {
    return 'direct';
  }
  const referrer = new URL(document.referrer);
  if (referrer.origin === location.origin) {
    return 'direct';
  }
  if (/(^|\.)(google\.[a-z.]+|bing\.com|yahoo\.com|duckduckgo\.com)$/.test(referrer.hostname)) {
    return 'search';
  }
  if (
    /(^|\.)(facebook\.com|instagram\.com|linkedin\.com|youtube\.com|tiktok\.com|x\.com|t\.co)$/.test(
      referrer.hostname
    )
  ) {
    return 'social';
  }
  return 'referral';
}
