import { useCallback, useEffect, useState } from 'react';
import type { ChangeEvent } from 'react';
import { Button, Card, CardContent, ConfirmDialog, Input, Label, Badge } from '@/components/ui';
import { toast } from 'sonner';
import * as api from '@/services/api/instances';
import type {
  CloudAccountEvent, CloudDiagnostics, CloudTemplate, EmbeddedAsset, Instance, MarketingMessagesStatus,
} from '@/types/instance';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import CloudProfileTab from './cloud/CloudProfileTab';
import CloudBlocklistTab from './cloud/CloudBlocklistTab';
import CoexistencePanel from './cloud/CoexistencePanel';
import TemplateSendForm from './cloud/TemplateSendForm';

type Props = { instance: Instance };
type Tab = 'overview' | 'credentials' | 'phone' | 'profile' | 'templates' | 'blocklist' | 'events' | 'diagnostics';

const emptyForm = {
  appId: '',
  wabaId: '',
  phoneNumberId: '',
  businessId: '',
  accessToken: '',
  enforceWindow: true,
};

const emptyTemplate = { name: '', language: 'en_US', category: 'UTILITY', header: '', body: '', footer: '', buttons: '' };

export default function CloudSettingsCard({ instance }: Props) {
  const { t } = useI18n();
  const token = instance.apikey || '';
  const [tab, setTab] = useState<Tab>('overview');
  const [form, setForm] = useState(emptyForm);
  const [pin, setPin] = useState('');
  const [diagnostics, setDiagnostics] = useState<CloudDiagnostics | null>(null);
  const [templates, setTemplates] = useState<CloudTemplate[]>([]);
  const [events, setEvents] = useState<CloudAccountEvent[]>([]);
  const [eventField, setEventField] = useState('');
  const [templateForm, setTemplateForm] = useState(emptyTemplate);
  const [editingTemplate, setEditingTemplate] = useState<CloudTemplate | null>(null);
  const [deleteTarget, setDeleteTarget] = useState<CloudTemplate | null>(null);
  const [busy, setBusy] = useState<string | null>(null);
  const [embeddedState, setEmbeddedState] = useState('');
  const [embeddedAssets, setEmbeddedAssets] = useState<EmbeddedAsset[]>([]);
  const [coexistence, setCoexistence] = useState(false);
  const [marketing, setMarketing] = useState<MarketingMessagesStatus | null>(null);
  const [sendTemplate, setSendTemplate] = useState<CloudTemplate | null>(null);

  const load = useCallback(async () => {
    if (!token) return;
    try {
      const [creds, diag, tpls, evts, mm] = await Promise.all([
        api.getCloudCredentials(token).catch(() => null),
        api.getCloudDiagnostics(token).catch(() => null),
        api.listCloudTemplates(token).catch(() => []),
        api.listCloudAccountEvents(token, { limit: 100 }).catch(() => []),
        api.getMarketingMessagesStatus(token).catch(() => null),
      ]);
      if (creds?.configured) {
        setForm({
          appId: creds.appId || '',
          wabaId: creds.wabaId || '',
          phoneNumberId: creds.phoneNumberId || '',
          businessId: creds.businessId || '',
          accessToken: '',
          enforceWindow: creds.enforceWindow !== false,
        });
      }
      setDiagnostics(diag);
      setTemplates(tpls);
      setEvents(evts);
      setMarketing(mm);
    } catch (error) {
      console.error(error);
    }
  }, [token]);

  // The loading function owns the network fetch and its resulting state.
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => { void load(); }, [load]);

  const set = (key: keyof typeof form) => (e: ChangeEvent<HTMLInputElement>) =>
    setForm((prev) => ({ ...prev, [key]: e.target.value }));

  const save = async () => {
    setBusy('save');
    try {
      await api.setCloudCredentials(token, {
        appId: form.appId || undefined,
        wabaId: form.wabaId,
        phoneNumberId: form.phoneNumberId,
        businessId: form.businessId || undefined,
        accessToken: form.accessToken || undefined,
        enforceWindow: form.enforceWindow,
      });
      toast.success(t('cloud.credentials.saved'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.credentials.saveError'));
    } finally { setBusy(null); }
  };

  const verify = async () => {
    setBusy('verify');
    try {
      await api.verifyCloud(token);
      toast.success(t('cloud.overview.verified'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.overview.verifyError'));
    } finally { setBusy(null); }
  };

  const register = async () => {
    setBusy('register');
    try {
      await api.registerCloudPhone(token, pin);
      setPin('');
      toast.success(t('cloud.phone.registered'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.phone.registerError'));
    } finally { setBusy(null); }
  };

  const deregister = async () => {
    setBusy('deregister');
    try {
      await api.deregisterCloudPhone(token);
      toast.success(t('cloud.phone.deregistered'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.phone.deregisterError'));
    } finally { setBusy(null); }
  };

  const startEmbedded = async () => {
    setBusy('embedded');
    try {
      const start = await api.startEmbeddedSignup(token, { coexistence });
      setEmbeddedState(start.state);
      setEmbeddedAssets([]);
      window.open(start.url, '_blank', 'noopener,noreferrer');
      toast.success(t('cloud.embedded.started'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.embedded.startError'));
    } finally { setBusy(null); }
  };

  const loadEmbeddedAssets = async () => {
    if (!embeddedState) return;
    setBusy('embedded-assets');
    try {
      setEmbeddedAssets(await api.listEmbeddedAssets(token, embeddedState));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.embedded.assetsError'));
    } finally { setBusy(null); }
  };

  const chooseEmbeddedAsset = async (asset: EmbeddedAsset) => {
    setBusy('embedded-select');
    try {
      await api.selectEmbeddedAsset(token, embeddedState, asset.wabaId, asset.phoneNumberId);
      setEmbeddedAssets([]);
      setEmbeddedState('');
      toast.success(t('cloud.embedded.connected'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.embedded.selectError'));
    } finally { setBusy(null); }
  };

  const sync = async () => {
    setBusy('sync');
    try {
      setTemplates(await api.syncCloudTemplates(token));
      toast.success(t('cloud.templates.synced'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.templates.syncError'));
    } finally { setBusy(null); }
  };

  const loadEvents = async (field = eventField) => {
    setBusy('events');
    try {
      setEvents(await api.listCloudAccountEvents(token, { field: field || undefined, limit: 100 }));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.events.loadError'));
    } finally { setBusy(null); }
  };

  const saveTemplate = async () => {
    if (!templateForm.name.trim() || !templateForm.language.trim()) {
      toast.error(t('cloud.templates.nameRequired'));
      return;
    }
    if (!editingTemplate && !templateForm.body.trim()) {
      toast.error(t('cloud.templates.bodyRequired'));
      return;
    }
    setBusy('template');
    try {
      const components: Array<Record<string, unknown>> = [];
      if (templateForm.header.trim()) components.push({ type: 'HEADER', format: 'TEXT', text: templateForm.header.trim() });
      if (templateForm.body.trim()) components.push({ type: 'BODY', text: templateForm.body.trim() });
      if (templateForm.footer.trim()) components.push({ type: 'FOOTER', text: templateForm.footer.trim() });
      const buttonLabels = templateForm.buttons.split(',').map((b) => b.trim()).filter(Boolean);
      if (buttonLabels.length > 0) {
        components.push({ type: 'BUTTONS', buttons: buttonLabels.map((text) => ({ type: 'QUICK_REPLY', text })) });
      }
      if (editingTemplate) {
        await api.updateCloudTemplate(token, editingTemplate.name, editingTemplate.language, {
          category: templateForm.category,
          components: components.length ? components : undefined,
        });
        toast.success(t('cloud.templates.updated'));
      } else {
        await api.createCloudTemplate(token, {
          name: templateForm.name.trim(),
          language: templateForm.language.trim(),
          category: templateForm.category,
          components: components.length ? components : undefined,
        });
        toast.success(t('cloud.templates.created'));
      }
      setTemplateForm(emptyTemplate);
      setEditingTemplate(null);
      setTemplates(await api.listCloudTemplates(token));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.templates.saveError'));
    } finally { setBusy(null); }
  };

  const deleteTemplate = async () => {
    if (!deleteTarget) return;
    setBusy('delete-template');
    try {
      await api.deleteCloudTemplate(token, deleteTarget.name, deleteTarget.language);
      setDeleteTarget(null);
      setTemplates(await api.listCloudTemplates(token));
      toast.success(t('cloud.templates.deleted'));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.templates.deleteError'));
    } finally { setBusy(null); }
  };

  const tabs: Array<{ id: Tab; label: string }> = [
    { id: 'overview', label: t('cloud.tab.overview') },
    { id: 'credentials', label: t('cloud.tab.credentials') },
    { id: 'phone', label: t('cloud.tab.phone') },
    { id: 'profile', label: t('cloud.tab.profile') },
    { id: 'templates', label: t('cloud.tab.templates') },
    { id: 'blocklist', label: t('cloud.tab.blocklist') },
    { id: 'events', label: t('cloud.tab.events') },
    { id: 'diagnostics', label: t('cloud.tab.diagnostics') },
  ];
  const yes = (v?: boolean) => (v ? t('cloud.yes') : t('cloud.no'));

  return (
    <Card className="scroll-mt-16 border-sidebar-border bg-card">
      <CardContent className="space-y-4 p-6">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <div>
            <h2 className="text-lg font-semibold text-sidebar-foreground">{t('cloud.title')}</h2>
            <p className="text-xs text-sidebar-foreground/60">{t('cloud.subtitle')}</p>
          </div>
          <div className="flex gap-2">
            {diagnostics?.phoneRegistered && <Badge className="bg-green-500/10 text-green-600">{t('cloud.badge.registered')}</Badge>}
            {diagnostics?.subscribed && <Badge className="bg-blue-500/10 text-blue-600">{t('cloud.badge.subscribed')}</Badge>}
            {diagnostics && !diagnostics.tokenValid && <Badge className="bg-red-500/10 text-red-600">{t('cloud.badge.tokenInvalid')}</Badge>}
          </div>
        </div>

        <div className="flex flex-wrap gap-1 border-b border-sidebar-border pb-2">
          {tabs.map((item) => (
            <Button
              key={item.id}
              size="sm"
              variant={tab === item.id ? 'default' : 'ghost'}
              onClick={() => setTab(item.id)}
            >
              {item.label}
            </Button>
          ))}
        </div>

        {tab === 'overview' && (
          <div className="space-y-3">
            <div className="grid gap-2 rounded-md bg-sidebar-accent/30 p-3 text-xs md:grid-cols-2">
              <div>{t('cloud.field.displayPhone')}: {diagnostics?.displayPhoneNumber || '—'}</div>
              <div>{t('cloud.field.verifiedName')}: {diagnostics?.verifiedName || '—'}</div>
              <div>{t('cloud.field.quality')}: {diagnostics?.qualityRating || '—'}</div>
              <div>{t('cloud.field.messagingLimit')}: {diagnostics?.messagingLimit || '—'}</div>
              <div>{t('cloud.field.templates', {
                approved: diagnostics?.templatesApproved ?? 0,
                pending: diagnostics?.templatesPending ?? 0,
                rejected: diagnostics?.templatesRejected ?? 0,
              })}</div>
              <div>{t('cloud.field.lastWebhook')}: {diagnostics?.lastWebhookAt || '—'}</div>
              <div>{t('cloud.field.effectiveRps')}: {diagnostics?.effectiveRPS ?? '—'}</div>
              <div>{t('cloud.field.appSecret')}: {diagnostics?.appSecretSet ? t('cloud.configured') : t('cloud.missing')}</div>
              <div className="md:col-span-2">
                {t('cloud.field.marketingMessages')}: {marketing?.status ? <Badge variant="secondary">{marketing.status}</Badge> : '—'}
              </div>
            </div>
            <div className="flex flex-wrap gap-2">
              <Button onClick={verify} disabled={!!busy}>{busy === 'verify' ? t('cloud.overview.verifying') : t('cloud.overview.verify')}</Button>
              <Button variant="outline" onClick={sync} disabled={!!busy}>{busy === 'sync' ? t('cloud.templates.syncing') : t('cloud.templates.sync')}</Button>
            </div>
          </div>
        )}

        {tab === 'credentials' && (
          <div className="space-y-4">
            <div className="grid gap-3 md:grid-cols-2">
              <div className="space-y-1">
                <Label>{t('cloud.credentials.appId')}</Label>
                <Input value={form.appId} onChange={set('appId')} placeholder="1234567890" />
              </div>
              <div className="space-y-1">
                <Label>{t('cloud.credentials.wabaId')}</Label>
                <Input value={form.wabaId} onChange={set('wabaId')} placeholder="9876543210" />
              </div>
              <div className="space-y-1">
                <Label>{t('cloud.credentials.phoneNumberId')}</Label>
                <Input value={form.phoneNumberId} onChange={set('phoneNumberId')} placeholder="1122334455" />
              </div>
              <div className="space-y-1">
                <Label>{t('cloud.credentials.businessId')}</Label>
                <Input value={form.businessId} onChange={set('businessId')} placeholder="5566778899" />
              </div>
              <div className="space-y-1 md:col-span-2">
                <Label>{t('cloud.credentials.accessToken')} {form.accessToken ? '' : t('cloud.credentials.unchangedIfBlank')}</Label>
                <Input
                  type="password"
                  autoComplete="off"
                  value={form.accessToken}
                  onChange={set('accessToken')}
                  placeholder="EAAG..."
                />
              </div>
            </div>
            <Button onClick={save} disabled={!!busy}>{busy === 'save' ? t('cloud.saving') : t('cloud.credentials.save')}</Button>
          </div>
        )}

        {tab === 'phone' && (
          <div className="space-y-4">
            <div className="rounded-md border border-sidebar-border p-3">
              <Label>{t('cloud.phone.registerLabel')}</Label>
              <div className="mt-2 flex gap-2">
                <Input value={pin} onChange={(e) => setPin(e.target.value)} maxLength={6} placeholder="123456" />
                <Button onClick={register} disabled={!!busy || pin.length !== 6}>
                  {busy === 'register' ? t('cloud.phone.registering') : t('cloud.phone.register')}
                </Button>
                <Button variant="outline" onClick={deregister} disabled={!!busy}>
                  {busy === 'deregister' ? t('cloud.phone.deregistering') : t('cloud.phone.deregister')}
                </Button>
              </div>
              <p className="mt-1 text-xs text-sidebar-foreground/60">
                {t('cloud.phone.pinHint')}
              </p>
            </div>
            <div className="grid gap-2 rounded-md bg-sidebar-accent/30 p-3 text-xs md:grid-cols-2">
              <div>{t('cloud.field.status')}: {diagnostics?.phoneRegistered ? t('cloud.phone.isRegistered') : t('cloud.phone.notRegistered')}</div>
              <div>{t('cloud.field.subscription')}: {diagnostics?.subscribed ? t('cloud.phone.isSubscribed') : t('cloud.phone.notSubscribed')}</div>
              <div>{t('cloud.field.displayPhone')}: {diagnostics?.displayPhoneNumber || '—'}</div>
              <div>{t('cloud.field.quality')}: {diagnostics?.qualityRating || '—'}</div>
            </div>

            <div className="rounded-md border border-sidebar-border p-3">
              <h3 className="text-sm font-semibold">{t('cloud.embedded.title')}</h3>
              <p className="mt-1 text-xs text-sidebar-foreground/60">{t('cloud.embedded.description')}</p>
              <label className="mt-2 flex items-start gap-2 text-xs">
                <input
                  type="checkbox"
                  className="mt-0.5"
                  checked={coexistence}
                  onChange={(e) => setCoexistence(e.target.checked)}
                />
                <span>
                  <span className="font-medium">{t('cloud.embedded.coexistence')}</span>
                  <span className="block text-sidebar-foreground/60">{t('cloud.embedded.coexistenceHint')}</span>
                </span>
              </label>
              <div className="mt-2 flex flex-wrap gap-2">
                <Button onClick={startEmbedded} disabled={!!busy}>
                  {busy === 'embedded' ? t('cloud.embedded.opening') : t('cloud.embedded.connect')}
                </Button>
                <Button variant="outline" onClick={() => void loadEmbeddedAssets()} disabled={!embeddedState || !!busy}>
                  {busy === 'embedded-assets' ? t('cloud.loading') : t('cloud.embedded.loadAssets')}
                </Button>
              </div>
              {embeddedAssets.length > 0 && (
                <div className="mt-2 divide-y divide-sidebar-border rounded border border-sidebar-border">
                  {embeddedAssets.map((asset) => (
                    <div key={`${asset.wabaId}:${asset.phoneNumberId}`} className="flex items-center justify-between gap-2 p-2 text-xs">
                      <div>
                        <div className="font-medium">{asset.wabaName || asset.wabaId}</div>
                        <div className="text-sidebar-foreground/60">{asset.displayPhoneNumber || asset.phoneNumberId}</div>
                      </div>
                      <Button size="sm" onClick={() => void chooseEmbeddedAsset(asset)} disabled={!!busy}>
                        {busy === 'embedded-select' ? t('cloud.embedded.connecting') : t('cloud.embedded.useNumber')}
                      </Button>
                    </div>
                  ))}
                </div>
              )}
            </div>

            <CoexistencePanel token={token} />
          </div>
        )}

        {tab === 'profile' && <CloudProfileTab token={token} />}

        {tab === 'blocklist' && <CloudBlocklistTab token={token} />}

        {tab === 'templates' && (
          <div className="space-y-4">
            <div className="rounded-md border border-sidebar-border p-3">
              <div className="mb-2 flex items-center justify-between gap-2">
                <h3 className="text-sm font-semibold">{editingTemplate ? t('cloud.templates.edit') : t('cloud.templates.create')}</h3>
                {editingTemplate && (
                  <Button variant="ghost" size="sm" onClick={() => { setEditingTemplate(null); setTemplateForm(emptyTemplate); }}>
                    {t('cloud.templates.cancelEdit')}
                  </Button>
                )}
              </div>
              <div className="grid gap-2 md:grid-cols-3">
                <Input
                  value={templateForm.name}
                  onChange={(e) => setTemplateForm((p) => ({ ...p, name: e.target.value }))}
                  placeholder="order_update"
                  disabled={!!editingTemplate}
                />
                <Input
                  value={templateForm.language}
                  onChange={(e) => setTemplateForm((p) => ({ ...p, language: e.target.value }))}
                  placeholder="en_US"
                  disabled={!!editingTemplate}
                />
                <select
                  className="h-9 rounded-md border border-sidebar-border bg-sidebar px-2 text-sm"
                  value={templateForm.category}
                  onChange={(e) => setTemplateForm((p) => ({ ...p, category: e.target.value }))}
                >
                  <option value="UTILITY">UTILITY</option>
                  <option value="MARKETING">MARKETING</option>
                  <option value="AUTHENTICATION">AUTHENTICATION</option>
                </select>
              </div>
              <div className="mt-2 grid gap-2 md:grid-cols-2">
                <Input
                  value={templateForm.header}
                  onChange={(e) => setTemplateForm((p) => ({ ...p, header: e.target.value }))}
                  placeholder={t('cloud.templates.headerPlaceholder')}
                />
                <Input
                  value={templateForm.footer}
                  onChange={(e) => setTemplateForm((p) => ({ ...p, footer: e.target.value }))}
                  placeholder={t('cloud.templates.footerPlaceholder')}
                />
              </div>
              <textarea
                className="mt-2 min-h-20 w-full rounded-md border border-sidebar-border bg-sidebar p-2 text-sm"
                value={templateForm.body}
                onChange={(e) => setTemplateForm((p) => ({ ...p, body: e.target.value }))}
                placeholder={editingTemplate ? t('cloud.templates.bodyKeep') : t('cloud.templates.bodyPlaceholder')}
              />
              <Input
                className="mt-2"
                value={templateForm.buttons}
                onChange={(e) => setTemplateForm((p) => ({ ...p, buttons: e.target.value }))}
                placeholder={t('cloud.templates.buttonsPlaceholder')}
              />
              <div className="mt-2 flex gap-2">
                <Button onClick={saveTemplate} disabled={!!busy}>{busy === 'template' ? t('cloud.saving') : editingTemplate ? t('cloud.templates.submitUpdate') : t('cloud.templates.create')}</Button>
                <Button variant="outline" onClick={sync} disabled={!!busy}>{busy === 'sync' ? t('cloud.templates.syncing') : t('cloud.templates.syncFromMeta')}</Button>
              </div>
            </div>

            {sendTemplate && (
              <TemplateSendForm
                key={`${sendTemplate.name}:${sendTemplate.language}`}
                token={token}
                template={sendTemplate}
                onClose={() => setSendTemplate(null)}
              />
            )}

            <div className="space-y-2">
              <div className="flex items-center justify-between">
                <h3 className="text-sm font-semibold">{t('cloud.tab.templates')}</h3>
                <Badge variant="secondary">{templates.length}</Badge>
              </div>
              {templates.length === 0 ? (
                <p className="text-xs text-sidebar-foreground/60">{t('cloud.templates.empty')}</p>
              ) : (
                <div className="max-h-72 divide-y divide-sidebar-border overflow-auto rounded-md border border-sidebar-border">
                  {templates.map((tpl) => (
                    <div key={`${tpl.name}:${tpl.language}`} className="flex items-center justify-between gap-2 p-2 text-xs">
                      <div className="min-w-0">
                        <div className="truncate font-medium">{tpl.name}</div>
                        <div className="truncate text-sidebar-foreground/60">{tpl.language} · {tpl.category || '—'}</div>
                        {tpl.rejectedReason && <div className="truncate text-red-500">{tpl.rejectedReason}</div>}
                      </div>
                      <Badge variant="secondary">{tpl.status || 'UNKNOWN'}</Badge>
                      <div className="flex gap-1">
                        <Button
                          variant="ghost"
                          size="sm"
                          onClick={() => {
                            setEditingTemplate(tpl);
                            setTemplateForm({
                              name: tpl.name, language: tpl.language,
                              category: tpl.category || 'UTILITY', header: '', body: '', footer: '', buttons: '',
                            });
                          }}
                        >
                          {t('cloud.edit')}
                        </Button>
                        {(tpl.status || '').toUpperCase() === 'APPROVED' && (
                          <Button variant="ghost" size="sm" onClick={() => setSendTemplate(tpl)}>{t('cloud.send.send')}</Button>
                        )}
                        <Button variant="ghost" size="sm" onClick={() => setDeleteTarget(tpl)}>{t('cloud.delete')}</Button>
                      </div>
                    </div>
                  ))}
                </div>
              )}
            </div>
          </div>
        )}

        {tab === 'events' && (
          <div className="space-y-3">
            <div className="flex flex-wrap items-end gap-2">
              <div className="space-y-1">
                <Label>{t('cloud.events.filter')}</Label>
                <Input
                  value={eventField}
                  onChange={(e) => setEventField(e.target.value)}
                  placeholder="message_template_status_update"
                />
              </div>
              <Button variant="outline" onClick={() => void loadEvents()} disabled={!!busy}>
                {busy === 'events' ? t('cloud.loading') : t('cloud.events.apply')}
              </Button>
              <Button variant="ghost" onClick={() => { setEventField(''); void loadEvents(''); }}>{t('cloud.events.clear')}</Button>
            </div>
            {events.length === 0 ? (
              <p className="text-xs text-sidebar-foreground/60">{t('cloud.events.empty')}</p>
            ) : (
              <div className="max-h-80 divide-y divide-sidebar-border overflow-auto rounded-md border border-sidebar-border">
                {events.map((event) => (
                  <div key={event.id} className="space-y-1 p-2 text-xs">
                    <div className="flex flex-wrap items-center justify-between gap-2">
                      <span className="font-medium">{event.field}</span>
                      <Badge variant="secondary">{event.eventType || 'event'}</Badge>
                    </div>
                    <div className="text-sidebar-foreground/60">{event.receivedAt || '—'}</div>
                    {event.payload && (
                      <pre className="max-h-24 overflow-auto rounded bg-sidebar-accent/40 p-2 text-[11px]">
                        {event.payload}
                      </pre>
                    )}
                  </div>
                ))}
              </div>
            )}
          </div>
        )}

        {tab === 'diagnostics' && (
          <div className="space-y-2 text-xs">
            <div className="grid gap-2 rounded-md bg-sidebar-accent/30 p-3 md:grid-cols-2">
              <div>{t('cloud.diag.tokenValid')}: {yes(diagnostics?.tokenValid)}</div>
              <div>{t('cloud.diag.appSecretSet')}: {yes(diagnostics?.appSecretSet)}</div>
              <div>{t('cloud.diag.phoneRegistered')}: {yes(diagnostics?.phoneRegistered)}</div>
              <div>{t('cloud.diag.appSubscribed')}: {yes(diagnostics?.subscribed)}</div>
              <div>{t('cloud.field.quality')}: {diagnostics?.qualityRating || '—'}</div>
              <div>{t('cloud.field.messagingLimit')}: {diagnostics?.messagingLimit || '—'}</div>
              <div>{t('cloud.field.effectiveRps')}: {diagnostics?.effectiveRPS ?? '—'}</div>
              <div>{t('cloud.field.lastWebhook')}: {diagnostics?.lastWebhookAt || '—'}</div>
            </div>
            {diagnostics?.lastGraphError && (
              <div className="rounded-md border border-red-500/30 bg-red-500/5 p-3 text-red-500">
                {diagnostics.lastGraphError}
              </div>
            )}
            <pre className="max-h-72 overflow-auto rounded-md border border-sidebar-border p-3">
              {JSON.stringify(diagnostics, null, 2)}
            </pre>
          </div>
        )}
      </CardContent>

      <ConfirmDialog
        open={!!deleteTarget}
        title={t('cloud.templates.deleteTitle')}
        description={deleteTarget ? t('cloud.templates.deleteDescription', { name: deleteTarget.name, language: deleteTarget.language }) : ''}
        confirmLabel={busy === 'delete-template' ? t('cloud.deleting') : t('cloud.delete')}
        cancelLabel={t('cloud.cancel')}
        destructive
        onConfirm={() => void deleteTemplate()}
        onCancel={() => setDeleteTarget(null)}
      />
    </Card>
  );
}
