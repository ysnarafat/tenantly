import { environment } from '../../../environments/environment';
import { HttpInterceptorFn, HttpErrorResponse } from '@angular/common/http';
import { inject } from '@angular/core';
import { Router } from '@angular/router';
import { Store } from '@ngrx/store';
import { Actions, ofType } from '@ngrx/effects';
import {
  Observable,
  catchError,
  switchMap,
  throwError,
  take,
  finalize,
  shareReplay,
  timeout,
} from 'rxjs';
import { AuthService, AUTH_REFRESH_TIMEOUT_MS } from '../services/auth.service';
import { AppState } from '../../store';
import * as AuthSelectors from '../../store/auth/auth.selectors';
import * as AuthActions from '../../store/auth/auth.actions';

// Shared across all interceptor invocations (module-level, not per-call) so
// that N concurrent requests hitting a 401 (or an expired token) at once
// trigger exactly one refresh dispatch instead of one each — avoids a stampede
// of parallel /auth/refresh calls racing to rotate the same refresh token.
let refreshInFlight$: Observable<string> | null = null;

function triggerRefresh(authService: AuthService, actions: Actions): Observable<string> {
  if (!refreshInFlight$) {
    refreshInFlight$ = new Observable<string>((subscriber) => {
      // Subscribe before dispatch so synchronous effects cannot lose the result.
      const subscription = actions
        .pipe(
          ofType(
            AuthActions.refreshTokenSuccess,
            AuthActions.refreshTokenFailure,
            AuthActions.logout,
            AuthActions.logoutSuccess
          ),
          take(1)
        )
        .subscribe((action) => {
          if (action.type === AuthActions.refreshTokenSuccess.type && action.response.token) {
            subscriber.next(action.response.token);
            subscriber.complete();
          } else {
            subscriber.error(new Error('Session refresh failed'));
          }
        });
      authService.refreshToken();
      return () => subscription.unsubscribe();
    }).pipe(
      timeout({ first: AUTH_REFRESH_TIMEOUT_MS }),
      finalize(() => {
        refreshInFlight$ = null;
      }),
      shareReplay({ bufferSize: 1, refCount: true })
    );
  }
  return refreshInFlight$;
}

export const authInterceptor: HttpInterceptorFn = (req, next) => {
  const authService = inject(AuthService);
  const store = inject(Store<AppState>);
  const router = inject(Router);
  const actions = inject(Actions);

  // Skip auth for login/refresh endpoints and public static assets (e.g. i18n
  // JSON, fetched on every page including fully anonymous ones). Routing a
  // translation-file request through the expired-token refresh dance below
  // would fire a silent /auth/refresh attempt — and on failure, force-navigate
  // to /login — on pages that have nothing to do with authentication, such as
  // the 401/404 error pages themselves.
  if (
    req.url.includes('/auth/login') ||
    req.url.includes('/auth/refresh') ||
    req.url.includes('/auth/reset-password') ||
    req.url.includes('/auth/confirm-reset-password') ||
    req.url.startsWith(`${environment.apiUrl}/public/`) ||
    req.url.includes('assets/i18n/')
  ) {
    return next(req);
  }

  // Get token from NgRx store
  let token: string | null = null;
  let isTokenExpired = false;

  store
    .select(AuthSelectors.selectToken)
    .pipe(take(1))
    .subscribe((t) => (token = t));
  store
    .select(AuthSelectors.selectIsTokenExpired)
    .pipe(take(1))
    .subscribe((expired) => (isTokenExpired = expired));

  const retryWithRefresh = () =>
    triggerRefresh(authService, actions).pipe(
      catchError((error) => {
        // Clear local auth synchronously so error handling cannot start another refresh.
        store.dispatch(AuthActions.logoutSuccess());
        void router.navigate(['/login']);
        return throwError(() => error);
      }),
      switchMap((newToken) =>
        next(req.clone({ headers: req.headers.set('Authorization', `Bearer ${newToken}`) }))
      )
    );

  if (token && !isTokenExpired) {
    const authReq = req.clone({ headers: req.headers.set('Authorization', `Bearer ${token}`) });
    return next(authReq).pipe(
      catchError((error: HttpErrorResponse) => {
        if (
          error.status === 403 &&
          ['TOKEN_AUDIENCE_MISMATCH', 'OPERATIONS_PORTAL_REQUIRED'].includes(error.error?.code)
        ) {
          store.dispatch(AuthActions.logoutSuccess());
        }
        if (error.status === 401) return retryWithRefresh();
        return throwError(() => error);
      })
    );
  }
  if (isTokenExpired && token !== null) return retryWithRefresh();

  return next(req);
};
