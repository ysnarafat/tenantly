import { CommonModule } from '@angular/common';
import { Component, Input, Output, EventEmitter } from '@angular/core';

import { RouterModule } from '@angular/router';
import { MatCardModule } from '@angular/material/card';
import { MatIconModule } from '@angular/material/icon';
import { MatButtonModule } from '@angular/material/button';
import { MatChipsModule } from '@angular/material/chips';
import { MatTooltipModule } from '@angular/material/tooltip';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { Property, Building, UnitType, UnitWithDetails } from '../../../core/models';

export interface DisplayedProperty extends Property {
  expanded: boolean;
  buildings?: BuildingWithUnits[];
}

export interface BuildingWithUnits extends Building {
  expanded: boolean;
  units?: UnitWithDetails[];
}

@Component({
  selector: 'app-property-card',
  standalone: true,
  imports: [
    CommonModule,
    RouterModule,
    MatCardModule,
    MatIconModule,
    MatButtonModule,
    MatChipsModule,
    MatTooltipModule,
    MatProgressSpinnerModule,
  ],
  templateUrl: './property-card.html',
  styleUrls: ['./property-card.scss'],
})
export class PropertyCardComponent {
  @Input() property!: DisplayedProperty;

  @Output() toggleProperty = new EventEmitter<DisplayedProperty>();
  @Output() editProperty = new EventEmitter<DisplayedProperty>();
  @Output() deleteProperty = new EventEmitter<DisplayedProperty>();
  @Output() addBuilding = new EventEmitter<DisplayedProperty>();
  @Output() editBuilding = new EventEmitter<{
    building: BuildingWithUnits;
    property: DisplayedProperty;
  }>();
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
  @Output() viewUnitDetails = new EventEmitter<{
    unit: UnitWithDetails;
    building: BuildingWithUnits;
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

  onViewUnitDetails(unit: UnitWithDetails, building: BuildingWithUnits, event: Event) {
    event.stopPropagation();
    this.viewUnitDetails.emit({ unit, building });
  }

  getPropertyTypeColor(type: string): string {
    switch (type) {
      case 'Residential':
        return 'primary';
      case 'Commercial':
        return 'accent';
      case 'Mixed':
        return 'warn';
      default:
        return '';
    }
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
    return building.units?.length ?? 0;
  }

  getOccupancyRate(building: BuildingWithUnits): number {
    const units = building.units ?? [];
    if (units.length === 0) return 0;
    const occupied = units.filter((u) => u.lease_active).length;
    return Math.round((occupied / units.length) * 100);
  }

  getOccupiedCount(building: BuildingWithUnits): number {
    return building.units?.filter((u) => u.lease_active).length ?? 0;
  }

  getBuildingTypeDescription(building: BuildingWithUnits): string {
    const types = new Set(building.units?.map((u) => u.unit_type) ?? []);
    return [...types].join(' & ');
  }

  getTotalUnits(property: DisplayedProperty): number {
    return property.buildings?.length
      ? property.buildings.reduce((sum, building) => sum + (building.units?.length ?? 0), 0)
      : 0;
  }

  getPropertyOccupancy(property: DisplayedProperty): number {
    const buildings = property.buildings ?? [];
    let total_units = 0;
    let occupied_units = 0;
    if (buildings.length === 0) return 0;
    buildings.forEach((building) => {
      const building_units = building.units ?? [];
      const total_in_building = building_units.length;
      const occupied_in_building = building_units.filter((u) => u.lease_active).length;
      total_units += total_in_building;
      occupied_units += occupied_in_building;
    });
    return total_units > 0 ? Math.round((occupied_units / total_units) * 100) : 0;
  }

  getOccupiedUnits(property: DisplayedProperty): number {
    const buildings = property.buildings ?? [];
    let total_occupied = 0;
    buildings.forEach((building) => {
      const building_units = building.units ?? [];
      total_occupied += building_units.filter((u) => u.lease_active).length;
    });
    return total_occupied;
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

  getUnitRent(unit: UnitWithDetails): string {
    const meta = unit.metadata as { monthly_rent?: number } | undefined;
    const rent = meta?.monthly_rent;
    return rent ? `৳ ${rent.toLocaleString()} / mo` : '—';
  }

  getUnitDetailLine(unit: UnitWithDetails): string {
    const parts: string[] = [];
    if (unit.floor !== undefined && unit.floor !== null && unit.floor !== 0) {
      parts.push(`Level ${unit.floor}`);
    }
    const meta = unit.metadata as { area_sqft?: number } | undefined;
    const area = meta?.area_sqft;
    if (area) {
      parts.push(`${area.toLocaleString()} sqft`);
    }
    parts.push(unit.tenant_name ? `Tenant: ${unit.tenant_name}` : 'Unassigned');
    return parts.join(' • ');
  }
}
