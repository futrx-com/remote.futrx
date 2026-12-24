//! WebKit holds pages to 60 frames a second by default, which looks slow on a
//! 120 Hz display. Only a private WebKit switch lifts it, so every step checks
//! that it is still there and otherwise leaves the page as it was.

use objc2::{class, msg_send, rc::Retained, runtime::AnyObject, sel};
use objc2_foundation::NSString;

const NEAR_60_FPS: &str = "PreferPageRenderingUpdatesNear60FPSEnabled";

/// Lets the window draw as fast as its display.
pub fn uncap(window: &tauri::WebviewWindow) {
    let result = window.with_webview(|webview| {
        let view: *mut AnyObject = webview.inner().cast();
        // SAFETY: Tauri hands over its live WKWebView on the main thread, and
        // the private selectors are sent only after the objects claim them.
        unsafe {
            let class = class!(WKPreferences);
            let listed: bool = msg_send![class, respondsToSelector: sel!(_features)];
            let configuration: Retained<AnyObject> = msg_send![view, configuration];
            let preferences: Retained<AnyObject> = msg_send![&*configuration, preferences];
            let settable: bool = msg_send![
                &*preferences,
                respondsToSelector: sel!(_setEnabled:forFeature:)
            ];
            if !listed || !settable {
                return;
            }
            let features: Retained<AnyObject> = msg_send![class, _features];
            let count: usize = msg_send![&*features, count];
            for index in 0..count {
                let feature: Retained<AnyObject> = msg_send![&*features, objectAtIndex: index];
                let key: Retained<NSString> = msg_send![&*feature, key];
                if key.to_string() == NEAR_60_FPS {
                    let _: () = msg_send![&*preferences, _setEnabled: false, forFeature: &*feature];
                }
            }
        }
    });
    if let Err(error) = result {
        eprintln!("could not raise the frame rate: {error}");
    }
}
