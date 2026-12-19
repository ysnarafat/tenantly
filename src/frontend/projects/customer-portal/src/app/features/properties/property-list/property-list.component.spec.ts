import { selectUserRole } from '../../../store/auth/auth.selectors';
import { provideHttpClient } from '@angular/common/http';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { provideRouter } from '@angular/router';
import { Actions } from '@ngrx/effects';
import { MockStore, provideMockStore } from '@ngrx/store/testing';
import { provideTranslateService } from '@ngx-translate/core';
import { EMPTY, of } from 'rxjs';
import { Building, Property } from '../../../core/models';
import { BuildingService } from '../../../core/services/building.service';
import { UnitService } from '../../../core/services/unit.service';
import {
  selectAllProperties,
  selectPropertyError,
  selectPropertyLoading,
} from '../store/property.selectors';
import { PropertyListComponent } from './property-list.component';

describe('PropertyListComponent', () => {
  let fixture: ComponentFixture<PropertyListComponent>;
  let host: HTMLElement;
  let loadUnits: jasmine.Spy;

  beforeEach(() => {
    const active: Property = {
      id: 1,
      property_name: 'Active property',
      property_code: 'ACTIVE',
      address: 'Dhaka',
      property_type: 'Residential',
      total_buildings: 0,
      active: true,
      created_at: '',
      updated_at: '',
    };
    const inactive = { ...active, id: 2, property_name: 'Inactive property', active: false };
    const building: Building = {
      id: 1,
      property_id: active.id,
      building_name: 'Main Building',
      building_code: 'MAIN',
      building_type: 'Residential',
      has_elevator: false,
      active_status: true,
      created_at: '',
      updated_at: '',
    };
    loadUnits = jasmine.createSpy('getUnitsByBuilding').and.returnValue(of({ units: [] }));
    TestBed.configureTestingModule({
      imports: [PropertyListComponent],
      providers: [
        provideHttpClient(),
        provideRouter([]),
        provideTranslateService(),
        provideMockStore({
          selectors: [
            { selector: selectUserRole, value: 'Admin' },
            { selector: selectAllProperties, value: [active, inactive] },
            { selector: selectPropertyLoading, value: false },
            { selector: selectPropertyError, value: null },
          ],
        }),
        { provide: Actions, useValue: new Actions(EMPTY) },
        {
          provide: BuildingService,
          useValue: {
            getBuildingsByProperty: (id: number) =>
              of({ buildings: id === active.id ? [building] : [] }),
          },
        },
        { provide: UnitService, useValue: { getUnitsByBuilding: loadUnits } },
      ],
    });
    fixture = TestBed.createComponent(PropertyListComponent);
    fixture.detectChanges();
    host = fixture.nativeElement;
  });

  it('hides property creation and destructive actions for a property manager', () => {
    const store = TestBed.inject(MockStore);
    store.overrideSelector(selectUserRole, 'PropertyManager');
    store.refreshState();
    fixture.detectChanges();
    expect(host.querySelector('.add-property-btn')).toBeNull();
    expect(host.querySelector('.mobile-fab')).toBeNull();
    expect(host.querySelector('app-property-card button[color="warn"]')).toBeNull();
  });

  it('starts with properties and buildings collapsed and loads units on expansion', () => {
    const propertyToggles = Array.from(host.querySelectorAll<HTMLButtonElement>('.toggle-btn'));
    expect(propertyToggles.map((toggle) => toggle.getAttribute('aria-expanded'))).toEqual([
      'false',
      'false',
    ]);

    const headerToggle = host.querySelector<HTMLButtonElement>('.property-header-toggle')!;
    const chevron = host.querySelector('.property-chevron mat-icon')!;
    expect(chevron.textContent?.trim()).toBe('expand_more');
    expect(headerToggle.offsetWidth).toBe(headerToggle.parentElement!.clientWidth);
    expect(headerToggle.offsetHeight).toBe(headerToggle.parentElement!.clientHeight);
    headerToggle.click();
    fixture.detectChanges();
    expect(headerToggle.getAttribute('aria-expanded')).toBe('true');
    expect(chevron.textContent?.trim()).toBe('expand_less');
    const buildingToggle = host.querySelector<HTMLButtonElement>('.building-header-toggle')!;
    expect(buildingToggle.getAttribute('aria-expanded')).toBe('false');
    expect(loadUnits).not.toHaveBeenCalled();

    buildingToggle.click();
    fixture.detectChanges();
    expect(buildingToggle.getAttribute('aria-expanded')).toBe('true');
    expect(loadUnits).toHaveBeenCalledOnceWith(1, 1);

    headerToggle.click();
    fixture.detectChanges();
    expect(headerToggle.getAttribute('aria-expanded')).toBe('false');
    expect(chevron.textContent?.trim()).toBe('expand_more');
    expect(host.querySelector('.building-card')).toBeNull();
  });

  it('toggles the Active filter and clears it when filters are reset', () => {
    const pill = host.querySelector<HTMLButtonElement>('.stat-chip.active')!;
    const total = host.querySelector<HTMLButtonElement>('.stat-chip.total')!;
    const visibleProperties = () =>
      Array.from(host.querySelectorAll('.property-name'), (title) => title.textContent?.trim());

    expect(visibleProperties()).toEqual(['Active property', 'Inactive property']);
    expect(total.getAttribute('aria-pressed')).toBe('true');
    pill.click();
    fixture.detectChanges();
    expect(pill.getAttribute('aria-pressed')).toBe('true');
    expect(total.getAttribute('aria-pressed')).toBe('false');
    expect(visibleProperties()).toEqual(['Active property']);

    fixture.componentInstance.searchQuery.set('Inactive');
    fixture.detectChanges();
    expect(visibleProperties()).toEqual([]);
    pill.click();
    fixture.detectChanges();
    expect(pill.getAttribute('aria-pressed')).toBe('false');
    expect(visibleProperties()).toEqual(['Inactive property']);

    total.click();
    fixture.detectChanges();
    expect(total.getAttribute('aria-pressed')).toBe('true');
    expect(visibleProperties()).toEqual(['Active property', 'Inactive property']);

    pill.click();
    fixture.detectChanges();
    total.click();
    fixture.detectChanges();
    expect(pill.getAttribute('aria-pressed')).toBe('false');
    expect(visibleProperties()).toEqual(['Active property', 'Inactive property']);

    pill.click();
    host.querySelector<HTMLButtonElement>('.reset-btn')!.click();
    fixture.detectChanges();
    expect(pill.getAttribute('aria-pressed')).toBe('false');
    expect(visibleProperties()).toEqual(['Active property', 'Inactive property']);
  });
});
