import assert from 'node:assert/strict';
import { EventEmitter } from 'node:events';
import test from 'node:test';
import { readMessages, writeFrame } from './websocket.mjs';

class Socket extends EventEmitter {
  writes = [];
  destroyed = false;
  ended = false;
  corkCount = 0;
  uncorkCount = 0;

  write(value) { this.writes.push(Buffer.from(value)); }
  cork() { this.corkCount++; }
  uncork() { this.uncorkCount++; }
  destroy() { this.destroyed = true; }
  end() { this.ended = true; }
}

function clientFrame(payload, { opcode = 1, fin = true, mask = [1, 2, 3, 4] } = {}) {
  const body = Buffer.from(payload);
  const size = body.length < 126 ? 2 : body.length < 65_536 ? 4 : 10;
  const header = Buffer.alloc(size + 4);
  header[0] = (fin ? 0x80 : 0) | opcode;
  if (size === 2) header[1] = 0x80 | body.length;
  else if (size === 4) { header[1] = 0x80 | 126; header.writeUInt16BE(body.length, 2); }
  else { header[1] = 0x80 | 127; header.writeBigUInt64BE(BigInt(body.length), 2); }
  Buffer.from(mask).copy(header, size);
  for (let i = 0; i < body.length; i++) body[i] ^= mask[i & 3];
  return Buffer.concat([header, body]);
}

test('writeFrame encodes short and extended payload lengths', () => {
  for (const [length, marker, headerLength] of [[5, 5, 2], [126, 126, 4], [65_536, 127, 10]]) {
    const socket = new Socket();
    writeFrame(socket, 2, Buffer.alloc(length));
    const header = socket.writes[0];
    assert.equal(header[0], 0x82);
    assert.equal(header[1], marker);
    assert.equal(header.length, headerLength);
    assert.equal(socket.writes[1].length, length);
    assert.equal(socket.corkCount, 1);
    assert.equal(socket.uncorkCount, 1);
  }
});

test('readMessages unmasks and joins fragmented client messages', () => {
  const socket = new Socket();
  const received = [];
  const first = clientFrame('frag', { fin: false });
  const second = clientFrame('mented', { opcode: 0 });
  readMessages(socket, first, (opcode, message) => received.push([opcode, message.toString()]));
  socket.emit('data', second);

  assert.deepEqual(received, [[1, 'fragmented']]);
  assert.equal(socket.destroyed, false);
});

test('readMessages responds to ping, closes cleanly, and rejects oversized frames', () => {
  const pingSocket = new Socket();
  readMessages(pingSocket, Buffer.alloc(0), () => {});
  pingSocket.emit('data', clientFrame('ping', { opcode: 9 }));
  assert.equal(pingSocket.writes[0][0], 0x8a);
  assert.equal(pingSocket.writes[1].toString(), 'ping');

  const closeSocket = new Socket();
  readMessages(closeSocket, Buffer.alloc(0), () => {});
  closeSocket.emit('data', clientFrame('', { opcode: 8 }));
  assert.equal(closeSocket.ended, true);

  const oversizedSocket = new Socket();
  readMessages(oversizedSocket, Buffer.alloc(0), () => {});
  const oversizedHeader = Buffer.alloc(14);
  oversizedHeader[0] = 0x81;
  oversizedHeader[1] = 0xff;
  oversizedHeader.writeBigUInt64BE(1_048_577n, 2);
  oversizedSocket.emit('data', oversizedHeader);
  assert.equal(oversizedSocket.destroyed, true);
});
