/**
 * Instances API Service
 * Handles all instance-related API calls
 */

import apiClient from './client';
import type {
  Instance,
  InstanceOverview,
  ProxyConfig,
  ProxyTestResult,
  RawInstance,
  InstancesResponse,
  CreateInstancePayload,
  ConnectionState,
  InstanceStatus,
  S3Config,
  HmacStatus,
  HmacResponse,
  InstanceHealth,
  CloudCredentialsInput,
  CloudStatus,
  CloudDiagnostics,
  CloudTemplate,
  CloudAccountEvent,
  CloudTemplateInput,
  EmbeddedAsset,
  EmbeddedStart,
  CloudBusinessProfile,
  CoexistenceSyncRequest,
  MarketingMessagesStatus,
  Blocklist,
} from '@/types/instance';
import type { LogEntry } from '@/utils/instanceLogs';

/**
 * Normalize raw instance data from WaMux API
 */
const normalizeInstance = (raw: RawInstance): Instance => {
  // Determine status from connected field
  const status: InstanceStatus = raw.connected ? 'open' : 'close';

  // Parse QR code if available
  let qrcode: Instance['qrcode'];
  if (raw.qrcode) {
    const parts = raw.qrcode.split('|');
    qrcode = {
      base64: parts[0] || undefined,
      code: parts[1] || undefined,
    };
  }

  return {
    id: raw.id,
    instanceName: raw.name,
    integration: raw.integration || 'WHATSAPP-BAILEYS',
    status,
    apikey: raw.token,
    // jid is "5514900000003:5@s.whatsapp.net": drop the "@server" and the
    // ":device" agent suffix, so the UI shows the plain phone number.
    owner: raw.jid ? raw.jid.split('@')[0].split(':')[0] : '',
    profileName: raw.name,
    connected: raw.connected,
    qrcode,
    webhook: raw.webhook || undefined,
    rabbitmqEnable: raw.rabbitmqEnable || undefined,
    websocketEnable: raw.websocketEnable || undefined,
    natsEnable: raw.natsEnable || undefined,
    events: raw.events || undefined,
    disconnectReason: raw.disconnect_reason || undefined,
    createdAt: raw.createdAt,
    clientName: raw.client_name || undefined,
    osName: raw.os_name || undefined,
    alwaysOnline: raw.alwaysOnline,
    rejectCall: raw.rejectCall,
    readMessages: raw.readMessages,
    ignoreGroups: raw.ignoreGroups,
    ignoreStatus: raw.ignoreStatus,
  };
};

/**
 * Fetch all instances
 * GET /instance/all
 */
export const fetchInstances = async (): Promise<Instance[]> => {
  const response = await apiClient.get<InstancesResponse>('/instance/all');
  // Normalize the instances from WaMux format to our format
  return response.data.data.map(normalizeInstance);
};

/**
 * Fetch a single instance by ID
 * GET /instance/info/:instanceId
 */
export const fetchInstance = async (instanceId: string): Promise<Instance> => {
  const response = await apiClient.get<{
    message: string;
    data: RawInstance;
  }>(`/instance/info/${instanceId}`);
  return normalizeInstance(response.data.data);
};

/**
 * Fetch an instance's logs, newest first
 * GET /instance/logs/:instanceId
 * Uses the admin apikey (default header)
 */
export const fetchInstanceLogs = async (
  instanceId: string,
  params: { limit: number; level?: string }
): Promise<LogEntry[]> => {
  const response = await apiClient.get<LogEntry[] | null>(
    `/instance/logs/${encodeURIComponent(instanceId)}`,
    { params }
  );
  return response.data ?? [];
};

/**
 * Fetch the per-instance overview (own profile picture, push name, contact and
 * message counts)
 * GET /instance/overview/:instanceId
 * Uses the admin apikey (default header)
 */
export const fetchInstanceOverview = async (
  instanceId: string
): Promise<InstanceOverview> => {
  const response = await apiClient.get<{
    message: string;
    data: InstanceOverview;
  }>(`/instance/overview/${instanceId}`);
  return response.data.data;
};

/**
 * Rename an instance (display name only; id and token stay the same)
 * PUT /instance/name/:instanceId
 * Uses the admin apikey (default header)
 */
