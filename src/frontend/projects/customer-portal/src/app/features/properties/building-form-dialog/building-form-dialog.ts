import { Component, inject, OnInit, signal } from '@angular/core';

import { FormBuilder, FormGroup, Validators, ReactiveFormsModule } from '@angular/forms';
import { MatDialogRef, MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatButtonModule } from '@angular/material/button';
import { MatSelectModule } from '@angular/material/select';
import { MatIconModule } from '@angular/material/icon';
import { MatChipsModule } from '@angular/material/chips';
import { MatProgressSpinnerModule } from '@angular/material/progress-spinner';
import { MatSnackBar } from '@angular/material/snack-bar';
import { TranslateModule } from '@ngx-translate/core';
import {
  Building,
  BuildingMetadata,
  BuildingType,
  CreateBuildingRequest,
  Property,
} from '../../../core/models';
import { BuildingService } from '../../../core/services/building.service';
import { notifyError } from '../../../shared/utils/notify.utils';
import { PropertyAttachmentPicker } from '../property-attachment-picker/property-attachment-picker';

export interface BuildingFormDialogData {
  building?: Building;
  property: Property;
  mode: 'create' | 'edit';
  onDelete?: () => void;
}

@Component({
  selector: 'app-building-form-dialog',
  standalone: true,
  imports: [
    ReactiveFormsModule,
    MatDialogModule,
    MatFormFieldModule,
    MatInputModule,
    MatButtonModule,
    MatSelectModule,
    MatIconModule,
    MatChipsModule,
    MatProgressSpinnerModule,
    TranslateModule,
    PropertyAttachmentPicker,
  ],
  templateUrl: './building-form-dialog.html',
  styleUrl: '../property-dialog.scss',
})
export class BuildingFormDialogComponent implements OnInit {
  private fb = inject(FormBuilder);
  private dialogRef = inject(MatDialogRef<BuildingFormDialogComponent>);
  private buildingService = inject(BuildingService);
  private snackBar = inject(MatSnackBar);
  public data = inject<BuildingFormDialogData>(MAT_DIALOG_DATA);

  buildingForm!: FormGroup;
  buildingTypes: BuildingType[] = ['Residential', 'Commercial', 'Mixed'];
  readonly amenityOptions = [
    'security',
    'generator',
    'parking',
    'rooftop_garden',
    'gym',
    'water_tank',
  ];
  currentYear = new Date().getFullYear();
  loading = signal(false);

  private codeUserEdited = false;

  ngOnInit() {
    this.initializeForm();

    if (!this.isEditMode) {
      this.buildingForm.get('building_name')!.valueChanges.subscribe((name: string) => {
        if (!this.codeUserEdited && name) {
          const code = this.generateBuildingCode(name);
          this.buildingForm.get('building_code')!.setValue(code, { emitEvent: false });
        }
      });

      this.buildingForm.get('building_code')!.valueChanges.subscribe(() => {
        this.codeUserEdited = true;
      });
    }
  }

  private initializeForm() {
    const building = this.data.building;

    this.buildingForm = this.fb.group({
      building_name: [
        building?.building_name || '',
        [Validators.required, Validators.minLength(3), Validators.maxLength(100)],
      ],
      building_code: [
        building?.building_code || '',
        [Validators.required, Validators.pattern(/^[A-Z0-9-]+$/)],
      ],
      building_type: [building?.building_type || 'Residential', [Validators.required]],
      total_floors: [
        building?.total_floors ?? 1,
        [Validators.required, Validators.min(1), Validators.max(200)],
      ],
      active_status: [building?.active_status ?? true],
      planned_units: [
        building?.metadata?.['planned_units'] ?? null,
        [Validators.min(1), Validators.pattern(/^\d+$/)],
      ],
      elevator_count: [
        building?.metadata?.['elevator_count'] ?? (building?.has_elevator ? 1 : 0),
        [Validators.required, Validators.min(0), Validators.pattern(/^\d+$/)],
      ],
      parking_spaces: [
        building?.metadata?.parking_spaces ?? null,
        [Validators.min(0), Validators.pattern(/^\d+$/)],
      ],
      address_override: [building?.metadata?.['address_override'] ?? '', Validators.maxLength(180)],
      amenities: [building?.metadata?.amenities ?? []],
      notes: [building?.metadata?.['notes'] ?? '', Validators.maxLength(500)],
      construction_year: [
        building?.construction_year || null,
        [Validators.min(1800), Validators.max(this.currentYear + 5)],
      ],
    });

    if (this.isEditMode) {
      this.buildingForm.get('building_code')?.disable();
    }
  }

