const maxActionBodyBytes = 16_384;

export function createBrowserHttpHandler({
  isAuthorized,
  isLoopback,
  listPorts,
  listTabs,
  resolveSharedBrowserContext,
  performAction,
  viewers,
  touchActivity,
}) {
  return async function handleRequest(request, response) {
    touchActivity();
    response.setHeader('X-Content-Type-Options', 'nosniff');
    try {
      if (!isAuthorized(request)) return send(response, 401, { error: 'Not authorized.' });
      const url = new URL(request.url ?? '/', 'http://service');
      const handled = await routeRequest(request, response, url, {
        isLoopback,
        listPorts,
        listTabs,
        resolveSharedBrowserContext,
        performAction,
        viewers,
      });
      if (!handled) send(response, 404, { error: 'Route not found.' });
    } catch (error) {
      const message = error.message === 'fetch failed' ? 'Chromium is offline. Choose Try again to start it.' : error.message;
      send(response, error.status ?? 503, { error: message });
    }
  };
}

async function routeRequest(request, response, url, dependencies) {
  const { isLoopback, listPorts, listTabs, resolveSharedBrowserContext, performAction, viewers } = dependencies;
  const path = url.pathname;
  if (request.method === 'GET' && path === '/api/ports') {
    send(response, 200, await listPorts());
    return true;
  }
  if (request.method === 'GET' && path === '/api/tabs' && isLoopback(request)) {
    const viewerId = url.searchParams.get('viewerId') ?? url.searchParams.get('context');
    const context = await resolveSharedBrowserContext();
    send(response, 200, await listTabs(context, viewerId));
    return true;
  }
  if (request.method === 'POST' && path === '/api/agent-cursor' && isLoopback(request) &&
      request.headers['x-browser-agent'] === 'cursor') {
    publishAgentCursor(request, response, url, viewers);
    return true;
  }
  if (request.method === 'POST' && path === '/api/action' && isLoopback(request)) {
    await postAction(request, response, resolveSharedBrowserContext, performAction);
    return true;
  }
  return false;
}

function publishAgentCursor(request, response, url, viewers) {
  const tab = url.searchParams.get('tab');
  const type = url.searchParams.get('type');
  const x = Number(url.searchParams.get('x'));
  const y = Number(url.searchParams.get('y'));
  if (type === 'down' && url.searchParams.has('x') && url.searchParams.has('y') &&
      Number.isFinite(x) && Number.isFinite(y)) {
    for (const viewer of viewers) {
      if (viewer.tab === tab && viewer.page?.readyState === WebSocket.OPEN) {
        viewer.send({ t: 'agent-cursor', type, x, y });
      }
    }
  }
  response.writeHead(204);
  response.end();
}

async function postAction(request, response, resolveSharedBrowserContext, performAction) {
  const body = await readJsonBody(request);
  const context = body.action === 'start' ? undefined : await resolveSharedBrowserContext();
  send(response, 200, await performAction(body, context));
}

async function readJsonBody(request) {
  let body = '';
  for await (const chunk of request) {
    body += chunk;
    if (body.length > maxActionBodyBytes) {
      const error = new Error('Request too large.');
      error.status = 413;
      throw error;
    }
  }
  return JSON.parse(body || '{}');
}

function send(response, status, data) {
  response.writeHead(status, { 'Content-Type': 'application/json', 'Cache-Control': 'no-store' });
  response.end(JSON.stringify(data));
}
