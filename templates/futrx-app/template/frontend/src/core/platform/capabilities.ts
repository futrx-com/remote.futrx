// What this device can do, for the screen "What this device can do". Checked here and now, not looked up.
import { installed } from "#core/platform/device.ts";

export interface Capability {
  name: string;
  works: boolean;
}

export interface Group {
  name: string;
  items: Capability[];
}

const has = (where: object | undefined, name: string) => Boolean(where && name in where);

export function capabilities(): Group[] {
  const { navigator: device } = window;
  const media = device.mediaDevices as MediaDevices | undefined;
  return [
    {
      name: "The app itself",
      items: [
        { name: "Installed on this device", works: installed },
        { name: "Opens without a connection", works: has(device, "serviceWorker") && "caches" in window },
        { name: "Notifications", works: "PushManager" in window && "Notification" in window },
        { name: "Number on the icon", works: has(device, "setAppBadge") },
        { name: "Files kept when space runs out", works: has(device.storage, "persist") },
        { name: "Smooth screen changes", works: "startViewTransition" in document }
      ]
    },
    {
      name: "Sharing and files",
      items: [
        { name: "Share menu", works: has(device, "share") },
        { name: "Copy", works: has(device.clipboard, "writeText") },
        { name: "Choose files or take photos", works: true },
        { name: "Edit files in place", works: "showOpenFilePicker" in window }
      ]
    },
    {
      name: "Camera, sound and speech",
      items: [
        { name: "Camera and microphone", works: has(media, "getUserMedia") },
        { name: "Recording", works: "MediaRecorder" in window },
        { name: "Read text aloud", works: "speechSynthesis" in window },
        { name: "Speech to text by the browser", works: "SpeechRecognition" in window || "webkitSpeechRecognition" in window },
        { name: "Play controls on the lock screen", works: has(device, "mediaSession") }
      ]
    },
    {
      name: "The device",
      items: [
        { name: "Location", works: has(device, "geolocation") },
        { name: "Keep the screen on", works: has(device, "wakeLock") },
        { name: "Vibration", works: has(device, "vibrate") && device.maxTouchPoints > 0 },
        { name: "Full screen", works: Boolean(document.fullscreenEnabled) },
        { name: "Motion and tilt", works: "DeviceMotionEvent" in window && device.maxTouchPoints > 0 },
        { name: "Face, fingerprint or passkey sign-in", works: "PublicKeyCredential" in window },
        { name: "Payments", works: "PaymentRequest" in window },
        { name: "Bluetooth", works: has(device, "bluetooth") },
        { name: "USB", works: has(device, "usb") },
        { name: "NFC tags", works: "NDEFReader" in window },
        { name: "Contacts", works: has(device, "contacts") },
        { name: "Scan barcodes", works: "BarcodeDetector" in window },
        { name: "3D graphics (WebGPU)", works: has(device, "gpu") }
      ]
    }
  ];
}
