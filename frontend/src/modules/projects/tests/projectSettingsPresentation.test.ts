import assert from "node:assert/strict";
import { test } from "vitest";
import { projectSettingsPresentation } from "@/modules/projects/services/projectSettingsPresentation.ts";

const { protectedSecretsDescription, secretsDescription } =
  projectSettingsPresentation;

test("says that agents can read variables", () => {
  assert.equal(secretsDescription({ loading: true }), "Loading variables…");
  assert.equal(
    secretsDescription({ loading: false, error: "500" }),
    "Variables could not be loaded.",
  );
  assert.equal(
    secretsDescription({ loading: false, data: [] }),
    "Agents can read these · 0 variables",
  );
});

test("says that secrets are protected from agents", () => {
  assert.equal(
    protectedSecretsDescription({ loading: true }),
    "Loading secrets…",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, error: "500" }),
    "Secrets could not be loaded.",
  );
  assert.equal(
    protectedSecretsDescription({ loading: false, data: [] }),
    "Protected from agents · 0 secrets",
  );
});

test("lists the protocol and selected account without displaying public keys", () => {
  const { secretDestination } = projectSettingsPresentation;
  const legacy = {
    key: "API_KEY",
    baseUrl: "https://example.com",
    updatedAt: 1,
    updatedBy: "user",
  };
  const server = { ...legacy, host: "server.example.com", username: "admin" };
  assert.equal(secretDestination(legacy), legacy.baseUrl);
  assert.equal(
    secretDestination({
      ...server,
      protocol: "ssh",
      hostKey: "ssh-ed25519 example",
      port: 22,
    }),
    "SSH / SFTP · server.example.com:22 · admin",
  );
  assert.equal(
    secretDestination({
      ...server,
      protocol: "postgresql",
      port: 5432,
      database: "db",
    }),
    "PostgreSQL · server.example.com:5432 · db · admin",
  );
  assert.equal(
    secretDestination({
      ...server,
      protocol: "email",
      port: 993,
      smtpPort: 465,
      appId: "my-mail",
    }),
    "Email (SMTP + IMAP) · server.example.com (SMTP 465, IMAP 993) · admin · my-mail",
  );
});
