import assert from 'node:assert/strict';
import test from 'node:test';
import { setImmediate } from 'node:timers/promises';
import { Link, socketUrl } from '../scripts/link.js';

test('toolbar requests, tab updates and frame acknowledgments share one socket', async t => {
  let socket;
  class ViewerSocket {
    readyState = 1;
    sent = [];

    constructor(url) {
      this.url = url;
      socket = this;
    }

    send(message) {
      this.sent.push(message);
    }

    close() {
      this.readyState = 3;
      this.onclose();
    }
  }

  let tickets = 0;
  let receivedTabs;
  let receivedFrame;
  let receivedViewport;
  const link = new Link({
    url: socketUrl('/api/projects/p/applications/a/backend/ticket', 'https://remote.example'),
    ticket: async () => 'ticket-' + ++tickets,
    WebSocketImpl: ViewerSocket,
  }, {
    onTabs: tabs => { receivedTabs = tabs; },
    onFrame: (frame, viewport) => {
      receivedFrame = frame;
      receivedViewport = viewport;
    },
  });
  t.after(() => link.close());
  await setImmediate();

  assert.equal(socket.url, 'wss://remote.example/api/projects/p/applications/a/socket/ws?ticket=ticket-1');
  socket.onmessage({ data: '{"t":"hello"}' });
  const reply = link.rpc('ports');
  assert.deepEqual(JSON.parse(socket.sent.shift()), { op: 'rpc', rid: 1, name: 'ports' });
  socket.onmessage({ data: '{"t":"rpc","rid":1,"ok":true,"result":[]}' });
  assert.deepEqual(await reply, []);

  socket.onmessage({ data: '{"t":"tabs","tabs":[{"id":"tab"}]}' });
  assert.deepEqual(receivedTabs, [{ id: 'tab' }]);
  const viewport = { t: 'frame-viewport', tab: 'tab', width: 390, height: 640 };
  socket.onmessage({ data: JSON.stringify(viewport) });
  socket.onmessage({ data: Uint8Array.of(1, 2, 3).buffer });
  assert.deepEqual(receivedViewport, viewport);
  assert.deepEqual(receivedFrame, Uint8Array.of(1, 2, 3));
  assert.equal(socket.sent.shift().byteLength, 0);
  assert.equal(tickets, 1);

  const pending = link.rpc('ports');
  socket.close();
  await assert.rejects(pending, /Connection lost/);
});
