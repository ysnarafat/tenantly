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
});
