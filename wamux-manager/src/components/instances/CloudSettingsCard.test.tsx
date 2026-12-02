import { act } from 'react';
import { createRoot, type Root } from 'react-dom/client';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';

import { I18nProvider } from '@/i18n/I18nContext';
import * as api from '@/services/api/instances';
import type { CloudTemplate, Instance } from '@/types/instance';
import CloudSettingsCard from './CloudSettingsCard';

(globalThis as unknown as { IS_REACT_ACT_ENVIRONMENT: boolean }).IS_REACT_ACT_ENVIRONMENT = true;

vi.mock('sonner', () => ({ toast: { info: vi.fn(), success: vi.fn(), error: vi.fn() } }));

vi.mock('@/services/api/instances', async (original) => ({
  ...(await original<typeof api>()),
  getCloudCredentials: vi.fn(),
  getCloudDiagnostics: vi.fn(),
  listCloudTemplates: vi.fn(),
  listCloudAccountEvents: vi.fn(),
  getMarketingMessagesStatus: vi.fn(),
  startEmbeddedSignup: vi.fn(),
  getCloudProfile: vi.fn(),
  updateCloudProfile: vi.fn(),
  setCloudProfilePicture: vi.fn(),
  requestCoexistenceSync: vi.fn(),
  getBlocklist: vi.fn(),
  blockContact: vi.fn(),
  unblockContact: vi.fn(),
  sendCloudTemplate: vi.fn(),
}));

const instance = { id: 'c1', instanceName: 'Cloud', apikey: 'tok', integration: 'WHATSAPP-BUSINESS' } as unknown as Instance;

const promo: CloudTemplate = { name: 'promo', language: 'pt_BR', category: 'MARKETING', status: 'APPROVED' } as CloudTemplate;

describe('CloudSettingsCard', () => {
  let root: Root;
  let host: HTMLDivElement;

  beforeEach(() => {
    localStorage.setItem('wamux-lang', 'en');
    vi.mocked(api.getCloudCredentials).mockResolvedValue({ configured: false } as never);
    vi.mocked(api.getCloudDiagnostics).mockResolvedValue({ tokenValid: true } as never);
    vi.mocked(api.listCloudTemplates).mockResolvedValue([promo]);
    vi.mocked(api.listCloudAccountEvents).mockResolvedValue([]);
    vi.mocked(api.getMarketingMessagesStatus).mockResolvedValue({ status: 'ONBOARDED' });
    vi.mocked(api.getCloudProfile).mockResolvedValue({ about: 'Open 9-5', websites: ['https://a.example'] });
    vi.mocked(api.updateCloudProfile).mockResolvedValue();
    vi.mocked(api.requestCoexistenceSync).mockResolvedValue([
      { type: 'contacts', requestId: 'req-c' }, { type: 'history', requestId: 'req-h' },
    ]);
    vi.mocked(api.getBlocklist).mockResolvedValue({ Items: [{ PN: '5511888888888@s.whatsapp.net', Active: true }] });
    vi.mocked(api.unblockContact).mockResolvedValue();
    vi.mocked(api.sendCloudTemplate).mockResolvedValue();
    vi.mocked(api.startEmbeddedSignup).mockResolvedValue({ url: 'https://meta.example', state: 's1' });
    vi.spyOn(window, 'open').mockReturnValue(null);
    host = document.createElement('div');
    document.body.appendChild(host);
    root = createRoot(host);
  });

  afterEach(() => {
    act(() => root.unmount());
    host.remove();
    localStorage.clear();
    vi.clearAllMocks();
  });

  const render = async () => {
    await act(async () => {
      root.render(<I18nProvider><CloudSettingsCard instance={instance} /></I18nProvider>);
    });
  };
  const button = (label: string) =>
    Array.from(host.querySelectorAll('button')).find((b) => b.textContent?.trim() === label) as HTMLButtonElement;
  const click = async (label: string) => {
    const b = button(label);
    expect(b, `button "${label}"`).toBeTruthy();
    await act(async () => b.click());
  };
  const type = async (el: HTMLInputElement | HTMLTextAreaElement, value: string) => {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    Object.getOwnPropertyDescriptor(proto, 'value')!.set!.call(el, value);
    await act(async () => el.dispatchEvent(new Event('input', { bubbles: true })));
  };

  it('shows the Marketing Messages onboarding status', async () => {
    await render();
    expect(host.textContent).toContain('ONBOARDED');
  });

  it('edits the business profile', async () => {
    await render();
    await click('Profile');
    const about = host.querySelector<HTMLInputElement>('#cloud-about')!;
    expect(about.value).toBe('Open 9-5');

    await type(about, 'We answer in minutes');
    await click('Save profile');
    expect(api.updateCloudProfile).toHaveBeenCalledWith('tok', expect.objectContaining({
      about: 'We answer in minutes', websites: ['https://a.example'],
    }));

    await type(about, 'x'.repeat(140));
    expect(button('Save profile').disabled).toBe(true);
  });

  it('requests a coexistence sync and starts signup in coexistence mode', async () => {
    await render();
    await click('Phone');
    await click('Sync contacts and history');
    expect(api.requestCoexistenceSync).toHaveBeenCalledWith('tok', ['contacts', 'history']);
    expect(host.textContent).toContain('req-h');

    const box = Array.from(host.querySelectorAll<HTMLInputElement>('input[type=checkbox]'))[0];
    await act(async () => box.click());
    await click('Connect with Meta');
    expect(api.startEmbeddedSignup).toHaveBeenCalledWith('tok', { coexistence: true });
  });

  it('lists and unblocks blocked numbers', async () => {
    await render();
    await click('Blocked');
    expect(host.textContent).toContain('5511888888888');
    await click('Unblock');
    expect(api.unblockContact).toHaveBeenCalledWith('tok', '5511888888888');
  });

  it('sends an approved marketing template through the Marketing Messages API', async () => {
    await render();
    await click('Templates');
    await click('Send');
    await type(host.querySelector<HTMLInputElement>('#tpl-number')!, '5511999999999');
    const form = host.querySelector('#tpl-number')!.closest('.border-primary\\/40')!;
    const send = Array.from(form.querySelectorAll('button')).find((b) => b.textContent?.trim() === 'Send')!;
    await act(async () => send.click());
    expect(api.sendCloudTemplate).toHaveBeenCalledWith('tok', expect.objectContaining({
      number: '5511999999999', name: 'promo', language: 'pt_BR', marketingMessages: true,
    }));
  });

  it('is translated', async () => {
    localStorage.setItem('wamux-lang', 'pt');
    await render();
    expect(button('Perfil')).toBeTruthy();
    expect(button('Bloqueados')).toBeTruthy();
  });
});
