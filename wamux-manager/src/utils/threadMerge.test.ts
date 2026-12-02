import { describe, expect, it } from 'vitest';
import type { HistoryMessage } from '@/types/messages';
import { mergeNewestPage } from './threadMerge';

// Row n has timestamp minute n, so a higher n is newer.
const msg = (n: number, patch: Partial<HistoryMessage> = {}): HistoryMessage =>
  ({
    id: `id${String(n).padStart(3, '0')}`,
    message_id: `m${n}`,
    timestamp: `2026-01-01 10:${String(n).padStart(2, '0')}:00`,
    status: 'Sent',
    ...patch,
  }) as HistoryMessage;

/** Newest-first rows from `newest` down to `oldest`. */
const range = (newest: number, oldest: number) =>
  Array.from({ length: newest - oldest + 1 }, (_, i) => msg(newest - i));

const ids = (pages: HistoryMessage[][]) => pages.flat().map((m) => m.message_id);

describe('mergeNewestPage', () => {
  it('uses the fresh page alone when nothing is loaded', () => {
    expect(mergeNewestPage(undefined, range(5, 1), 5, undefined)).toEqual({
      pages: [range(5, 1)],
      pageParams: [undefined],
    });
  });

  it('replaces a single loaded page', () => {
    const old = { pages: [range(5, 1)], pageParams: [undefined] };
    const merged = mergeNewestPage(old, range(7, 3), 5, undefined);
    expect(merged.pages).toEqual([range(7, 3)]);
  });

  it('replaces everything when the fresh page is the whole thread', () => {
    const old = { pages: [range(10, 6), range(5, 1)], pageParams: [undefined, 'c1'] };
    const merged = mergeNewestPage(old, range(3, 1), 5, undefined);
    expect(merged.pages).toEqual([range(3, 1)]);
  });

  it('keeps older pages and the rows pushed out of the newest window', () => {
    const old = {
      pages: [range(15, 11), range(10, 6), range(5, 1)],
      pageParams: [undefined, 'c1', 'c2'],
    };
    // Two new messages arrived: 17 and 16.
    const merged = mergeNewestPage(old, range(17, 13), 5, undefined);

    expect(ids(merged.pages)).toEqual(ids([range(17, 1)]));
    expect(merged.pages.at(-1)).toBe(old.pages[2]);
    expect(merged.pageParams).toEqual([undefined, undefined, 'c1', 'c2']);
  });

  it('takes status updates from the fresh page', () => {
    const old = { pages: [range(10, 6), range(5, 1)], pageParams: [undefined, 'c1'] };
    const fresh = range(10, 6).map((m) => ({ ...m, status: 'Read' }));
    const merged = mergeNewestPage(old, fresh, 5, undefined);

    expect(merged.pages[0].every((m) => m.status === 'Read')).toBe(true);
    expect(ids(merged.pages)).toEqual(ids([range(10, 1)]));
  });

  it('drops an optimistic row inside the fresh window', () => {
    const temp = msg(9, { id: 'local-1', message_id: 'local-1' });
    const old = { pages: [[temp, ...range(8, 4)], range(3, 1)], pageParams: [undefined, 'c1'] };
    const merged = mergeNewestPage(old, range(10, 6), 5, undefined);

    expect(ids(merged.pages)).not.toContain('local-1');
    expect(ids(merged.pages)).toEqual(ids([range(10, 1)]));
  });

  it('keeps the hasMore flag on a filtered page', () => {
    const middle = Object.assign(range(10, 6), { hasMore: true });
    const old = { pages: [range(15, 11), middle, range(5, 1)], pageParams: [undefined, 'c1', 'c2'] };
    const merged = mergeNewestPage(old, range(17, 13), 5, undefined);

    expect((merged.pages[2] as { hasMore?: boolean }).hasMore).toBe(true);
  });
});
