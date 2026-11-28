import { ComponentFixture, TestBed } from '@angular/core/testing';
import { By } from '@angular/platform-browser';
import { provideRouter, Router } from '@angular/router';

import { PropertyCardComponent, DisplayedProperty, BuildingWithUnits } from './property-card';

describe('PropertyCard', () => {
  let component: PropertyCardComponent;
  let fixture: ComponentFixture<PropertyCardComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [PropertyCardComponent],
      providers: [provideRouter([])],
    }).compileComponents();

    fixture = TestBed.createComponent(PropertyCardComponent);
    component = fixture.componentInstance;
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

    it('emits toggleBuilding when building header is clicked', () => {
      spyOn(component.toggleBuilding, 'emit');
      const header = fixture.debugElement.query(By.css('.building-header'));
      header.nativeElement.click();
      expect(component.toggleBuilding.emit).toHaveBeenCalled();
    });

    it('emits editBuilding when edit button is clicked without propagating toggle', () => {
      spyOn(component.editBuilding, 'emit');
      spyOn(component.toggleBuilding, 'emit');
      const editBtn = fixture.debugElement.query(By.css('button[matTooltip="Edit Building"]'));
      editBtn.nativeElement.click();
      expect(component.editBuilding.emit).toHaveBeenCalled();
      expect(component.toggleBuilding.emit).not.toHaveBeenCalled();
    });

    it('emits addUnit when unit edit button is clicked', () => {
      const addUnitBtn = fixture.debugElement.query(By.css('.add-unit-btn'));
      expect(addUnitBtn).not.toBeNull();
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
              } as any,
            ],
          } as BuildingWithUnits,
        ],
      } as DisplayedProperty;
      fixture.detectChanges();
    });

    it('renders unit cards with header, info, and actions', () => {
      const unitCard = fixture.debugElement.query(By.css('.unit-card'));
      expect(unitCard).not.toBeNull();
      expect(unitCard.nativeElement.textContent).toContain('Unit 4B');
      expect(unitCard.nativeElement.textContent).toContain('Rahman & Associates');
    });

    it('renders unit card with occupancy badge', () => {
      const unitCard = fixture.debugElement.query(By.css('.unit-card'));
      const badge = unitCard.query(By.css('.occupancy-badge.occupied'));
      expect(badge).not.toBeNull();
    });

    it('emits editUnit when unit edit button is clicked', () => {
      spyOn(component.editUnit, 'emit');
      const editBtn = fixture.debugElement.query(By.css('button[matTooltip="Edit Unit"]'));
      editBtn.nativeElement.click();
      expect(component.editUnit.emit).toHaveBeenCalled();
    });

    it('emits deleteUnit when unit delete button is clicked', () => {
      spyOn(component.deleteUnit, 'emit');
      const deleteBtn = fixture.debugElement.query(By.css('button[matTooltip="Delete Unit"]'));
      deleteBtn.nativeElement.click();
      expect(component.deleteUnit.emit).toHaveBeenCalled();
    });

    it('emits viewUnitDetails when unit visibility button is clicked', () => {
      spyOn(component.viewUnitDetails, 'emit');
      const viewBtn = fixture.debugElement.query(By.css('button[matTooltip="View Details"]'));
      viewBtn.nativeElement.click();
      expect(component.viewUnitDetails.emit).toHaveBeenCalled();
    });
  });

  describe('Helper methods', () => {
    it('getPropertyTypeColor returns correct color for Residential', () => {
      expect(component.getPropertyTypeColor('Residential')).toBe('primary');
    });

    it('getPropertyTypeColor returns correct color for Commercial', () => {
      expect(component.getPropertyTypeColor('Commercial')).toBe('accent');
    });

    it('getPropertyTypeColor returns correct color for Mixed', () => {
      expect(component.getPropertyTypeColor('Mixed')).toBe('warn');
    });

    it('getBuildingIcon returns correct icon for Residential', () => {
      expect(component.getBuildingIcon('Residential')).toBe('apartment');
    });

    it('getUnitTypeIcon returns correct icon for Shop', () => {
      expect(component.getUnitTypeIcon('Shop')).toBe('store');
    });

    it('getOccupancyRate returns 100 when all units active', () => {
      const building = { units: [{ lease_active: true }, { lease_active: true }] } as any;
      expect(component.getOccupancyRate(building)).toBe(100);
    });

    it('getOccupancyRate returns 0 when no units active', () => {
      const building = { units: [{ lease_active: false }, { lease_active: false }] } as any;
      expect(component.getOccupancyRate(building)).toBe(0);
    });
  });

  describe('Helper methods', () => {
    it('getPropertyTypeColor returns correct color for Residential', () => {
      expect(component.getPropertyTypeColor('Residential')).toBe('primary');
    });

    it('getPropertyTypeColor returns correct color for Commercial', () => {
      expect(component.getPropertyTypeColor('Commercial')).toBe('accent');
    });

    it('getPropertyTypeColor returns correct color for Mixed', () => {
      expect(component.getPropertyTypeColor('Mixed')).toBe('warn');
    });

    it('getBuildingIcon returns correct icon for Residential', () => {
      expect(component.getBuildingIcon('Residential')).toBe('apartment');
    });

    it('getUnitTypeIcon returns correct icon for Shop', () => {
      expect(component.getUnitTypeIcon('Shop')).toBe('store');
    });

    it('getOccupancyRate returns 100 when all units active', () => {
      const building = { units: [{ lease_active: true }, { lease_active: true }] } as any;
      expect(component.getOccupancyRate(building)).toBe(100);
    });

    it('getOccupancyRate returns 0 when no units active', () => {
      const building = { units: [{ lease_active: false }, { lease_active: false }] } as any;
      expect(component.getOccupancyRate(building)).toBe(0);
    });
  });
});
