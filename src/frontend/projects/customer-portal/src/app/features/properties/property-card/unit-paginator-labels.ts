import { inject } from '@angular/core';
import { takeUntilDestroyed } from '@angular/core/rxjs-interop';
import { MatPaginatorIntl } from '@angular/material/paginator';
import { TranslateService } from '@ngx-translate/core';

export function createUnitPaginatorLabels(): MatPaginatorIntl {
  const translate = inject(TranslateService);
  const labels = new MatPaginatorIntl();
  const prefix = 'PROPERTY_LIST.UNIT_PAGINATION.';
  const keys = ['PAGE_SIZE', 'FIRST', 'PREVIOUS', 'NEXT', 'LAST'].map((key) => prefix + key);

  translate
    .stream(keys)
    .pipe(takeUntilDestroyed())
    .subscribe((text) => {
      const [pageSize, first, previous, next, last] = keys.map((key) => text[key]);
      labels.itemsPerPageLabel = pageSize;
      labels.firstPageLabel = first;
      labels.previousPageLabel = previous;
      labels.nextPageLabel = next;
      labels.lastPageLabel = last;
      labels.changes.next();
    });

  labels.getRangeLabel = (page, pageSize, total) => {
    const start = total ? page * pageSize + 1 : 0;
    const end = Math.min((page + 1) * pageSize, total);
    return translate.instant(prefix + 'RANGE', { start, end, total });
  };

  return labels;
}
