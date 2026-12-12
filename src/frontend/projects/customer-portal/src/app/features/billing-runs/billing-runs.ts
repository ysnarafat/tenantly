import { CommonModule } from '@angular/common';
import { Component, DestroyRef, OnInit, computed, inject, signal } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { FormsModule } from '@angular/forms';
import { RouterModule } from '@angular/router';
import { TranslateModule, TranslateService } from '@ngx-translate/core';
import { Building } from '../../core/models/building.model';
import { BillingRun, BillingRunItem } from '../../core/models/billing-run.model';
import { Property } from '../../core/models/property.model';
import { BillingRunService } from '../../core/services/billing-run.service';
import { BuildingService } from '../../core/services/building.service';
import { PropertyService } from '../../core/services/property.service';
import { MatIconModule } from '@angular/material/icon';
import { concatMap, finalize, from, tap } from 'rxjs';

@Component({
  selector: 'app-billing-runs',
  standalone: true,
  imports: [CommonModule, FormsModule, RouterModule, TranslateModule, MatIconModule],
  templateUrl: './billing-runs.html',
  styleUrl: './billing-runs.scss',
})
export class BillingRuns implements OnInit {
  private readonly billingService = inject(BillingRunService);
  private readonly buildingService = inject(BuildingService);
  private readonly propertyService = inject(PropertyService);
  private readonly translate = inject(TranslateService);
  private readonly destroyRef = inject(DestroyRef);
  private readonly savedItems = signal(new Map<number, BillingRunItem>());

  properties = signal<Property[]>([]);
  buildings = signal<Building[]>([]);
  run = signal<BillingRun | null>(null);
  loading = signal(false);
  savingDraft = signal(false);
  draftSaved = signal(false);
  error = signal('');
  private readonly draftChanges = computed(() =>
    (this.run()?.items ?? []).filter((item) => {
      const saved = this.savedItems().get(item.id);
      return (
        item.electricity_amount !== saved?.electricity_amount ||
        item.meter_number !== saved?.meter_number
      );
    })
  );
  readonly hasUnsavedChanges = computed(() => this.draftChanges().length > 0);
  readonly canSaveDraft = computed(() =>
    this.draftChanges().some((item) => item.electricity_amount !== null)
  );
  selectedPropertyId: number | null = null;
  selectedBuildingId: number | null = null;
  month = new Date().getMonth() + 1;
  year = new Date().getFullYear();

  ngOnInit(): void {
    this.loadProperties();
  }

  onPropertyChange(propertyId: number | null): void {
    this.selectedPropertyId = propertyId;
    this.selectedBuildingId = null;
    this.buildings.set([]);
    this.run.set(null);
    this.error.set('');
    if (propertyId) {
      this.loadBuildings(propertyId);
    }
  }

  onBuildingChange(buildingId: number | null): void {
    this.selectedBuildingId = buildingId;
    this.loadRun();
  }

  private loadProperties(page = 1, loaded: Property[] = []): void {
    this.propertyService.getProperties({ active: true, page, page_size: 100 }).subscribe({
      next: (response) => {
        const properties = [...loaded, ...(response.properties ?? [])];
        if (response.pagination?.has_next) {
          this.loadProperties(page + 1, properties);
        } else {
          this.properties.set(properties);
        }
      },
      error: () => this.error.set(this.translate.instant('BILLING_RUN.ERRORS.LOAD_PROPERTIES')),
    });
  }

  private loadBuildings(propertyId: number, page = 1, loaded: Building[] = []): void {
    this.buildingService.getBuildingsByProperty(propertyId, { page, page_size: 100 }).subscribe({
      next: (response) => {
        const buildings = [...loaded, ...(response.buildings ?? [])];
        if (response.pagination?.has_next) {
          this.loadBuildings(propertyId, page + 1, buildings);
        } else {
          this.buildings.set(buildings.filter((building) => building.active_status));
        }
      },
      error: () => this.error.set(this.translate.instant('BILLING_RUN.ERRORS.LOAD_BUILDINGS')),
    });
  }

  loadRun(): void {
    if (!this.selectedBuildingId || !this.validPeriod()) return;
    this.loading.set(true);
    this.error.set('');
    this.run.set(null);
    this.billingService.getByPeriod(this.selectedBuildingId, this.month, this.year).subscribe({
      next: (run) => {
        this.setRun(run);
        this.loading.set(false);
      },
      error: (err) => {
        this.loading.set(false);
        if (err.status !== 404) {
          this.error.set(err.error?.error ?? this.translate.instant('BILLING_RUN.ERRORS.LOAD_RUN'));
        }
      },
    });
  }

  createRun(): void {
    if (!this.selectedBuildingId || !this.validPeriod()) return;
    this.loading.set(true);
    this.error.set('');
    this.billingService
      .create({ building_id: this.selectedBuildingId, month: this.month, year: this.year })
      .subscribe({
        next: (run) => {
          this.setRun(run);
          this.loading.set(false);
        },
        error: (err) => {
          this.loading.set(false);
          this.error.set(
            err.error?.error ?? this.translate.instant('BILLING_RUN.ERRORS.CREATE_RUN')
          );
        },
      });
  }

