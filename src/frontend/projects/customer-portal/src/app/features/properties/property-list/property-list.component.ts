import { selectUserRole } from '../../../store/auth/auth.selectors';
import { Component, DestroyRef, OnInit, computed, effect, inject, signal } from '@angular/core';

import { RouterModule } from '@angular/router';
import { FormsModule } from '@angular/forms';
import { MatCardModule } from '@angular/material/card';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { Actions, ofType } from '@ngrx/effects';
import { map } from 'rxjs';
import { collectPropertyPages } from '../collect-property-pages';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatDialog } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { TranslateModule } from '@ngx-translate/core';
import { Store } from '@ngrx/store';
import { PropertyActions } from '../store/property.actions';
import { BuildingActions } from '../store/building.actions';
import { UnitActions } from '../store/unit.actions';
import {
  selectAllProperties,
  selectPropertyLoading,
  selectPropertyError,
} from '../store/property.selectors';
import { BuildingService } from '../../../core/services/building.service';
import { UnitService } from '../../../core/services/unit.service';
import { Building, PropertyType, Unit, UnitWithDetails } from '../../../core/models';
import {
  BuildingWithUnits,
  DisplayedProperty,
  PropertyCardComponent,
} from '../property-card/property-card';
import { PropertyFormDialogComponent } from '../property-form-dialog/property-form-dialog';
import { BuildingFormDialogComponent } from '../building-form-dialog/building-form-dialog';
import { UnitFormDialogComponent } from '../unit-form-dialog/unit-form-dialog';
import { PaymentCreateDialog } from '../../payments/payment-list/payment-list';
import { PaymentService } from '../../../core/services/payment.service';
import { LoadingSpinner } from '../../../shared/components/loading-spinner/loading-spinner';
import { ConfirmDeleteDialogComponent } from '../../../shared/components/confirm-delete-dialog/confirm-delete-dialog';
import { safeErrorMessage } from '../../../shared/utils/error.utils';
import { notifySuccess, notifyError } from '../../../shared/utils/notify.utils';

type OccupancyFilter = 'full' | 'vacancies';

@Component({
  selector: 'app-property-list',
  standalone: true,
  imports: [
    RouterModule,
    FormsModule,
    MatCardModule,
    MatButtonModule,
    MatIconModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatTooltipModule,
    PropertyCardComponent,
    TranslateModule,
    LoadingSpinner,
  ],
  templateUrl: './property-list.component.html',
  styleUrls: ['./property-list.component.scss'],
})
export class PropertyListComponent implements OnInit {
  private store = inject(Store);
  private buildingService = inject(BuildingService);
  private unitService = inject(UnitService);
  private dialog = inject(MatDialog);
  private paymentService = inject(PaymentService);
  private snackBar = inject(MatSnackBar);

  readonly role = this.store.selectSignal(selectUserRole);
  readonly canAdminister = computed(() => ['Admin', 'ORG_ADMIN'].includes(this.role() ?? ''));

  // Store selectors
  properties = this.store.selectSignal(selectAllProperties);
  loading = this.store.selectSignal(selectPropertyLoading);
  error = this.store.selectSignal(selectPropertyError);

  private readonly destroyRef = inject(DestroyRef);
  private readonly actions = inject(Actions);
  private readonly expandedProperties = signal(new Set<number>());
  private readonly expandedBuildings = signal(new Set<number>());
  private readonly loadedBuildings = signal(new Map<number, Building[] | null>());
  private readonly loadedUnits = signal(new Map<number, UnitWithDetails[] | null>());
  private readonly buildingRequests = new Map<number, symbol>();
  private readonly unitRequests = new Map<number, symbol>();

  readonly searchQuery = signal('');
  readonly activeOnly = signal(false);
  readonly propertyTypeFilter = signal<PropertyType | null>(null);
  readonly occupancyFilter = signal<OccupancyFilter | null>(null);
  readonly propertyTypes: PropertyType[] = ['Residential', 'Commercial', 'Mixed'];

