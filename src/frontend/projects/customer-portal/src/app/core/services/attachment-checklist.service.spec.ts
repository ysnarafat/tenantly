import { TestBed } from '@angular/core/testing';
import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { AttachmentChecklistService } from './attachment-checklist.service';
import { environment } from '../../../environments/environment';

describe('Paperwork checklist API', () => {
  let service: AttachmentChecklistService;
  let http: HttpTestingController;
  const api = `${environment.apiUrl}/attachments`;
  beforeEach(() => {
    TestBed.configureTestingModule({
      providers: [provideHttpClient(), provideHttpClientTesting()],
    });
    service = TestBed.inject(AttachmentChecklistService);
    http = TestBed.inject(HttpTestingController);
  });
  afterEach(() => http.verify());
  it('loads the organization requirements for a record type', () => {
    service.requirements('tenant').subscribe((items) => expect(items).toEqual([]));
    http.expectOne(`${api}/requirements?entity_type=tenant`).flush({ requirements: [] });
  });
  it('assigns a public attachment link ID to a specific record and requirement', () => {
    service.assign('lease', 8, 2, 9).subscribe();
    const request = http.expectOne(`${api}/checklists/lease/8/2`);
    expect(request.request.method).toBe('PUT');
    expect(request.request.body).toEqual({ attachment_id: 9 });
    request.flush({});
  });
  it('clears an assignment without requesting deletion of the file', () => {
    service.assign('tenant', 8, 2, null).subscribe();
    const request = http.expectOne(`${api}/checklists/tenant/8/2`);
    expect(request.request.method).toBe('DELETE');
    request.flush({});
  });
});
