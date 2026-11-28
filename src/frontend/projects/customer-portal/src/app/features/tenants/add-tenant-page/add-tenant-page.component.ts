import { Component, OnInit, inject } from '@angular/core';

import {
  FormBuilder,
  FormGroup,
  FormsModule,
  Validators,
  ReactiveFormsModule,
} from '@angular/forms';
import { Router, RouterModule } from '@angular/router';
import { MatFormFieldModule } from '@angular/material/form-field';
import { MatInputModule } from '@angular/material/input';
import { MatSelectModule } from '@angular/material/select';
import { MatButtonModule } from '@angular/material/button';
import { MatIconModule } from '@angular/material/icon';
import { MatSnackBar, MatSnackBarModule } from '@angular/material/snack-bar';
import { TenantService } from '../../../core/services/tenant.service';
import { CreateTenantRequest } from '../../../core/models/tenant.model';

export type TenantType = 'Individual' | 'Business';

export type DocumentCategory = 'nid' | 'trade_license' | 'passport' | 'authorization' | 'other';

export interface RelationOption {
  value: string;
  label: string;
}

export interface DocumentCategoryOption {
  value: DocumentCategory;
  label: string;
}

export interface TenantDocumentItem {
  id: string;
  file?: File;
  name: string;
  sizeLabel: string;
  category: DocumentCategory;
  isPdf: boolean;
}

export interface AddTenantFormData {
  type: TenantType;
  name: string;
  companyName?: string;
  tradeLicenseNo?: string;
  nid: string;
  phone: string;
  email?: string;
  address?: string;
  emergencyContactName?: string;
  emergencyContactRelation?: string;
  emergencyContactPhone?: string;
  emergencyContactEmail?: string;
  emergencyContactAddress?: string;
  notes?: string;
  documents?: TenantDocumentItem[];
}

@Component({
  selector: 'app-add-tenant-page',
  standalone: true,
  imports: [
    FormsModule,
    ReactiveFormsModule,
    RouterModule,
    MatFormFieldModule,
    MatInputModule,
    MatSelectModule,
    MatButtonModule,
    MatIconModule,
    MatSnackBarModule,
  ],
  templateUrl: './add-tenant-page.component.html',
  styleUrls: ['./add-tenant-page.component.scss'],
})
export class AddTenantPageComponent implements OnInit {
  private fb = inject(FormBuilder);
  private router = inject(Router);
  private snackBar = inject(MatSnackBar);
  private tenantService = inject(TenantService);

  tenantForm!: FormGroup;
  isSubmitting = false;
  isDragOver = false;

  readonly relationOptions: RelationOption[] = [
    { value: 'spouse', label: 'Spouse' },
    { value: 'parent', label: 'Parent' },
    { value: 'sibling', label: 'Sibling' },
    { value: 'colleague', label: 'Colleague' },
    { value: 'friend', label: 'Friend' },
    { value: 'other', label: 'Other' },
  ];

  readonly documentCategories: DocumentCategoryOption[] = [
    { value: 'nid', label: 'National ID (NID)' },
    { value: 'trade_license', label: 'Trade License' },
    { value: 'passport', label: 'Passport / Photo' },
    { value: 'authorization', label: 'Authorization Letter' },
    { value: 'other', label: 'Other' },
  ];

  attachedDocuments: TenantDocumentItem[] = [];

  ngOnInit(): void {
    this.initForm();
  }

