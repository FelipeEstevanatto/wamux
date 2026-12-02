import { useState } from 'react';
import { toast } from 'sonner';
import { Button, Input, Label } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import * as api from '@/services/api/instances';
import type { CloudTemplate } from '@/types/instance';

/** Sends one approved template, optionally through the Marketing Messages API. */
export default function TemplateSendForm({
  token,
  template,
  onClose,
}: {
  token: string;
  template: CloudTemplate;
  onClose: () => void;
}) {
  const { t } = useI18n();
  const marketing = (template.category || '').toUpperCase() === 'MARKETING';
  const [number, setNumber] = useState('');
  const [components, setComponents] = useState('');
  const [useMarketingApi, setUseMarketingApi] = useState(marketing);
  const [busy, setBusy] = useState(false);

  const send = async () => {
    let parsed: unknown;
    if (components.trim()) {
      try {
        parsed = JSON.parse(components);
      } catch {
        toast.error(t('cloud.send.badJson'));
        return;
      }
    }
    setBusy(true);
    try {
      await api.sendCloudTemplate(token, {
        number: number.trim(),
        name: template.name,
        language: template.language,
        components: parsed,
        marketingMessages: marketing && useMarketingApi,
      });
      toast.success(t('cloud.send.sent'));
      onClose();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.send.error'));
    } finally {
      setBusy(false);
    }
  };

  return (
    <div className="space-y-2 rounded-md border border-primary/40 p-3">
      <div className="flex items-center justify-between gap-2">
        <h3 className="text-sm font-semibold">
          {t('cloud.send.title', { name: template.name, language: template.language })}
        </h3>
        <Button variant="ghost" size="sm" onClick={onClose}>{t('cloud.cancel')}</Button>
      </div>
      <div className="space-y-1">
        <Label htmlFor="tpl-number">{t('cloud.send.number')}</Label>
        <Input id="tpl-number" value={number} onChange={(e) => setNumber(e.target.value)} placeholder="5511999999999" />
      </div>
      <div className="space-y-1">
        <Label htmlFor="tpl-components">{t('cloud.send.components')}</Label>
        <textarea
          id="tpl-components"
          className="min-h-20 w-full rounded-md border border-sidebar-border bg-sidebar p-2 font-mono text-xs"
          value={components}
          onChange={(e) => setComponents(e.target.value)}
          placeholder='[{"type":"body","parameters":[{"type":"text","text":"12345"}]}]'
        />
      </div>
      {marketing && (
        <label className="flex items-start gap-2 text-xs">
          <input
            type="checkbox"
            className="mt-0.5"
            checked={useMarketingApi}
            onChange={(e) => setUseMarketingApi(e.target.checked)}
          />
          <span>
            <span className="font-medium">{t('cloud.send.marketingApi')}</span>
            <span className="block text-sidebar-foreground/60">{t('cloud.send.marketingApiHint')}</span>
          </span>
        </label>
      )}
      <Button onClick={() => void send()} disabled={busy || !number.trim()}>
        {busy ? t('cloud.send.sending') : t('cloud.send.send')}
      </Button>
    </div>
  );
}
