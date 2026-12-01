import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import test from 'node:test';
import { enableSessionRestore } from './profile-preferences.mjs';

const launcher = fs.readFileSync(new URL('./browser-up.sh', import.meta.url), 'utf8');

function withPreferences(t, contents) {
  const directory = fs.mkdtempSync(path.join(os.tmpdir(), 'browser-preferences-'));
  t.after(() => fs.rmSync(directory, { recursive: true, force: true }));
  const file = path.join(directory, 'Preferences');
  if (contents !== undefined) fs.writeFileSync(file, contents);
  return file;
}

test('profile setup creates session restore preferences when the file is absent', t => {
  const file = withPreferences(t);

  enableSessionRestore(file);

  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), {
    session: { restore_on_startup: 1 },
  });
});

test('profile setup preserves unrelated preferences and enables session restore', t => {
  const original = {
    account: { signedIn: true },
    session: { restore_on_startup: 0, startup_urls: ['https://example.test'] },
  };
  const file = withPreferences(t, JSON.stringify(original));
  const cookies = Buffer.from('persistent cookie data');
  fs.writeFileSync(path.join(path.dirname(file), 'Cookies'), cookies);

  enableSessionRestore(file);

  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), {
    account: { signedIn: true },
    session: { restore_on_startup: 1, startup_urls: ['https://example.test'] },
  });
  assert.deepEqual(fs.readFileSync(path.join(path.dirname(file), 'Cookies')), cookies);
});

test('profile setup normalizes invalid preference containers', t => {
  const file = withPreferences(t, JSON.stringify({ session: [] }));

  enableSessionRestore(file);

  assert.deepEqual(JSON.parse(fs.readFileSync(file, 'utf8')), {
    session: { restore_on_startup: 1 },
  });
});

test('profile setup leaves malformed preferences unchanged and fails', t => {
  const malformed = '{"session":';
  const file = withPreferences(t, malformed);

  assert.throws(() => enableSessionRestore(file));
  assert.equal(fs.readFileSync(file, 'utf8'), malformed);
});

test('browser launcher delegates profile preferences to the installed module', () => {
  assert.match(launcher, /\/usr\/bin\/node \/opt\/remote-browser\/profile-preferences\.mjs/);
});