  private setRun(run: BillingRun): void {
    this.savedItems.set(new Map(run.items.map((item) => [item.id, item])));
    this.draftSaved.set(false);
    this.run.set(run);
  }

  editItem(
    id: number,
    changes: Partial<Pick<BillingRunItem, 'meter_number' | 'electricity_amount'>>
  ): void {
    this.run.update(
      (run) =>
        run && {
          ...run,
          items: run.items.map((item) => (item.id === id ? { ...item, ...changes } : item)),
        }
    );
    this.draftSaved.set(false);
  }

  saveDraft(): void {
    const run = this.run();
    if (!run || run.status !== 'Draft' || this.loading() || this.savingDraft()) return;

    const entries = this.draftChanges().flatMap(({ id, meter_number, electricity_amount }) =>
      electricity_amount === null ? [] : [{ id, meter_number, electricity_amount }]
    );
    if (entries.length === 0) return;
    if (
      entries.some(
        ({ electricity_amount }) => !Number.isFinite(electricity_amount) || electricity_amount < 0
      )
    ) {
      this.error.set(this.translate.instant('BILLING_RUN.ERRORS.INVALID_AMOUNT'));
      return;
    }

    this.error.set('');
    this.draftSaved.set(false);
    this.savingDraft.set(true);
    from(entries)
      .pipe(
        concatMap(({ id, meter_number, electricity_amount }) =>
          this.billingService.updateElectricity(run.id, id, meter_number, electricity_amount).pipe(
            tap((updated) => {
              const saved = updated.items.find((item) => item.id === id);
              if (saved) {
                this.savedItems.update((items) => new Map(items).set(id, saved));
                this.editItem(id, {
                  meter_number: saved.meter_number,
                  electricity_amount: saved.electricity_amount,
                });
              }
            })
          )
        ),
        finalize(() => this.savingDraft.set(false)),
        takeUntilDestroyed(this.destroyRef)
      )
      .subscribe({
        error: (err) => {
          this.error.set(
            err.error?.error ?? this.translate.instant('BILLING_RUN.ERRORS.SAVE_ELECTRICITY')
          );
        },
        complete: () => this.draftSaved.set(!this.hasUnsavedChanges()),
      });
  }

  finalize(): void {
    const run = this.run();
    if (
      !run ||
      run.status !== 'Draft' ||
      this.loading() ||
      this.savingDraft() ||
      this.hasUnsavedChanges()
    )
      return;
    if (this.hasMissingAmounts()) {
      this.error.set(this.translate.instant('BILLING_RUN.ERRORS.MISSING_AMOUNTS'));
      return;
    }
    if (!window.confirm(this.translate.instant('BILLING_RUN.CONFIRM_FINALIZE'))) {
      return;
    }
    this.error.set('');
    this.loading.set(true);
    this.billingService.finalize(run.id).subscribe({
      next: (finalized) => {
        this.run.set(finalized);
        this.loading.set(false);
      },
      error: (err) => {
        this.error.set(
          err.error?.error ?? this.translate.instant('BILLING_RUN.ERRORS.FINALIZE_RUN')
        );
        this.loading.set(false);
      },
    });
  }

  printRegister(): void {
    if (this.hasMissingAmounts()) {
      this.error.set(this.translate.instant('BILLING_RUN.ERRORS.MISSING_AMOUNTS'));
      return;
    }
    this.error.set('');
    window.print();
  }

  itemsForColumn(column: number): BillingRunItem[] {
    const items = this.run()?.items ?? [];
    const midpoint = Math.ceil(items.length / 2);
    return column === 0 ? items.slice(0, midpoint) : items.slice(midpoint);
  }

  hasMissingAmounts(): boolean {
    const items = this.run()?.items ?? [];
    return items.length === 0 || items.some((item) => item.electricity_amount === null);
  }

  totalAmount(): number {
    return (this.run()?.items ?? []).reduce(
      (total, item) => total + (item.electricity_amount ?? 0),
      0
    );
  }

  unitsTotal(): number {
    return this.run()?.items.length ?? 0;
  }

  unitsCompleted(): number {
    return (this.run()?.items ?? []).filter((item) => item.electricity_amount !== null).length;
  }

  monthName(month: number): string {
    const monthKeys = [
      'JAN',
      'FEB',
      'MAR',
      'APR',
      'MAY',
      'JUN',
      'JUL',
      'AUG',
      'SEP',
      'OCT',
      'NOV',
      'DEC',
    ];
    return this.translate.instant(`PAYMENT_COLLECT.MONTHS.${monthKeys[month - 1]}`);
  }

  preparedDate(): string {
    return new Intl.DateTimeFormat(this.translate.currentLang || 'en').format(new Date());
  }

  private validPeriod(): boolean {
    return this.month >= 1 && this.month <= 12 && this.year >= 2020;
  }
}