export const renameInstance = async (
  instanceId: string,
  name: string
): Promise<Instance> => {
  const response = await apiClient.put<{
    message: string;
    data: RawInstance;
  }>(`/instance/name/${instanceId}`, { name });
  return normalizeInstance(response.data.data);
};

/**
 * Create a new instance
 * POST /instance/create
 */
export const createInstance = async (
  payload: CreateInstancePayload
): Promise<Instance> => {
  const response = await apiClient.post<Instance>('/instance/create', payload);
  return response.data;
};

export interface ConnectConfig {
  webhookUrl?: string;
  subscribe?: string[];
  phone?: string;
  rabbitmqEnable?: string;
  websocketEnable?: string;
  natsEnable?: string;
  alwaysOnline?: boolean;
  rejectCall?: boolean;
  readMessages?: boolean;
  ignoreGroups?: boolean;
  ignoreStatus?: boolean;
}

export interface PairConfig {
  subscribe: string[];
  phone: string;
}

export interface AdvancedSettings {
  alwaysOnline?: boolean;
  rejectCall?: boolean;
  readMessages?: boolean;
  ignoreGroups?: boolean;
  ignoreStatus?: boolean;
}

/**
 * Connect to an instance (get QR code or connection status)
 * POST /instance/connect
 * Requires instance token in apikey header
 */
export const connectInstance = async (
  instanceToken: string,
  config?: ConnectConfig
): Promise<{ jid: string; webhookUrl: string; eventString: string }> => {
  const payload = {
    webhookUrl: config?.webhookUrl || '',
    subscribe: config?.subscribe || [],
    rabbitmqEnable: config?.rabbitmqEnable || '',
    websocketEnable: config?.websocketEnable || '',
    natsEnable: config?.natsEnable || '',
  };

  const response = await apiClient.post<{
    message: string;
    data: { jid: string; webhookUrl: string; eventString: string };
  }>(
    '/instance/connect',
    payload,
    {
      headers: {
        apikey: instanceToken,
      },
    }
  );
  return response.data.data;
};

/**
 * Pair instance with phone number (get pairing code)
 * POST /instance/pair
 * Requires instance token in apikey header
 */
export const pairInstance = async (
  instanceToken: string,
  config: PairConfig
): Promise<{ pairingCode: string }> => {
  const response = await apiClient.post<{
    message: string;
    data: { PairingCode: string };
  }>(
    '/instance/pair',
    {
      subscribe: config.subscribe,
      phone: config.phone,
    },
    {
      headers: {
        apikey: instanceToken,
      },
    }
  );

  return {
    pairingCode: response.data.data.PairingCode,
  };
};

/**
 * Get advanced settings for an instance
 * GET /instance/:instanceId/advanced-settings
 * Requires instance token in apikey header
 */
export const getAdvancedSettings = async (
  instanceId: string,
  instanceToken: string
): Promise<AdvancedSettings> => {
  const response = await apiClient.get<{
    message: string;
    data: AdvancedSettings;
  }>(
    `/instance/${instanceId}/advanced-settings`,
    {
      headers: {
        apikey: instanceToken,
      },
    }
  );
  return response.data.data;
};

/**
 * Update advanced settings for an instance
 * PUT /instance/:instanceId/advanced-settings
 * Requires instance token in apikey header
 */
export const updateAdvancedSettings = async (
  instanceId: string,
  instanceToken: string,
  settings: AdvancedSettings
): Promise<void> => {
  await apiClient.put(
    `/instance/${instanceId}/advanced-settings`,
    settings,
    {
      headers: {
        apikey: instanceToken,
      },
    }
  );
};

/**
 * Get QR Code for an instance
 * GET /instance/qr
 * Requires instance token in apikey header
 */