  constructor() {
    effect(() => {
      for (const property of this.properties()) {
        if (!this.loadedBuildings().has(property.id)) this.loadBuildings(property.id);
      }

      if (!this.searchQuery().trim()) return;
      for (const property of this.propertiesMatchingTypeAndStatus()) {
        for (const building of this.loadedBuildings().get(property.id) ?? []) {
          if (!this.loadedUnits().has(building.id)) this.loadUnits(building.id);
        }
      }
    });

    this.actions
      .pipe(
        ofType(BuildingActions.createBuildingSuccess, BuildingActions.updateBuildingSuccess),
        takeUntilDestroyed()
      )
      .subscribe(({ building }) => this.loadBuildings(building.property_id, true));

    this.actions
      .pipe(ofType(BuildingActions.deleteBuildingSuccess), takeUntilDestroyed())
      .subscribe(({ id }) => {
        const property = this.properties().find((item) =>
          this.loadedBuildings()
            .get(item.id)
            ?.some((building) => building.id === id)
        );
        if (property) this.loadBuildings(property.id, true);
      });

    this.actions
      .pipe(
        ofType(UnitActions.createUnitSuccess, UnitActions.updateUnitSuccess),
        takeUntilDestroyed()
      )
      .subscribe(({ unit }) => this.refreshUnits(unit.building_id, unit.property_id));

    this.actions
      .pipe(ofType(UnitActions.deleteUnitSuccess), takeUntilDestroyed())
      .subscribe(({ id }) => {
        for (const [buildingId, units] of this.loadedUnits()) {
          const unit = units?.find((item) => item.id === id);
          if (unit) {
            this.refreshUnits(buildingId, unit.property_id);
            break;
          }
        }
      });
  }

  readonly activeCount = computed(() => this.properties().filter((p) => p.active).length);

  private readonly propertiesMatchingTypeAndStatus = computed(() => {
    const type = this.propertyTypeFilter();
    const activeOnly = this.activeOnly();
    return this.properties().filter(
      (property) => (!activeOnly || property.active) && (!type || property.property_type === type)
    );
  });

  readonly hasActiveFilters = computed(
    () =>
      this.activeOnly() ||
      !!(this.searchQuery().trim() || this.propertyTypeFilter() || this.occupancyFilter())
  );

  readonly displayedProperties = computed(() => {
    const query = this.searchQuery().trim().toLowerCase();
    const occupancy = this.occupancyFilter();

    return this.propertiesMatchingTypeAndStatus()
      .map((property): DisplayedProperty => {
        const buildings = this.loadedBuildings()
          .get(property.id)
          ?.map(
            (building): BuildingWithUnits => ({
              ...building,
              expanded: this.expandedBuildings().has(building.id),
              units: this.loadedUnits().get(building.id) ?? undefined,
              unitsFailed: this.loadedUnits().get(building.id) === null,
              unitCount: 'unit_count' in building ? Number(building.unit_count) : undefined,
              occupiedCount:
                'occupied_units' in building ? Number(building.occupied_units) : undefined,
            })
          );
        const counts = buildings?.every(
          (building) => building.unitCount !== undefined && building.occupiedCount !== undefined
        )
          ? buildings.reduce(
              (result, building) => ({
                total: result.total + (building.unitCount ?? 0),
                occupied: result.occupied + (building.occupiedCount ?? 0),
              }),
              { total: 0, occupied: 0 }
            )
          : undefined;
        return {
          ...property,
          expanded: this.expandedProperties().has(property.id),
          buildings,
          buildingsFailed: this.loadedBuildings().get(property.id) === null,
          occupancy: counts,
        };
      })
      .filter((property) => {
        const counts = property.occupancy;
        if (
          occupancy &&
          (!counts ||
            counts.total === 0 ||
            (occupancy === 'full'
              ? counts.occupied !== counts.total
              : counts.occupied >= counts.total))
        ) {
          return false;
        }
        return !query || this.matchesSearch(property, query);
      });
  });

  readonly filtering = computed(() => {
    const search = !!this.searchQuery().trim();
    const occupancy = this.occupancyFilter();
    return (
      (search || occupancy) &&
      this.propertiesMatchingTypeAndStatus().some((property) => {
        const buildings = this.loadedBuildings().get(property.id);
        return (
          buildings === undefined ||
          (search && buildings?.some((building) => !this.loadedUnits().has(building.id)))
        );
      })
    );
  });

  readonly filterFailures = computed(() => {
    const search = !!this.searchQuery().trim();
    const occupancy = this.occupancyFilter();
    const properties: number[] = [];
    const buildings: number[] = [];
    if (search || occupancy) {
      for (const property of this.propertiesMatchingTypeAndStatus()) {
        const loaded = this.loadedBuildings().get(property.id);
        if (loaded === null) properties.push(property.id);
        if (search && loaded) {
          for (const building of loaded) {
            if (this.loadedUnits().get(building.id) === null) buildings.push(building.id);
          }
        }
      }
    }
    return { properties, buildings };
  });

