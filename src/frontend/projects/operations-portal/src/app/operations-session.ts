import { Injectable } from '@angular/core';
import { Subject } from 'rxjs';

export const OPERATIONS_TOKEN_KEY = 'tenantly_ops_token';

@Injectable({ providedIn: 'root' })
export class OperationsSession {
  private readonly expiredSubject = new Subject<void>();
  readonly expired$ = this.expiredSubject.asObservable();

  expire(token: string): void {
    // A late response from an old session must not sign out a new session.
    if (sessionStorage.getItem(OPERATIONS_TOKEN_KEY) !== token) return;
    sessionStorage.removeItem(OPERATIONS_TOKEN_KEY);
    this.expiredSubject.next();
  }
}
