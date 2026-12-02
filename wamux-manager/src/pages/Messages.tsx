import {
  Fragment,
  useCallback,
  useEffect,
  useMemo,
  useRef,
  useState,
  type ClipboardEvent,
  type CSSProperties,
  type DragEvent,
} from 'react';
import {
  focusManager,
  type InfiniteData,
  useInfiniteQuery,
  useMutation,
  useQuery,
  useQueryClient,
} from '@tanstack/react-query';
import {
  AlertCircle,
  Archive,
  ArrowDown,
  ArrowLeft,
  BellOff,
  Check,
  CheckCheck,
  FlaskConical,
  History,
  Info,
  Loader2,
  Maximize2,
  MessageSquare,
  MessageSquarePlus,
  Paperclip,
  Pin,
  RefreshCw,
  Search,
  SendHorizontal,
  Users,
  Wifi,
  WifiOff,
  X,
  Forward,
} from 'lucide-react';
import { Link, useSearchParams } from 'react-router-dom';
import { toast } from 'sonner';

import { Button, Input, Skeleton } from '@/components/ui';
import NewChatDialog from '@/components/messages/NewChatDialog';
import MediaViewer from '@/components/messages/MediaViewer';
import TestMessageModal from '@/components/instances/TestMessageModal';
import { useI18n } from '@/i18n/I18nContext';
import useInstances from '@/hooks/useInstances';
import FileCard from '@/components/messages/FileCard';
import ThreadSearch from '@/components/messages/ThreadSearch';
import useInstanceEvents from '@/hooks/useInstanceEvents';
import { useInView } from '@/hooks/useInView';
import { useMediaSrc } from '@/hooks/useMediaSrc';
import { PANE_MAX, PANE_MIN, useResizablePane } from '@/hooks/useResizablePane';
import * as messagesApi from '@/services/api/messages';
import type { HistoryCursor, HistoryPageArray } from '@/services/api/messages';
import { fetchServerStats } from '@/services/api/server';
import type { ChatSummary, HistoryMessage } from '@/types/messages';
import { cn } from '@/utils/cn';
import { applyEdits } from '@/utils/messageEdits';
import { unreadLabel, unreadMessages } from '@/utils/unread';
import { chatHeading, chatKind, jidUser, type ChatKind } from '@/utils/chatTitle';
import { captionOf, humanSize, showsInline } from '@/utils/fileInfo';
import { mergeNewestPage } from '@/utils/threadMerge';
import '@/i18n/namespaces/messages';

const PAGE_SIZE = 50;
// When to look for what a history request brought in.
const RECOVER_RELOAD_DELAYS_MS = [4000, 12000, 30000];

type TabId = 'all' | ChatKind;
type ThreadData = InfiniteData<HistoryMessage[], string | undefined>;

interface SendVars {
  instanceId: string;
  token: string;
  chat: string;
  text: string;
  file: File | null;
}

interface SendContext {
  previousThread?: ThreadData;
  previousChats?: ChatSummary[];
  tempId?: string;
}

// Feature flags reported by GET /server/stats. When mediaLocal/history are off
// there is nothing stored to preview or read back, and the UI says so.
interface FeatureFlags {
  historyEnabled: boolean;
  mediaLocal: boolean;
  webhookFiles: boolean;
  maxUploadBytes?: number;
  loaded: boolean;
}

// How far back a search hit can be opened: 40 pages of history.
const MAX_JUMP_PAGES = 40;
const JUMP_HIGHLIGHT_MS = 2500;

const messageKeys = {
  chats: (instanceId: string) => ['message-chats', instanceId] as const,
  thread: (instanceId: string, chat: string) =>
    ['message-thread', instanceId, chat] as const,
  senders: (instanceId: string, chat: string) =>
    ['message-senders', instanceId, chat] as const,
  flags: ['server-flags'] as const,
};

// Larger files stream through the server, which only works for these two kinds.
const MAX_IN_MEMORY_BYTES = 64 * 1024 * 1024;

function fileKind(file: File): 'image' | 'video' | 'audio' | 'document' {
  if (file.size > MAX_IN_MEMORY_BYTES) {
    return file.type === 'video/mp4' ? 'video' : 'document';
  }
  if (file.type.startsWith('image/')) return 'image';
  if (file.type.startsWith('video/')) return 'video';
  if (file.type.startsWith('audio/')) return 'audio';
  return 'document';
}

function parseTs(ts: string): Date | null {
  if (!ts) return null;
  const d = new Date(ts.includes('T') ? ts : ts.replace(' ', 'T'));
  return Number.isNaN(d.getTime()) ? null : d;
}

function formatShort(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d ? d.toLocaleString(locale, { day: '2-digit', month: '2-digit' }) : '';
}

function formatTime(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d
    ? d.toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' })
    : '';
}

function formatDay(ts: string, locale: string): string {
  const d = parseTs(ts);
  return d
    ? d.toLocaleDateString(locale, {
        weekday: 'short',
        day: '2-digit',
        month: 'short',
        year: 'numeric',
      })
    : '';
}

function nowDbTimestamp(): string {
  const d = new Date();
  const p = (n: number) => String(n).padStart(2, '0');
  return `${d.getFullYear()}-${p(d.getMonth() + 1)}-${p(d.getDate())} ${p(
    d.getHours()
  )}:${p(d.getMinutes())}:${p(d.getSeconds())}`;
}

function addOptimisticMessage(
  data: ThreadData | undefined,
  message: HistoryMessage
): ThreadData | undefined {
  if (!data || data.pages.length === 0) return data;
  return {
    ...data,
    pages: [[message, ...data.pages[0]], ...data.pages.slice(1)],
  };
}

function removeMessage(
  data: ThreadData | undefined,
  messageId: string
): ThreadData | undefined {
  if (!data) return data;
  return {
    ...data,
    pages: data.pages.map((page) =>
      page.filter((m) => m.message_id !== messageId)
    ),
  };
}

function upsertChatSummary(
  chats: ChatSummary[] | undefined,
  chatJid: string,
  patch: Partial<ChatSummary>
): ChatSummary[] | undefined {
  if (!chats) return chats;
  const index = chats.findIndex((c) => c.chat_jid === chatJid);
  if (index >= 0) {
    return chats.map((c, i) => (i === index ? { ...c, ...patch } : c));
  }
  const base: ChatSummary = {
    chat_jid: chatJid,
    last_message_id: '',
    last_timestamp: '',
    last_message_type: '',
    last_text_content: '',
    last_status: '',
    last_media_url: '',
    last_sender_jid: '',
    last_from_me: false,
    message_count: 0,
  };
  return [{ ...base, ...patch }, ...chats];
}

// A small, theme-safe palette for group sender names, picked deterministically
// from the name so the same person keeps the same colour across renders.
const SENDER_COLORS = [
  'text-rose-500',
  'text-emerald-500',
  'text-sky-500',
  'text-amber-500',
  'text-violet-500',
  'text-teal-500',
  'text-pink-500',
  'text-indigo-500',
];

function senderColor(name: string): string {
  let h = 0;
  for (let i = 0; i < name.length; i++) h = (h * 31 + name.charCodeAt(i)) >>> 0;
  return SENDER_COLORS[h % SENDER_COLORS.length];
}

function StatusTick({ status }: { status: string }) {
  if (status === 'Played')
    return <CheckCheck className="h-3.5 w-3.5 text-emerald-400" />;
  if (status === 'Read')
    return <CheckCheck className="h-3.5 w-3.5 text-sky-400" />;
  if (status === 'Delivered')
    return <CheckCheck className="h-3.5 w-3.5 opacity-70" />;
  return <Check className="h-3.5 w-3.5 opacity-70" />;
}

// Profile-picture URLs are cached. The empty string is a cached "no picture",
// so a contact without one is not re-requested every render.
const avatarCache = new Map<string, string>();

