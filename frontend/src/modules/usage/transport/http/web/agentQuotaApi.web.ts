import { API_ROUTES } from "@/core/constants/routes.ts";
import type {
  AccountQuota,
  QuotaWindow,
  QuotaWindowKind,
} from "@/modules/usage/models/web/agentQuota.web.ts";
import { sendHttpRequest } from "@/core/transport/http/web/http.web.ts";
import { isRecord } from "@/core/services/web/isRecord.web.ts";

export const agentQuotaApi = {
  /** Reads stored plan windows by provider account. A response that cannot be
   *  trusted rejects rather than reading as empty, so callers keep their last
   *  good snapshot. */
  async list(signal?: AbortSignal): Promise<AccountQuota[]> {
    const response = await sendHttpRequest(
      "GET",
      API_ROUTES.agentQuota,
      undefined,
      {
        signal,
        cache: "no-store",
      },
    );
    if (!response.ok) throw new Error("Failed to load subscription quota.");
    const body: unknown = await response.json();
    if (!isRecord(body))
      throw new Error("Invalid subscription quota response.");
    if (!("accounts" in body) && Object.keys(body).length > 0) {
      throw new Error("Invalid subscription quota response.");
    }
    if (body.accounts == null) return [];
    if (!Array.isArray(body.accounts))
      throw new Error("Invalid subscription quota response.");
    return body.accounts.map(readAccountQuota);
  },
};

function readAccountQuota(value: unknown): AccountQuota {
  if (
    !isRecord(value) ||
    typeof value.provider !== "string" ||
    !value.provider.trim()
  ) {
    throw new Error("Invalid subscription quota provider.");
  }
  const accountId = value.accountId ?? "";
  if (typeof accountId !== "string")
    throw new Error("Invalid subscription quota account.");
  return {
    provider: value.provider,
    accountId,
    session: readWindow(value.session, "session"),
    weekly: readWindow(value.weekly, "weekly"),
    error:
      typeof value.error === "string" && value.error.trim()
        ? value.error.trim()
        : undefined,
  };
}

function readWindow(
  value: unknown,
  kind: QuotaWindowKind,
): QuotaWindow | undefined {
  if (value == null) return undefined;
  if (!isRecord(value)) throw new Error("Invalid subscription quota window.");
  if (value.window !== undefined && value.window !== kind) {
    throw new Error("Invalid subscription quota window.");
  }
  return {
    window: kind,
    usedPercent: finiteNumber(value.usedPercent),
    resetsAt: positiveTimestamp(value.resetsAt),
    status: typeof value.status === "string" ? value.status : undefined,
    measuredAt: positiveTimestamp(value.measuredAt) ?? 0,
  };
}

function finiteNumber(value: unknown): number | undefined {
  return typeof value === "number" && Number.isFinite(value)
    ? value
    : undefined;
}

function positiveTimestamp(value: unknown): number | undefined {
  const timestamp = finiteNumber(value);
  return timestamp !== undefined && timestamp > 0 ? timestamp : undefined;
}
