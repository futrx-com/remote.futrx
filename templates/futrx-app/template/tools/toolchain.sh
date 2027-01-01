# Sets up Go. Read by ./app. All apps in /workspace share one copy, which survives when the container is replaced.
# On a computer without that folder, the copy is in the home folder.
GO_VERSION=1.27.5
# Checksums from go.dev/dl.
case "$(uname -m)" in
  aarch64 | arm64) GO_ARCH=arm64 GO_CHECKSUM=6646f0fca41f88090aef3ebbfc2b93a80b33c329f16f8a140302809eea0ebbdb ;;
  *) GO_ARCH=amd64 GO_CHECKSUM=174b28eaedab04ef98bf14ee72d24122d14f66fcde618c76028b61d9f88fff91 ;;
esac
if [ -w /workspace ]; then TOOLS=/workspace/.tools; else TOOLS="$HOME/.cache/futrx-tools"; fi
TOOLS="${FUTRX_TOOLS:-$TOOLS}"
GO_HOME="$TOOLS/go-$GO_VERSION"

if [ ! -x "$GO_HOME/bin/go" ]; then
  echo "Installing Go $GO_VERSION (once for all apps)"
  mkdir -p "$TOOLS"
  download="$(mktemp -d "$TOOLS/go-download.XXXXXX")"
  curl -fsSL -o "$download/go.tar.gz" "https://go.dev/dl/go$GO_VERSION.linux-$GO_ARCH.tar.gz"
  echo "$GO_CHECKSUM  $download/go.tar.gz" | sha256sum --check --quiet
  tar -xzf "$download/go.tar.gz" -C "$download"
  mv "$download/go" "$GO_HOME"
  rm -r "$download"
fi

export PATH="$GO_HOME/bin:$PATH" GOTOOLCHAIN=local GOTELEMETRY=off CGO_ENABLED=0
export GOPATH="$TOOLS/go-path" GOCACHE="$TOOLS/go-build"