function useChatAvatar(
  instanceToken: string,
  jid: string,
  enabled: boolean
): string {
  const user = jidUser(jid);
  const key = `${instanceToken}|${user}`;
  // Resolve the cached value during render so a known avatar paints on the
  // first pass, without an effect-driven extra render.
  const [src, setSrc] = useState(() => avatarCache.get(key) ?? '');
  const [lastKey, setLastKey] = useState(key);
  if (key !== lastKey) {
    setLastKey(key);
    setSrc(avatarCache.get(key) ?? '');
  }

  useEffect(() => {
    if (!enabled || !instanceToken || !user || user === '—') return;
    if (avatarCache.has(key)) return;
    let active = true;
    messagesApi
      .getAvatar(instanceToken, user)
      .then((url) => {
        avatarCache.set(key, url);
        if (active) setSrc(url);
      })
      .catch(() => {
        avatarCache.set(key, '');
      });
    return () => {
      active = false;
    };
  }, [key, instanceToken, user, enabled]);

  return src;
}

/**
 * A WhatsApp-like round avatar: the profile picture when there is one, the
 * group/initial glyph otherwise. Groups and channels always show the glyph
 * (their picture is not resolvable through the user-avatar endpoint).
 */
function ChatAvatar({
  jid,
  token,
  label,
  size = 40,
}: {
  jid: string;
  token: string;
  label?: string;
  size?: number;
}) {
  const kind = chatKind(jid);
  const isGroupLike = kind !== 'contact';
  const [ref, inView] = useInView<HTMLSpanElement>();
  const src = useChatAvatar(token, jid, !isGroupLike && inView);
  const [failed, setFailed] = useState(false);

  const initial = (label?.trim() || jidUser(jid)).charAt(0).toUpperCase() || '?';

  return (
    <span
      ref={ref}
      className="inline-flex shrink-0 items-center justify-center overflow-hidden rounded-full bg-muted text-xs font-semibold text-muted-foreground"
      style={{ width: size, height: size }}
      aria-hidden="true"
    >
      {isGroupLike ? (
        <Users className="h-5 w-5" />
      ) : src && !failed ? (
        <img
          src={src}
          alt=""
          className="h-full w-full object-cover"
          loading="lazy"
          onError={() => setFailed(true)}
        />
      ) : (
        <span>{initial}</span>
      )}
    </span>
  );
}

function MessageText({ text }: { text: string }) {
  const parts = text.split(/(https?:\/\/[^\s]+)/g);
  return (
    <>
      {parts.map((part, index) =>
        /^https?:\/\//.test(part) ? (
          <a
            key={`${part}-${index}`}
            href={part}
            target="_blank"
            rel="noreferrer noopener"
            className="break-all underline opacity-90 hover:opacity-100"
          >
            {part}
          </a>
        ) : (
          <Fragment key={index}>{part}</Fragment>
        )
      )}
    </>
  );
}

function MediaContent({
  message,
  token,
  mediaLocal,
  mine,
  onOpenMedia,
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  mine: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
}) {
  const { t } = useI18n();
  const inline = showsInline(message);
  const { src, loading, failed } = useMediaSrc(inline ? message.media_url : '', token);

  if (!inline && (message.media_url || message.file_name)) {
    return <FileCard message={message} token={token} mine={mine} />;
  }

  if (!message.media_url) {
    const label = message.message_type || t('messages.mediaFallback');
    return (
      <p className="italic opacity-80">
        [{label}]
        {!mediaLocal && (
          <span
            className="ml-1 not-italic opacity-70"
            title="MEDIA_LOCAL_STORE=false"
          >
            {t('messages.mediaNotStored')}
          </span>
        )}
      </p>
    );
  }
  if (loading) {
    return (
      <div className="mb-1 h-40 w-56 max-w-full animate-pulse rounded-md bg-black/10" />
    );
  }
  if (failed || !src) {
    return (
      <p className="mb-1 flex items-center gap-1.5 italic opacity-80">
        <AlertCircle className="h-4 w-4" />
        {t('messages.mediaUnavailable')}
      </p>
    );
  }

  const mime = message.media_mimetype || '';
  if (mime.startsWith('image/')) {
    return (
      <button
        type="button"
        onClick={() => onOpenMedia?.(message)}
        className="mb-1 block max-w-full overflow-hidden rounded-md"
        title={t('messages.mediaViewerTitle')}
      >
        <img
          src={src}
          alt={message.message_type}
          className="max-h-72 w-auto max-w-full object-cover transition-opacity hover:opacity-90"
          loading="lazy"
        />
      </button>
    );
  }
  if (mime.startsWith('video/')) {
    return (
      <div className="relative mb-1">
        <video src={src} controls className="max-h-72 max-w-full rounded-md" />
        <button
          type="button"
          onClick={() => onOpenMedia?.(message)}
          className="absolute right-2 top-2 rounded-full bg-background/80 p-1.5 text-foreground shadow-sm"
          title={t('messages.mediaViewerTitle')}
          aria-label={t('messages.mediaViewerTitle')}
        >
          <Maximize2 className="h-4 w-4" />
        </button>
      </div>
    );
  }
  if (mime.startsWith('audio/')) {
    return <audio src={src} controls className="mb-1 w-64 max-w-full" />;
  }
  return null;
}

function Bubble({
  message,
  token,
  mediaLocal,
  senderName,
  showSender,
  quotedMessage,
  highlighted = false,
  onOpenMedia,
}: {
  message: HistoryMessage;
  token: string;
  mediaLocal: boolean;
  senderName?: string;
  showSender: boolean;
  quotedMessage?: HistoryMessage;
  highlighted?: boolean;
  onOpenMedia?: (message: HistoryMessage) => void;
}) {
  const { t, locale } = useI18n();
  const mine = message.is_from_me;
  const isMedia =
    !!message.media_url ||
    ['image', 'video', 'audio', 'document', 'sticker'].includes(
      message.message_type
    );
  // Prefer the resolved name; fall back to the sender number, then a generic
  // label so a group message always shows who wrote it.
  const label =
    senderName?.trim() ||
    jidUser(message.sender_jid) ||
    t('messages.unknownSender');
  const caption = captionOf(message);
  const hasBody = Boolean(caption) || isMedia;

  return (
    <div
      data-message-id={message.message_id}
      className={`mb-1.5 flex last:mb-0 ${mine ? 'justify-end' : 'justify-start'}`}
    >
      <div
        className={`max-w-[85%] rounded-lg px-3 py-2 text-sm shadow-xs sm:max-w-[75%] ${
          mine ? 'bg-primary text-primary-foreground' : 'bg-muted text-foreground'
        } ${highlighted ? 'ring-2 ring-amber-400' : ''}`}
      >
        {showSender && !mine && (
          <p className={`mb-0.5 text-[11px] font-semibold ${senderColor(label)}`}>
            {label}
          </p>
        )}

        {message.is_forwarded && (
          <p className="mb-0.5 flex items-center gap-1 text-[11px] italic opacity-70">
            <Forward className="h-3 w-3" />
            {t('messages.forwarded')}
          </p>
        )}

        {message.quoted_message_id && (
          <div
            className={`mb-1 rounded border-l-2 px-2 py-1 text-xs ${
              mine
                ? 'border-primary-foreground/40 bg-primary-foreground/10'
                : 'border-primary bg-primary/5'
            }`}
          >
            {quotedMessage ? (
              <>
                <p className="truncate font-medium opacity-90">
                  {quotedMessage.is_from_me
                    ? t('messages.you')
                    : jidUser(quotedMessage.sender_jid) ||
                      t('messages.unknownSender')}
                </p>
                <p className="truncate opacity-70">
                  {quotedMessage.text_content ||
                    `[${quotedMessage.message_type}]`}
                </p>
              </>
            ) : (
              <p className="italic opacity-70">
                {t('messages.quotedUnavailable')}
              </p>
            )}
          </div>
        )}

        {isMedia && (
          <MediaContent
            message={message}
            token={token}
            mediaLocal={mediaLocal}
            mine={mine}
            onOpenMedia={onOpenMedia}
          />
        )}
        {caption ? (
          <p className="break-words whitespace-pre-wrap">
            <MessageText text={caption} />
          </p>
        ) : !hasBody ? (
          <p className="italic opacity-80">
            {message.message_type === 'deleted'
              ? t('messages.deleted')
              : `[${message.message_type || t('messages.unsupportedMessage')}]`}
          </p>
        ) : null}

        <span
          className={`mt-1 flex items-center justify-end gap-1 text-[10px] ${
            mine ? 'text-primary-foreground/70' : 'text-muted-foreground'
          }`}
          title={message.timestamp}
        >
          {message.edited && <span>{t('messages.edited')}</span>}
          {formatTime(message.timestamp, locale)}
          {mine && <StatusTick status={message.status} />}
        </span>
      </div>
    </div>
  );
}

