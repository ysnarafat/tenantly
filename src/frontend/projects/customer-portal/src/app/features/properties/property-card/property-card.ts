import { CommonModule } from '@angular/common';
import { Component, computed, Input, Output, EventEmitter, signal } from '@angular/core';

import { MatPaginatorIntl, MatPaginatorModule, PageEvent } from '@angular/material/paginator';
import { MatProgressBarModule } from '@angular/material/progress-bar';
import { MatTableModule } from '@angular/material/table';
import { TranslateModule } from '@ngx-translate/core';
import { MatCardModule } from '@angular/material/card';
import { MatIconModule } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { Property, Building, UnitType, UnitWithDetails } from '../../../core/models';
import { createUnitPaginatorLabels } from './unit-paginator-labels';

export interface DisplayedProperty extends Property {
  expanded: boolean;
  buildings?: BuildingWithUnits[];
  buildingsFailed?: boolean;
  occupancy?: { occupied: number; total: number };
}

export interface BuildingWithUnits extends Building {
  expanded: boolean;
  units?: UnitWithDetails[];
  unitsFailed?: boolean;
  unitCount?: number;
  occupiedCount?: number;
}

type UnitStatus = 'all' | 'occupied' | 'vacant';

interface UnitPageState {
  status: UnitStatus;
  pageIndex: number;
  pageSize: number;
}

const defaultUnitPage: UnitPageState = { status: 'all', pageIndex: 0, pageSize: 10 };

@Component({
  selector: 'app-property-card',
  standalone: true,
  imports: [
    CommonModule,
    MatPaginatorModule,
    MatProgressBarModule,
    MatTableModule,
    TranslateModule,
    MatCardModule,
    MatIconModule,
    MatButtonModule,
    MatChipsModule,
    MatTooltipModule,
    MatProgressSpinnerModule,
  ],
  providers: [{ provide: MatPaginatorIntl, useFactory: createUnitPaginatorLabels }],
  templateUrl: './property-card.html',
  styleUrls: ['./property-card.scss'],
})
export class PropertyCardComponent {
  @Input() canDelete = false;
  private readonly displayedProperty = signal<DisplayedProperty | undefined>(undefined);
  private readonly unitPages = signal<Partial<Record<number, UnitPageState>>>({});

  @Input() set property(property: DisplayedProperty) {
    this.displayedProperty.set(property);
  }

  get property(): DisplayedProperty {
    return this.displayedProperty()!;
  }

  readonly unitColumns = ['unit', 'typeSize', 'tenant', 'rent', 'status', 'actions'];
  readonly unitStatuses: UnitStatus[] = ['all', 'occupied', 'vacant'];
  readonly unitPageSizes = [5, 10, 25, 50];

  readonly unitViews = computed(() => {
    const pages = this.unitPages();
    const buildings = this.displayedProperty()?.buildings ?? [];
    return new Map(
      buildings
        .filter((building) => building.units !== undefined)
        .map((building) => {
          const units = building.units ?? [];
          const page = pages[building.id] ?? defaultUnitPage;
          const occupied = units.filter((unit) => unit.lease_active).length;
          const counts = { all: units.length, occupied, vacant: units.length - occupied };
          const matching =
            page.status === 'all'
              ? units
              : units.filter((unit) => unit.lease_active === (page.status === 'occupied'));
          const pageIndex = Math.min(
            page.pageIndex,
            Math.max(0, Math.ceil(matching.length / page.pageSize) - 1)
          );
          const start = pageIndex * page.pageSize;
          return [
            building.id,
            {
              ...page,
              pageIndex,
              counts,
              length: matching.length,
              rows: matching.slice(start, start + page.pageSize),
            },
          ] as const;
        })
    );
  });

  setUnitStatus(buildingId: number, status: UnitStatus): void {
    this.unitPages.update((pages) => ({
      ...pages,
      [buildingId]: { ...(pages[buildingId] ?? defaultUnitPage), status, pageIndex: 0 },
    }));
  }

  setUnitPage(buildingId: number, { pageIndex, pageSize }: PageEvent): void {
    this.unitPages.update((pages) => ({
      ...pages,
      [buildingId]: { ...(pages[buildingId] ?? defaultUnitPage), pageIndex, pageSize },
    }));
  }

