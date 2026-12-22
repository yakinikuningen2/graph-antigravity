function getRuntimeEnv(key: string): string | undefined {
  const proc = (globalThis as unknown as { process?: { env?: Record<string, string | undefined> } }).process;
  return proc?.env?.[key];
}

export function getServerApiBase(): string {
  return (
    getRuntimeEnv('INTERNAL_API_URL') ||
    getRuntimeEnv('PUBLIC_API_URL') ||
    import.meta.env.PUBLIC_API_URL ||
    'http://localhost:8080'
  ).replace(/\/$/, '');
}

export function getPublicWsUrl(): string {
  const explicitWs = getRuntimeEnv('PUBLIC_WS_URL') || import.meta.env.PUBLIC_WS_URL;
  if (explicitWs) {
    return explicitWs.replace(/\/$/, '');
  }
  const apiUrl = getRuntimeEnv('PUBLIC_API_URL') || import.meta.env.PUBLIC_API_URL;
  if (apiUrl) {
    return apiUrl.replace(/^http/, 'ws').replace(/\/$/, '') + '/ws';
  }
  return 'ws://localhost:8080/ws';
}
