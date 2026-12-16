import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse } from '@angular/common/http';
import { MatDialogRef } from '@angular/material/dialog';
import { TranslateModule } from '@ngx-translate/core';
import { of, Subject, throwError } from 'rxjs';
import { AttachmentChecklistComponent } from './attachment-checklist.component';
import { ChecklistRequirementsDialog } from './checklist-requirements-dialog';
import {
  AttachmentChecklist,
  AttachmentChecklistService,
} from '../../../core/services/attachment-checklist.service';
import { PermissionService } from '../../../core/services/permission.service';

const missing: AttachmentChecklist = {
  configured: true,
  complete: false,
  provided: 0,
  required: 1,
  items: [
    {
      id: 2,
      name: 'Signed agreement',
      entity_type: 'lease',
      attachment_id: null,
      file_name: null,
      expiry_date: null,
      status: 'missing',
    },
  ],
};
const supplied: AttachmentChecklist = {
  ...missing,
  complete: true,
  provided: 1,
  items: [{ ...missing.items[0], attachment_id: 9, file_name: 'signed.pdf', status: 'provided' }],
};

describe('Paperwork checklist workflows', () => {
  let service: jasmine.SpyObj<AttachmentChecklistService>;
  let admin: boolean;
  beforeEach(() => {
    admin = true;
    service = jasmine.createSpyObj('AttachmentChecklistService', [
      'checklist',
      'assign',
      'requirements',
      'create',
      'update',
      'remove',
    ]);
    service.checklist.and.returnValue(of(missing));
    service.requirements.and.returnValue(of([]));
    TestBed.configureTestingModule({
      imports: [
        AttachmentChecklistComponent,
        ChecklistRequirementsDialog,
        TranslateModule.forRoot(),
      ],
      providers: [
        { provide: AttachmentChecklistService, useValue: service },
        {
          provide: PermissionService,
          useValue: { isAdmin: () => admin, isPropertyManager: () => false },
        },
        { provide: MatDialogRef, useValue: { close: jasmine.createSpy() } },
      ],
    });
  });
  it('shows the checklist for the selected record and reloads after assignment', () => {
    const fixture = TestBed.createComponent(AttachmentChecklistComponent);
    fixture.componentRef.setInput('entityType', 'lease');
    fixture.componentRef.setInput('entityId', 8);
    fixture.componentRef.setInput('attachments', [
      {
        id: 9,
        file_name: 'signed.pdf',
        content_type: 'application/pdf',
        file_size: 20,
        uploaded_at: '2026-12-16',
      },
    ]);
    fixture.detectChanges();
    expect(service.checklist).toHaveBeenCalledWith('lease', 8);
    expect(fixture.nativeElement.textContent).toContain('Signed agreement');
    service.assign.and.returnValue(of({}));
    service.checklist.and.returnValue(of(supplied));
    fixture.componentInstance.assign(missing.items[0], 9);
    expect(service.assign).toHaveBeenCalledWith('lease', 8, 2, 9);
    expect(fixture.componentInstance.checklist?.complete).toBeTrue();
    expect(fixture.componentInstance.saving).toBeFalse();
  });
  it('keeps a newer record checklist if the previous request returns late', () => {
    const old = new Subject<AttachmentChecklist>();
    const current = new Subject<AttachmentChecklist>();
    service.checklist.and.returnValues(old, current);
    const component = TestBed.createComponent(AttachmentChecklistComponent).componentInstance;
    component.entityId = 8;
    component.load();
    component.entityId = 10;
    component.load();
    current.next(missing);
    old.next(supplied);
    expect(component.checklist).toEqual(missing);
  });
  it('shows read-only results without an assignment control for an accountant', () => {
    admin = false;
    service.checklist.and.returnValue(of(supplied));
    const fixture = TestBed.createComponent(AttachmentChecklistComponent);
    fixture.componentRef.setInput('entityType', 'lease');
    fixture.componentRef.setInput('entityId', 8);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector('mat-select')).toBeNull();
    expect(fixture.nativeElement.textContent).toContain('signed.pdf');
    fixture.componentInstance.assign(missing.items[0], 9);
    expect(service.assign).not.toHaveBeenCalled();
  });
  it('waits for the server before marking an item supplied and supports clearing it', () => {
    const response = new Subject<object>();
    service.assign.and.returnValue(response);
    const component = TestBed.createComponent(AttachmentChecklistComponent).componentInstance;
    component.entityType = 'lease';
    component.entityId = 8;
    component.load();
    component.assign(missing.items[0], 9);
    expect(component.checklist?.complete).toBeFalse();
    expect(component.saving).toBeTrue();
    response.error(new HttpErrorResponse({ status: 404 }));
    expect(component.failed).toBeTrue();
    expect(component.checklist?.complete).toBeFalse();
    component.load();
    service.assign.and.returnValue(of({}));
    component.assign(supplied.items[0], 0);
    expect(service.assign).toHaveBeenCalledWith('lease', 8, 2, null);
  });
  it('reports duplicate requirement names and keeps the name ready to edit', () => {
    service.create.and.returnValue(
      throwError(
        () => new HttpErrorResponse({ status: 409, error: { code: 'REQUIREMENT_DUPLICATE' } })
      )
    );
    const component = TestBed.createComponent(ChecklistRequirementsDialog).componentInstance;
    component.newName = '  Identity evidence  ';
    component.add();
    expect(service.create).toHaveBeenCalledWith('tenant', 'Identity evidence');
    expect(component.error).toBe('CHECKLIST.ERRORS.DUPLICATE');
    expect(component.newName).toBe('  Identity evidence  ');
    expect(component.saving).toBeFalse();
  });
  it('preserves unsaved names and a new requirement draft when saving another row', () => {
    const component = TestBed.createComponent(ChecklistRequirementsDialog).componentInstance;
    const first = { id: 1, entity_type: 'tenant' as const, name: 'Identity' };
    const second = { id: 2, entity_type: 'tenant' as const, name: 'Address' };
    component.requirements = [first, second];
    component.names = { 1: 'Identity evidence', 2: 'Address evidence draft' };
    component.newName = 'New draft';
    service.update.and.returnValue(of({}));
    component.rename(first);
    expect(service.update).toHaveBeenCalledWith(1, 'Identity evidence');
    expect(component.requirements[0].name).toBe('Identity evidence');
    expect(component.names[2]).toBe('Address evidence draft');
    expect(component.newName).toBe('New draft');
  });
});
