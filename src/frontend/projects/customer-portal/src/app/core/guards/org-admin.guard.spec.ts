import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { Store } from '@ngrx/store';
import { of } from 'rxjs';
import { orgAdminGuard } from './org-admin.guard';
import { selectUserRole } from '../../store/auth/auth.selectors';

describe('orgAdminGuard', () => {
  let store: jasmine.SpyObj<Store>;
  let router: jasmine.SpyObj<Router>;
  beforeEach(() => {
    store = jasmine.createSpyObj('Store', ['select']);
    router = jasmine.createSpyObj('Router', ['navigate']);
    TestBed.configureTestingModule({
      providers: [
        { provide: Store, useValue: store },
        { provide: Router, useValue: router },
      ],
    });
  });
  for (const role of ['SUPER_ADMIN', 'ORG_ADMIN', 'Admin']) {
    it(`allows ${role}`, (done) => {
      store.select.and.returnValue(of(role));
      TestBed.runInInjectionContext(() => orgAdminGuard()).subscribe((allowed) => {
        expect(store.select.calls.mostRecent().args[0]).toBe(selectUserRole);
        expect(allowed).toBeTrue();
        expect(router.navigate).not.toHaveBeenCalled();
        done();
      });
    });
  }
  it('redirects unauthorized roles', (done) => {
    store.select.and.returnValue(of('Accountant'));
    TestBed.runInInjectionContext(() => orgAdminGuard()).subscribe((allowed) => {
      expect(allowed).toBeFalse();
      expect(router.navigate).toHaveBeenCalledWith(['/403']);
      done();
    });
  });
});
