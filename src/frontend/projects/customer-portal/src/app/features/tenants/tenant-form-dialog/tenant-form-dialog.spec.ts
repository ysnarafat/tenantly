import { AttachmentChecklistService } from '../../../core/services/attachment-checklist.service';
import { AttachmentService } from '../../../core/services/attachment.service';
import { TranslateModule } from '@ngx-translate/core';
import { ComponentFixture, TestBed } from '@angular/core/testing';
import { TenantFormDialogComponent } from './tenant-form-dialog';
import { FormBuilder, ReactiveFormsModule } from '@angular/forms';
import { MatDialogRef, MAT_DIALOG_DATA, MatDialogModule } from '@angular/material/dialog';
import { of } from 'rxjs';
import { Tenant } from '../../../core/models/tenant.model';
import { TenantService } from '../../../core/services/tenant.service';
import { MfaService } from '../../../core/services/mfa.service';
import { PermissionService } from '../../../core/services/permission.service';

describe('TenantFormDialogComponent', () => {
  let component: TenantFormDialogComponent;
  let fixture: ComponentFixture<TenantFormDialogComponent>;
  let dialogRefSpy: jasmine.SpyObj<MatDialogRef<TenantFormDialogComponent>>;
  let tenantServiceSpy: jasmine.SpyObj<TenantService>;
  let mfaServiceSpy: jasmine.SpyObj<MfaService>;

  const mockTenant: Tenant = {
    id: 1,
    name: 'John Doe',
    tenant_type: 'Individual',
    email: 'john@example.com',
    phone_number: '1234567890',
    nid_last_four: 'D123',
    address: '123 Main St',
    active: true,
    created_at: new Date().toISOString(),
    updated_at: new Date().toISOString(),
  };

  beforeEach(async () => {
    dialogRefSpy = jasmine.createSpyObj('MatDialogRef', ['close']);
    tenantServiceSpy = jasmine.createSpyObj('TenantService', ['getTenantNid']);
    tenantServiceSpy.getTenantNid.and.returnValue(of({ nid_number: 'NID123' }));
    mfaServiceSpy = jasmine.createSpyObj('MfaService', ['ensureStepUp', 'clearStepUp']);
    mfaServiceSpy.ensureStepUp.and.returnValue(of('step-up-token'));

    await TestBed.configureTestingModule({
      imports: [
        TenantFormDialogComponent,
        TranslateModule.forRoot(),
        ReactiveFormsModule,
        MatDialogModule,
      ],
      providers: [
        {
          provide: AttachmentChecklistService,
          useValue: {
            checklist: () =>
              of({ configured: false, complete: false, required: 0, provided: 0, items: [] }),
          },
        },
        { provide: AttachmentService, useValue: { listEntityFiles: () => of([]) } },
        FormBuilder,
        {
          provide: PermissionService,
          useValue: {
            isSuperAdmin: () => false,
            isOrgAdmin: () => false,
            isAdmin: () => true,
            isPropertyManager: () => false,
          },
        },
        { provide: MatDialogRef, useValue: dialogRefSpy },
        { provide: MAT_DIALOG_DATA, useValue: { mode: 'create' } },
        { provide: TenantService, useValue: tenantServiceSpy },
        { provide: MfaService, useValue: mfaServiceSpy },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(TenantFormDialogComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it('should create', () => {
    expect(component).toBeTruthy();
  });

  it('should initialize form in create mode', () => {
    expect(component.tenantForm.get('name')?.value).toBe('');
    expect(component.tenantForm.get('tenant_type')?.value).toBe('Individual');
    expect(component.isEditMode).toBeFalse();
    expect(component.dialogTitle).toBe('Add New Tenant');
  });

  it('should initialize form in edit mode with data', () => {
    // Re-configure for edit mode
    TestBed.resetTestingModule();
    TestBed.configureTestingModule({
      imports: [
        TenantFormDialogComponent,
        TranslateModule.forRoot(),
        ReactiveFormsModule,
        MatDialogModule,
      ],
      providers: [
        {
          provide: AttachmentChecklistService,
          useValue: {
            checklist: () =>
              of({ configured: false, complete: false, required: 0, provided: 0, items: [] }),
          },
        },
        { provide: AttachmentService, useValue: { listEntityFiles: () => of([]) } },
        FormBuilder,
        {
          provide: PermissionService,
          useValue: {
            isSuperAdmin: () => false,
            isOrgAdmin: () => false,
            isAdmin: () => true,
            isPropertyManager: () => false,
          },
        },
        { provide: MatDialogRef, useValue: dialogRefSpy },
        { provide: MAT_DIALOG_DATA, useValue: { mode: 'edit', tenant: mockTenant } },
        { provide: TenantService, useValue: tenantServiceSpy },
        { provide: MfaService, useValue: mfaServiceSpy },
      ],
    });

    const editFixture = TestBed.createComponent(TenantFormDialogComponent);
    const editComponent = editFixture.componentInstance;
    editFixture.detectChanges();

    expect(editComponent.tenantForm.get('name')?.value).toBe(mockTenant.name);
    expect(editComponent.tenantForm.get('email')?.value).toBe(mockTenant.email);
    expect(editComponent.isEditMode).toBeTrue();
    expect(editComponent.dialogTitle).toBe('Edit Tenant');
  });

  it('should mark form as invalid when required fields are empty', () => {
    component.tenantForm.patchValue({
      name: '',
      tenant_type: '',
    });
    expect(component.tenantForm.valid).toBeFalse();
  });

  it('should validate email format', () => {
    const emailControl = component.tenantForm.get('email');
    emailControl?.setValue('invalid-email');
    expect(emailControl?.valid).toBeFalse();
    expect(emailControl?.errors?.['email']).toBeTruthy();

    emailControl?.setValue('valid@example.com');
    expect(emailControl?.valid).toBeTrue();
  });

  it('should close dialog with form value on valid submit', () => {
    const formData = {
      name: 'Jane Doe',
      tenant_type: 'Individual',
      email: 'jane@example.com',
      phone_number: '9876543210',
      nid_number: 'NID456',
      address: '456 Elm St',
    };

    component.tenantForm.patchValue(formData);
    component.onSubmit();

    expect(dialogRefSpy.close).toHaveBeenCalledWith(jasmine.objectContaining(formData));
  });

  it('should not close dialog on invalid submit', () => {
    component.tenantForm.patchValue({ name: '' });
    component.onSubmit();

    expect(dialogRefSpy.close).not.toHaveBeenCalled();
    expect(component.tenantForm.get('name')?.touched).toBeTrue();
  });
});