  retryFilterData() {
    const failures = this.filterFailures();
    for (const id of failures.properties) this.loadBuildings(id);
    for (const id of failures.buildings) this.loadUnits(id);
  }

  private matchesSearch(property: DisplayedProperty, query: string): boolean {
    const matches = (fields: (string | undefined)[]) =>
      fields.some((field) => field?.toLowerCase().includes(query));
    return (
      matches([property.property_name, property.property_code, property.address, property.city]) ||
      !!property.buildings?.some(
        (building) =>
          matches([building.building_name, building.building_code]) ||
          building.units?.some((unit) =>
            matches([unit.unit_number, unit.unit_name, unit.tenant_name])
          )
      )
    );
  }

  resetFilters() {
    this.searchQuery.set('');
    this.activeOnly.set(false);
    this.propertyTypeFilter.set(null);
    this.occupancyFilter.set(null);
  }

  ngOnInit() {
    this.store.dispatch(PropertyActions.loadProperties({}));
  }

  toggleProperty(property: DisplayedProperty) {
    this.expandedProperties.update((ids) => this.toggleId(ids, property.id));
  }

  toggleBuilding(building: BuildingWithUnits) {
    this.expandedBuildings.update((ids) => this.toggleId(ids, building.id));
    if (this.expandedBuildings().has(building.id) && !this.loadedUnits().has(building.id)) {
      this.loadUnits(building.id);
    }
  }

  private toggleId(ids: Set<number>, id: number): Set<number> {
    const next = new Set(ids);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    return next;
  }

