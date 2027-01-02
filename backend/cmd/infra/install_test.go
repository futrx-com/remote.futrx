package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host"
	"github.com/futrx-com/remote.futrx.com/cmd/infra/internal/host/hosttest"
	containerimage "github.com/futrx-com/remote.futrx.com/internal/modules/container/service/image"
	harnessprovisioning "github.com/futrx-com/remote.futrx.com/internal/modules/harness/service/provisioning"
)

// installFixture is a fresh Ubuntu host under a temporary root with a tagged
// checkout installed.
type installFixture struct {
	root    string
	install string
	runner  *hosttest.Runner
	dns     *fakeDNS
	store   *fakeStore
	health  *fakeHealth
}

// fakeDNS is a scripted publicResolver.
type fakeDNS struct {
	server  string
	records []string
}

func (d *fakeDNS) ServerIPv4(context.Context) string { return d.server }

func (d *fakeDNS) ResolveA(context.Context, string) ([]string, error) { return d.records, nil }

func newInstallFixture(t *testing.T) *installFixture {
	t.Helper()
	root := t.TempDir()
	install := filepath.Join(root, "opt", "remote.futrx")
	if err := os.MkdirAll(filepath.Join(install, "backend"), 0o755); err != nil {
		t.Fatal(err)
	}
	runGit(t, install, "init", "--quiet")
	commit(t, install, "release", "0.30.0")
	writeFile(t, filepath.Join(root, "proc", "meminfo"), "MemTotal:  4194304 kB\nSwapTotal: 4194304 kB\n", 0o644)
	writeFile(t, filepath.Join(root, legacyIPv4HealScript), "#!/bin/bash\n", 0o755)
	if err := os.MkdirAll(filepath.Join(root, "etc", "caddy"), 0o755); err != nil {
		t.Fatal(err)
	}

	f := &installFixture{
		root: root, install: install, runner: hosttest.New(t),
		dns:   &fakeDNS{server: "203.0.113.7", records: []string{"203.0.113.7"}},
		store: &fakeStore{}, health: &fakeHealth{},
	}
	r := f.runner
	r.Have("caddy", "lxc", "loginctl")
	node := harnessprovisioning.MustPin("NODE_MIN_VERSION")
	r.On("node -p process.versions.node").Return(node + "\n")
	r.On("dpkg --compare-versions")
	r.On("node -v").Return("v" + node + "\n")
	r.On("npm -v").Return("11.0.0\n")
	r.On("ss -tlnp").Return("State Recv-Q Send-Q Local Address:Port Peer Address:Port\nLISTEN 0 4096 0.0.0.0:22 0.0.0.0:*\n")
	r.On("caddy version").Return("v2.10.0 h1:abc\n")
	r.On("caddy validate")
	r.On("systemd-detect-virt").Fail(1, "")
	r.On("snap list lxd")
	r.On("lxc network show lxdbr0")
	r.On("lxc version").Return("6.1,6.1\n")
	r.On("iptables -S FORWARD").Return("-P FORWARD ACCEPT\n")
	r.On("iptables -S DOCKER-USER").Fail(1, "No chain")
	r.On("lxc network get lxdbr0 ipv4.address").Return("10.1.2.1/24\n")
	r.On("lxc network get lxdbr0 raw.dnsmasq").Return("\n")
	r.On("lxc network set lxdbr0 raw.dnsmasq")
	r.On("dig @10.1.2.1 remote.example.com. A").Return(";; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 1\nremote.example.com. 0 IN A 10.1.2.1\n")
	r.On("dig @10.1.2.1 remote.example.com. AAAA").Return(";; ->>HEADER<<- opcode: QUERY, status: NOERROR, id: 2\n")
	r.On("go run ./cmd/install-host-agents")
	r.On("npm install")
	r.On("npm run build").Return("built\n")
	r.On("go build").Do(buildOutput("binary"))
	r.On("loginctl enable-linger root")
	r.On("lxc info --resources")
	r.On("lxc image list").Return("")
	r.On("go run ./cmd/build-base-image")
	r.On("sshd -t")
	r.On("sshd -T").Return("passwordauthentication no\n")
	r.On("systemctl")
	r.On("systemctl is-active --quiet systemd-resolved").Fail(3, "")
	r.On("systemctl is-active --quiet remote.futrx.dev.service").Fail(3, "")
	r.On("systemctl is-enabled --quiet remote.futrx.dev.service").Fail(1, "")
	// Fresh host: the service is inactive before the first start only.
	r.On("systemctl is-active --quiet remote.futrx.service").Fail(3, "").Once()
	// The built migrate binary runs from a temporary directory.
	r.On("/").Do(func(c host.Command) (string, error) {
		if filepath.Base(c.Name) != "migrate" {
			t.Errorf("unexpected binary: %s", c.Name)
		}
		return "", nil
	})
	r.On("/usr/bin/apt-get -o APT::Update::Error-Mode=any update -qq")
	r.On("/usr/bin/apt-get install -y -qq")
	return f
}

