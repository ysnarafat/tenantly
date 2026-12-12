import { HttpErrorResponse, HttpInterceptorFn } from '@angular/common/http';
import { inject } from '@angular/core';
import { catchError, throwError } from 'rxjs';
import { OPERATIONS_TOKEN_KEY, OperationsSession } from './operations-session';

export const operationsAuthInterceptor: HttpInterceptorFn = (request, next) => {
  if (request.url.includes('/auth/login')) {
    return next(request);
  }

  const session = inject(OperationsSession);
  const token = sessionStorage.getItem(OPERATIONS_TOKEN_KEY);
  if (!token) {
    return next(request);
  }

  return next(request.clone({ setHeaders: { Authorization: `Bearer ${token}` } })).pipe(
    catchError((error: HttpErrorResponse) => {
      if (
        error.status === 401 ||
        (error.status === 403 && error.error?.code === 'TOKEN_AUDIENCE_MISMATCH')
      ) {
        session.expire(token);
      }
      return throwError(() => error);
    })
  );
};
