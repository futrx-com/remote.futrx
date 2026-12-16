import * as tus from "tus-js-client";
import { RESUMABLE_UPLOAD_CONFIG } from "@/core/constants/web/transport.web.ts";

interface ResumableUploadOptions {
  endpoint: string;
  fingerprint: () => Promise<string>;
  metadata: Record<string, string>;
  onProgress: (loaded: number, total: number) => void;
  onSuccess: () => void;
  onError: (error: Error) => void;
}

interface ResumableUploadHandle {
  abort: () => Promise<void>;
}

/**
 * Start a resumable upload. Connection drops are retried automatically and
 * fingerprinted upload URLs are retained so later browser sessions can resume.
 */
export function startResumableUpload(
  file: File,
  options: ResumableUploadOptions,
): ResumableUploadHandle {
  return new TusResumableUpload(file, options);
}

class TusResumableUpload implements ResumableUploadHandle {
  readonly #upload: tus.Upload;

  constructor(file: File, options: ResumableUploadOptions) {
    this.#upload = new tus.Upload(file, {
      endpoint: options.endpoint,
      // 5 MiB chunks: small enough for snappy progress + retry, large enough
      // that HTTP/TLS overhead stays well under 1%.
      chunkSize: RESUMABLE_UPLOAD_CONFIG.chunkSizeBytes,
      retryDelays: [...RESUMABLE_UPLOAD_CONFIG.retryDelaysMs],
      // tus-js-client stores the upload URL in localStorage under this identity.
      fingerprint: options.fingerprint,
      storeFingerprintForResuming:
        RESUMABLE_UPLOAD_CONFIG.storeFingerprintForResuming,
      removeFingerprintOnSuccess:
        RESUMABLE_UPLOAD_CONFIG.removeFingerprintOnSuccess,
      metadata: options.metadata,
      onError(error) {
        options.onError(error);
      },
      onProgress(loaded, total) {
        options.onProgress(loaded, total);
      },
      onSuccess() {
        options.onSuccess();
      },
    });

    this.#resumeOrStart();
  }

  readonly abort = (): Promise<void> => this.#upload.abort(true);

  #resumeOrStart(): void {
    // If a previous session left a partial upload, resume it; otherwise start fresh.
    void this.#upload.findPreviousUploads().then((previousUploads) => {
      if (previousUploads.length > 0) {
        this.#upload.resumeFromPreviousUpload(previousUploads[0]);
      }
      this.#upload.start();
    });
  }
}
