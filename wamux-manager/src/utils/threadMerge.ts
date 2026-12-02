import type { InfiniteData } from '@tanstack/react-query';
import type { HistoryMessage } from '@/types/messages';

type Thread<P> = InfiniteData<HistoryMessage[], P>;

/** Whether `a` sorts after `b` in the thread's newest-first order (timestamp, then id). */
function isOlder(a: HistoryMessage, b: HistoryMessage): boolean {
  if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp;
  return a.id < b.id;
}

/**
 * Fold a freshly fetched newest page into a loaded thread.
 *
 * Invalidating an infinite query refetches every loaded page in sequence, so a
 * thread scrolled back ten pages cost ten requests per incoming message or
 * receipt. Fetching only the newest page and merging it keeps that at one.
 *
 * - `fresh` replaces the first page; it is the server's truth for its window.
 * - Earlier pages keep only what is older than `fresh`, which drops rows that
 *   moved into the window and stale optimistic rows inside it.
 * - The last page is left as loaded: the next-page cursor is read from it.
 * - If `fresh` is not a full page it is the whole thread, and replaces it.
 *
 * Status changes on messages older than the newest page are not picked up; they
 * show on the next full load of the thread.
 */
export function mergeNewestPage<P>(
  old: Thread<P> | undefined,
  fresh: HistoryMessage[],
  pageSize: number,
  firstParam: P
): Thread<P> {
  const whole = { pages: [fresh], pageParams: [firstParam] };
  if (!old || old.pages.length <= 1 || fresh.length < pageSize) return whole;

  const oldest = fresh[fresh.length - 1];
  const ids = new Set(fresh.map((m) => m.message_id));
  const pages: HistoryMessage[][] = [fresh];
  const pageParams: P[] = [firstParam];
  const lastIndex = old.pages.length - 1;

  // The old first page is included: new messages pushed its tail out of the
  // newest window, and the view must not lose those rows.
  for (let i = 0; i < lastIndex; i++) {
    const page = old.pages[i];
    const kept = page.filter((m) => !ids.has(m.message_id) && isOlder(m, oldest));
    if (kept.length === 0) continue;
    pages.push(keepPageMeta(page, kept));
    pageParams.push(old.pageParams[i]);
  }
  pages.push(old.pages[lastIndex]);
  pageParams.push(old.pageParams[lastIndex]);
  return { pages, pageParams };
}

/** Keep the `hasMore` flag the API attaches to a page array. */
function keepPageMeta(from: HistoryMessage[], to: HistoryMessage[]): HistoryMessage[] {
  const hasMore = (from as { hasMore?: boolean }).hasMore;
  return hasMore === undefined ? to : Object.assign(to, { hasMore });
}
