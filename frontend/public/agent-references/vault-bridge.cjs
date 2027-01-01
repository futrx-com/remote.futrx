#!/usr/bin/env node
// Run inside the project. Open one loopback port for an existing vault login.
// Only the Remote host sees the private key or password.
const https = require("node:https");
const net = require("node:net");

const [, , variable, port] = process.argv;
if (
  !/^[a-zA-Z_]\w*_URL$/.test(variable || "") ||
  !/^[0-9]+$/.test(port || "") ||
  Number(port) < 1 ||
  Number(port) > 65535
) {
  console.error("Usage: node vault-bridge.cjs LOGIN_URL 15432");
  process.exit(1);
}
let target;
try {
  target = new URL(process.env[variable]);
  if (
    target.protocol !== "https:" ||
    !target.pathname.startsWith("/vault-gateway/") ||
    target.username ||
    target.password ||
    target.search ||
    target.hash
  )
    throw Error();
} catch {
  console.error("Expected an HTTPS gateway address in the selected variable.");
  process.exit(1);
}

const server = net.createServer({ pauseOnConnect: true }, (local) => {
  const request = https.get(target, {
    agent: false,
    headers: { Connection: "Upgrade", Upgrade: "remote-vault" },
  });
  const fail = () => {
    local.destroy();
    request.destroy();
  };
  local.on("error", fail);
  local.on("close", () => request.destroy());
  request.setTimeout(15000, fail);
  request.on("error", fail);
  request.on("response", (response) => {
    console.error("Gateway declined the login (HTTP %d).", response.statusCode);
    fail();
  });
  request.on("upgrade", (response, remote, first) => {
    remote.setTimeout(0);
    if (
      response.statusCode !== 101 ||
      response.headers.upgrade !== "remote-vault"
    ) {
      remote.destroy();
      fail();
      return;
    }
    remote.on("error", fail);
    remote.on("close", () => local.destroy());
    local.on("close", () => remote.destroy());
    if (first.length) local.write(first);
    remote.pipe(local).pipe(remote);
  });
});
server.maxConnections = 32;
server.listen(Number(port), "127.0.0.1", () => {
  console.log("Ready on 127.0.0.1:%s", port);
});
