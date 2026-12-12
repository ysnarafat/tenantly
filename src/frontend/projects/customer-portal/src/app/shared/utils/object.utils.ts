export function cleanEmptyFields<T extends object>(obj: T): Partial<T> {
  return Object.fromEntries(
    Object.entries(obj).filter(([, value]) => value !== '' && value !== null && value !== undefined)
  ) as Partial<T>;
}
