import { provideHttpClient } from '@angular/common/http';
import { HttpTestingController, provideHttpClientTesting } from '@angular/common/http/testing';
import { TestBed } from '@angular/core/testing';
import { TranslateModule } from '@ngx-translate/core';
import { AuthService } from '../../../core/services/auth.service';
import { environment } from '../../../../environments/environment';
import { PropertyManagers } from './property-managers';

describe('PropertyManagers', () => {
  let http: HttpTestingController;
  const manager = {
    user_id: 7,
    username: 'manager',
    email: 'manager@example.com',
    assigned: false,
  };
  const url = `${environment.apiUrl}/properties/4/managers`;
  function setup(role = 'ORG_ADMIN') {
    TestBed.configureTestingModule({
      imports: [PropertyManagers, TranslateModule.forRoot()],
      providers: [
        provideHttpClient(),
        provideHttpClientTesting(),
        { provide: AuthService, useValue: { getUserRole: () => role } },
      ],
    });
    http = TestBed.inject(HttpTestingController);
    const fixture = TestBed.createComponent(PropertyManagers);
    fixture.componentRef.setInput('propertyId', 4);
    fixture.detectChanges();
    return fixture;
  }
  afterEach(() => http.verify());

  it('lists eligible managers and assigns and revokes access', () => {
    const fixture = setup();
    const page = fixture.componentInstance;
    http.expectOne(url).flush({ managers: [manager] });
    page.toggle(manager);
    page.toggle(manager);
    const assign = http.expectOne(`${url}/7`);
    expect(assign.request.method).toBe('PUT');
    assign.flush({});
    expect(page.managers()[0].assigned).toBeTrue();
    page.toggle(page.managers()[0]);
    const revoke = http.expectOne(`${url}/7`);
    expect(revoke.request.method).toBe('DELETE');
    revoke.flush({});
    expect(page.managers()[0].assigned).toBeFalse();
    expect(page.saved()).toBeTrue();
  });

  it('preserves the current assignment when saving fails', () => {
    const page = setup('Admin').componentInstance;
    http.expectOne(url).flush({ managers: [manager] });
    page.toggle(manager);
    http.expectOne(`${url}/7`).flush({}, { status: 500, statusText: 'Server Error' });
    expect(page.managers()[0].assigned).toBeFalse();
    expect(page.pending()).toBeNull();
    expect(page.error()).toBe('ASSIGNMENTS.ERRORS.SAVE');
  });

  it('never fetches or renders assignment management for a PropertyManager', () => {
    const fixture = setup('PropertyManager');
    http.expectNone(url);
    expect(fixture.nativeElement.querySelector('section')).toBeNull();
    fixture.componentInstance.toggle(manager);
    http.expectNone(`${url}/7`);
  });

  it('shows loading errors and can retry', () => {
    const page = setup().componentInstance;
    http.expectOne(url).flush({}, { status: 500, statusText: 'Server Error' });
    expect(page.error()).toBe('ASSIGNMENTS.ERRORS.LOAD');
    page.load();
    http.expectOne(url).flush({ managers: [] });
    expect(page.error()).toBe('');
    expect(page.loading()).toBeFalse();
  });
});
