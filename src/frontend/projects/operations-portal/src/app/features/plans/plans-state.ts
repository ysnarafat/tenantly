import { Injectable, inject, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';
import { PortalMessages } from '../../portal-messages';
import { PlansApi } from './plans-api';
import { PlanDraft } from '../../operations-models';

@Injectable({ providedIn: 'root' })
export class PlansState {
  private readonly plansApi = inject(PlansApi);
  private readonly messages = inject(PortalMessages);

  private readonly plansState = signal<PlanDraft[]>([]);
  get plans(): PlanDraft[] {
    return this.plansState();
  }
  set plans(value: PlanDraft[]) {
    this.plansState.set(value);
  }
  savePlan(plan: PlanDraft): void {
    plan.saving = true;
    this.plans = [...this.plans];
    this.messages.clear();
    const body = {
      name_en: plan.name_en,
      name_bn: plan.name_bn,
      description_en: plan.description_en,
      description_bn: plan.description_bn,
      price_minor: plan.price_taka === null ? null : Math.round(plan.price_taka * 100),
      currency: plan.currency,
      billing_period: plan.billing_period,
      max_users: Number(plan.max_users),
      max_properties: plan.max_properties === null ? null : Number(plan.max_properties),
      features_en: plan.features_en_text.split(/\r?\n/),
      features_bn: plan.features_bn_text.split(/\r?\n/),
      is_public: plan.is_public,
      is_active: plan.is_active,
      sort_order: Number(plan.sort_order),
    };
    this.plansApi.save(plan.code, body).subscribe({
      next: () => {
        plan.saving = false;
        this.plans = [...this.plans];
        this.messages.notice = `${plan.name_en} plan saved.`;
        this.loadPlans();
      },
      error: (error: HttpErrorResponse) => {
        plan.saving = false;
        this.plans = [...this.plans];
        this.messages.showError(error);
      },
    });
  }

  loadPlans(): void {
    this.plansApi.list().subscribe({
      next: ({ plans }) => {
        this.plans = plans.map((plan) => ({
          ...plan,
          price_taka: plan.price_minor === null ? null : plan.price_minor / 100,
          features_en_text: plan.features_en.join('\n'),
          features_bn_text: plan.features_bn.join('\n'),
        }));
      },
      error: (error: HttpErrorResponse) => this.messages.showError(error),
    });
  }
}