export const getQrCode = async (
  instanceToken: string
): Promise<{
  qrcode: string;
  code: string;
  paired?: boolean;
  connected?: boolean;
}> => {
  // The API answers { data: { qrcode, code } } in lowercase. This used to read
  // data.Qrcode / data.Code (capitalised): axios type annotations are not
  // checked at runtime, so the fields came back undefined with no error and the
  // modal opened with a blank QR code. Both spellings are accepted so older
  // installs keep working.
  const response = await apiClient.get<{
    message: string;
    data: {
      qrcode?: string;
      code?: string;
      Qrcode?: string;
      Code?: string;
      paired?: boolean;
      connected?: boolean;
    };
  }>('/instance/qr', {
    headers: {
      apikey: instanceToken,
    },
  });

  const data = response.data?.data;

  return {
    qrcode: data?.qrcode ?? data?.Qrcode ?? '',
    code: data?.code ?? data?.Code ?? '',
    // Already-paired instances have no QR to scan: the API reports `paired`
    // and the session is resumed in the background.
    paired: data?.paired ?? false,
    connected: data?.connected ?? false,
  };
};

/**
 * Proxy configuration for an instance (admin apikey).
 * GET/POST/DELETE /instance/proxy/:instanceId, POST .../test and .../reconnect
 */
export const getProxy = async (
  instanceId: string
): Promise<ProxyConfig | null> => {
  const response = await apiClient.get<{
    message: string;
    data: ProxyConfig | null;
  }>(`/instance/proxy/${instanceId}`);
  return response.data.data;
};

export const setProxy = async (
  instanceId: string,
  config: ProxyConfig
): Promise<void> => {
  await apiClient.post(`/instance/proxy/${instanceId}`, config);
};

/** Tests a proxy. Omit `config` (or pass an empty host) to test the saved one. */
export const testProxy = async (
  instanceId: string,
  config?: ProxyConfig
): Promise<ProxyTestResult> => {
  const response = await apiClient.post<ProxyTestResult>(
    `/instance/proxy/${instanceId}/test`,
    config ?? {}
  );
  return response.data;
};

export const reconnectProxy = async (instanceId: string): Promise<void> => {
  await apiClient.post(`/instance/proxy/${instanceId}/reconnect`);
};

export const deleteProxy = async (instanceId: string): Promise<void> => {
  await apiClient.delete(`/instance/proxy/${instanceId}`);
};

// Per-instance S3. Uses the instance token: the endpoint is scoped by the
// authenticated instance, not by the id in the path.
export const getS3Config = async (instanceToken: string): Promise<S3Config> => {
  const response = await apiClient.get<{ message: string; data: S3Config }>(
    '/instance/s3',
    { headers: { apikey: instanceToken } }
  );
  return response.data.data;
};

export const setS3Config = async (
  instanceToken: string,
  config: S3Config
): Promise<S3Config> => {
  const response = await apiClient.post<{ message: string; data: S3Config }>(
    '/instance/s3',
    config,
    { headers: { apikey: instanceToken } }
  );
  return response.data.data;
};

export const testS3Config = async (
  instanceToken: string,
  config: S3Config
): Promise<{ bucket: string; region?: string }> => {
  const response = await apiClient.post<{ bucket: string; region?: string }>(
    '/instance/s3/test',
    config,
    { headers: { apikey: instanceToken } }
  );
  return response.data;
};

export const deleteS3Config = async (instanceToken: string): Promise<void> => {
  await apiClient.delete('/instance/s3', { headers: { apikey: instanceToken } });
};

// Per-instance webhook HMAC. The endpoint is scoped by the instance token.
export const getHmacStatus = async (instanceToken: string): Promise<HmacStatus> => {
  const response = await apiClient.get<{ message: string; data: HmacStatus }>(
    '/instance/hmac',
    { headers: { apikey: instanceToken } }
  );
  return response.data.data;
};

export const setHmacKey = async (
  instanceToken: string,
  hmacKey?: string,
  generate = false
): Promise<HmacResponse> => {
  const response = await apiClient.post<{ message: string; data: HmacResponse }>(
    '/instance/hmac',
    { hmacKey, generate },
    { headers: { apikey: instanceToken } }
  );
  return response.data.data;
};

export const deleteHmacKey = async (instanceToken: string): Promise<void> => {
  await apiClient.delete('/instance/hmac', { headers: { apikey: instanceToken } });
};

/** Health verdict returned next to the status. */
export const getInstanceHealth = async (
  instanceToken: string
): Promise<InstanceHealth | undefined> => {
  const response = await apiClient.get<{
    message: string;
    data: { health?: InstanceHealth };
  }>('/instance/status', { headers: { apikey: instanceToken } });
  return response.data.data?.health;
};

/**
 * Get connection status of an instance
 * GET /instance/status
 */