  loadBuildings(propertyId: number, refresh = false) {
    if (!refresh && this.buildingRequests.has(propertyId)) return;
    const request = Symbol();
    this.buildingRequests.set(propertyId, request);
    collectPropertyPages((page) =>
      this.buildingService
        .getBuildingsByProperty(propertyId, { page, page_size: 100, include_stats: true })
        .pipe(map(({ buildings, pagination }) => ({ items: buildings, pagination })))
    )
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (buildings) => {
          if (this.buildingRequests.get(propertyId) !== request) return;
          this.buildingRequests.delete(propertyId);
          this.loadedBuildings.update((entries) => new Map(entries).set(propertyId, buildings));
        },
        error: () => {
          if (this.buildingRequests.get(propertyId) !== request) return;
          this.buildingRequests.delete(propertyId);
          this.loadedBuildings.update((entries) => new Map(entries).set(propertyId, null));
        },
      });
  }

  loadUnits(buildingId: number, refresh = false) {
    if (!refresh && this.unitRequests.has(buildingId)) return;
    const request = Symbol();
    this.unitRequests.set(buildingId, request);
    collectPropertyPages((page) =>
      this.unitService
        .getUnitsByBuilding(buildingId, page)
        .pipe(map(({ units, pagination }) => ({ items: units, pagination })))
    )
      .pipe(takeUntilDestroyed(this.destroyRef))
      .subscribe({
        next: (units) => {
          if (this.unitRequests.get(buildingId) !== request) return;
          this.unitRequests.delete(buildingId);
          this.loadedUnits.update((entries) => new Map(entries).set(buildingId, units));
        },
        error: () => {
          if (this.unitRequests.get(buildingId) !== request) return;
          this.unitRequests.delete(buildingId);
          this.loadedUnits.update((entries) => new Map(entries).set(buildingId, null));
        },
      });
  }

  private refreshUnits(buildingId: number, propertyId: number) {
    this.loadUnits(buildingId, true);
    this.loadBuildings(propertyId, true);
  }

  // Property CRUD handlers
  addProperty() {
    if (!this.canAdminister()) return;
    const dialogRef = this.dialog.open(PropertyFormDialogComponent, {
      maxWidth: '95vw',
      width: '600px',
      data: { mode: 'create' },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        this.store.dispatch(PropertyActions.createProperty({ property: result }));
      }
    });
  }

  editProperty(property: DisplayedProperty) {
    const dialogRef = this.dialog.open(PropertyFormDialogComponent, {
      maxWidth: '95vw',
      width: '600px',
      data: {
        mode: 'edit',
        property,
        onDelete: this.canAdminister() ? () => this.deleteProperty(property) : undefined,
      },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        this.store.dispatch(
          PropertyActions.updateProperty({
            id: property.id,
            property: result,
          })
        );
      }
    });
  }

  deleteProperty(property: DisplayedProperty) {
    const dialogRef = this.dialog.open(ConfirmDeleteDialogComponent, {
      width: '480px',
      data: { entityLabel: 'property', entityName: property.property_name },
    });

    dialogRef.afterClosed().subscribe((confirmed) => {
      if (confirmed) {
        this.store.dispatch(PropertyActions.deleteProperty({ id: property.id }));
      }
    });
  }

  // Building CRUD handlers
  addBuilding(property: DisplayedProperty) {
    const dialogRef = this.dialog.open(BuildingFormDialogComponent, {
      maxWidth: '95vw',
      width: '760px',
      data: { mode: 'create', property },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        notifySuccess(this.snackBar, 'Building created successfully');
        this.loadBuildings(property.id, true);
      }
    });
  }

  editBuilding(building: BuildingWithUnits, property: DisplayedProperty) {
    const dialogRef = this.dialog.open(BuildingFormDialogComponent, {
      maxWidth: '95vw',
      width: '760px',
      data: {
        mode: 'edit',
        building,
        property,
        onDelete: this.canAdminister() ? () => this.deleteBuilding(building) : undefined,
      },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        this.store.dispatch(
          BuildingActions.updateBuilding({
            id: building.id,
            request: result,
          })
        );
      }
    });
  }

  deleteBuilding(building: BuildingWithUnits) {
    const dialogRef = this.dialog.open(ConfirmDeleteDialogComponent, {
      width: '480px',
      data: { entityLabel: 'building', entityName: building.building_name },
    });

    dialogRef.afterClosed().subscribe((confirmed) => {
      if (confirmed) {
        this.store.dispatch(BuildingActions.deleteBuilding({ id: building.id }));
      }
    });
  }

  // Unit CRUD handlers
  addUnit(building: BuildingWithUnits, property: DisplayedProperty) {
    const dialogRef = this.dialog.open(UnitFormDialogComponent, {
      maxWidth: '95vw',
      width: '600px',
      data: { mode: 'create', building, property },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        this.store.dispatch(UnitActions.createUnit({ request: result }));
      }
    });
  }

  editUnit(unit: Unit, building: BuildingWithUnits, property: DisplayedProperty) {
    const dialogRef = this.dialog.open(UnitFormDialogComponent, {
      maxWidth: '95vw',
      width: '600px',
      data: { mode: 'edit', unit, building, property, onDelete: () => this.deleteUnit(unit) },
    });

    dialogRef.afterClosed().subscribe((result) => {
      if (result) {
        this.store.dispatch(
          UnitActions.updateUnit({
            id: unit.id,
            request: result,
          })
        );
      }
    });
  }

  deleteUnit(unit: Unit) {
    const dialogRef = this.dialog.open(ConfirmDeleteDialogComponent, {
      width: '480px',
      data: { entityLabel: 'unit', entityName: unit.unit_number },
    });

    dialogRef.afterClosed().subscribe((confirmed) => {
      if (confirmed) {
        this.store.dispatch(UnitActions.deleteUnit({ id: unit.id }));
      }
    });
  }

  addPaymentForUnit(
    unit: UnitWithDetails,
    building: BuildingWithUnits,
    property: DisplayedProperty
  ) {
    this.paymentService.searchLeases(unit.unit_number).subscribe({
      next: (res) => {
        const lease = res.results.find((l) => l.unit_id === unit.id) ?? null;
        const ref = this.dialog.open(PaymentCreateDialog, {
          width: '560px',
          maxWidth: '95vw',
          data: {
            unit_id: unit.id,
            unit_number: unit.unit_number,
            building_name: building.building_name,
            property_name: property.property_name,
            lease,
          },
        });
        ref.afterClosed().subscribe((req) => {
          if (req) {
            this.paymentService.createPayment(req).subscribe({
              next: () => {
                notifySuccess(this.snackBar, 'Payment recorded successfully');
              },
              error: (err: unknown) => {
                console.error('Failed to create payment', safeErrorMessage(err));
                notifyError(this.snackBar, 'Failed to record payment');
              },
            });
          }
        });
      },
      error: (err: unknown) => console.error('Failed to load lease', safeErrorMessage(err)),
    });
  }
}
