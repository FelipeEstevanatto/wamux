import { useCallback, useEffect, useState } from 'react';
import { toast } from 'sonner';
import { Button, Input, Label } from '@/components/ui';
import { useI18n } from '@/i18n/I18nContext';
import '@/i18n/namespaces/cloud';
import * as api from '@/services/api/instances';
import type { CloudBusinessProfile } from '@/types/instance';

// Meta's limits for each profile field.
const LIMITS = { about: 139, address: 256, description: 512, email: 128 } as const;

// Meta's business categories (the `vertical` field).
const VERTICALS = [
  'UNDEFINED', 'OTHER', 'AUTO', 'BEAUTY', 'APPAREL', 'EDU', 'ENTERTAIN', 'EVENT_PLAN',
  'FINANCE', 'GROCERY', 'GOVT', 'HOTEL', 'HEALTH', 'NONPROFIT', 'PROF_SERVICES',
  'RETAIL', 'TRAVEL', 'RESTAURANT', 'NOT_A_BIZ',
];

type Form = {
  about: string;
  address: string;
  description: string;
  email: string;
  website1: string;
  website2: string;
  vertical: string;
};

const toForm = (p: CloudBusinessProfile): Form => ({
  about: p.about ?? '',
  address: p.address ?? '',
  description: p.description ?? '',
  email: p.email ?? '',
  website1: p.websites?.[0] ?? '',
  website2: p.websites?.[1] ?? '',
  vertical: p.vertical ?? '',
});

/** The public business profile of a Cloud number: text fields and picture. */
export default function CloudProfileTab({ token }: { token: string }) {
  const { t } = useI18n();
  const [profile, setProfile] = useState<CloudBusinessProfile | null>(null);
  const [form, setForm] = useState<Form>(toForm({}));
  const [picture, setPicture] = useState('');
  const [busy, setBusy] = useState<'load' | 'save' | 'picture' | null>(null);

  const load = useCallback(async () => {
    setBusy('load');
    try {
      const p = await api.getCloudProfile(token);
      setProfile(p);
      setForm(toForm(p));
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.profile.loadError'));
    } finally {
      setBusy(null);
    }
  }, [token, t]);

  // The loading function owns the network fetch and its resulting state.
  // eslint-disable-next-line react-hooks/set-state-in-effect
  useEffect(() => { void load(); }, [load]);

  const field = (key: keyof Form) => ({
    value: form[key],
    onChange: (e: React.ChangeEvent<HTMLInputElement | HTMLTextAreaElement | HTMLSelectElement>) =>
      setForm((prev) => ({ ...prev, [key]: e.target.value })),
  });

  const save = async () => {
    setBusy('save');
    try {
      await api.updateCloudProfile(token, {
        about: form.about,
        address: form.address,
        description: form.description,
        email: form.email,
        websites: [form.website1, form.website2].map((w) => w.trim()).filter(Boolean),
        ...(form.vertical ? { vertical: form.vertical } : {}),
      });
      toast.success(t('cloud.profile.saved'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.profile.saveError'));
    } finally {
      setBusy(null);
    }
  };

  const savePicture = async () => {
    setBusy('picture');
    try {
      await api.setCloudProfilePicture(token, picture.trim());
      setPicture('');
      toast.success(t('cloud.profile.pictureSaved'));
      await load();
    } catch (error) {
      toast.error(error instanceof Error ? error.message : t('cloud.profile.pictureError'));
    } finally {
      setBusy(null);
    }
  };

  const tooLong = (Object.keys(LIMITS) as Array<keyof typeof LIMITS>).find(
    (k) => form[k].length > LIMITS[k]
  );

  return (
    <div className="space-y-4">
      <div className="flex items-center gap-3 rounded-md border border-sidebar-border p-3">
        {profile?.profilePictureUrl ? (
          <img
            src={profile.profilePictureUrl}
            alt={t('cloud.profile.pictureAlt')}
            className="h-16 w-16 rounded-full object-cover"
          />
        ) : (
          <div className="h-16 w-16 rounded-full bg-sidebar-accent" />
        )}
        <div className="flex-1 space-y-1">
          <Label htmlFor="cloud-picture">{t('cloud.profile.picture')}</Label>
          <div className="flex gap-2">
            <Input
              id="cloud-picture"
              value={picture}
              onChange={(e) => setPicture(e.target.value)}
              placeholder="https://example.com/logo.jpg"
            />
            <Button onClick={() => void savePicture()} disabled={!!busy || !picture.trim()}>
              {busy === 'picture' ? t('cloud.saving') : t('cloud.profile.setPicture')}
            </Button>
          </div>
          <p className="text-xs text-sidebar-foreground/60">{t('cloud.profile.pictureHint')}</p>
        </div>
      </div>

      <div className="grid gap-3 md:grid-cols-2">
        <div className="space-y-1 md:col-span-2">
          <Label htmlFor="cloud-about">
            {t('cloud.profile.about')} ({form.about.length}/{LIMITS.about})
          </Label>
          <Input id="cloud-about" {...field('about')} />
        </div>
        <div className="space-y-1 md:col-span-2">
          <Label htmlFor="cloud-description">
            {t('cloud.profile.description')} ({form.description.length}/{LIMITS.description})
          </Label>
          <textarea
            id="cloud-description"
            className="min-h-20 w-full rounded-md border border-sidebar-border bg-sidebar p-2 text-sm"
            {...field('description')}
          />
        </div>
        <div className="space-y-1">
          <Label htmlFor="cloud-address">{t('cloud.profile.address')}</Label>
          <Input id="cloud-address" {...field('address')} />
        </div>
        <div className="space-y-1">
          <Label htmlFor="cloud-email">{t('cloud.profile.email')}</Label>
          <Input id="cloud-email" type="email" {...field('email')} />
        </div>
        <div className="space-y-1">
          <Label htmlFor="cloud-web1">{t('cloud.profile.website')} 1</Label>
          <Input id="cloud-web1" {...field('website1')} placeholder="https://" />
        </div>
        <div className="space-y-1">
          <Label htmlFor="cloud-web2">{t('cloud.profile.website')} 2</Label>
          <Input id="cloud-web2" {...field('website2')} placeholder="https://" />
        </div>
        <div className="space-y-1">
          <Label htmlFor="cloud-vertical">{t('cloud.profile.vertical')}</Label>
          <select
            id="cloud-vertical"
            className="h-9 w-full rounded-md border border-sidebar-border bg-sidebar px-2 text-sm"
            {...field('vertical')}
          >
            <option value="">—</option>
            {VERTICALS.map((v) => <option key={v} value={v}>{v}</option>)}
          </select>
        </div>
      </div>

      {tooLong && (
        <p className="text-xs text-red-500">
          {t('cloud.profile.tooLong', { field: t(`cloud.profile.${tooLong}`), max: LIMITS[tooLong] })}
        </p>
      )}
      <div className="flex gap-2">
        <Button onClick={() => void save()} disabled={!!busy || !!tooLong}>
          {busy === 'save' ? t('cloud.saving') : t('cloud.profile.save')}
        </Button>
        <Button variant="outline" onClick={() => void load()} disabled={!!busy}>
          {busy === 'load' ? t('cloud.loading') : t('cloud.reload')}
        </Button>
      </div>
    </div>
  );
}
