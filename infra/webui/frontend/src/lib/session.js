import { apiClient } from './api';

export const SESSION_STORAGE_KEY = 'haron.sessionId';

const UUID_PATTERN = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

// Builds an RFC 4122 version 4 UUID. crypto.randomUUID only exists in secure
// contexts, so plain http deployments fall back to raw random bytes.
export const createSessionId = () => {
  if (typeof crypto !== 'undefined' && typeof crypto.randomUUID === 'function') {
    return crypto.randomUUID();
  }

  const bytes = new Uint8Array(16);
  if (typeof crypto !== 'undefined' && typeof crypto.getRandomValues === 'function') {
    crypto.getRandomValues(bytes);
  } else {
    for (let i = 0; i < bytes.length; i++) bytes[i] = Math.floor(Math.random() * 256);
  }

  bytes[6] = (bytes[6] & 0x0f) | 0x40;
  bytes[8] = (bytes[8] & 0x3f) | 0x80;

  const hex = Array.from(bytes, (byte) => byte.toString(16).padStart(2, '0')).join('');

  return [
    hex.slice(0, 8),
    hex.slice(8, 12),
    hex.slice(12, 16),
    hex.slice(16, 20),
    hex.slice(20, 32),
  ].join('-');
};

const readStoredSessionId = () => {
  try {
    return window.localStorage.getItem(SESSION_STORAGE_KEY);
  } catch {
    return null;
  }
};

const writeStoredSessionId = (sessionId) => {
  try {
    window.localStorage.setItem(SESSION_STORAGE_KEY, sessionId);
  } catch {
    // A blocked storage API still lets the player through for this page load.
  }
};

const isSessionId = (value) => typeof value === 'string' && UUID_PATTERN.test(value);

// Returns the session id for this browser, creating and persisting one when the
// stored value is missing or was tampered with.
export const ensureSessionId = () => {
  const stored = readStoredSessionId();
  if (isSessionId(stored)) return stored;

  const sessionId = createSessionId();
  writeStoredSessionId(sessionId);
  return sessionId;
};

// Rotates the session id. The manager derives the flag from the session id, so
// a new session is a new player as far as the deployment is concerned.
export const resetSessionId = () => {
  const sessionId = createSessionId();
  writeStoredSessionId(sessionId);
  return sessionId;
};

// Reads the deployment's auth mode. A manager that predates the endpoint, or one
// that cannot be reached, keeps the webui on the access token form.
export const fetchAuthConfig = async () => {
  try {
    const res = await apiClient.get('/config');
    return { loginless: Boolean(res.data?.loginless), platform: res.data?.platform ?? '' };
  } catch {
    return { loginless: false, platform: '' };
  }
};

export const fetchAccount = async (accessToken) => {
  if (!accessToken) return null;

  try {
    const res = await apiClient.get(`/profile?accessToken=${encodeURIComponent(accessToken)}`);
    const account = res.data?.data;
    if (!account || account.name === 'invalid') return null;
    return account;
  } catch {
    return null;
  }
};

export const shortenSessionId = (sessionId) =>
  typeof sessionId === 'string' && sessionId.length > 13
    ? `${sessionId.slice(0, 8)}...${sessionId.slice(-4)}`
    : (sessionId ?? '');
