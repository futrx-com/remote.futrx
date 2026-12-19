import { QRGenerator } from "@/core/services/QRGenerator.js";

const qrGenerator = new QRGenerator();

/** The QR encoder shared by every platform's QR code component. */
export function useQrGenerator(): QRGenerator {
  return qrGenerator;
}