export const getConnectionState = async (): Promise<ConnectionState> => {
  const response = await apiClient.get<ConnectionState>('/instance/status');
  return response.data;
};

/**
 * Disconnect/logout an instance
 * DELETE /instance/logout
 */
export const logoutInstance = async (instanceToken: string): Promise<void> => {
  await apiClient.delete('/instance/logout', {
    headers: {
      apikey: instanceToken,
    },
  });
};

/**
 * Delete an instance permanently
 * DELETE /instance/delete/:instanceId
 */
export const deleteInstance = async (instanceId: string): Promise<void> => {
  await apiClient.delete(`/instance/delete/${instanceId}`);
};

/**
 * Reconnect an instance
 * POST /instance/reconnect
 */
export const restartInstance = async (): Promise<void> => {
  await apiClient.post('/instance/reconnect');
};

/**
 * Send a text message
 * POST /send/text
 * Requires instance token in apikey header
 */
export const sendMessage = async (
  instanceToken: string,
  payload: { number: string; text: string }
): Promise<{ message: string; data: unknown }> => {
  const response = await apiClient.post<{
    message: string;
    data: unknown;
  }>(
    '/send/text',
    payload,
    {
      headers: {
        apikey: instanceToken,
      },
    }
  );
  return response.data;
};

/**
 * Send a button message (test scenarios)
 * POST /send/button
 */
export const sendButtonMessage = async (
  instanceToken: string,
  payload: Record<string, unknown>
): Promise<{ message: string; data: unknown }> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/button',
    payload,
    { headers: { apikey: instanceToken } }
  );
  return response.data;
};

/**
 * Send a list message (test scenarios)
 * POST /send/list
 */
export const sendListMessage = async (
  instanceToken: string,
  payload: Record<string, unknown>
): Promise<{ message: string; data: unknown }> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/list',
    payload,
    { headers: { apikey: instanceToken } }
  );
  return response.data;
};

/**
 * Send a carousel message (test scenarios)
 * POST /send/carousel
 */
export const sendCarouselMessage = async (
  instanceToken: string,
  payload: Record<string, unknown>
): Promise<{ message: string; data: unknown }> => {
  const response = await apiClient.post<{ message: string; data: unknown }>(
    '/send/carousel',
    payload,
    { headers: { apikey: instanceToken } }
  );
  return response.data;
};

export default {
  fetchInstances,
  fetchInstance,
  fetchInstanceOverview,
  renameInstance,
  createInstance,
  connectInstance,
  pairInstance,
  getAdvancedSettings,
  updateAdvancedSettings,
  getQrCode,
  getProxy,
  setProxy,
  testProxy,
  reconnectProxy,
  deleteProxy,
  getConnectionState,
  logoutInstance,
  deleteInstance,
  restartInstance,
  sendMessage,
  sendButtonMessage,
  sendListMessage,
  sendCarouselMessage,
};

// --- WhatsApp Cloud API -----------------------------------------------------

