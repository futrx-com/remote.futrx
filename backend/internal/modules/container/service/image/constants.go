package image

import "time"

const (
	// Alias is the image alias the project-container lifecycle launches by
	// default.
	Alias = "futrx-remote-dev-base"

	// FingerprintProperty is the image property that holds the Fingerprint the
	// image was built from. LXD copies image properties onto every container
	// launched from the image, as ContainerFingerprintKey.
	FingerprintProperty = "recipe"

	// ContainerFingerprintKey is a container's config key for the fingerprint
	// of the image it was launched from.
	ContainerFingerprintKey = "image." + FingerprintProperty

	// SourceImage is the upstream image used as the builder rootfs when
	// (re)building Alias.
	SourceImage = "ubuntu:24.04"

	// baseImageBuilderName is the name used for the throwaway builder
	// container. Kept stable so a retry can clean up a leftover builder
	// from a previous failed run.
	baseImageBuilderName = "futrx-remote-dev-builder"

	baseImageBuildTimeout    = 15 * time.Minute
	baseImagePublishTimeout  = 15 * time.Minute
	baseImageNetworkWarmup   = 3 * time.Second
	baseImageNetworkTimeout  = 90 * time.Second
	baseImageNetworkPoll     = 2 * time.Second
	baseImageProgressTick    = 30 * time.Second
	baseImageBuildStageCount = 4
	deleteTimeout            = 30 * time.Second
)

// ipv4EgressProbe opens a TCP connection to well-known IPv4-only resolver
// endpoints. Bash's /dev/tcp keeps this dependency-free, which matters because
// the probe runs before the install script has added anything to the rootfs.
const ipv4EgressProbe = `for endpoint in 1.1.1.1 9.9.9.9 8.8.8.8; do
    timeout 8 bash -c "exec 3<>/dev/tcp/${endpoint}/443" 2>/dev/null && exit 0
done
exit 1`

// ipv4EgressHint explains the failure in the terms an operator can act on,
// rather than the terms the probe failed in. It takes the time waited and the
// number of attempts, so the message cannot be mistaken for a single unlucky
// probe. It deliberately does not assert a cause: every candidate below has
// been the real one at least once, and naming only the most familiar of them
// sends operators to audit a firewall that may not even be installed.
const ipv4EgressHint = `the builder container had no IPv4 egress after %s (%d attempts).

The container reached the point of having a route, or never got one at all.
Check which, on the host:

  lxc launch ubuntu:24.04 nettest
  lxc exec nettest -- ip -4 addr show scope global
  lxc exec nettest -- bash -c 'timeout 5 bash -c "exec 3<>/dev/tcp/1.1.1.1/443" && echo OK'
  lxc delete -f nettest

No address on eth0 means DHCP on the bridge is not answering. An address but
no connection means forwarded IPv4 is not getting out, and the usual causes
are, in the order worth checking:

  sysctl net.ipv4.ip_forward                 must be 1 (IPv6 forwarding can be
                                             on while this is off, which is why
                                             IPv6 destinations keep working)
  lxc network get lxdbr0 ipv4.nat            must be true
  nft list ruleset                           expect a masquerade rule for the
                                             bridge subnet
  iptables -S FORWARD                        and iptables-legacy -S FORWARD:
                                             both backends are live, and a DROP
                                             in either one is enough

Docker is a common source of that last one — it sets the FORWARD policy to DROP
and allows only its own bridges. If it is installed:
  iptables -I DOCKER-USER -i lxdbr0 -j ACCEPT
  iptables -I DOCKER-USER -o lxdbr0 -j ACCEPT

Re-running infra/install.sh applies those rules for you.`

// The states a build stage reports, in order. A stage starts, reports that it
// is still running while it runs, and ends succeeded or failed.
const (
	ProgressStarted ProgressState = iota
	ProgressRunning
	ProgressSucceeded
	ProgressFailed
)

// baseImageInstallPreamble is the provider-neutral part of the shell recipe.
// Agent packages contribute the npm packages and binaries appended below.
const baseImageInstallPreamble = `set -e
export DEBIAN_FRONTEND=noninteractive
apt-get update -qq

# Core build / shell / network deps, plus git + ssh + jq for everyday agent
# work. python3-pip pulls in python3 too. Skip wrangler/aws/gcloud/hcloud —
# project-specific; agent installs them on demand and records in
# /workspace/setup.sh (replayed automatically after each reprovision).
apt-get install -y -qq \
    curl ca-certificates gnupg \
    git openssh-client \
    jq build-essential python3-pip

# Node __NODE_MAJOR__ (provides node + npm + npx for agent CLIs and JS tooling).
NODE_MAJOR=__NODE_MAJOR__
curl -fsSL "https://deb.nodesource.com/setup_${NODE_MAJOR}.x" | bash - >/dev/null 2>&1
apt-get install -y -qq nodejs

# Official GitHub CLI repo. Auth comes from $GITHUB_TOKEN at runtime,
# pushed per-project from the Secrets UI.
curl -fsSL https://cli.github.com/packages/githubcli-archive-keyring.gpg \
    | dd of=/usr/share/keyrings/githubcli-archive-keyring.gpg 2>/dev/null
chmod go+r /usr/share/keyrings/githubcli-archive-keyring.gpg
echo "deb [arch=$(dpkg --print-architecture) signed-by=/usr/share/keyrings/githubcli-archive-keyring.gpg] https://cli.github.com/packages stable main" \
    > /etc/apt/sources.list.d/github-cli.list
apt-get update -qq
apt-get install -y -qq gh`
