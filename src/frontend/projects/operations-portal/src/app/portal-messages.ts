import { Injectable, signal } from '@angular/core';
import { HttpErrorResponse } from '@angular/common/http';

@Injectable({ providedIn: 'root' })
export class PortalMessages {
  private readonly errorState = signal('');
  private readonly noticeState = signal('');
  get error(): string {
    return this.errorState();
  }
  set error(value: string) {
    this.errorState.set(value);
  }
  get notice(): string {
    return this.noticeState();
  }
  set notice(value: string) {
    this.noticeState.set(value);
  }
  clear(): void {
    this.error = '';
    this.notice = '';
  }
  showError(error: HttpErrorResponse): void {
    this.error = error.error?.message ?? error.error?.error ?? 'Request failed. Please retry.';
  }
}
