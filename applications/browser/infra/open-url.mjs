#!/usr/bin/node
try {
  const url = new URL(process.argv[2]);
  if (!['https:', 'http:'].includes(url.protocol)) throw new Error('Expected an HTTP or HTTPS URL.');
  const response = await fetch('http://127.0.0.1:9222/json/new?' + encodeURIComponent(url.href), {
    method: 'PUT', signal: AbortSignal.timeout(5000),
  });
  if (!response.ok) throw new Error('Chromium could not open the link.');
} catch (error) {
  console.error(error.message === 'fetch failed' ? 'Open the Browser drawer first.' : error.message);
  process.exitCode = 1;
}
