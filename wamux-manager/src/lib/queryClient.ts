import { QueryClient } from '@tanstack/react-query';

/**
 * Shared server-state cache.
 *
 * Defaults are tuned for a live operational UI: data is considered fresh for a
 * short window (so several components mounting at once share one request), it is
 * kept for five minutes after unmount, and a single retry smooths transient blips.
 *
 * Polling pauses while the tab is hidden and does not fire immediately when it
 * comes back, so a returning user could look at minutes-old instance state until
 * the next tick. Refetching on focus closes that gap; it only touches queries
 * older than staleTime, so quick tab switches cost nothing.
 */
const queryClient = new QueryClient({
  defaultOptions: {
    queries: {
      staleTime: 30_000,
      gcTime: 5 * 60_000,
      retry: 1,
      refetchOnWindowFocus: true,
    },
  },
});

export default queryClient;
