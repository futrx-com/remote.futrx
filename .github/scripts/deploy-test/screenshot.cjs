const { crc32, deflateSync, inflateSync } = require("node:zlib");

// Accept only the tour's Chromium format: 8-bit, non-interlaced RGB with
// IDAT chunks between IHDR and IEND. Recompress the bounded scanlines so
// neither metadata nor any bytes after the zlib stream reach the public host.
function screenshot(data, view) {
  const [width, height] = view === "desktop" ? [1440, 900] : [780, 1688];
  if (
    data.length < 57 ||
    data.subarray(0, 16).toString("hex") !==
      "89504e470d0a1a0a0000000d49484452" ||
    data.readUInt32BE(16) !== width ||
    data.readUInt32BE(20) !== height ||
    data.subarray(24, 29).toString("hex") !== "0802000000" ||
    data.readUInt32BE(29) !== crc32(data.subarray(12, 29)) ||
    data.subarray(-12).toString("hex") !== "0000000049454e44ae426082"
  )
    return;

  const chunks = [];
  const end = data.length - 12;
  for (let offset = 33; offset < end;) {
    if (end - offset < 12) return;
    const length = data.readUInt32BE(offset);
    const next = offset + 12 + length;
    if (
      next > end ||
      data.toString("latin1", offset + 4, offset + 8) !== "IDAT" ||
      data.readUInt32BE(next - 4) !== crc32(data.subarray(offset + 4, next - 4))
    )
      return;
    chunks.push(data.subarray(offset + 8, next - 4));
    offset = next;
  }
  const stride = 1 + width * 3;
  const maxOutputLength = stride * height;
  let rows;
  try {
    rows = inflateSync(Buffer.concat(chunks), { maxOutputLength });
  } catch {
    return;
  }
  if (rows.length !== maxOutputLength) return;
  for (let row = 0; row < height; row++) {
    if (rows[row * stride] > 4) return;
  }
  const compressed = deflateSync(rows);
  const bytes = Buffer.concat([Buffer.from("IDAT"), compressed]);
  const size = Buffer.alloc(4);
  const checksum = Buffer.alloc(4);
  size.writeUInt32BE(compressed.length);
  checksum.writeUInt32BE(crc32(bytes));
  return Buffer.concat([
    data.subarray(0, 33),
    size,
    bytes,
    checksum,
    data.subarray(-12),
  ]);
}

module.exports = { screenshot };