  private initForm(): void {
    this.tenantForm = this.fb.group({
      type: ['Individual' as TenantType, Validators.required],
      name: ['', [Validators.required, Validators.minLength(3)]],
      companyName: [''],
      tradeLicenseNo: [''],
      nid: ['', [Validators.required, Validators.pattern(/^[0-9]{10,17}$/)]],
      phone: ['', [Validators.required, Validators.pattern(/^(?:\+?880|0)?1[3-9]\d{8}$/)]],
      email: ['', [Validators.email]],
      address: [''],
      emergencyContactName: [''],
      emergencyContactRelation: ['spouse'],
      emergencyContactPhone: ['', [Validators.pattern(/^(?:\+?880|0)?1[3-9]\d{8}$/)]],
      emergencyContactEmail: ['', [Validators.email]],
      emergencyContactAddress: [''],
      notes: [''],
    });

    this.tenantForm.get('type')?.valueChanges.subscribe((type: TenantType) => {
      const companyControl = this.tenantForm.get('companyName');
      const tradeLicenseControl = this.tenantForm.get('tradeLicenseNo');

      if (type === 'Business') {
        companyControl?.setValidators([Validators.required]);
        tradeLicenseControl?.setValidators([Validators.required]);
      } else {
        companyControl?.clearValidators();
        tradeLicenseControl?.clearValidators();
      }
      companyControl?.updateValueAndValidity();
      tradeLicenseControl?.updateValueAndValidity();
    });
  }

  get isBusiness(): boolean {
    return this.tenantForm.get('type')?.value === 'Business';
  }

  selectTenantType(type: TenantType): void {
    this.tenantForm.patchValue({ type });
  }

  onFilesSelected(event: Event): void {
    const input = event.target as HTMLInputElement;
    if (input.files?.length) {
      this.appendFiles(input.files);
      input.value = '';
    }
  }

  onDragOver(event: DragEvent): void {
    event.preventDefault();
    this.isDragOver = true;
  }

  onDragLeave(): void {
    this.isDragOver = false;
  }

  onDrop(event: DragEvent): void {
    event.preventDefault();
    this.isDragOver = false;
    if (event.dataTransfer?.files?.length) {
      this.appendFiles(event.dataTransfer.files);
    }
  }

  private appendFiles(fileList: FileList): void {
    const maxBytes = 10 * 1024 * 1024;

    Array.from(fileList).forEach((file) => {
      if (file.size > maxBytes) {
        this.snackBar.open(`"${file.name}" exceeds the 10 MB limit.`, 'Dismiss', {
          duration: 3500,
        });
        return;
      }

      const lower = file.name.toLowerCase();
      const defaultCategory: DocumentCategory = lower.includes('nid')
        ? 'nid'
        : lower.includes('trade') || lower.includes('license')
          ? 'trade_license'
          : lower.includes('passport') || lower.includes('photo')
            ? 'passport'
            : 'other';

      this.attachedDocuments.push({
        id: `${Date.now()}-${Math.random().toString(36).slice(2, 7)}`,
        file,
        name: file.name,
        sizeLabel: this.formatFileSize(file.size),
        category: defaultCategory,
        isPdf: lower.endsWith('.pdf'),
      });
    });
  }

  removeDocument(id: string): void {
    this.attachedDocuments = this.attachedDocuments.filter((doc) => doc.id !== id);
  }

  private formatFileSize(bytes: number): string {
    const kb = Math.max(1, Math.round(bytes / 1024));
    return kb >= 1024 ? `${(kb / 1024).toFixed(1)} MB` : `${kb} KB`;
  }

  onSubmit(): void {
    if (this.tenantForm.invalid) {
      this.tenantForm.markAllAsTouched();
      return;
    }

    this.isSubmitting = true;
    const formVal = this.tenantForm.getRawValue() as AddTenantFormData;

    const createTenantRequest: CreateTenantRequest = {
      name: formVal.name,
      tenant_type: formVal.type as TenantType,
      phone_number: formVal.phone,
      email: formVal.email || '',
      nid_number: formVal.nid,
      address: formVal.address || '',
    };

    this.tenantService.createTenant(createTenantRequest).subscribe({
      next: (createdTenant) => {
        this.isSubmitting = false;
        this.snackBar.open(`Tenant "${createdTenant.name}" created`, 'Dismiss', {
          duration: 3000,
        });
        this.router.navigate(['/tenants']);
      },
      error: (error) => {
        this.isSubmitting = false;
        this.snackBar.open('Failed to create tenant', 'Dismiss', {
          duration: 3000,
        });
        console.error('Tenant creation failed:', error);
      },
    });
  }

  onCancel(): void {
    this.router.navigate(['/tenants']);
  }
}
