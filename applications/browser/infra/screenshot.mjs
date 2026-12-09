import { randomUUID } from 'node:crypto';
import { lstat, mkdir, writeFile } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { basename, join } from 'node:path';

export async function saveScreenshot(data, name) {
  const dir = join(tmpdir(), 'browser');
  const filename = name ? basename(name) : `browser-${randomUUID()}.png`;
  if (!filename.toLowerCase().endsWith('.png')) throw new Error('Use a .png filename.');
  const file = join(dir, filename);
  await mkdir(dir, { recursive: true, mode: 0o700 });
  const info = await lstat(dir);
  if (!info.isDirectory() || info.uid !== process.getuid() || (info.mode & 0o077)) {
    throw new Error('The Browser screenshot directory must be private and owned by the current user.');
  }
  await writeFile(file, Buffer.from(data, 'base64'), { flag: 'wx', mode: 0o600 });
  return file;
}
