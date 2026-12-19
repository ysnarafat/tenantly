import { EMPTY, Observable, expand, map, reduce } from 'rxjs';
import { Pagination } from '../../core/models';

export function collectPropertyPages<T>(
  fetch: (page: number) => Observable<{ items: T[] | null; pagination: Pagination }>
): Observable<T[]> {
  return fetch(1).pipe(
    expand(({ pagination }) => (pagination?.has_next ? fetch(pagination.current_page + 1) : EMPTY)),
    map(({ items }) => items ?? []),
    reduce((all, items) => {
      all.push(...items);
      return all;
    }, [] as T[])
  );
}
