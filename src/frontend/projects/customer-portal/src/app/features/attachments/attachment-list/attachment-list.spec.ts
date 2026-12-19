import { TestBed } from '@angular/core/testing';
import { MatDialog } from '@angular/material/dialog';
import { MatSnackBar } from '@angular/material/snack-bar';
import { TranslateModule } from '@ngx-translate/core';
import { of, Subject } from 'rxjs';
import {
  Attachment,
  AttachmentService,
  AttachmentStatus,
  AttachmentType,
} from '../../../core/services/attachment.service';
import { AuthService } from '../../../core/services/auth.service';
import { AttachmentList } from './attachment-list';
import { AttachmentPreview } from '../attachment-preview/attachment-preview';

describe('AttachmentList', () => {
  let service: jasmine.SpyObj<AttachmentService>;
  let dialog: jasmine.SpyObj<MatDialog>;
  let role: string;
  const image: Attachment = {
    id: 'portfolio_1',
    entity_type: 'property',
    entity_id: 4,
    file_name: 'photo.png',
    content_type: 'image/png',
    file_size: 8,
    attachment_type: AttachmentType.PHOTO,
    status: AttachmentStatus.ACTIVE,
    created_at: '2026-12-01',
  };
  beforeEach(() => {
    role = 'ORG_ADMIN';
    service = jasmine.createSpyObj('AttachmentService', [
      'getAllAttachments',
      'getAttachmentsByEntity',
      'downloadAttachment',
    ]);
    service.getAllAttachments.and.returnValue(of([image]));
    service.getAttachmentsByEntity.and.returnValue(of([image]));
    dialog = jasmine.createSpyObj('MatDialog', ['open']);
    TestBed.configureTestingModule({
      imports: [AttachmentList, TranslateModule.forRoot()],
      providers: [
        { provide: AttachmentService, useValue: service },
        { provide: AuthService, useValue: { getUserRole: () => role } },
        { provide: MatDialog, useValue: dialog },
        { provide: MatSnackBar, useValue: { open: jasmine.createSpy('open') } },
      ],
    });
  });
  it('loads documents only for the selected entity and filters by filename', () => {
    const page = TestBed.createComponent(AttachmentList).componentInstance;
    page.entityType = 'property';
    page.entityId = 4;
    page.ngOnInit();
    expect(service.getAttachmentsByEntity).toHaveBeenCalledWith('property', 4);
    expect(service.getAllAttachments).not.toHaveBeenCalled();
    page.searchQuery = 'missing';
    page.applyFilters();
    expect(page.filteredAttachments).toEqual([]);
    page.searchQuery = 'PHOTO';
    page.applyFilters();
    expect(page.filteredAttachments).toEqual([image]);
  });
  it('previews images and releases the object URL when the preview closes', () => {
    const page = TestBed.createComponent(AttachmentList).componentInstance;
    const closed = new Subject<void>();
    dialog.open.and.returnValue({ afterClosed: () => closed } as never);
    service.downloadAttachment.and.returnValue(of(new Blob(['image'], { type: 'image/png' })));
    spyOn(URL, 'createObjectURL').and.returnValue('blob:test-image');
    const revoke = spyOn(URL, 'revokeObjectURL');
    page.viewAttachment(image);
    expect(dialog.open).toHaveBeenCalledWith(
      AttachmentPreview,
      jasmine.objectContaining({ data: { url: 'blob:test-image', name: 'photo.png' } })
    );
    expect(revoke).not.toHaveBeenCalled();
    closed.next();
    closed.complete();
    expect(revoke).toHaveBeenCalledWith('blob:test-image');
  });
  it('downloads PDF files instead of opening an image preview', () => {
    const page = TestBed.createComponent(AttachmentList).componentInstance;
    const download = spyOn(page, 'downloadAttachment');
    const pdf = { ...image, content_type: 'application/pdf' };
    page.viewAttachment(pdf);
    expect(download).toHaveBeenCalledWith(pdf);
    expect(dialog.open).not.toHaveBeenCalled();
  });
  it('allows document changes for org admins and assigned managers, and keeps accountants read-only', () => {
    const page = TestBed.createComponent(AttachmentList).componentInstance;
    for (const value of ['ORG_ADMIN', 'Admin', 'PropertyManager']) {
      role = value;
      expect(page.canUpload()).toBeTrue();
      expect(page.canDelete()).toBeTrue();
    }
    role = 'Accountant';
    expect(page.canUpload()).toBeFalse();
    expect(page.canDelete()).toBeFalse();
  });
});