// installer returns an installer over the fixture.
func (f *installFixture) installer(options installOptions) *installer {
	console, _, _ := testConsole()
	options.installDir = f.install
	if options.hostname == "" {
		options.hostname = "remote.example.com"
	}
	options.servicePort = defaultServicePort
	options.osID = "ubuntu"
	i := newInstaller(gitRunner{f.runner}, console, options, f.root)
	i.dns = f.dns
	i.health = f.health
	i.conversations = f.store
	i.sleep = func(time.Duration) {}
	return i
}

func TestInstallConvergesAFreshHost(t *testing.T) {
	f := newInstallFixture(t)
	i := f.installer(installOptions{checkoutRef: "0.30.0", googleClientID: "client", googleClientSecret: `se"cret<`})
	if err := i.Run(context.Background()); err != nil {
		t.Fatalf("install failed: %v\n%s", err, i.console.Err)
	}

	for path, want := range map[string]string{
		"etc/systemd/system/remote.futrx.service":       "Environment=BASE_URL=https://remote.example.com",
		"etc/systemd/system/futrx-lxd-forward.service":  "remote-infra forward-containers --bridge=lxdbr0",
		"etc/systemd/system/lxc-ipv4-heal.service":      "remote-infra heal-container-ipv4",
		"etc/systemd/system/lxc-ipv4-heal.timer":        "OnUnitActiveSec=1min",
		"etc/profile.d/remote-futrx-host-clis.sh":       "/opt/remote.futrx/data/host-clis/bin",
		"etc/caddy/Caddyfile":                           "remote.example.com {",
		"etc/ssh/sshd_config.d/10-futrx-hardening.conf": "PasswordAuthentication no",
		"usr/local/bin/remote":                          "export BASE_URL=https://remote.example.com",
	} {
		got := readFile(t, filepath.Join(f.root, path))
		if !strings.Contains(got, strings.ReplaceAll(want, "/opt/remote.futrx", f.install)) {
			t.Errorf("%s does not contain %q:\n%s", path, want, got)
		}
	}
	if _, err := os.Stat(filepath.Join(f.root, legacyIPv4HealScript)); !errors.Is(err, os.ErrNotExist) {
		t.Error("the shell IPv4 sweep from earlier installers was not removed")
	}
	if got := readFile(t, filepath.Join(f.install, "data", "oauth.json")); got != "{\n  \"googleClientId\": \"client\",\n  \"googleClientSecret\": \"se\\\"cret<\"\n}\n" {
		t.Errorf("oauth.json = %q", got)
	}
	if info, _ := os.Stat(filepath.Join(f.install, "data")); info.Mode().Perm() != 0o700 {
		t.Errorf("data dir mode %v", info.Mode())
	}

	calls := f.runner.Calls()
	order := []string{
		"systemctl daemon-reload", "systemctl enable --now futrx-lxd-forward.service",
		"/usr/bin/apt-get -o APT::Update::Error-Mode=any update -qq",
		"/usr/bin/apt-get install -y -qq " + strings.Join(basePackages, " "),
		"node -p", "ss -tln", "loginctl enable-linger root", "snap list lxd", "iptables -S FORWARD", "lxc network set lxdbr0 raw.dnsmasq",
		"go run ./cmd/install-host-agents --prefix " + filepath.Join(f.install, "data", "host-clis"),
		"npm install", "go build -trimpath -ldflags=-s -w -X main.buildVersion=0.30.0",
		"caddy validate", "go build -o", "systemctl enable --now remote.futrx.service",
		"go run ./cmd/build-base-image", "sshd -t", "systemctl enable --now lxc-ipv4-heal.timer",
	}
	last := -1
	for _, prefix := range order {
		at := indexOf(calls, prefix)
		if at < 0 {
			t.Fatalf("%q never ran:\n%s", prefix, strings.Join(calls, "\n"))
		}
		if at < last {
			t.Fatalf("%q ran out of order:\n%s", prefix, strings.Join(calls, "\n"))
		}
		last = at
	}
	if got := strings.Join(f.store.calls, ","); got != "migrate,clear" {
		t.Errorf("storage calls = %s", got)
	}
	if f.health.calls != 1 {
		t.Errorf("health checked %d times", f.health.calls)
	}
}

