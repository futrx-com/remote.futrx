import assert from 'node:assert/strict';
import { createServer } from 'node:http';
import test from 'node:test';
import { createBrowserHttpHandler } from './http_api.mjs';

async function serve(t, overrides = {}) {
  const events = { actions: [], cursors: [], activity: 0 };
  const dependencies = {
    isAuthorized: request => request.headers.authorization === 'Bearer test',
    isLoopback: request => request.headers['x-loopback'] === 'yes',
    listPorts: async () => [{ port: 9222 }],
    listTabs: async context => [{ id: 'tab-1', context }],
    resolveAgentContext: async (context, tab) => ({ context, tab }),
    performAction: async (body, context) => {
      events.actions.push({ body, context });
      return { ok: true };
    },
    viewers: [{ tab: 'tab-1', page: { readyState: 1 }, send: message => events.cursors.push(message) }],
    touchActivity: () => { events.activity++; },
    ...overrides,
  };
  const server = createServer(createBrowserHttpHandler(dependencies));
  await new Promise(resolve => server.listen(0, '127.0.0.1', resolve));
  t.after(() => new Promise(resolve => server.close(resolve)));
  return { url: `http://127.0.0.1:${server.address().port}`, events };
}

const authorized = { authorization: 'Bearer test' };

test('HTTP handler authorizes requests and touches activity before returning', async t => {
  const { url, events } = await serve(t);
  const response = await fetch(`${url}/api/ports`);

  assert.equal(response.status, 401);
  assert.equal(response.headers.get('x-content-type-options'), 'nosniff');
  assert.equal(response.headers.get('cache-control'), 'no-store');
  assert.deepEqual(await response.json(), { error: 'Not authorized.' });
  assert.equal(events.activity, 1);
});

test('HTTP handler routes ports and loopback-only tabs requests', async t => {
  const { url } = await serve(t);
  const ports = await fetch(`${url}/api/ports`, { headers: authorized });
  const deniedTabs = await fetch(`${url}/api/tabs?context=profile-1`, { headers: authorized });
  const tabs = await fetch(`${url}/api/tabs?context=profile-1&tab=tab-1`, {
    headers: { ...authorized, 'x-loopback': 'yes' },
  });

  assert.deepEqual(await ports.json(), [{ port: 9222 }]);
  assert.equal(deniedTabs.status, 404);
  assert.deepEqual(await tabs.json(), [{ id: 'tab-1', context: { context: 'profile-1', tab: 'tab-1' } }]);
});

test('HTTP handler applies actions with the resolved context and skips it for start', async t => {
  const { url, events } = await serve(t);
  const request = body => fetch(`${url}/api/action`, {
    method: 'POST',
    headers: { ...authorized, 'x-loopback': 'yes', 'content-type': 'application/json' },
    body: JSON.stringify(body),
  });

  assert.equal((await request({ action: 'close', context: 'profile-2', id: 'tab-2' })).status, 200);
  assert.equal((await request({ action: 'start' })).status, 200);
  assert.deepEqual(events.actions, [
    { body: { action: 'close', context: 'profile-2', id: 'tab-2' }, context: { context: 'profile-2', tab: 'tab-2' } },
    { body: { action: 'start' }, context: undefined },
  ]);
});

test('HTTP handler forwards valid cursor events only to the matching viewer', async t => {
  const previous = Object.getOwnPropertyDescriptor(globalThis, 'WebSocket');
  Object.defineProperty(globalThis, 'WebSocket', { configurable: true, value: { OPEN: 1 } });
  t.after(() => {
    if (previous) Object.defineProperty(globalThis, 'WebSocket', previous);
    else Reflect.deleteProperty(globalThis, 'WebSocket');
  });
  const { url, events } = await serve(t);
  const response = await fetch(`${url}/api/agent-cursor?tab=tab-1&type=down&x=12&y=34`, {
    method: 'POST',
    headers: { ...authorized, 'x-loopback': 'yes', 'x-browser-agent': 'cursor' },
  });

  assert.equal(response.status, 204);
  assert.deepEqual(events.cursors, [{ t: 'agent-cursor', type: 'down', x: 12, y: 34 }]);
});

test('HTTP handler preserves action errors and rejects oversized bodies', async t => {
  const { url } = await serve(t, { performAction: async () => { throw Object.assign(new Error('Conflict.'), { status: 409 }); } });
  const headers = { ...authorized, 'x-loopback': 'yes', 'content-type': 'application/json' };
  const conflict = await fetch(`${url}/api/action`, { method: 'POST', headers, body: '{}' });
  const tooLarge = await fetch(`${url}/api/action`, {
    method: 'POST',
    headers,
    body: JSON.stringify({ value: 'x'.repeat(16_385) }),
  });

  assert.equal(conflict.status, 409);
  assert.deepEqual(await conflict.json(), { error: 'Conflict.' });
  assert.equal(tooLarge.status, 413);
  assert.deepEqual(await tooLarge.json(), { error: 'Request too large.' });
});

test('HTTP handler maps a failed Chromium fetch to the offline message', async t => {
  const { url } = await serve(t, { listPorts: async () => { throw new Error('fetch failed'); } });
  const response = await fetch(`${url}/api/ports`, { headers: authorized });

  assert.equal(response.status, 503);
  assert.deepEqual(await response.json(), { error: 'Chromium is offline. Choose Try again to start it.' });
});
