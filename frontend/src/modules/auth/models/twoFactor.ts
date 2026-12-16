/** The second sign-in step, as each platform reaches the server for it. */
export interface TwoFactorService {
  verify: (code: string) => Promise<void>;
  cancel: () => Promise<void>;
}