func TestInstallStopsWhenPublicDNSPointsElsewhere(t *testing.T) {
	f := newInstallFixture(t)
	f.dns.records = []string{"198.51.100.1", "198.51.100.2"}
	i := f.installer(installOptions{})
	err := i.Run(context.Background())
	var status exitStatus
	if !errors.As(err, &status) {
		t.Fatalf("DNS mismatch returned %v", err)
	}
	// Only the boot units are repaired before the DNS check.
	if calls := f.runner.Calls(); len(calls) != 2 || calls[0] != "systemctl daemon-reload" || calls[1] != "systemctl enable --now futrx-lxd-forward.service" {
		t.Fatalf("changed the host before failing the DNS check: %v", calls)
	}
	if !strings.Contains(text(i.console.Err), "resolves to 198.51.100.1,198.51.100.2, not 203.0.113.7") {
		t.Fatalf("unclear DNS error: %s", i.console.Err)
	}
}

func TestInstallSkipsTheDNSCheckOnRequest(t *testing.T) {
	f := newInstallFixture(t)
	f.dns.records = nil
	if err := f.installer(installOptions{skipDNSCheck: true, checkoutRef: "0.30.0"}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestInstallRefusesPort80HeldByAnotherProcess(t *testing.T) {
	f := newInstallFixture(t)
	f.runner.On("ss -tlnp").Return(`LISTEN 0 511 0.0.0.0:80 0.0.0.0:* users:(("nginx",pid=1,fd=6))` + "\n")
	i := f.installer(installOptions{checkoutRef: "0.30.0"})
	if err := i.Run(context.Background()); err == nil {
		t.Fatal("install accepted a port held by nginx")
	}
	if f.runner.Ran("snap") || f.runner.Ran("go run") {
		t.Fatal("converged past the port check")
	}
}

func TestInstallAcceptsPortsHeldByCaddy(t *testing.T) {
	f := newInstallFixture(t)
	f.runner.On("ss -tlnp").Return(`LISTEN 0 511 *:443 *:* users:(("caddy",pid=1,fd=6))` + "\n")
	if err := f.installer(installOptions{checkoutRef: "0.30.0"}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
}

func TestInstallReportsAFailedStartAndShowsLogs(t *testing.T) {
	f := newInstallFixture(t)
	f.health.err = errors.New("timeout")
	f.runner.On("journalctl").Return("backend crashed\n")
	i := f.installer(installOptions{checkoutRef: "0.30.0"})
	if err := i.Run(context.Background()); err == nil {
		t.Fatal("install accepted an unhealthy backend")
	}
	stderr := text(i.console.Err)
	if !strings.Contains(stderr, "Backend did not respond on 127.0.0.1:7682") || !strings.Contains(stderr, "backend crashed") {
		t.Fatalf("missing failure details: %s", stderr)
	}
	if f.runner.Ran("go run ./cmd/build-base-image") {
		t.Fatal("continued past the failed start")
	}
}

func TestInstallRejectsACheckoutThatDoesNotMatchItsRef(t *testing.T) {
	f := newInstallFixture(t)
	i := f.installer(installOptions{checkoutRef: "0.31.0"})
	if err := i.Run(context.Background()); err == nil {
		t.Fatal("built a checkout that is not the selected release")
	}
	if f.runner.Ran("go build") {
		t.Fatal("built the backend for a mismatched checkout")
	}
}

func TestInstallKeepsAnExistingOAuthConfig(t *testing.T) {
	f := newInstallFixture(t)
	writeFile(t, filepath.Join(f.install, "data", "oauth.json"), `{"googleClientId":"kept"}`, 0o600)
	i := f.installer(installOptions{checkoutRef: "0.30.0"})
	if err := i.Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if got := readFile(t, filepath.Join(f.install, "data", "oauth.json")); got != `{"googleClientId":"kept"}` {
		t.Fatalf("existing oauth.json was replaced: %s", got)
	}
	if !strings.Contains(text(i.console.Out), "Existing Google user sign-in settings were preserved.") {
		t.Fatal("summary does not note the preserved sign-in settings")
	}
}

func TestLocalHTTPSCoexistsWithRunnerProxy(t *testing.T) {
	const listener = `LISTEN 0 4096 127.0.0.2:443 0.0.0.0:* users:(("outbound-proxy",pid=2082,fd=4))`
	f := newInstallFixture(t)
	f.runner.On("ss -tlnp").Return(listener + "\n")
	options := installOptions{skipDNSCheck: true, checkoutRef: "0.30.0"}
	normal := f.installer(options)
	if err := normal.checkPorts(t.Context()); err == nil {
		t.Fatal("a normal install needs all HTTPS addresses, even with --skip-dns-check")
	}
	config, err := renderTemplate("Caddyfile", normal.templateValues())
	if err != nil || strings.Contains(string(config), "default_bind") {
		t.Fatalf("unexpected public Caddyfile: %v\n%s", err, config)
	}
	t.Setenv("SUDO_USER", "alice")
	options, err = parseInstallOptions([]string{"--local", "--install-dir=" + f.install}, "")
	if err != nil {
		t.Fatal(err)
	}
	options, err = parseInstallOptions(options.selectedArgs("0.30.0")[1:], "")
	if err != nil || !options.local || !options.selected || !options.skipDNSCheck || options.hostname != "remote.localhost" {
		t.Fatalf("local hand-off: %+v, %v", options, err)
	}
	f.dns.records = nil
	r := f.runner
	r.On("systemctl is-active --quiet systemd-resolved")
	r.On("dig @10.1.2.1 remote.localhost. A").Return(";; status: NOERROR,\nremote.localhost. 0 IN A 10.1.2.1\n")
	r.On("dig @10.1.2.1 remote.localhost. AAAA").Return(";; status: NOERROR,\n")
	r.Have("ufw")
	r.On("ufw")
	r.On("ufw status").Return("Status: active\n")
	r.On("caddy trust")
	r.On("runuser -u caddy -- cat").Return("public root")
	r.On("runuser -u alice -- sh -ec")
	r.On("curl --noproxy")
	if err := f.installer(options).Run(t.Context()); err != nil {
		t.Fatal(err)
	}
	local := readFile(t, filepath.Join(f.root, "etc/caddy/Caddyfile"))
	for _, want := range []string{"default_bind 127.0.0.1 10.1.2.1\n", "local_certs", "auto_https disable_redirects", "skip_install_trust", "*.remote.localhost {", "*.dev.remote.localhost {", "forward_auth", "resolvers 10.1.2.1:53"} {
		if !strings.Contains(local, want) {
			t.Errorf("missing %q in local Caddyfile", want)
		}
	}
	if strings.Contains(local, "on_demand") || r.Ran("sshd") || r.Ran("ufw allow 80") || r.Ran("ufw allow 443") {
		t.Fatal("local installation enabled a public server setting")
	}
	if got := readFile(t, filepath.Join(f.root, resolvedDropInPath)); !strings.Contains(got, "DNS=10.1.2.1\nDomains=~lxd\n") {
		t.Errorf("local DNS routes: %s", got)
	}
	if got := readFile(t, filepath.Join(f.root, systemdUnitDir, "caddy.service.d/remote-local.conf")); !strings.Contains(got, "Restart=on-failure") {
		t.Errorf("Caddy startup: %s", got)
	}
	calls := strings.Join(r.Calls(), "\n")
	for _, want := range []string{"ufw allow in on lxdbr0", "caddy trust", "runuser -u alice -- sh", "address=/remote.localhost/10.1.2.1", "-f https://remote.localhost/", "https://app--example.remote.localhost/", "https://example--5173.dev.remote.localhost/"} {
		if !strings.Contains(calls, want) {
			t.Errorf("missing command containing %q", want)
		}
	}
}

func TestLocalInstallRequiresExplicitModeAndResolver(t *testing.T) {
	f := newInstallFixture(t)
	for _, args := range [][]string{{"--local", "--hostname=remote.example.com"}, {"--hostname=remote.localhost"}} {
		if _, err := parseInstallOptions(append(args, "--install-dir="+f.install), ""); err == nil {
			t.Errorf("accepted %v", args)
		}
	}
	if err := f.installer(installOptions{local: true, hostname: localHostname}).Run(t.Context()); err == nil || f.runner.Ran("/usr/bin/apt-get") {
		t.Fatal("missing systemd-resolved should stop the installation early")
	}
}

func TestPortConflict(t *testing.T) {
	output := "State Recv-Q Send-Q Local Address:Port Peer\nLISTEN 0 4096 0.0.0.0:8080 0.0.0.0:*\nLISTEN 0 4096 [::]:443 [::]:*\n"
	if portConflict(output, "80", false) != "" {
		t.Error("8080 matched port 80")
	}
	if portConflict(output, "443", false) == "" {
		t.Error("[::]:443 did not match port 443")
	}
	prefix := "LISTEN 0 4096 127.0.0.2:443 0.0.0.0:*\n" +
		"LISTEN 0 4096 127.0.0.1:443 0.0.0.0:* users:((\"caddy\",pid=1,fd=3))\n"
	for _, address := range []string{"127.0.0.1", "10.1.2.1", "0.0.0.0", "*", "[::]"} {
		line := "LISTEN 0 4096 " + address + ":443 *:*"
		if got := portConflict(prefix+line, "443", true); got != line {
			t.Errorf("expected conflict %q, got %q", line, got)
		}
	}
	if portConflict("LISTEN 0 4096 127.0.0.2:80 *:*", "80", true) == "" {
		t.Error("the HTTP redirect still needs port 80")
	}
}

func TestInstallRewritesShellBootUnitsBeforeAnythingCanFail(t *testing.T) {
	f := newInstallFixture(t)
	units := filepath.Join(f.root, systemdUnitDir)
	// The units a shell release left behind point at scripts the checkout no
	// longer has.
	writeFile(t, filepath.Join(units, forwardUnit), "[Service]\nExecStart=/opt/remote.futrx/infra/lib/container-forwarding.sh apply lxdbr0\n", 0o644)
	writeFile(t, filepath.Join(units, "lxc-ipv4-heal.service"), "[Service]\nExecStart=/usr/local/sbin/lxc-ipv4-heal\n", 0o644)
	// The very first convergence step fails.
	f.runner.On("/usr/bin/apt-get -o APT::Update::Error-Mode=any update -qq").Fail(100, "E: Failed to fetch https://archive.ubuntu.com/ubuntu/dists/noble/InRelease  Connection timed out")

	if err := f.installer(installOptions{checkoutRef: "0.30.0"}).Run(context.Background()); err == nil {
		t.Fatal("install ignored a failed APT refresh")
	}
	for name, want := range map[string]string{
		forwardUnit:             "ExecStart=" + f.install + "/backend/remote-infra forward-containers --bridge=lxdbr0",
		"lxc-ipv4-heal.service": "ExecStart=" + f.install + "/backend/remote-infra heal-container-ipv4",
	} {
		if got := readFile(t, filepath.Join(units, name)); !strings.Contains(got, want) {
			t.Errorf("%s was not rewritten before the failure:\n%s", name, got)
		}
	}
	if _, err := os.Stat(filepath.Join(units, "lxc-ipv4-heal.timer")); !errors.Is(err, os.ErrNotExist) {
		t.Error("an absent heal timer was installed before LXD")
	}
	calls := f.runner.Calls()
	if indexOf(calls, "systemctl enable --now futrx-lxd-forward.service") > indexOf(calls, "/usr/bin/apt-get") {
		t.Fatalf("the forwarding unit was enabled after convergence started:\n%s", strings.Join(calls, "\n"))
	}
}

func TestInstallBootUnitsDoNotNeedLXD(t *testing.T) {
	f := newInstallFixture(t)
	i := f.installer(installOptions{checkoutRef: "0.30.0"})
	if err := i.installBootUnits(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, call := range f.runner.Calls() {
		if strings.HasPrefix(call, "lxc") || strings.HasPrefix(call, "snap") {
			t.Fatalf("boot units needed LXD: %v", f.runner.Calls())
		}
	}
}

func TestInstallRefreshesAndUpgradesBasePackagesOnAConvergedHost(t *testing.T) {
	f := newInstallFixture(t)
	if err := f.installer(installOptions{checkoutRef: "0.30.0"}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	calls := f.runner.Calls()
	refresh := indexOf(calls, "/usr/bin/apt-get -o APT::Update::Error-Mode=any update -qq")
	install := indexOf(calls, "/usr/bin/apt-get install -y -qq "+strings.Join(basePackages, " "))
	if refresh < 0 || install < refresh {
		t.Fatalf("base packages were not installed after the refresh on a converged host:\n%s", strings.Join(calls, "\n"))
	}
}

func TestInstallContinuesWhenSwapCannotBeEnabled(t *testing.T) {
	f := newInstallFixture(t)
	writeFile(t, filepath.Join(f.root, "proc", "meminfo"), "MemTotal:  1048576 kB\nSwapTotal: 0 kB\n", 0o644)
	f.runner.On("mkswap")
	f.runner.On("swapon /").Fail(255, "swapon: /swapfile: swapon failed: Operation not permitted")
	i := f.installer(installOptions{checkoutRef: "0.30.0"})
	i.swap.Disk = func(string) (int, int, error) { return 40960, 51200, nil }
	f.runner.On("fallocate").Do(func(c host.Command) (string, error) {
		return "", os.WriteFile(c.Args[len(c.Args)-1], nil, 0o644)
	})
	if err := i.Run(context.Background()); err != nil {
		t.Fatalf("a refused swapon aborted the install: %v\n%s", err, i.console.Err)
	}
	if !strings.Contains(text(i.console.Out)+text(i.console.Err), "Swap provisioning failed; continuing without it") {
		t.Fatal("the swap failure was not reported as a warning")
	}
}

func TestInstallOpensAnActiveUFWForTheBridge(t *testing.T) {
	f := newInstallFixture(t)
	f.runner.Have("ufw")
	f.runner.On("ufw status").Return("Status: active\n")
	f.runner.On("ufw allow").Return("Skipping adding existing rule\n")
	f.runner.On("ufw route allow")
	if err := f.installer(installOptions{checkoutRef: "0.30.0"}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, rule := range []string{
		"ufw allow 80/tcp", "ufw allow 443/tcp",
		"ufw allow in on lxdbr0", "ufw route allow in on lxdbr0", "ufw route allow out on lxdbr0",
	} {
		if !f.runner.Ran(rule) {
			t.Errorf("%q did not run: %v", rule, f.runner.Calls())
		}
	}
}

func TestInstallLeavesAnInactiveUFWAlone(t *testing.T) {
	f := newInstallFixture(t)
	f.runner.Have("ufw")
	f.runner.On("ufw status").Return("Status: inactive\n")
	if err := f.installer(installOptions{checkoutRef: "0.30.0"}).Run(context.Background()); err != nil {
		t.Fatal(err)
	}
	if f.runner.Ran("ufw allow") || f.runner.Ran("ufw route") {
		t.Fatalf("changed an inactive UFW: %v", f.runner.Calls())
	}
}

func TestInstallRebuildsTheBaseImageOnlyWhenItsRecipeChanged(t *testing.T) {
	for _, tc := range []struct {
		name, label string
		missing     bool
		want        bool
	}{
		{"current", containerimage.Fingerprint() + "\n", false, false},
		{"changed", "older\n", false, true},
		{"built before fingerprints", "\n", false, true},
		{"not published", "", true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newInstallFixture(t)
			label := f.runner.On("lxc image get-property " + baseImageAlias + " recipe")
			if tc.missing {
				label.Fail(1, "Image not found")
			} else {
				label.Return(tc.label)
			}
			if err := f.installer(installOptions{rebuildBaseImage: true}).ensureBaseImage(context.Background()); err != nil {
				t.Fatal(err)
			}
			if got := f.runner.Ran("go run ./cmd/build-base-image -overwrite"); got != tc.want {
				t.Fatalf("rebuilt = %v, want %v: %v", got, tc.want, f.runner.Calls())
			}
		})
	}
}
