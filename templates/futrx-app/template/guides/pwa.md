# Device features

- Every screen has its own address in `registry.ts`. Notifications open the exact one (`URL`).
- Ask for camera, microphone, location or notifications only right after a tap.
- Never change the port, `id` or `start_url` of an app people installed.
- After changing name, color or icon in `app.json`, run `./app brand`. iPhones keep the old icon until the app is added again.
- Keep the iPhone icon (`apple-touch-icon`) inside the page as a `data:` address, as `build/pwa.ts` does. iPhones fetch a linked icon without Remote's sign-in, so it would not appear.
- Leave the service worker alone. A mistake there stays on people's phones.

**Ready** means it is in `core/platform` or works by itself. Support changes, so look on [caniuse.com](https://caniuse.com) before promising something.

| Feature | iPhone | Android | Desktop | Ready |
|---|---|---|---|---|
| Install, own window, icon, launch screen | Through Share, Add to Home Screen | Install button | Install button | Yes |
| Opens without a connection | Yes | Yes | Yes | Yes |
| Notifications | Only from the home screen | Yes | Yes | Yes |
| Number on the icon | Yes, with notifications on | A dot | Yes | Yes |
| Share menu, copy | Yes | Yes | Yes | Yes |
| Receive files from other apps (`share_target`) | No | Yes | Some | No |
| Camera, microphone, recording | Yes | Yes | Yes | Yes |
| Speech to text | The keyboard's own microphone | Same | Some | No |
| Read text aloud | Yes | Yes | Yes | Yes |
| Location while open | Yes | Yes | Yes | Yes |
| Keep the screen on | Yes | Yes | Yes | Yes |
| Vibration | No | Yes | No | Yes |
| Passkeys, Face ID, fingerprint | Yes | Yes | Yes | No |
| Payments with Apple or Google Pay | Yes | Yes | Yes | No |
| Shortcuts on the icon | No | Yes | Yes | Yes |
| Buttons in notifications | No | Yes | Yes | No |
| Work in the background while closed | No | A little | A little | The server does it |
| Bluetooth, USB | No | Yes | Yes | No |
| NFC, contacts | No | Yes | No | No |
| Open and save files in place | No | Some | Chrome and Edge | No |
| Read barcodes | Needs a library | Built in | Some | No |

**Not possible for any PWA:** Apple Health and Health Connect, home screen widgets, other apps' data, location while closed. Say so before building.