function FeatureNotice({
  summary,
  howLabel,
  how,
}: {
  summary: string;
  howLabel: string;
  how: string;
}) {
  return (
    <div className="flex items-start gap-2 border-b border-border bg-muted/50 px-4 py-2 text-xs text-muted-foreground">
      <Info className="mt-0.5 h-3.5 w-3.5 shrink-0" />
      <div className="min-w-0">
        <p>{summary}</p>
        <details className="mt-1">
          <summary className="cursor-pointer text-foreground/80">{howLabel}</summary>
          <p className="mt-1">{how}</p>
        </details>
      </div>
    </div>
  );
}

export default function Messages() {
  const { t, locale } = useI18n();
  const [searchParams, setSearchParams] = useSearchParams();
  const queryClient = useQueryClient();
  const {
    instances,
    isLoading: instancesLoading,
    fetchInstances,
  } = useInstances();
  const connected = useMemo(
    () => instances.filter((i) => i.connected),
    [instances]
  );

  // `?instance=` is how a card opens this inbox. The id is the URL string,
  // not a field off the instance object, so later memos can depend on it.
  // Fall back to the first connected instance when the link does not name one.
  const requestedId = searchParams.get('instance') || '';
  const requested = instances.find((i) => i.id === requestedId);
  const instanceId = requested?.connected ? requestedId : connected[0]?.id || '';
  const instance = useMemo(
    () => instances.find((i) => i.id === instanceId),
    [instances, instanceId]
  );
  const token = instance?.apikey ?? '';
  // Live events are only published to /ws when the instance's WebSocket option
  // is enabled; otherwise the socket connects but stays silent.
  const wsEnabled =
    instance?.websocketEnable === 'enabled' ||
    instance?.websocketEnable === 'true';

  const [refreshing, setRefreshing] = useState(false);
  const [chatQuery, setChatQuery] = useState('');
  const [tab, setTab] = useState<TabId>('all');

  const [selectedChat, setSelectedChat] = useState('');
  const [searchOpen, setSearchOpen] = useState(false);
  const [jumpTarget, setJumpTarget] = useState('');
  const [draft, setDraft] = useState('');
  const [attachFile, setAttachFile] = useState<File | null>(null);
  const [attachPreview, setAttachPreview] = useState('');
  const [uploadProgress, setUploadProgress] = useState<number | null>(null);
  const [sending, setSending] = useState(false);
  const [mobileThread, setMobileThread] = useState(false);
  const [testModalOpen, setTestModalOpen] = useState(false);
  const [newChatOpen, setNewChatOpen] = useState(false);
  const [syncing, setSyncing] = useState(false);
  const [dragging, setDragging] = useState(false);
  const [viewer, setViewer] = useState<{
    items: HistoryMessage[];
    index: number;
  } | null>(null);

  const [atBottom, setAtBottom] = useState(true);
  const atBottomRef = useRef(true);
  // Where the divider goes in the open chat. It stays until the chat is left, so the
  // reader keeps their place after the badge has cleared.
  const [unreadMark, setUnreadMark] = useState<{ chat: string; readAt: string } | null>(null);
  const justOpenedRef = useRef(false);
  const scrollToUnreadRef = useRef(false);
  const [pageVisible, setPageVisible] = useState(!document.hidden);
  const threadRef = useRef<HTMLDivElement>(null);
  const panesRef = useRef<HTMLDivElement>(null);
  const listPane = useResizablePane('wamux.messages.listWidth', panesRef);
  const prevChatRef = useRef('');
  const prevCountRef = useRef(0);
  const refreshTimer = useRef<number | undefined>(undefined);
  const fileInputRef = useRef<HTMLInputElement>(null);
  const objectUrlRef = useRef('');

  // setAttachment swaps the pending file, revoking the previous preview URL.
  // The preview is an opaque blob: URL from the browser, and React escapes the
  // src attribute, so it is never parsed as markup.
  const setAttachment = (file: File | null) => {
    if (objectUrlRef.current) {
      URL.revokeObjectURL(objectUrlRef.current);
      objectUrlRef.current = '';
    }
    if (
      file &&
      (file.type.startsWith('image/') || file.type.startsWith('video/'))
    ) {
      objectUrlRef.current = URL.createObjectURL(file);
    }
    setAttachFile(file);
    setAttachPreview(objectUrlRef.current);
  };

  useEffect(
    () => () => {
      if (objectUrlRef.current) URL.revokeObjectURL(objectUrlRef.current);
    },
    []
  );

  // Populate the instance list when this page is opened directly.
  useEffect(() => {
    void fetchInstances();
  }, [fetchInstances]);

  // Fetch only the newest page and fold it into the loaded thread. Invalidating
  // would refetch every loaded page in turn: one request per page for each
  // message, receipt and poll. See utils/threadMerge.ts.
  const refreshNewestPage = useCallback(
    async (instId: string, chat: string, instanceToken: string) => {
      const key = messageKeys.thread(instId, chat);
      if (!queryClient.getQueryData(key)) {
        await queryClient.invalidateQueries({ queryKey: key });
        return;
      }
      try {
        const fresh = await messagesApi.getHistory(instanceToken, chat, PAGE_SIZE);
        queryClient.setQueryData<ThreadData>(key, (old) =>
          mergeNewestPage(old, fresh, PAGE_SIZE, undefined)
        );
      } catch {
        // A failed refresh keeps what is on screen; the next event or poll retries.
      }
    },
    [queryClient]
  );

  const refreshThreadAndChats = useCallback(
    (withChats: boolean) => {
      if (!instanceId) return;
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current);
      refreshTimer.current = window.setTimeout(() => {
        if (selectedChat && token) {
          void refreshNewestPage(instanceId, selectedChat, token);
        }
        if (withChats) {
          void queryClient.invalidateQueries({
            queryKey: messageKeys.chats(instanceId),
          });
        }
      }, 400);
    },
    [instanceId, queryClient, selectedChat, token, refreshNewestPage]
  );

  const wsStatus = useInstanceEvents(instance?.id, (event) => {
    if (event.event === 'Message' || event.event === 'SendMessage') {
      refreshThreadAndChats(true);
    } else if (event.event === 'Receipt') {
      refreshThreadAndChats(false);
    }
  });
  // An open socket proves nothing when the instance publishes no events to it.
  const liveUpdates = wsEnabled && wsStatus === 'open';

  useEffect(
    () => () => {
      if (refreshTimer.current) window.clearTimeout(refreshTimer.current);
    },
    []
  );

  const chatsQuery = useQuery<ChatSummary[]>({
    queryKey: messageKeys.chats(instanceId),
    queryFn: () => messagesApi.listChats(token),
    enabled: Boolean(token),
    staleTime: 15_000,
    refetchInterval: liveUpdates ? false : 15_000,
  });
  const chats = useMemo(() => chatsQuery.data ?? [], [chatsQuery.data]);
  const chatsLoading = chatsQuery.isLoading;

  const threadQuery = useInfiniteQuery({
    queryKey: messageKeys.thread(instanceId, selectedChat),
    queryFn: ({ pageParam }) =>
      messagesApi.getHistory(
        token,
        selectedChat,
        PAGE_SIZE,
        pageParam as HistoryCursor | undefined
      ),
    initialPageParam: undefined as HistoryCursor | undefined,
    getNextPageParam: (lastPage) => {
      const page = lastPage as HistoryPageArray;
      if (page.hasMore === false) return undefined;
      if (page.length < PAGE_SIZE) return undefined;
      const last = page[page.length - 1];
      return last ? { before: last.timestamp, beforeId: last.id } : undefined;
    },
    enabled: Boolean(token && selectedChat),
    staleTime: 10_000,
    // Refreshes go through refreshNewestPage (events, the poll below), never a
    // refetch of every loaded page.
    refetchOnWindowFocus: false,
  });

  // Without live events, poll the newest page while the tab is in front.
  useEffect(() => {
    if (!selectedChat || !token || !instanceId || liveUpdates) return;
    const timer = window.setInterval(() => {
      if (focusManager.isFocused()) void refreshNewestPage(instanceId, selectedChat, token);
    }, 10_000);
    return () => window.clearInterval(timer);
  }, [selectedChat, token, instanceId, liveUpdates, refreshNewestPage]);

  const sendersQuery = useQuery<Record<string, string>>({
    queryKey: messageKeys.senders(instanceId, selectedChat),
    queryFn: () => messagesApi.getSenderNames(token, selectedChat),
    enabled:
      Boolean(token && selectedChat) &&
      chatKind(selectedChat) !== 'contact',
    staleTime: 5 * 60_000,
  });

  const flagsQuery = useQuery({
    queryKey: messageKeys.flags,
    queryFn: fetchServerStats,
    staleTime: 60_000,
  });

  const flags = useMemo<FeatureFlags>(() => {
    const s = flagsQuery.data?.storage;
    return {
      historyEnabled: s?.historyEnabled ?? true,
      mediaLocal: s?.mediaLocal ?? true,
      webhookFiles: s?.webhookFiles ?? true,
      maxUploadBytes: s?.maxUploadBytes,
      loaded: flagsQuery.isFetched,
    };
  }, [flagsQuery.data, flagsQuery.isFetched]);

  const messages = useMemo(() => {
    const byId = new Map<string, HistoryMessage>();
    for (const page of threadQuery.data?.pages ?? []) {
      for (const message of page) byId.set(message.message_id, message);
    }
    const sorted = Array.from(byId.values()).sort((a, b) => {
      if (a.timestamp !== b.timestamp) return a.timestamp < b.timestamp ? 1 : -1;
      return a.id < b.id ? 1 : -1;
    });
    return applyEdits(sorted);
  }, [threadQuery.data]);

  const ordered = useMemo(() => [...messages].reverse(), [messages]);
  const hasMore = Boolean(threadQuery.hasNextPage);
  const messagesLoading = threadQuery.isLoading;
  const olderLoading = threadQuery.isFetchingNextPage;

  const activeChat = useMemo(
    () => chats.find((c) => c.chat_jid === selectedChat),
    [chats, selectedChat]
  );
  const activeKind = selectedChat ? chatKind(selectedChat) : 'contact';
  const showSenderNames = activeKind !== 'contact';
  const namesForChat = sendersQuery.data ?? {};
  const activeHeading = chatHeading(selectedChat, activeChat?.name, t);
  const messagesById = useMemo(
    () => new Map(messages.map((m) => [m.message_id, m])),
    [messages]
  );
  const mediaMessages = useMemo(
    () =>
      ordered.filter(
        (m) => Boolean(m.media_url) && showsInline(m) && !m.media_mimetype.startsWith('audio/')
      ),
    [ordered]
  );

  // Reset the conversation view when the selected instance changes, during
  // render rather than in an effect.
  const [lastToken, setLastToken] = useState(token);
  if (token !== lastToken) {
    setLastToken(token);
    setSelectedChat('');
    setMobileThread(false);
    setNewChatOpen(false);
    setViewer(null);
  }

  // Keep the thread scrolled to the newest message when the chat opens or when
  // new messages arrive while the user is already at the bottom. Loading older
  // pages must not move the viewport.
  useEffect(() => {
    const el = threadRef.current;
    if (!el) return;
    const chatChanged = prevChatRef.current !== selectedChat;
    const grew = ordered.length > prevCountRef.current;
    if (chatChanged || (atBottomRef.current && grew)) {
      el.scrollTop = el.scrollHeight;
      atBottomRef.current = true;
      setAtBottom(true);
    }
    prevChatRef.current = selectedChat;
    prevCountRef.current = ordered.length;
  }, [selectedChat, ordered.length, messagesLoading]);

  const handleScroll = () => {
    const el = threadRef.current;
    if (!el) return;
    const bottom =
      el.scrollHeight - el.scrollTop - el.clientHeight < 80;
    atBottomRef.current = bottom;
    setAtBottom(bottom);
  };

  const scrollToBottom = () => {
    const el = threadRef.current;
    if (!el) return;
    el.scrollTop = el.scrollHeight;
    atBottomRef.current = true;
    setAtBottom(true);
  };

  // A chat with unread messages opens at the first of them, and otherwise follows the
  // conversation. Messages arriving while scrolled up get the divider too.
  const unreadCount = activeChat?.unread_count ?? 0;
  useEffect(() => {
    if (!selectedChat || !activeChat) return;
    const opening = justOpenedRef.current;
    justOpenedRef.current = false;
    if (unreadCount === 0 || unreadMark?.chat === selectedChat) return;
    if (opening || !atBottomRef.current) {
      scrollToUnreadRef.current = opening;
      setUnreadMark({ chat: selectedChat, readAt: activeChat.last_read_at ?? '' });
    }
  }, [selectedChat, activeChat, unreadCount, unreadMark]);

  const unreadInThread = useMemo(
    () =>
      unreadMark?.chat === selectedChat ? unreadMessages(ordered, unreadMark.readAt) : [],
    [ordered, unreadMark, selectedChat]
  );
  const firstUnreadId = unreadInThread[0]?.message_id ?? '';

  useEffect(() => {
    if (!firstUnreadId || !scrollToUnreadRef.current) return;
    scrollToUnreadRef.current = false;
    threadRef.current
      ?.querySelector('[data-unread-divider]')
      ?.scrollIntoView({ block: 'center' });
    handleScroll();
  }, [firstUnreadId]);

  useEffect(() => {
    const onChange = () => setPageVisible(!document.hidden);
    document.addEventListener('visibilitychange', onChange);
    return () => document.removeEventListener('visibilitychange', onChange);
  }, []);

  // Read means seen: the chat is open on the newest message, in a tab being looked at.
  const newestTimestamp = ordered[ordered.length - 1]?.timestamp ?? '';
  useEffect(() => {
    if (!token || !selectedChat || !newestTimestamp || unreadCount === 0) return;
    if (!pageVisible || !atBottom || !atBottomRef.current) return;
    if (!mobileThread && window.matchMedia('(max-width: 1023px)').matches) return;
    queryClient.setQueryData<ChatSummary[]>(messageKeys.chats(instanceId), (list) =>
      list?.map((c) =>
        c.chat_jid === selectedChat
          ? { ...c, unread_count: 0, last_read_at: newestTimestamp }
          : c
      )
    );
    messagesApi.markChatRead(token, selectedChat, newestTimestamp).catch(() => {
      // The badge comes back on the next refresh, which is the right state.
    });
  }, [
    token,
    selectedChat,
    newestTimestamp,
    unreadCount,
    pageVisible,
    atBottom,
    mobileThread,
    instanceId,
    queryClient,
  ]);

  const openChat = useCallback((chat: string) => {
    if (!chat) return;
    justOpenedRef.current = true;
    setUnreadMark(null);
    setSelectedChat(chat);
    setSearchOpen(false);
    setJumpTarget('');
    setMobileThread(true);
    atBottomRef.current = true;
    setAtBottom(true);
    // Listed so the compiler keeps this callback; both setters are stable.
  }, [setMobileThread, setSearchOpen]);

  // A hit can be older than what is loaded, so pages come in until it appears.
  const jumpToMessage = async (messageId: string) => {
    const isLoaded = (pages: HistoryMessage[][] | undefined) =>
      Boolean(pages?.some((page) => page.some((m) => m.message_id === messageId)));

    let pages = threadQuery.data?.pages;
    let more = threadQuery.hasNextPage;
    for (let i = 0; i < MAX_JUMP_PAGES && more && !isLoaded(pages); i++) {
      const next = await threadQuery.fetchNextPage();
      pages = next.data?.pages;
      more = next.hasNextPage;
    }

    if (isLoaded(pages)) setJumpTarget(messageId);
    else toast.info(t('messages.searchTooOld'));
  };

  useEffect(() => {
    if (!jumpTarget) return;
    const bubble = threadRef.current?.querySelector(
      `[data-message-id="${CSS.escape(jumpTarget)}"]`
    );
    if (!bubble) return; // Rendered by the next update of the thread.
    bubble.scrollIntoView({ block: 'center' });
    const timer = window.setTimeout(() => setJumpTarget(''), JUMP_HIGHLIGHT_MS);
    return () => window.clearTimeout(timer);
  }, [jumpTarget, ordered.length]);

  const loadOlder = () => {
    if (threadQuery.hasNextPage && !threadQuery.isFetchingNextPage) {
      void threadQuery.fetchNextPage();
    }
  };

  const sendMutation = useMutation<unknown, unknown, SendVars, SendContext>({
    mutationFn: (vars) => {
      if (vars.file) {
        return messagesApi.sendMedia(
          vars.token,
          {
            number: vars.chat,
            type: fileKind(vars.file),
            caption: vars.text || undefined,
            filename: vars.file.name,
            file: vars.file,
          },
          (percent) => setUploadProgress(percent)
        );
      }
      return messagesApi.sendText(vars.token, {
        number: vars.chat,
        text: vars.text,
      });
    },
    onMutate: async (vars) => {
      const threadKey = messageKeys.thread(vars.instanceId, vars.chat);
      const chatsKey = messageKeys.chats(vars.instanceId);
      await queryClient.cancelQueries({ queryKey: threadKey });

      const previousThread = queryClient.getQueryData<ThreadData>(threadKey);
      const previousChats = queryClient.getQueryData<ChatSummary[]>(chatsKey);
      const tempId = `local-${Date.now()}-${Math.random()
        .toString(36)
        .slice(2)}`;
      const timestamp = nowDbTimestamp();
      const type = vars.file ? fileKind(vars.file) : 'text';
      const temp: HistoryMessage = {
        id: tempId,
        message_id: tempId,
        instance_id: vars.instanceId,
        timestamp,
        status: 'Sent',
        source: jidUser(vars.chat),
        chat_jid: vars.chat,
        sender_jid: '',
        message_type: type,
        text_content: vars.text,
        media_url: '',
        media_mimetype: vars.file?.type ?? '',
        quoted_message_id: '',
        is_from_me: true,
      };

      if (previousThread) {
        queryClient.setQueryData<ThreadData>(threadKey, (old) =>
          addOptimisticMessage(old, temp)
        );
      }
      queryClient.setQueryData<ChatSummary[]>(chatsKey, (old) =>
        upsertChatSummary(old, vars.chat, {
          last_message_id: tempId,
          last_timestamp: timestamp,
          last_message_type: type,
          last_text_content: vars.text,
          last_status: 'Sent',
          last_from_me: true,
          message_count: (old?.find((c) => c.chat_jid === vars.chat)
            ?.message_count ?? 0) + 1,
        })
      );

      return { previousThread, previousChats, tempId };
    },
    onError: (error, vars, context) => {
      if (context?.previousThread) {
        queryClient.setQueryData(
          messageKeys.thread(vars.instanceId, vars.chat),
          context.previousThread
        );
      }
      if (context?.previousChats) {
        queryClient.setQueryData(
          messageKeys.chats(vars.instanceId),
          context.previousChats
        );
      }
      const message =
        (error as { message?: string })?.message || t('messages.errorSend');
      toast.error(message);
    },
    onSuccess: async (_data, vars, context) => {
      // Refetch first so the server message is present before the optimistic
      // row is removed (avoids a brief empty gap).
      await refreshNewestPage(vars.instanceId, vars.chat, vars.token);
      if (context?.tempId) {
        queryClient.setQueryData<ThreadData>(
          messageKeys.thread(vars.instanceId, vars.chat),
          (old) => removeMessage(old, context.tempId!)
        );
      }
      void queryClient.invalidateQueries({
        queryKey: messageKeys.chats(vars.instanceId),
      });
    },
    onSettled: () => {
      setUploadProgress(null);
      setSending(false);
    },
  });

  const selectedChatRef = useRef(selectedChat);
  useEffect(() => {
    selectedChatRef.current = selectedChat;
  }, [selectedChat]);

  const send = async () => {
    const text = draft.trim();
    if (!token || !selectedChat || sending) return;
    if (!text && !attachFile) return;

    // Refused here because the server cuts the upload off, which reaches the browser
    // as a connection error instead of the reason.
    if (attachFile && flags.maxUploadBytes && attachFile.size > flags.maxUploadBytes) {
      toast.error(t('messages.fileTooLarge', { limit: humanSize(flags.maxUploadBytes) }));
      return;
    }

    const file = attachFile;
    const chatAtSend = selectedChat;
    setSending(true);
    setUploadProgress(file ? 0 : null);
    atBottomRef.current = true;
    setAtBottom(true);
    setUnreadMark(null);
    try {
      await sendMutation.mutateAsync({
        instanceId,
        token,
        chat: selectedChat,
        text,
        file,
      });
      if (selectedChatRef.current === chatAtSend) {
        setDraft((current) => (current === text ? '' : current));
        setAttachment(null);
      }
    } catch {
      // The mutation shows the error toast and restores the optimistic cache.
    }
  };

  const manualRefresh = async () => {
    if (refreshing) return;
    setRefreshing(true);
    const startedAt = Date.now();
    try {
      await Promise.all([
        chatsQuery.refetch(),
        selectedChat ? threadQuery.refetch() : Promise.resolve(),
      ]);
    } finally {
      const elapsed = Date.now() - startedAt;
      if (elapsed < 600) {
        await new Promise((resolve) => setTimeout(resolve, 600 - elapsed));
      }
      setRefreshing(false);
    }
  };

  // Ask WhatsApp for historical messages, then reload as they get stored.
  // Uses the newest known message of the selected chat as the cursor.
  const recoverHistory = async () => {
    if (!token || syncing) return;
    if (!selectedChat) {
      toast.error(t('messages.errorNoChatToRecover'));
      return;
    }
    setSyncing(true);
    try {
      const isGroup = selectedChat.endsWith('@g.us');
      const newest = messages[0];
      let messageInfo = {
        Chat: selectedChat,
        IsFromMe: newest?.is_from_me ?? false,
        IsGroup: isGroup,
        ID: newest?.message_id ?? '',
        Timestamp: newest?.timestamp
          ? newest.timestamp.replace(' ', 'T') + 'Z'
          : new Date().toISOString(),
      };
      if (!newest) {
        const page = await messagesApi.getHistory(token, selectedChat, 1);
        if (page[0]) {
          messageInfo = {
            Chat: selectedChat,
            IsFromMe: page[0].is_from_me,
            IsGroup: isGroup,
            ID: page[0].message_id,
            Timestamp: page[0].timestamp.replace(' ', 'T') + 'Z',
          };
        }
      }
      await messagesApi.requestHistorySync(token, messageInfo, PAGE_SIZE);
      toast.success(t('messages.syncRequested'));
      // The phone answers on its own time, with no reply to wait on.
      for (const delay of RECOVER_RELOAD_DELAYS_MS) {
        window.setTimeout(() => {
          void threadQuery.refetch();
          void chatsQuery.refetch();
        }, delay);
      }
    } catch {
      toast.error(t('messages.errorSync'));
    } finally {
      setSyncing(false);
    }
  };

  // Chats matching the text filter, then the active tab.
  const filteredChats = useMemo(() => {
    const q = chatQuery.trim().toLowerCase();
    if (!q) return chats;
    return chats.filter(
      (c) =>
        c.chat_jid.toLowerCase().includes(q) ||
        (c.name ?? '').toLowerCase().includes(q)
    );
  }, [chats, chatQuery]);

  // Tab counts reflect the text filter, so a badge always matches what the tab
  // would show.
  const counts = useMemo(() => {
    const c = { all: filteredChats.length, contact: 0, group: 0, channel: 0 };
    for (const chat of filteredChats) c[chatKind(chat.chat_jid)] += 1;
    return c;
  }, [filteredChats]);

  const tabs = useMemo(
    () =>
      [
        { id: 'all' as TabId, label: t('messages.tabAll'), count: counts.all },
        {
          id: 'contact' as TabId,
          label: t('messages.sectionContacts'),
          count: counts.contact,
        },
        {
          id: 'group' as TabId,
          label: t('messages.sectionGroups'),
          count: counts.group,
        },
        {
          id: 'channel' as TabId,
          label: t('messages.sectionChannels'),
          count: counts.channel,
        },
      ].filter((tabDef) => tabDef.id === 'all' || tabDef.count > 0),
    [counts, t]
  );

  // The tab actually shown: if the active category has no rows (e.g. a filter
  // excluded them all), fall back to "all" without a state write, so the list is
  // never mysteriously empty.
  const activeTab: TabId = tabs.some((tabDef) => tabDef.id === tab)
    ? tab
    : 'all';

  const visibleChats = useMemo(() => {
    if (activeTab === 'all') return filteredChats;
    return filteredChats.filter((c) => chatKind(c.chat_jid) === activeTab);
  }, [filteredChats, activeTab]);

  const wsBadge = (
    <span
      className={`hidden items-center gap-1 text-xs sm:inline-flex ${
        wsStatus === 'open'
          ? 'text-green-600'
          : wsStatus === 'connecting'
            ? 'text-amber-600'
            : 'text-red-600'
      }`}
      title={
        wsStatus === 'open'
          ? t('messages.wsConnectedTitle')
          : wsStatus === 'connecting'
            ? t('messages.wsConnectingTitle')
            : t('messages.wsOfflineTitle')
      }
    >
      {wsStatus === 'open' ? (
        <Wifi className="h-3.5 w-3.5" />
      ) : (
        <WifiOff className="h-3.5 w-3.5" />
      )}
      {wsStatus === 'open'
        ? t('messages.wsConnected')
        : wsStatus === 'connecting'
          ? t('messages.wsConnecting')
          : t('messages.wsOffline')}
    </span>
  );

  const openMedia = (message: HistoryMessage) => {
    const index = mediaMessages.findIndex(
      (m) => m.message_id === message.message_id
    );
    setViewer({ items: mediaMessages, index: Math.max(0, index) });
  };

  const handleDrop = (e: DragEvent) => {
    e.preventDefault();
    setDragging(false);
    const file = e.dataTransfer.files?.[0];
    if (file) setAttachment(file);
  };

  const handlePaste = (e: ClipboardEvent) => {
    const file = e.clipboardData.files?.[0];
    if (file) {
      e.preventDefault();
      setAttachment(file);
    }
  };

  if (instancesLoading && instances.length === 0) {
    return (
      <div className="flex h-full items-center justify-center p-8 text-sm text-muted-foreground">
        {t('messages.loadingInstances')}
      </div>
    );
  }

  const requestedOffline = Boolean(requested && !requested.connected);
  if (connected.length === 0 || requestedOffline) {
    return (
      <div className="flex h-full flex-col items-center justify-center gap-3 p-8 text-center">
        <MessageSquare className="h-10 w-10 text-muted-foreground" />
        <p className="max-w-sm text-sm text-muted-foreground">
          {requestedOffline
            ? t('messages.instanceOffline', { name: requested?.instanceName ?? '' })
            : t('messages.noConnectedInstance')}
        </p>
        <Button asChild>
          <Link to="/manager/instances">{t('messages.connectInstance')}</Link>
        </Button>
      </div>
    );
  }

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-border p-3 sm:gap-3 sm:p-4">
        <h1 className="hidden text-xl font-semibold sm:block">
          {t('messages.title')}
        </h1>
        <select
          value={instanceId}
          onChange={(e) =>
            setSearchParams({ instance: e.target.value }, { replace: true })
          }
          aria-label={t('messages.title')}
          className="h-9 min-w-0 flex-1 rounded-md border border-input bg-background px-3 text-sm sm:max-w-xs sm:flex-none"
        >
          {connected.map((i) => (
            <option key={i.id} value={i.id}>
              {i.instanceName}
              {i.owner ? ` (${i.owner})` : ''}
            </option>
          ))}
        </select>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setNewChatOpen(true)}
          title={t('messages.newConversation')}
        >
          <MessageSquarePlus />
          <span className="hidden sm:inline">
            {t('messages.newConversation')}
          </span>
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => void manualRefresh()}
          disabled={refreshing}
          title={t('messages.refresh')}
        >
          <RefreshCw className={refreshing ? 'animate-spin' : ''} />
          <span className="hidden sm:inline">{t('messages.refresh')}</span>
        </Button>
        <Button
          variant="outline"
          size="sm"
          onClick={() => setTestModalOpen(true)}
          title={t('messages.testMessagesTitle')}
        >
          <FlaskConical />
          <span className="hidden lg:inline">{t('messages.testMessages')}</span>
        </Button>
        {wsEnabled ? (
          wsBadge
        ) : (
          <span
            className="hidden items-center gap-1 text-xs text-amber-600 sm:inline-flex"
            title={t('messages.wsDisabledTitle')}
          >
            <WifiOff className="h-3.5 w-3.5" /> {t('messages.wsDisabled')}
          </span>
        )}
      </div>

      {flags.loaded && !flags.mediaLocal && (
        <FeatureNotice
          summary={t('messages.mediaLocalDisabled')}
          howLabel={t('messages.showHow')}
          how={t('messages.mediaLocalDisabledHow')}
        />
      )}
      {flags.loaded && !flags.historyEnabled && (
        <FeatureNotice
          summary={t('messages.historyDisabled')}
          howLabel={t('messages.showHow')}
          how={t('messages.historyDisabledHow')}
        />
      )}

      <div
        ref={panesRef}
        style={{ '--list-w': `${listPane.width}px` } as CSSProperties}
        className={cn(
          'relative grid min-h-0 flex-1 lg:grid-cols-[min(var(--list-w),calc(100%_-_360px))_minmax(0,1fr)]',
          listPane.dragging && 'cursor-col-resize select-none'
        )}
      >
        {/* Drag to resize the list, like WhatsApp Desktop. */}
        <div
          role="separator"
          tabIndex={0}
          aria-orientation="vertical"
          aria-label={t('messages.resizeList')}
          aria-valuemin={PANE_MIN}
          aria-valuemax={PANE_MAX}
          aria-valuenow={listPane.width}
          {...listPane.handleProps}
          className={cn(
            'absolute inset-y-0 z-20 hidden w-2 -translate-x-1/2 cursor-col-resize touch-none transition-colors hover:bg-primary/30 focus-visible:bg-primary/30 focus-visible:outline-none lg:left-[min(var(--list-w),calc(100%_-_360px))] lg:block',
            listPane.dragging && 'bg-primary/30'
          )}
        />

        {/* Conversation list */}
        <aside
          className={`min-h-0 flex-col border-r border-border ${
            mobileThread ? 'hidden lg:flex' : 'flex'
          }`}
        >
          <div className="space-y-2 border-b border-border p-3">
            <div className="relative">
              <Search className="pointer-events-none absolute left-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-muted-foreground" />
              <Input
                className="pl-8 pr-8"
                placeholder={t('messages.filterPlaceholder')}
                value={chatQuery}
                onChange={(e) => setChatQuery(e.target.value)}
              />
              {chatQuery && (
                <button
                  type="button"
                  onClick={() => setChatQuery('')}
                  aria-label={t('messages.clearFilter')}
                  title={t('messages.clearFilter')}
                  className="absolute right-2 top-1/2 -translate-y-1/2 rounded-sm p-0.5 text-muted-foreground transition-colors hover:text-foreground"
                >
                  <X className="h-3.5 w-3.5" />
                </button>
              )}
            </div>
          </div>

          {/* Category tabs (contacts / groups / channels) with counts, like the
              WhatsApp chat list. */}
          <div className="flex flex-wrap gap-1 border-b border-border p-2">
            {tabs.map((tabDef) => (
              <button
                key={tabDef.id}
                type="button"
                onClick={() => setTab(tabDef.id)}
                className={cn(
                  'inline-flex items-center gap-1.5 rounded-full px-2.5 py-1 text-xs font-medium transition-colors',
                  activeTab === tabDef.id
                    ? 'bg-primary text-primary-foreground'
                    : 'text-muted-foreground hover:bg-muted'
                )}
              >
                {tabDef.label}
                <span
                  className={cn(
                    'rounded-full px-1.5 text-[10px] leading-4',
                    activeTab === tabDef.id
                      ? 'bg-primary-foreground/20'
                      : 'bg-foreground/10'
                  )}
                >
                  {tabDef.count}
                </span>
              </button>
            ))}
          </div>

          <div className="min-h-0 flex-1 overflow-y-auto overscroll-contain">
            {chatsLoading && chats.length === 0 ? (
              <div className="space-y-2 p-3">
                {Array.from({ length: 6 }).map((_, i) => (
                  <Skeleton key={i} className="h-14 w-full" />
                ))}
              </div>
            ) : chats.length === 0 ? (
              <p className="p-4 text-sm text-muted-foreground">
                {t('messages.noChats')}
              </p>
            ) : visibleChats.length === 0 ? (
              <p className="p-4 text-sm text-muted-foreground">
                {t('messages.noMessagesFiltered')}
              </p>
            ) : (
              visibleChats.map((c) => {
                const { title, detail } = chatHeading(c.chat_jid, c.name, t);
                // The server clears this on unmute; a stale timestamp only keeps
                // the icon until the next chat-state refresh, so avoid reading
                // the clock during render.
                const muted =
                  c.muted_until === -1 ||
                  (typeof c.muted_until === 'number' && c.muted_until > 0);
                const state = [
                  c.pinned ? 'pinned' : '',
                  c.archived ? 'archived' : '',
                  muted ? 'muted' : '',
                ]
                  .filter(Boolean)
                  .join(' ');
                return (
                  <button
                    key={c.chat_jid}
                    onClick={() => openChat(c.chat_jid)}
                    className={`flex w-full items-center gap-3 border-b border-border px-3 py-2 text-left hover:bg-accent ${
                      selectedChat === c.chat_jid ? 'bg-accent' : ''
                    }`}
                  >
                    <ChatAvatar jid={c.chat_jid} token={token} label={title} />
                    <div className="min-w-0 flex-1">
                      <span className="flex items-center justify-between gap-2">
                        <span className="flex min-w-0 items-center gap-1">
                          <span className="truncate text-sm font-medium">
                            {title}
                          </span>
                          {state && (
                            <span
                              data-chat-state={state}
                              className="flex shrink-0 items-center gap-0.5 text-muted-foreground"
                            >
                              {c.pinned && <Pin className="h-3 w-3" aria-label="pinned" />}
                              {c.archived && <Archive className="h-3 w-3" aria-label="archived" />}
                              {muted && <BellOff className="h-3 w-3" aria-label="muted" />}
                            </span>
                          )}
                        </span>
                        <span
                          className={`shrink-0 text-[11px] ${
                            c.unread_count ? 'font-medium text-primary' : 'text-muted-foreground'
                          }`}
                        >
                          {formatShort(c.last_timestamp, locale)}
                        </span>
                      </span>
                      {detail && (
                        <span className="block truncate text-[10px] text-muted-foreground">
                          {detail}
                        </span>
                      )}
                      <span className="flex items-center justify-between gap-2">
                        <span className="truncate text-xs text-muted-foreground">
                          {c.last_from_me ? t('messages.youPrefix') : ''}
                          {['delete', 'deleted'].includes(c.last_message_type)
                            ? t('messages.deleted')
                            : c.last_text_content ||
                              (c.last_message_type
                                ? `[${c.last_message_type}]`
                                : '')}
                        </span>
                        {c.unread_count ? (
                          <span
                            className="flex h-5 min-w-5 shrink-0 items-center justify-center rounded-full bg-primary px-1.5 text-[11px] font-semibold text-primary-foreground"
                            aria-label={t('messages.unreadCount', { count: c.unread_count })}
                          >
                            {unreadLabel(c.unread_count)}
                          </span>
                        ) : (
                          <span className="shrink-0 text-[10px] text-muted-foreground">
                            {t('messages.messageCount', {
                              count: c.message_count,
                            })}
                          </span>
                        )}
                      </span>
                    </div>
                  </button>
                );
              })
            )}
          </div>
        </aside>

        {/* Thread */}
        <section
          className={`relative min-h-0 flex-col ${mobileThread ? 'flex' : 'hidden lg:flex'}`}
          onDragOver={(e) => {
            e.preventDefault();
            setDragging(true);
          }}
          onDragLeave={(e) => {
            const next = e.relatedTarget as Node | null;
            if (!next || !e.currentTarget.contains(next)) setDragging(false);
          }}
          onDrop={handleDrop}
        >
          {!selectedChat ? (
            <div className="flex flex-1 items-center justify-center p-8 text-sm text-muted-foreground">
              {t('messages.selectChat')}
            </div>
          ) : (
            <>
              <div className="flex shrink-0 items-center gap-3 border-b border-border bg-background p-3">
                <Button
                  variant="ghost"
                  size="icon"
                  className="lg:hidden"
                  onClick={() => setMobileThread(false)}
                >
                  <ArrowLeft />
                </Button>
                <ChatAvatar
                  jid={selectedChat}
                  token={token}
                  label={activeHeading.title}
                  size={36}
                />
                <div className="min-w-0 flex-1">
                  <p className="truncate text-sm font-medium">{activeHeading.title}</p>
                  <p className="truncate text-xs text-muted-foreground">
                    {[
                      activeHeading.detail,
                      activeChat
                        ? t('messages.messageCount', {
                            count: activeChat.message_count,
                          })
                        : '',
                    ]
                      .filter(Boolean)
                      .join(' · ')}
                  </p>
                </div>
                <Button
                  variant="outline"
                  size="icon"
                  onClick={() => setSearchOpen((open) => !open)}
                  aria-pressed={searchOpen}
                  title={t('messages.searchInChat')}
                  aria-label={t('messages.searchInChat')}
                >
                  <Search />
                </Button>
                <Button
                  variant="outline"
                  size="icon"
                  onClick={() => void recoverHistory()}
                  disabled={syncing}
                  title={t('messages.recoverTitle')}
                  aria-label={t('messages.recoverTitle')}
                >
                  <History className={syncing ? 'animate-spin' : ''} />
                </Button>
              </div>

              {searchOpen && (
                <ThreadSearch
                  key={selectedChat}
                  token={token}
                  chat={selectedChat}
                  onOpen={(id) => void jumpToMessage(id)}
                  onClose={() => setSearchOpen(false)}
                />
              )}

              {/* The jump button lives in here, so whatever opens below the thread
                  (a media preview, the composer) can never end up under it. */}
              <div className="relative flex min-h-0 flex-1 flex-col">
              <div
                ref={threadRef}
                onScroll={handleScroll}
                className="min-h-0 flex-1 overflow-y-auto overscroll-contain p-3 sm:p-4"
              >
                {hasMore && messages.length > 0 && (
                  <div className="mb-3 flex justify-center">
                    <Button
                      variant="outline"
                      size="sm"
                      onClick={loadOlder}
                      disabled={olderLoading}
                    >
                      {olderLoading
                        ? t('common.loading')
                        : t('messages.loadOlder')}
                    </Button>
                  </div>
                )}
                {messagesLoading ? (
                  <div className="space-y-2">
                    {Array.from({ length: 8 }).map((_, i) => (
                      <Skeleton key={i} className="h-10 w-2/3" />
                    ))}
                  </div>
                ) : ordered.length === 0 ? (
                  <p className="py-10 text-center text-sm text-muted-foreground">
                    {t('messages.noMessages')}
                  </p>
                ) : (
                  ordered.map((m, index) => {
                    const prev = ordered[index - 1];
                    const albumKey = m.album_id ?? '';
                    // The group is rendered once, at its first item.
                    if (albumKey && prev?.album_id === albumKey) return null;
                    const albumItems = albumKey
                      ? ordered
                          .filter((item) => item.album_id === albumKey)
                          .sort((a, b) => (a.album_index ?? 0) - (b.album_index ?? 0))
                      : [m];
                    const newDay =
                      !prev || formatDay(prev.timestamp, locale) !== formatDay(m.timestamp, locale);
                    const showSender =
                      showSenderNames &&
                      !m.is_from_me &&
                      (newDay ||
                        !prev ||
                        prev.is_from_me ||
                        prev.sender_jid !== m.sender_jid);
                    const unreadInGroup = albumItems.some(
                      (item) => item.message_id === firstUnreadId
                    );
                    return (
                      <Fragment key={albumKey || m.message_id}>
                        {newDay && (
                          <div className="my-3 flex justify-center">
                            <span className="rounded-full bg-muted px-3 py-1 text-[11px] text-muted-foreground">
                              {formatDay(m.timestamp, locale)}
                            </span>
                          </div>
                        )}
                        {unreadInGroup && (
                          <div data-unread-divider className="my-3 flex justify-center">
                            <span className="rounded-full bg-primary/15 px-3 py-1 text-[11px] font-medium text-primary">
                              {t('messages.unreadCount', { count: unreadInThread.length })}
                            </span>
                          </div>
                        )}
                        <div
                          data-album-id={albumKey || undefined}
                          className={
                            albumKey && albumItems.length > 1
                              ? 'mb-1.5 rounded-xl border border-border/60 bg-background/50 p-1'
                              : undefined
                          }
                        >
                          {albumItems.map((item) => {
                            const quoted = item.quoted_message_id
                              ? messagesById.get(item.quoted_message_id)
                              : undefined;
                            return (
                              <Bubble
                                key={item.message_id}
                                message={item}
                                token={token}
                                mediaLocal={flags.mediaLocal}
                                senderName={namesForChat[jidUser(item.sender_jid)]}
                                showSender={
                                  albumItems.length === 1 ? showSender : false
                                }
                                quotedMessage={quoted}
                                highlighted={item.message_id === jumpTarget}
                                onOpenMedia={openMedia}
                              />
                            );
                          })}
                        </div>
                      </Fragment>
                    );
                  })
                )}
              </div>

              {!atBottom && ordered.length > 0 && (
                <Button
                  type="button"
                  size="icon"
                  variant="outline"
                  onClick={scrollToBottom}
                  className="absolute bottom-4 right-4 z-10 rounded-full shadow-md"
                  title={t('messages.jumpToLatest')}
                  aria-label={t('messages.jumpToLatest')}
                >
                  <ArrowDown className="h-4 w-4" />
                  {unreadCount > 0 && (
                    <span className="absolute -right-1.5 -top-1.5 flex h-5 min-w-5 items-center justify-center rounded-full bg-primary px-1 text-[11px] font-semibold text-primary-foreground">
                      {unreadLabel(unreadCount)}
                    </span>
                  )}
                </Button>
              )}
              </div>

              {dragging && (
                <div className="pointer-events-none absolute inset-3 z-20 flex items-center justify-center rounded-xl border-2 border-dashed border-primary bg-background/80 text-sm font-medium text-primary">
                  {t('messages.dropFile')}
                </div>
              )}

              {attachFile && (
                <div className="shrink-0 border-t border-border p-3">
                  <div className="flex items-center gap-3">
                    {attachPreview ? (
                      attachFile.type.startsWith('video/') ? (
                        <video
                          src={attachPreview}
                          className="h-14 w-14 rounded-md object-cover"
                          muted
                        />
                      ) : (
                        <img
                          src={attachPreview}
                          alt={attachFile.name}
                          className="h-14 w-14 rounded-md object-cover"
                        />
                      )
                    ) : (
                      <div className="flex h-14 w-14 items-center justify-center rounded-md bg-muted">
                        <Paperclip className="h-5 w-5 text-muted-foreground" />
                      </div>
                    )}
                    <div className="min-w-0 flex-1">
                      <p className="truncate text-xs font-medium">
                        {attachFile.name}
                      </p>
                      <p className="text-[11px] text-muted-foreground">
                        {humanSize(attachFile.size)}
                      </p>
                      {uploadProgress !== null && (
                        <div className="mt-1 h-1 w-full overflow-hidden rounded-full bg-muted">
                          <div
                            className="h-full bg-primary transition-all"
                            style={{ width: `${uploadProgress}%` }}
                          />
                        </div>
                      )}
                    </div>
                    <button
                      onClick={() => setAttachment(null)}
                      title={t('messages.removeAttachment')}
                    >
                      <X className="h-4 w-4" />
                    </button>
                  </div>
                </div>
              )}

              <div className="flex shrink-0 items-end gap-2 border-t border-border bg-background p-3 pb-[max(0.75rem,env(safe-area-inset-bottom))]">
                <input
                  ref={fileInputRef}
                  type="file"
                  className="hidden"
                  onChange={(e) => setAttachment(e.target.files?.[0] ?? null)}
                />
                <Button
                  variant="outline"
                  size="icon"
                  onClick={() => fileInputRef.current?.click()}
                  title={t('messages.attachTitle')}
                >
                  <Paperclip />
                </Button>
                <Input
                  value={draft}
                  onChange={(e) => setDraft(e.target.value)}
                  onPaste={handlePaste}
                  onKeyDown={(e) => {
                    if (e.key === 'Enter' && !e.shiftKey) {
                      e.preventDefault();
                      if (!sending) void send();
                    }
                  }}
                  placeholder={t('messages.messagePlaceholder')}
                />
                <Button
                  onClick={() => void send()}
                  disabled={sending || (!draft.trim() && !attachFile)}
                >
                  {sending ? (
                    <Loader2 className="animate-spin" />
                  ) : (
                    <SendHorizontal />
                  )}
                  <span className="hidden sm:inline">{t('messages.send')}</span>
                </Button>
              </div>
            </>
          )}
        </section>
      </div>

      <NewChatDialog
        open={newChatOpen}
        onOpenChange={setNewChatOpen}
        instanceId={instanceId}
        instanceToken={token}
        recentChats={chats}
        onSelect={openChat}
      />

      <MediaViewer
        open={Boolean(viewer)}
        items={viewer?.items ?? []}
        initialIndex={viewer?.index ?? 0}
        token={token}
        onClose={() => setViewer(null)}
      />

      <TestMessageModal
        open={testModalOpen}
        onClose={() => setTestModalOpen(false)}
        instance={instance ?? null}
      />
    </div>
  );
}
