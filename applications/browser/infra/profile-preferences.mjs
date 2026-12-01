import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

export function enableSessionRestore(preferencesPath) {
  let preferences = {};
  try {
    preferences = JSON.parse(fs.readFileSync(preferencesPath, 'utf8'));
  } catch (error) {
    if (error.code !== 'ENOENT') throw error;
  }
  if (!preferences || typeof preferences !== 'object' || Array.isArray(preferences)) preferences = {};
  if (!preferences.session || typeof preferences.session !== 'object' || Array.isArray(preferences.session)) {
    preferences.session = {};
  }
  preferences.session.restore_on_startup = 1;
  const temporary = preferencesPath + '.remote-browser-tmp';
  fs.writeFileSync(temporary, JSON.stringify(preferences));
  fs.renameSync(temporary, preferencesPath);
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  enableSessionRestore(process.argv[2]);
}
