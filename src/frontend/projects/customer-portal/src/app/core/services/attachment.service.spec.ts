import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AttachmentService } from './attachment.service';
import { environment } from '../../../environments/environment';

describe('Entity attachment API', () => {
  let service: AttachmentService;
  let http: HttpTestingController;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(AttachmentService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());

  it('unwraps the tenant attachment list from the existing endpoint', () => {
    service.listEntityFiles('tenant', 12).subscribe((files) => expect(files).toEqual([]));
    http.expectOne(`${environment.apiUrl}/tenants/12/attachments`).flush({ attachments: [] });
  });

  it('sends lease uploads as multipart files to the existing endpoint', () => {
    const file = new File(['%PDF-1.4'], 'agreement.pdf', { type: 'application/pdf' });
    service.uploadEntityFile('lease', 23, file, 'upload-123').subscribe();
    const request = http.expectOne(`${environment.apiUrl}/leases/23/attachments`);
    expect(request.request.method).toBe('POST');
    expect(request.request.headers.get('Idempotency-Key')).toBe('upload-123');
    expect((request.request.body as FormData).get('file')).toBe(file);
    request.flush({ id: 45 });
  });
  it('uses the catalog IDs and safely encodes search/filter parameters', () => {
    service
      .listDocuments({ search: 'identity & agreement', expiry: 'overdue', page: 2 })
      .subscribe();
    const request = http.expectOne((req) => req.url === `${environment.apiUrl}/attachments`);
    expect(request.request.params.get('search')).toBe('identity & agreement');
    expect(request.request.params.get('expiry')).toBe('overdue');
    expect(request.request.params.get('page')).toBe('2');
    request.flush({ attachments: [], total: 0, page: 2, page_size: 20 });
  });

  it('links a file through metadata rather than reuploading it', () => {
    service.linkDocument(77, 'property', 9).subscribe();
    const request = http.expectOne(`${environment.apiUrl}/attachments/77/links`);
    expect(request.request.method).toBe('POST');
    expect(request.request.body).toEqual({ entity_type: 'property', entity_id: 9 });
    request.flush({ id: 101 });
  });
});
