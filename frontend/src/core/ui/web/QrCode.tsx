import { useEffect, useRef } from "react";
import { useQrGenerator } from "@/core/hooks/useQrGenerator.ts";

export function QrCode({
  value,
  size = 200,
  className,
}: {
  value: string;
  size?: number;
  className?: string;
}) {
  const qrGenerator = useQrGenerator();
  const imgRef = useRef<HTMLImageElement>(null);

  useEffect(() => {
    let cancelled = false;
    qrGenerator
      .createDataUrl(value, size)
      .then((dataUrl) => {
        if (!cancelled && imgRef.current) imgRef.current.src = dataUrl;
      })
      .catch(() => {
        // Rendering failure just leaves the QR image blank; the enrollment
        // UI always shows the secret/otpauth URI as a manual-entry fallback.
      });
    return () => {
      cancelled = true;
    };
  }, [qrGenerator, value, size]);

  return (
    <img
      ref={imgRef}
      width={size}
      height={size}
      alt="Two-factor authentication QR code"
      className={className}
    />
  );
}
