const maxMessageBytes = 1 << 20;

export function writeFrame(socket, opcode, payload) {
  const length = payload.length;
  const header = Buffer.alloc(length < 126 ? 2 : length < 65536 ? 4 : 10);
  header[0] = 0x80 | opcode;
  if (length < 126) header[1] = length;
  else if (length < 65536) {
    header[1] = 126;
    header.writeUInt16BE(length, 2);
  } else {
    header[1] = 127;
    header.writeBigUInt64BE(BigInt(length), 2);
  }
  socket.cork();
  socket.write(header);
  socket.write(payload);
  socket.uncork();
}

export function readMessages(socket, head, onMessage) {
  let buffer = Buffer.alloc(0);
  let fragments = [];
  let fragmentBytes = 0;
  let messageOpcode = 0;

  function receive(chunk) {
    buffer = buffer.length ? Buffer.concat([buffer, chunk]) : chunk;
    while (buffer.length >= 2) {
      const fin = buffer[0] & 0x80;
      const opcode = buffer[0] & 0x0f;
      let length = buffer[1] & 0x7f;
      let offset = 2;
      if (length === 126) {
        if (buffer.length < 4) return;
        length = buffer.readUInt16BE(2);
        offset = 4;
      } else if (length === 127) {
        if (buffer.length < 10) return;
        length = Number(buffer.readBigUInt64BE(2));
        offset = 10;
      }
      if (!(buffer[1] & 0x80) || fragmentBytes + length > maxMessageBytes) return socket.destroy();
      if (buffer.length < offset + 4 + length) return;
      const mask = buffer.subarray(offset, offset + 4);
      const payload = Buffer.from(buffer.subarray(offset + 4, offset + 4 + length));
      for (let i = 0; i < payload.length; i++) payload[i] ^= mask[i & 3];
      buffer = buffer.subarray(offset + 4 + length);
      if (opcode === 8) {
        writeFrame(socket, 8, Buffer.alloc(0));
        socket.end();
        return;
      }
      if (opcode === 9) writeFrame(socket, 10, payload);
      if (opcode >= 8) continue;
      if (opcode) messageOpcode = opcode;
      fragments.push(payload);
      fragmentBytes += length;
      if (fin) {
        const message = Buffer.concat(fragments);
        fragments = [];
        fragmentBytes = 0;
        onMessage(messageOpcode, message);
      }
    }
  }

  if (head.length) receive(head);
  socket.on('data', receive);
}