  @Output() toggleProperty = new EventEmitter<DisplayedProperty>();
  @Output() editProperty = new EventEmitter<DisplayedProperty>();
  @Output() deleteProperty = new EventEmitter<DisplayedProperty>();
  @Output() addBuilding = new EventEmitter<DisplayedProperty>();
  @Output() editBuilding = new EventEmitter<{
    building: BuildingWithUnits;
    property: DisplayedProperty;
  }>();
  @Output() deleteBuilding = new EventEmitter<BuildingWithUnits>();
  @Output() retryBuildings = new EventEmitter<number>();
  @Output() retryUnits = new EventEmitter<number>();
  @Output() toggleBuilding = new EventEmitter<BuildingWithUnits>();
  @Output() addUnit = new EventEmitter<{
    building: BuildingWithUnits;
    property: DisplayedProperty;
  }>();
  @Output() editUnit = new EventEmitter<{
    unit: UnitWithDetails;
    building: BuildingWithUnits;
    property: DisplayedProperty;
  }>();
  @Output() deleteUnit = new EventEmitter<{ unit: UnitWithDetails; building: BuildingWithUnits }>();
  @Output() addPayment = new EventEmitter<{
    unit: UnitWithDetails;
    building: BuildingWithUnits;
    property: DisplayedProperty;
  }>();

  onToggleProperty() {
    this.toggleProperty.emit(this.property);
  }

  onEditProperty() {
    this.editProperty.emit(this.property);
  }

  onDeleteProperty() {
    this.deleteProperty.emit(this.property);
  }

  onAddBuilding() {
    this.addBuilding.emit(this.property);
  }

  onEditBuilding(building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.editBuilding.emit({ building, property: this.property });
  }

  onToggleBuilding(building: BuildingWithUnits) {
    this.toggleBuilding.emit(building);
  }

  onAddUnit(building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.addUnit.emit({ building, property: this.property });
  }

  onEditUnit(unit: UnitWithDetails, building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.editUnit.emit({ unit, building, property: this.property });
  }

  onDeleteUnit(unit: UnitWithDetails, building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.deleteUnit.emit({ unit, building });
  }

  onAddPayment(unit: UnitWithDetails, building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.addPayment.emit({ unit, building, property: this.property });
  }

  getUnitTypeIcon(type: UnitType): string {
    switch (type) {
      case 'Shop':
        return 'store';
      case 'Apartment':
        return 'home';
      case 'Office':
        return 'business';
      case 'Parking':
        return 'local_parking';
      case 'Storage':
        return 'inventory_2';
      default:
        return 'meeting_room';
    }
  }

  getBuildingIcon(type: string): string {
    switch (type) {
      case 'Residential':
        return 'apartment';
      case 'Commercial':
        return 'domain';
      case 'Mixed':
        return 'corporate_fare';
      default:
        return 'domain';
    }
  }

  getUnitCount(building: BuildingWithUnits): number {
    return building.unitCount ?? building.units?.length ?? 0;
  }

  getOccupancyRate(building: BuildingWithUnits): number {
    return this.occupancyRate(this.getOccupiedCount(building), this.getUnitCount(building));
  }

  getOccupiedCount(building: BuildingWithUnits): number {
    return (
      building.occupiedCount ?? building.units?.filter((unit) => unit.lease_active).length ?? 0
    );
  }

  occupancyRate(occupied: number, total: number): number {
    if (!total) return 0;
    return occupied === total ? 100 : Math.min(99, Math.round((occupied / total) * 100));
  }

  getPropertyTypeClass(type: string): string {
    switch (type) {
      case 'Residential':
        return 'type-residential';
      case 'Commercial':
        return 'type-commercial';
      case 'Mixed':
        return 'type-mixed';
      default:
        return '';
    }
  }

  getUnitRent(unit: UnitWithDetails): number | undefined {
    const metadata = unit.metadata as { monthly_rent?: number | string } | undefined;
    const rent = unit.monthly_rent ?? metadata?.monthly_rent;
    if (rent === undefined || rent === '') return undefined;
    const amount = Number(rent);
    return Number.isFinite(amount) ? amount : undefined;
  }

  getUnitArea(unit: UnitWithDetails): number | undefined {
    const metadata = unit.metadata as { area_sqft?: number } | undefined;
    return metadata?.area_sqft;
  }
}
