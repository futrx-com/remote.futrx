import { request } from "@/core/services/mobile/mobileRemoteService";
import { API_ROUTES } from "@/core/constants/routes";
import type { TwoFactorService } from "@/modules/auth/models/twoFactor";

export function createTwoFactorService(origin = ""): TwoFactorService {
  return {
    async verify(code) {
      const result = await request<{ authenticated?: boolean }>(
        origin,
        API_ROUTES.auth2fa.verify,
        "POST",
        { code },
      );
      if (!result?.authenticated)
        throw new Error("The server did not start a session.");
    },
    async cancel() {
      await request(origin, API_ROUTES.auth2fa.cancel, "POST");
    },
  };
}
