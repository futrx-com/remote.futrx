# noVNC browser drawer trial

The drawer enables the Remote tab strip over a shared 1440 × 900 Chrome desktop for QA project `fac748ef4ba2`. Selecting a tab brings it to the front for everyone using that desktop. The existing project membership check and one-use socket ticket protect the desktop route.

## Reproduce the QA workspace setup

Deploy the application build from this branch and install Browser in the test project. Copy this directory and the matching Browser service source into the test container. Run the following as root from this directory, setting `browser_source` to the absolute path of the copied `applications/b/browser/infra` directory from [futrx-com/remote-applications](https://github.com/futrx-com/remote-applications). Restarting Chrome disconnects open viewers.

```sh
set -eu
: "${browser_source:?set the path to the Browser service source}"
apt-get install -y xvfb xauth x11vnc patch
patch -o /tmp/browser-up-headed.sh "$browser_source/browser-up.sh" < headed.patch
install -m 0755 /tmp/browser-up-headed.sh /opt/remote-browser/browser-up.sh
install -m 0644 "$browser_source/server.mjs" /opt/remote-browser/server.mjs
install -m 0755 qa-vnc-session /opt/remote-browser/qa-vnc-session
install -m 0644 remote-browser-qa-vnc.socket remote-browser-qa-vnc@.service /etc/systemd/system/
systemctl daemon-reload
systemctl start remote-browser-qa-vnc.socket
/opt/remote-browser/browser-up.sh restart
systemctl restart remote-browser
```

Open the Browser drawer in the test project. The status shows **noVNC** when connected. Create two tabs, switch between them from the Remote strip, then switch from inside Chrome and check that the strip follows. Closing a tab should remove it from both views.
