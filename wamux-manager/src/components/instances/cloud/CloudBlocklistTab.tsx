import { useCallback, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { Badge, Button, Input, Label } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import * as api from '@/services/api/instances';

/** "5511999999999@s.whatsapp.net" or "US.123@bsuid" → the part to show and send. */
const userOf = (jid?: string) => (jid ?? '').split('@')[0];

/** Meta's block list for a Cloud number. */
export default function CloudBlocklistTab({ token }: { token: string }) {
  const { t } = useI18n();
  const [users, setUsers] = useState<string[]>([]);
  const [number, setNumber] = useState('');
  const [busy, setBusy] = useState<string | null>(null);

  const load = useCallback(async () => {
    setBusy('load');
    try {
      const list = await api.getBlocklist(token);
      setUsers((list.Items ?? []).map((i) => userOf(i.PN || i.LID)).filter(Boolean));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.blocklist.loadError'));
    } finally {
      setBusy(null);
    }
  }, [token, t]);

  // The loading function owns the network fetch and its resulting state.
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => { void load(); }, [load]);

  const block = async () => {
    setBusy('block');
    try {
      await api.blockContact(token, number.trim());
      setNumber('');
      toast.success(t('cloud.blocklist.blocked'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.blocklist.blockError'));
    } finally {
      setBusy(null);
    }
  };

  const unblock = async (user: string) => {
    setBusy(user);
    try {
      await api.unblockContact(token, user);
      toast.success(t('cloud.blocklist.unblocked'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.blocklist.unblockError'));
    } finally {
      setBusy(null);
    }
  };

  return (
    <div className="space-y-4">
      <div className="space-y-1">
        <Label htmlFor="cloud-block">{t('cloud.blocklist.number')}</Label>
        <div className="flex gap-2">
          <Input
            id="cloud-block"
            value={number}
            onChange={(e) => setNumber(e.target.value)}
            placeholder="5511999999999"
          />
          <Button onClick={() => void block()} disabled={!!busy || !number.trim()}>
            {busy === 'block' ? t('cloud.blocklist.blocking') : t('cloud.blocklist.block')}
          </Button>
        </div>
        <p className="text-xs text-sidebar-foreground/60">{t('cloud.blocklist.hint')}</p>
      </div>

      <div className="space-y-2">
        <div className="flex items-center justify-between">
          <h3 className="text-sm font-semibold">{t('cloud.blocklist.title')}</h3>
          <Badge variant="secondary">{users.length}</Badge>
        </div>
        {users.length === 0 ? (
          <p className="text-xs text-sidebar-foreground/60">
            {busy === 'load' ? t('cloud.loading') : t('cloud.blocklist.empty')}
          </p>
        ) : (
          <div className="max-h-72 divide-y divide-sidebar-border overflow-auto rounded-md border border-sidebar-border">
            {users.map((user) => (
              <div key={user} className="flex items-center justify-between gap-2 p-2 text-xs">
                <span className="font-mono">{user}</span>
                <Button variant="ghost" size="sm" onClick={() => void unblock(user)} disabled={!!busy}>
                  {busy === user ? t('cloud.blocklist.unblocking') : t('cloud.blocklist.unblock')}
                </Button>
              </div>
            ))}
          </div>
        )}
      </div>
    </div>
  );
}