  private generateBuildingCode(name: string): string {
    const initials = name
      .split(/\s+/)
      .filter((w) => w.length > 0)
      .map((w) => w[0].toUpperCase())
      .join('');
    return initials ? `${initials}-001` : '';
  }

  onSubmit() {
    if (this.loading()) return;

    if (this.buildingForm.invalid) {
      Object.keys(this.buildingForm.controls).forEach((key) => {
        this.buildingForm.get(key)?.markAsTouched();
      });
      return;
    }

    const {
      building_code,
      active_status,
      planned_units,
      elevator_count,
      parking_spaces,
      address_override,
      amenities,
      notes,
      ...fields
    } = this.buildingForm.getRawValue();
    const metadata: BuildingMetadata = {
      ...this.data.building?.metadata,
      planned_units,
      elevator_count,
      address_override: typeof address_override === 'string' ? address_override.trim() : '',
      notes: typeof notes === 'string' ? notes.trim() : '',
      amenities: [
        ...new Set<string>([
          ...(this.data.building?.metadata?.amenities ?? []).filter(
            (value) => !this.amenityOptions.includes(value)
          ),
          ...amenities,
        ]),
      ],
    };
    if (parking_spaces === null) delete metadata.parking_spaces;
    else metadata.parking_spaces = parking_spaces;
    const details = { ...fields, has_elevator: elevator_count > 0, metadata };

    if (this.isEditMode) {
      this.dialogRef.close({ ...details, active_status });
      return;
    }

    const payload: CreateBuildingRequest = {
      ...details,
      building_code,
      property_id: this.data.property.id,
    };

    this.loading.set(true);
    this.dialogRef.disableClose = true;
    this.buildingService.createBuilding(payload).subscribe({
      next: (building) => {
        this.loading.set(false);
        this.dialogRef.close(building);
      },
      error: (err) => {
        this.loading.set(false);
        this.dialogRef.disableClose = false;
        if (err?.error?.code === 'BUILDING_CODE_EXISTS') {
          const codeControl = this.buildingForm.get('building_code')!;
          codeControl.setErrors({
            serverError: 'Building code already exists — try a different one',
          });
          codeControl.markAsTouched();
          this.codeUserEdited = true;
        } else {
          notifyError(this.snackBar, 'Failed to create building');
        }
      },
    });
  }

  requestDelete() {
    const onDelete = this.data.onDelete;
    if (!this.isEditMode || !onDelete) return;
    this.dialogRef.afterClosed().subscribe(() => onDelete());
    this.dialogRef.close();
  }

  onCancel() {
    this.dialogRef.close();
  }

  getErrorMessage(fieldName: string): string {
    const control = this.buildingForm.get(fieldName);
    if (!control || !control.errors || !control.touched) return '';

    if (control.errors['serverError']) return control.errors['serverError'];
    if (control.errors['required']) return `${this.getFieldLabel(fieldName)} is required`;
    if (control.errors['minlength'])
      return `Minimum length is ${control.errors['minlength'].requiredLength}`;
    if (control.errors['maxlength'])
      return `Maximum length is ${control.errors['maxlength'].requiredLength}`;
    if (control.errors['min']) return `Minimum value is ${control.errors['min'].min}`;
    if (control.errors['max']) return `Maximum value is ${control.errors['max'].max}`;
    if (control.errors['pattern'] && fieldName === 'building_code')
      return 'Only uppercase letters, numbers, and hyphens allowed';
    return 'Invalid value';
  }

  private getFieldLabel(fieldName: string): string {
    const labels: Record<string, string> = {
      building_name: 'Building Name',
      building_code: 'Building Code',
      building_type: 'Building Type',
      total_floors: 'Total Floors',
      has_elevator: 'Has Elevator',
      construction_year: 'Construction Year',
    };
    return labels[fieldName] || fieldName;
  }

  get isEditMode(): boolean {
    return this.data.mode === 'edit';
  }

  get dialogTitle(): string {
    return this.isEditMode ? 'Edit Building' : 'Add New Building';
  }

  get propertyName(): string {
    return this.data.property.property_name;
  }
}
