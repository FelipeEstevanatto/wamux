import { useState } from 'react';
import { toast } from 'sonner';
import { Button } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import * as api from '@/services/api/instances';
import type { CoexistenceSyncRequest } from '@/types/instance';

/**
 * Coexistence: a number that keeps working in the WhatsApp Business app. After
 * onboarding, Meta sends the app's contacts and history once each, on request,
 * within 24 hours.
 */
export default function CoexistencePanel({ token }: { token: string }) {
  const { t } = useI18n();
  const [busy, setBusy] = useState(false);
  const [requests, setRequests] = useState<CoexistenceSyncRequest[]>([]);

  const sync = async (types: Array<'contacts' | 'history'>) => {
    setBusy(true);
    try {
      const done = await api.requestCoexistenceSync(token, types);
      setRequests((prev) => [...prev, ...done]);
      toast.success(t('cloud.coexistence.requested'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.coexistence.error'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="rounded-md border border-sidebar-border p-3">
      <h3 className="text-sm font-semibold">{t('cloud.coexistence.title')}</h3>
      <p className="mt-1 text-xs text-sidebar-foreground/60">{t('cloud.coexistence.description')}</p>
      <div className="mt-2 flex flex-wrap gap-2">
        <Button onClick={() => void sync(['contacts', 'history'])} disabled={busy}>
          {busy ? t('cloud.coexistence.requesting') : t('cloud.coexistence.syncBoth')}
        </Button>
        <Button variant="outline" onClick={() => void sync(['contacts'])} disabled={busy}>
          {t('cloud.coexistence.syncContacts')}
        </Button>
        <Button variant="outline" onClick={() => void sync(['history'])} disabled={busy}>
          {t('cloud.coexistence.syncHistory')}
        </Button>
      </div>
      <p className="mt-2 text-xs text-amber-600 dark:text-amber-400">{t('cloud.coexistence.deadline')}</p>
      {requests.length > 0 && (
        <ul className="mt-2 space-y-1 text-xs">
          {requests.map((r) => (
            <li key={`${r.type}:${r.requestId}`}>
              {t(`cloud.coexistence.type.${r.type}`)}: <span className="font-mono">{r.requestId || '—'}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}