export const getCloudCredentials = async (instanceToken: string) => {
  const response = await apiClient.get('/cloud/credentials', {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const setCloudCredentials = async (
  instanceToken: string,
  payload: CloudCredentialsInput
) => {
  const response = await apiClient.put('/cloud/credentials', payload, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const verifyCloud = async (instanceToken: string): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/verify', {}, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const registerCloudPhone = async (
  instanceToken: string,
  pin: string
): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/register', { pin }, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const getCloudDiagnostics = async (
  instanceToken: string
): Promise<CloudDiagnostics> => {
  const response = await apiClient.get('/cloud/diagnostics', {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const listCloudTemplates = async (
  instanceToken: string
): Promise<CloudTemplate[]> => {
  const response = await apiClient.get('/cloud/templates', {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const syncCloudTemplates = async (
  instanceToken: string
): Promise<CloudTemplate[]> => {
  const response = await apiClient.post('/cloud/templates/sync', {}, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const deleteCloudTemplate = async (
  instanceToken: string,
  name: string,
  language: string
) => {
  const response = await apiClient.delete(
    `/cloud/templates/${encodeURIComponent(name)}/${encodeURIComponent(language)}`,
    { headers: { apikey: instanceToken } }
  );
  return response.data;
};

export const deregisterCloudPhone = async (instanceToken: string): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/deregister', {}, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const listCloudAccountEvents = async (
  instanceToken: string,
  params: { field?: string; limit?: number; offset?: number } = {}
): Promise<CloudAccountEvent[]> => {
  const response = await apiClient.get('/cloud/account-events', {
    headers: { apikey: instanceToken },
    params,
  });
  return response.data.data;
};

export const createCloudTemplate = async (
  instanceToken: string,
  payload: CloudTemplateInput
): Promise<CloudTemplate> => {
  const response = await apiClient.post('/cloud/templates', payload, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const updateCloudTemplate = async (
  instanceToken: string,
  name: string,
  language: string,
  payload: CloudTemplateInput
): Promise<CloudTemplate> => {
  const response = await apiClient.put(
    `/cloud/templates/${encodeURIComponent(name)}/${encodeURIComponent(language)}`,
    payload,
    { headers: { apikey: instanceToken } }
  );
  return response.data.data;
};

export const startEmbeddedSignup = async (
  instanceToken: string,
  options: { coexistence?: boolean } = {}
): Promise<EmbeddedStart> => {
  const response = await apiClient.post('/cloud/embedded/start', options, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

export const listEmbeddedAssets = async (
  instanceToken: string,
  state: string
): Promise<EmbeddedAsset[]> => {
  const response = await apiClient.get('/cloud/embedded/assets', {
    headers: { apikey: instanceToken },
    params: { state },
  });
  return response.data.data;
};

export const selectEmbeddedAsset = async (
  instanceToken: string,
  state: string,
  wabaId: string,
  phoneNumberId: string
): Promise<CloudStatus> => {
  const response = await apiClient.post('/cloud/embedded/select', { state, wabaId, phoneNumberId }, {
    headers: { apikey: instanceToken },
  });
  return response.data.data;
};

// --- Cloud API: profile, coexistence, marketing, block list -----------------

const asInstance = (instanceToken: string) => ({ headers: { apikey: instanceToken } });

export const getCloudProfile = async (instanceToken: string): Promise<CloudBusinessProfile> => {
  const response = await apiClient.get('/cloud/profile', asInstance(instanceToken));
  return response.data.data ?? {};
};

/** Changes only the fields present in `profile`. */
export const updateCloudProfile = async (
  instanceToken: string,
  profile: Omit<CloudBusinessProfile, 'profilePictureUrl'>
): Promise<void> => {
  await apiClient.post('/cloud/profile', profile, asInstance(instanceToken));
};

/** Sets the profile picture from a public JPEG/PNG URL. */
export const setCloudProfilePicture = async (instanceToken: string, image: string): Promise<void> => {
  await apiClient.post('/cloud/profile/picture', { image }, asInstance(instanceToken));
};

/** Asks Meta for the WhatsApp Business app's contacts and/or history. */
export const requestCoexistenceSync = async (
  instanceToken: string,
  types: Array<'contacts' | 'history'>
): Promise<CoexistenceSyncRequest[]> => {
  const response = await apiClient.post('/cloud/coexistence/sync', { types }, asInstance(instanceToken));
  return response.data.data ?? [];
};

export const getMarketingMessagesStatus = async (
  instanceToken: string
): Promise<MarketingMessagesStatus> => {
  const response = await apiClient.get('/cloud/marketing-messages/status', asInstance(instanceToken));
  return response.data.data ?? {};
};

export const getBlocklist = async (instanceToken: string): Promise<Blocklist> => {
  const response = await apiClient.get('/user/blocklist', asInstance(instanceToken));
  return response.data.data ?? {};
};

export const blockContact = async (instanceToken: string, number: string): Promise<void> => {
  await apiClient.post('/user/block', { number }, asInstance(instanceToken));
};

export const unblockContact = async (instanceToken: string, number: string): Promise<void> => {
  await apiClient.post('/user/unblock', { number }, asInstance(instanceToken));
};

/** Sends an approved template; marketingMessages uses Meta's Marketing Messages API. */
export const sendCloudTemplate = async (
  instanceToken: string,
  payload: {
    number: string;
    name: string;
    language: string;
    components?: unknown;
    marketingMessages?: boolean;
  }
): Promise<void> => {
  await apiClient.post('/send/template', payload, asInstance(instanceToken));
};
