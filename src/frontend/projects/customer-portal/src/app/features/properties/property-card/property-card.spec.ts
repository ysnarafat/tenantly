import { ComponentFixture, TestBed } from '@angular/core/testing';
import { firstValueFrom } from 'rxjs';
import { By } from '@angular/platform-browser';
import { provideTranslateService, TranslateService } from '@ngx-translate/core';

import { PropertyCardComponent, DisplayedProperty, BuildingWithUnits } from './property-card';

describe('PropertyCard', () => {
  let component: PropertyCardComponent;
  let fixture: ComponentFixture<PropertyCardComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PropertyCardComponent],
      providers: [provideTranslateService()],
    }).compileComponents();

    const translate = TestBed.inject(TranslateService);
    translate.setTranslation('en', {
      PROPERTY_LIST: {
        CARD: {
          SHOW_BUILDINGS: 'Show Buildings',
          HIDE_BUILDINGS: 'Hide Buildings',
          OCCUPIED_UNITS: '{{occupied}} of {{total}} units occupied',
        },
      },
    });
    await firstValueFrom(translate.use('en'));

    fixture = TestBed.createComponent(PropertyCardComponent);
    component = fixture.componentInstance;
    component.canDelete = true;
    component.property = {
      id: 1,
      property_name: 'Test Property',
      address: '123 Test St',
      property_type: 'Residential',
      expanded: false,
    } as DisplayedProperty;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('hides destructive property, building and unit actions without admin permission', () => {
    component.canDelete = false;
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('.actions-right button[color="warn"]')).toBeNull();
  });

  describe('Delete action consistency (matching Tenant/Lease)', () => {
    it('renders the delete button with color="warn"', () => {
      const deleteButton = fixture.debugElement.query(
        By.css('mat-card-actions button[color="warn"]')
      );

      expect(deleteButton).withContext('delete button should exist').not.toBeNull();
    });

    it('renders the delete button with the shared "delete" icon', () => {
      const deleteButton = fixture.debugElement.query(
        By.css('mat-card-actions button[color="warn"]')
      );
      const icon = deleteButton.query(By.css('mat-icon'));

      expect(icon.nativeElement.textContent.trim()).toBe('delete');
    });
  });

  describe('Toggle property expansion', () => {
    it('renders toggle button showing "Show Buildings" when collapsed', () => {
      const toggleBtn = fixture.debugElement.query(By.css('.toggle-btn'));
      expect(toggleBtn).not.toBeNull();
      expect(toggleBtn.nativeElement.textContent).toContain('Show Buildings');
    });

    it('renders toggle button showing "Hide Buildings" when expanded', () => {
      component.property = { ...component.property, expanded: true } as DisplayedProperty;
      fixture.detectChanges();

      const toggleBtn = fixture.debugElement.query(By.css('.toggle-btn'));
      expect(toggleBtn.nativeElement.textContent).toContain('Hide Buildings');
    });

    it('emits toggleProperty when toggle button is clicked', () => {
      spyOn(component.toggleProperty, 'emit');
      const toggleBtn = fixture.debugElement.query(By.css('.toggle-btn'));
      toggleBtn.nativeElement.click();
      expect(component.toggleProperty.emit).toHaveBeenCalled();
    });

    it('emits editProperty when edit button is clicked', () => {
      spyOn(component.editProperty, 'emit');
      const editBtn = fixture.debugElement.query(By.css('.actions-right button:first-child'));
      editBtn.nativeElement.click();
      expect(component.editProperty.emit).toHaveBeenCalled();
    });

    it('emits deleteProperty when delete button is clicked', () => {
      spyOn(component.deleteProperty, 'emit');
      const deleteBtn = fixture.debugElement.query(By.css('.actions-right button[color="warn"]'));
      deleteBtn.nativeElement.click();
      expect(component.deleteProperty.emit).toHaveBeenCalled();
    });
  });

  describe('Building section when expanded', () => {
    beforeEach(() => {
      component.property = {
        ...component.property,
        expanded: true,
        buildings: [
          {
            id: 7,
            building_name: 'Block A',
            building_code: 'BLK-A',
            building_type: 'Residential',
            active_status: true,
            expanded: false,
            unitCount: 300,
            occupiedCount: 1,
          } as BuildingWithUnits,
        ],
      } as DisplayedProperty;
      fixture.detectChanges();
    });

    it('renders buildings section header', () => {
      const header = fixture.debugElement.query(By.css('.buildings-header'));
      expect(header).not.toBeNull();
    });

    it('renders building card with name and code', () => {
      const card = fixture.debugElement.query(By.css('.building-card'));
      expect(card).not.toBeNull();
      expect(card.nativeElement.textContent).toContain('Block A');
      expect(card.nativeElement.textContent).toContain('BLK-A');
    });

    it('emits addBuilding when "Add Building" button is clicked', () => {
      spyOn(component.addBuilding, 'emit');
      const btn = fixture.debugElement.query(By.css('.add-building-btn'));
      btn.nativeElement.click();
      expect(component.addBuilding.emit).toHaveBeenCalled();
    });

    it('emits toggleBuilding when the full header control is clicked', () => {
      spyOn(component.toggleBuilding, 'emit');
      const toggle = fixture.debugElement.query(By.css('.building-header-toggle'))
        .nativeElement as HTMLButtonElement;
      expect(toggle.offsetWidth).toBe(toggle.parentElement!.clientWidth);
      expect(toggle.offsetHeight).toBe(toggle.parentElement!.clientHeight);
      toggle.click();
      expect(component.toggleBuilding.emit).toHaveBeenCalled();
    });

    it('emits editBuilding when edit button is clicked without propagating toggle', () => {
      spyOn(component.editBuilding, 'emit');
      spyOn(component.toggleBuilding, 'emit');
      const editBtn = fixture.debugElement.query(
        By.css('button[aria-label="PROPERTY_LIST.CARD.EDIT_BUILDING"]')
      );
      editBtn.nativeElement.click();
      expect(component.editBuilding.emit).toHaveBeenCalled();
      expect(component.toggleBuilding.emit).not.toHaveBeenCalled();
    });

    it('emits deleteBuilding without toggling expansion', () => {
      spyOn(component.deleteBuilding, 'emit');
      spyOn(component.toggleBuilding, 'emit');
      const button = fixture.debugElement.query(
        By.css('button[aria-label="PROPERTY_LIST.CARD.DELETE_BUILDING"]')
      );
      button.nativeElement.click();
      expect(component.deleteBuilding.emit).toHaveBeenCalledWith(component.property.buildings![0]);
      expect(component.toggleBuilding.emit).not.toHaveBeenCalled();
    });

    it('shows live occupancy while collapsed without an Add Unit action', () => {
      const summary = fixture.debugElement.query(By.css('.building-occupancy'));
      const progress = summary.query(By.css('mat-progress-bar'));

      expect(progress.nativeElement.getAttribute('aria-valuenow')).toBe('0');
      expect(summary.nativeElement.textContent).toContain('1 of 300 units occupied');
      expect(fixture.debugElement.query(By.css('.add-unit-btn'))).toBeNull();
    });
  });

  describe('Units section when building expanded', () => {
    beforeEach(() => {
      component.property = {
        ...component.property,
        expanded: true,
        buildings: [
          {
            id: 7,
            building_name: 'Block A',
            building_code: 'BLK-A',
            building_type: 'Residential',
            active_status: true,
            expanded: true,
            units: [
              {
                id: 101,
                building_id: 7,
                property_id: 1,
                unit_number: 'Unit 4B',
                unit_type: 'Office',
                active: true,
                created_at: '2024-01-01',
                updated_at: '2024-01-01',
                property_name: 'Test Property',
                building_name: 'Block A',
                building_code: 'BLK-A',
                tenant_name: 'Rahman & Associates',
                lease_active: true,
                metadata: { area_sqft: 1200, monthly_rent: 65000 },
              } as unknown as NonNullable<BuildingWithUnits['units']>[number],
            ],
          } as BuildingWithUnits,
        ],
      } as DisplayedProperty;
      fixture.detectChanges();
    });

    it('shows occupancy while expanded and opens the Add Unit action', () => {
      const building = component.property.buildings![0];
      const progress = fixture.debugElement.query(By.css('.building-occupancy mat-progress-bar'));
      expect(progress.nativeElement.getAttribute('aria-valuenow')).toBe('100');

      spyOn(component.addUnit, 'emit');
      fixture.debugElement.query(By.css('.add-unit-btn')).nativeElement.click();
      expect(component.addUnit.emit).toHaveBeenCalledWith({
        building,
        property: component.property,
      });
    });

    it('renders the unit and tenant in the table', () => {
      const unitCard = fixture.debugElement.query(By.css('.unit-row'));
      expect(unitCard).not.toBeNull();
      expect(unitCard.nativeElement.textContent).toContain('Unit 4B');
      expect(unitCard.nativeElement.textContent).toContain('Rahman & Associates');
    });

    it('fills the available width and keeps narrow layouts scrollable', () => {
      const host = fixture.nativeElement as HTMLElement;
      const scrollRegion = host.querySelector<HTMLElement>('.units-table-scroll')!;
      const table = scrollRegion.querySelector('table')!;

      host.style.width = '1100px';
      expect(table.offsetWidth).toBe(scrollRegion.clientWidth);

      host.style.width = '360px';
      expect(scrollRegion.offsetWidth).toBeLessThan(host.clientWidth);
      expect(scrollRegion.scrollWidth).toBeGreaterThan(scrollRegion.clientWidth);
    });

    it('keeps the header visible while scrolling a long unit list', () => {
      const building = component.property.buildings![0];
      const unit = building.units![0];
      component.property = {
        ...component.property,
        buildings: [
          {
            ...building,
            units: Array.from({ length: 20 }, (_, id) => ({ ...unit, id })),
          },
        ],
      };
      fixture.detectChanges();

      const host = fixture.nativeElement as HTMLElement;
      const scrollRegion = host.querySelector<HTMLElement>('.units-table-scroll')!;
      const header = scrollRegion.querySelector('th')!;
      const initialTop = header.getBoundingClientRect().top;

      scrollRegion.scrollTop = 160;

      expect(scrollRegion.scrollTop).toBe(160);
      expect(header.getBoundingClientRect().top).toBeCloseTo(initialTop, 0);
    });

    it('fits the filter pills and pager controls within a narrow card', () => {
      const host = fixture.nativeElement as HTMLElement;
      host.style.width = '360px';

      const filters = host.querySelector<HTMLElement>('.unit-filter-pills')!;
      const pills = Array.from(filters.querySelectorAll('button'), (pill) =>
        pill.getBoundingClientRect()
      );
      expect(pills.every((pill) => pill.top === pills[0].top && pill.height >= 44)).toBeTrue();
      expect(filters.scrollWidth).toBe(filters.clientWidth);

      const pager = host.querySelector<HTMLElement>('.units-paginator')!;
      const pageSize = pager.querySelector('.mat-mdc-paginator-page-size')!.getBoundingClientRect();
      const range = pager
        .querySelector('.mat-mdc-paginator-range-actions')!
        .getBoundingClientRect();
      const firstPage = pager.querySelector('.mat-mdc-paginator-navigation-first')!;
      expect(range.top).toBeGreaterThanOrEqual(pageSize.bottom);
      expect(getComputedStyle(firstPage).display).toBe('none');
      expect(pager.scrollWidth).toBe(pager.clientWidth);
    });

    it('paginates units and resets to the first page when filtering by status', () => {
      const building = component.property.buildings![0];
      const unit = building.units![0];
      const units = Array.from({ length: 13 }, (_, id) => ({
        ...unit,
        id,
        unit_number: String(100 + id),
        lease_active: id < 12,
      }));
      component.property = { ...component.property, buildings: [{ ...building, units }] };
      fixture.detectChanges();

      expect(fixture.debugElement.queryAll(By.css('.unit-row')).length).toBe(10);
      fixture.debugElement
        .query(By.css('.mat-mdc-paginator-navigation-next'))
        .nativeElement.click();
      fixture.detectChanges();
      expect(fixture.debugElement.queryAll(By.css('.unit-row')).length).toBe(3);

      fixture.debugElement.queryAll(By.css('.unit-filter-pill'))[2].nativeElement.click();
      fixture.detectChanges();
      const rows = fixture.debugElement.queryAll(By.css('.unit-row'));
      expect(rows.length).toBe(1);
      expect(rows[0].nativeElement.textContent).toContain('112');
      expect(component.unitViews().get(building.id)?.pageIndex).toBe(0);
    });

    it('renders the occupied badge in the unit row', () => {
      const unitCard = fixture.debugElement.query(By.css('.unit-row'));
      const badge = unitCard.query(By.css('.occupancy-badge.occupied'));
      expect(badge).not.toBeNull();
    });

    it('emits editUnit when unit edit button is clicked', () => {
      spyOn(component.editUnit, 'emit');
      const editBtn = fixture.debugElement.query(
        By.css('button[aria-label="PROPERTY_LIST.CARD.EDIT_UNIT"]')
      );
      editBtn.nativeElement.click();
      expect(component.editUnit.emit).toHaveBeenCalled();
    });

    it('emits deleteUnit when unit delete button is clicked', () => {
      spyOn(component.deleteUnit, 'emit');
      const deleteBtn = fixture.debugElement.query(
        By.css('button[aria-label="PROPERTY_LIST.CARD.DELETE_UNIT"]')
      );
      deleteBtn.nativeElement.click();
      expect(component.deleteUnit.emit).toHaveBeenCalled();
    });
  });

  describe('Helper methods', () => {
    it('getBuildingIcon returns correct icon for Residential', () => {
      expect(component.getBuildingIcon('Residential')).toBe('apartment');
    });

    it('getUnitTypeIcon returns correct icon for Shop', () => {
      expect(component.getUnitTypeIcon('Shop')).toBe('store');
    });

    it('getOccupancyRate returns 100 when all units active', () => {
      const building = {
        units: [{ lease_active: true }, { lease_active: true }],
      } as unknown as BuildingWithUnits;
      expect(component.getOccupancyRate(building)).toBe(100);
    });

    it('getOccupancyRate returns 0 when no units active', () => {
      const building = {
        units: [{ lease_active: false }, { lease_active: false }],
      } as unknown as BuildingWithUnits;
      expect(component.getOccupancyRate(building)).toBe(0);
    });
  });
});
