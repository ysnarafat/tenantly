import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { TranslateModule } from '@ngx-translate/core';
import { of, Subject } from 'rxjs';
import {
  AttachmentDocument,
  AttachmentService,
  AttachmentType,
  DocumentPage,
} from '../../../core/services/attachment.service';
import { PermissionService } from '../../../core/services/permission.service';
import { AttachmentList } from '../../../features/attachments/attachment-list/attachment-list';
import { DocumentDetailsDialog } from './document-details-dialog';
import { DocumentPickerDialog } from './document-picker-dialog';

const document: AttachmentDocument = {
  id: 42,
  file_name: 'agreement.pdf',
  content_type: 'application/pdf',
  file_size: 10,
  uploaded_at: '2026-12-15T00:00:00Z',
  attachment_type: AttachmentType.CONTRACT,
  description: '',
  tags: '',
  expiry_date: '2026-12-30',
  expiry_status: 'upcoming',
  links: [{ id: 7, entity_type: 'tenant', entity_id: 3, label: 'Tenant' }],
};
const page = (documents: AttachmentDocument[]): DocumentPage => ({
  attachments: documents,
  total: documents.length,
  page: 1,
  page_size: 20,
});

describe('Reusable document library', () => {
  let service: jasmine.SpyObj<AttachmentService>;
  beforeEach(() => {
    service = jasmine.createSpyObj('AttachmentService', [
      'listDocuments',
      'linkDocument',
      'updateDocument',
    ]);
    service.listDocuments.and.returnValue(of(page([])));
    TestBed.configureTestingModule({
      imports: [
        AttachmentList,
        DocumentPickerDialog,
        DocumentDetailsDialog,
        TranslateModule.forRoot(),
      ],
      providers: [
        { provide: AttachmentService, useValue: service },
        {
          provide: PermissionService,
          useValue: { isAdmin: () => true, isPropertyManager: () => false },
        },
        { provide: MAT_DIALOG_DATA, useValue: { entityType: 'lease', entityId: 9 } },
        { provide: MatDialogRef, useValue: { close: jasmine.createSpy() } },
      ],
    });
  });
  it('keeps the newest search results when requests finish out of order', () => {
    const first = new Subject<DocumentPage>();
    const second = new Subject<DocumentPage>();
    service.listDocuments.and.returnValues(first, second);
    const list = TestBed.createComponent(AttachmentList).componentInstance;
    list.load();
    list.search = 'signed';
    list.find();
    second.next(page([document]));
    first.next(page([]));
    expect(list.documents).toEqual([document]);
    expect(list.loading).toBeFalse();
  });
  it('opens expiry results at the first page and includes the selected filter', () => {
    const list = TestBed.createComponent(AttachmentList).componentInstance;
    list.page = 4;
    list.filterExpiry('overdue');
    expect(list.page).toBe(0);
    expect(service.listDocuments).toHaveBeenCalledWith(
      jasmine.objectContaining({ expiry: 'overdue', page: 1 })
    );
  });
  it('links the existing file ID to the chosen record without uploading bytes', () => {
    service.linkDocument.and.returnValue(of({ ...document, id: 80 }));
    const picker = TestBed.createComponent(DocumentPickerDialog).componentInstance;
    expect(picker.attached(document)).toBeFalse();
    picker.attach(document);
    expect(service.linkDocument).toHaveBeenCalledWith(42, 'lease', 9);
    expect(TestBed.inject(MatDialogRef).close).toHaveBeenCalledWith(true);
    picker.data.entityType = 'tenant';
    picker.data.entityId = 3;
    expect(picker.attached(document)).toBeTrue();
  });
  it('clears an expiry date explicitly rather than storing an empty date', () => {
    TestBed.overrideProvider(MAT_DIALOG_DATA, { useValue: document });
    service.updateDocument.and.returnValue(of({}));
    const details = TestBed.createComponent(DocumentDetailsDialog).componentInstance;
    details.form.controls.expiry_date.setValue('');
    details.save();
    expect(service.updateDocument).toHaveBeenCalledWith(
      42,
      jasmine.objectContaining({ expiry_date: null })
    );
  });
});
