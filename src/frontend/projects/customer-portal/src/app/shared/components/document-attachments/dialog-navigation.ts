import { inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { NavigationEnd, Router } from '@angular/router';
import { filter } from 'rxjs';

export function closeDialogOnNavigation(dialog: { close(): void }): void {
  inject(Router, { optional: true })
    ?.events.pipe(
      filter((event) => event instanceof NavigationEnd),
      takeUntilDestroyed()
    )
    .subscribe(() => dialog.close());
}
