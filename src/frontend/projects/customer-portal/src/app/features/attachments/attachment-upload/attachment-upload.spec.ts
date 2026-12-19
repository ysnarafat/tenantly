import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { MAT_DIALOG_DATA, MatDialogRef } from '@angular/material/dialog';
import { TranslateModule } from '@ngx-translate/core';
import { environment } from '../../../../environments/environment';
import { AttachmentUpload, AttachmentUploadData } from './attachment-upload';

describe('AttachmentUpload', () => {
  let http: HttpTestingController;
  let ref: { close: jasmine.Spy; disableClose: boolean };
  function setup(data: AttachmentUploadData = {}) {
    ref = { close: jasmine.createSpy('close'), disableClose: false };
    TestBed.configureTestingModule({
      imports: [AttachmentUpload, TranslateModule.forRoot()],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: MAT_DIALOG_DATA, useValue: data },
        { provide: MatDialogRef, useValue: ref },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    return TestBed.createComponent(AttachmentUpload);
  }
  function select(page: AttachmentUpload, file: File) {
    const input = document.createElement('input');
    input.type = 'file';
    const transfer = new DataTransfer();
    transfer.items.add(file);
    input.files = transfer.files;
    page.selectFile({ target: input } as unknown as Event);
  }
  afterEach(() => http.verify());

  it('loads accessible targets and ignores responses for a previous target type', () => {
    const page = setup().componentInstance;
    const first = http.expectOne(`${environment.apiUrl}/attachments/targets?entity_type=property`);
    page.entityType = 'tenant';
    page.loadTargets();
    http
      .expectOne(`${environment.apiUrl}/attachments/targets?entity_type=tenant`)
      .flush([{ id: 2, name: 'Tenant' }]);
    first.flush([{ id: 1, name: 'Property' }]);
    expect(page.targets()).toEqual([{ id: 2, name: 'Tenant' }]);
  });

  it('uploads selected bytes and the existing entity context once', () => {
    const page = setup({ entityType: 'building', entityId: 4 }).componentInstance;
    const file = new File(['%PDF-1.4'], 'deed.pdf', { type: 'application/pdf' });
    select(page, file);
    page.upload();
    page.upload();
    const request = http.expectOne(`${environment.apiUrl}/attachments`);
    const data = request.request.body as FormData;
    expect(data.get('file')).toBe(file);
    expect(data.get('entity_type')).toBe('building');
    expect(data.get('entity_id')).toBe('4');
    expect(ref.disableClose).toBeTrue();
    request.flush({ id: 'portfolio_1' });
    expect(ref.close).toHaveBeenCalledWith({ id: 'portfolio_1' });
  });

  it('rejects unsupported, empty and oversized files before uploading', () => {
    const page = setup({ entityType: 'property', entityId: 4 }).componentInstance;
    for (const file of [
      new File(['bad'], 'bad.html', { type: 'text/html' }),
      new File([], 'empty.pdf', { type: 'application/pdf' }),
      new File([new Uint8Array(10 * 1024 * 1024 + 1)], 'large.pdf', { type: 'application/pdf' }),
    ]) {
      select(page, file);
      page.upload();
      expect(page.file).toBeNull();
      expect(page.error()).toBe('DOCUMENT_UPLOAD.ERRORS.FILE');
    }
    http.expectNone(`${environment.apiUrl}/attachments`);
  });

  it('keeps the selected file and allows retry after an upload failure', () => {
    const page = setup({ entityType: 'tenant', entityId: 5 }).componentInstance;
    select(page, new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' }));
    page.upload();
    http
      .expectOne(`${environment.apiUrl}/attachments`)
      .flush({}, { status: 500, statusText: 'Server Error' });
    expect(page.uploading()).toBeFalse();
    expect(ref.disableClose).toBeFalse();
    expect(page.file).not.toBeNull();
    expect(ref.close).not.toHaveBeenCalled();
    page.upload();
    http.expectOne(`${environment.apiUrl}/attachments`).flush({ id: 'tenant_1' });
    expect(ref.close).toHaveBeenCalled();
  });
});
