import { MatDialogRef } from '@angular/material/dialog';
import { Router, NavigationEnd, Event as RouterEvent } from '@angular/router';
import { TestBed } from '@angular/core/testing';
import { HttpErrorResponse, HttpEvent, HttpEventType, HttpResponse } from '@angular/common/http';
import { of, Subject, throwError } from 'rxjs';
import { TranslateModule } from '@ngx-translate/core';
import { AttachmentService, EntityAttachment } from '../../../core/services/attachment.service';
import { PermissionService } from '../../../core/services/permission.service';
import { DocumentAttachmentsComponent } from './document-attachments.component';

describe('Document attachment workflows', () => {
  const attachment: EntityAttachment = {
    id: 27,
    file_name: 'lease.pdf',
    content_type: 'application/pdf',
    file_size: 20,
    uploaded_at: '2026-12-14T00:00:00Z',
  };
  let service: jasmine.SpyObj<AttachmentService>;
  let component: DocumentAttachmentsComponent;
  let closing: Subject<void>;
  let navigation: Subject<RouterEvent>;

  beforeEach(() => {
    closing = new Subject<void>();
    navigation = new Subject<RouterEvent>();
    service = jasmine.createSpyObj<AttachmentService>('AttachmentService', [
      'listEntityFiles',
      'uploadEntityFile',
      'removeEntityFile',
      'downloadEntityFile',
    ]);
    service.listEntityFiles.and.returnValue(of([]));
    TestBed.configureTestingModule({
      imports: [DocumentAttachmentsComponent, TranslateModule.forRoot()],
      providers: [
        {
          provide: MatDialogRef,
          useValue: { beforeClosed: () => closing, close: jasmine.createSpy() },
        },
        { provide: Router, useValue: { events: navigation } },
        { provide: AttachmentService, useValue: service },
        {
          provide: PermissionService,
          useValue: { isAdmin: () => true, isPropertyManager: () => false },
        },
      ],
    });
    component = TestBed.createComponent(DocumentAttachmentsComponent).componentInstance;
    component.entityType = 'lease';
    component.entityId = 8;
  });

  it('ignores an old record list that returns after the record changes', async () => {
    const oldList = new Subject<EntityAttachment[]>();
    const newList = new Subject<EntityAttachment[]>();
    service.listEntityFiles.and.returnValues(oldList, newList);
    const first = component.load();
    component.entityId = 9;
    const second = component.load();
    newList.next([attachment]);
    await second;
    oldList.next([]);
    await first;
    expect(component.attachments).toEqual([attachment]);
  });

  it('loads persisted files for the selected record', async () => {
    service.listEntityFiles.and.returnValue(of([attachment]));
    await component.load();
    expect(service.listEntityFiles).toHaveBeenCalledWith('lease', 8);
    expect(component.attachments).toEqual([attachment]);
  });

  it('uses the server attachment ID after a real upload', async () => {
    service.uploadEntityFile.and.returnValue(
      of(
        { type: HttpEventType.UploadProgress as const, loaded: 20, total: 20 },
        new HttpResponse({ body: attachment })
      )
    );
    const file = new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' });
    const input = { files: [file], value: 'lease.pdf' };
    await component.handleFileUpload({ target: input } as unknown as Event);
    expect(service.uploadEntityFile).toHaveBeenCalledWith('lease', 8, file, jasmine.any(String));
    expect(component.attachments).toEqual([attachment]);
    expect(component.isUploading).toBeFalse();
    expect(input.value).toBe('');
  });

  it('shows saving after transfer and waits for server confirmation', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const input = {
      files: [new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' })],
      value: 'lease.pdf',
    };
    const upload = component.handleFileUpload({ target: input } as unknown as Event);
    expect(component.uploadPhase).toBe('uploading');
    events.next({ type: HttpEventType.UploadProgress, loaded: 999, total: 1000 });
    expect(component.progress).toBe(99);
    expect(component.uploadPhase).toBe('uploading');
    events.next({ type: HttpEventType.UploadProgress, loaded: 1000, total: 1000 });
    expect(component.uploadPhase).toBe('saving');
    expect(component.isUploading).toBeTrue();
    expect(component.attachments).toEqual([]);
    events.next(new HttpResponse({ body: attachment }));
    events.complete();
    await upload;
    expect(component.attachments).toEqual([attachment]);
    expect(component.isUploading).toBeFalse();
    expect(component.uploadPhase).toBeNull();
  });

  it('keeps progress indeterminate when the transfer total is unavailable', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const input = {
      files: [new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' })],
      value: 'lease.pdf',
    };
    const upload = component.handleFileUpload({ target: input } as unknown as Event);
    events.next({ type: HttpEventType.UploadProgress, loaded: 8 });
    expect(component.progress).toBeNull();
    expect(component.uploadPhase).toBe('uploading');
    events.next(new HttpResponse({ body: attachment }));
    events.complete();
    await upload;
    expect(component.isUploading).toBeFalse();
  });

  it('restores controls when saving fails after transfer completes', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const input = {
      files: [new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' })],
      value: 'lease.pdf',
    };
    const upload = component.handleFileUpload({ target: input } as unknown as Event);
    events.next({ type: HttpEventType.UploadProgress, loaded: 8, total: 8 });
    expect(component.uploadPhase).toBe('saving');
    events.error(new HttpErrorResponse({ status: 504 }));
    await upload;
    expect(component.isUploading).toBeFalse();
    expect(component.uploadPhase).toBeNull();
    expect(component.attachments).toEqual([]);
    expect(component.errorMessage).toBeTruthy();
    expect(input.value).toBe('');
  });

  it('keeps successful files when a later upload fails', async () => {
    component.attachments = [attachment];
    service.uploadEntityFile.and.returnValue(throwError(() => new Error('Upload failed')));
    const input = {
      files: [new File(['%PDF-1.4'], 'another.pdf', { type: 'application/pdf' })],
      value: 'another.pdf',
    };
    await component.handleFileUpload({ target: input } as unknown as Event);
    expect(component.attachments).toEqual([attachment]);
    expect(component.errorMessage).toBe('Upload failed');
    expect(component.isUploading).toBeFalse();
  });

  it('retains the file when removal fails', async () => {
    spyOn(window, 'confirm').and.returnValue(true);
    component.attachments = [attachment];
    service.removeEntityFile.and.returnValue(throwError(() => new Error('Removal failed')));
    await component.removeAttachment(attachment.id);
    expect(component.attachments).toEqual([attachment]);
    expect(component.errorMessage).toBe('Removal failed');
  });

  it('reuses the same upload identifier after an uncertain response', async () => {
    service.uploadEntityFile.and.returnValue(
      throwError(() => new HttpErrorResponse({ status: 504 }))
    );
    const file = new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' });
    await component.handleFileUpload({
      target: { files: [file], value: 'lease.pdf' },
    } as unknown as Event);
    const originalKey = service.uploadEntityFile.calls.mostRecent().args[3];
    expect(component.failedUpload).toBeTruthy();
    // The file can already be visible after reloading a lost response.
    component.attachments = [attachment];
    service.uploadEntityFile.and.returnValue(of(new HttpResponse({ body: attachment })));
    await component.retryUpload();
    expect(service.uploadEntityFile.calls.mostRecent().args[3]).toBe(originalKey);
    expect(component.attachments).toEqual([attachment]);
    expect(component.failedUpload).toBeNull();
  });

  it('aborts the current subscription and stops queued uploads when destroyed', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const files = ['first.pdf', 'second.pdf'].map(
      (name) => new File(['%PDF-1.4'], name, { type: 'application/pdf' })
    );
    const upload = component.handleFileUpload({
      target: { files, value: 'files' },
    } as unknown as Event);
    component.ngOnDestroy();
    await upload;
    expect(service.uploadEntityFile).toHaveBeenCalledTimes(1);
    expect(events.observed).toBeFalse();
    expect(component.attachments).toEqual([]);
    expect(component.isUploading).toBeFalse();
  });

  it('stops the queue as soon as dialog closing starts', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const files = ['first.pdf', 'second.pdf'].map(
      (name) => new File(['%PDF-1.4'], name, { type: 'application/pdf' })
    );
    const upload = component.handleFileUpload({
      target: { files, value: 'files' },
    } as unknown as Event);
    closing.next();
    await upload;
    expect(service.uploadEntityFile).toHaveBeenCalledTimes(1);
    expect(events.observed).toBeFalse();
  });

  it('cancels uploads and closes the dialog when navigation completes', async () => {
    const events = new Subject<HttpEvent<EntityAttachment>>();
    service.uploadEntityFile.and.returnValue(events);
    const files = ['first.pdf', 'second.pdf'].map(
      (name) => new File(['%PDF-1.4'], name, { type: 'application/pdf' })
    );
    const upload = component.handleFileUpload({
      target: { files, value: 'files' },
    } as unknown as Event);
    navigation.next(new NavigationEnd(2, '/leases', '/leases'));
    await upload;
    expect(events.observed).toBeFalse();
    expect(service.uploadEntityFile).toHaveBeenCalledTimes(1);
    expect(TestBed.inject(MatDialogRef).close).toHaveBeenCalled();
  });

  it('requires a saved record before uploading', async () => {
    component.entityId = undefined;
    const input = {
      files: [new File(['%PDF-1.4'], 'lease.pdf', { type: 'application/pdf' })],
      value: '',
    };
    await component.handleFileUpload({ target: input } as unknown as Event);
    expect(service.uploadEntityFile).not.toHaveBeenCalled();
  });
});
