// The message of a thrown Error, or the fallback for any other thrown value.
export function messageOf(err: unknown, fallback: string): string {
  return err instanceof Error ? err.message : fallback;
}
