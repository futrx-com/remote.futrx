package main

import "time"

// The defaults match infra/config/defaults.sh, which the shell entry points
// still source.
const (
	// defaultInstallDir is the installed checkout.
	defaultInstallDir = "/opt/remote.futrx"
	// defaultServiceName is the backend's systemd unit.
	defaultServiceName = "remote.futrx.service"
	// defaultServicePort is the backend's loopback port.
	defaultServicePort = "7682"
	// baseImageAlias is the LXD image every project container launches from.
	baseImageAlias = "futrx-remote-dev-base"

	// legacyServiceName is the unit installed before the rename.
	legacyServiceName = "remote.futrx.dev.service"
	// systemdUnitDir holds the units the installer writes.
	systemdUnitDir = "/etc/systemd/system"
	// hostCLIProfilePath puts the managed host agent CLIs on login shells' PATH.
	hostCLIProfilePath = "/etc/profile.d/remote-futrx-host-clis.sh"
	// launcherPath is the `remote` command for shells on the host.
	launcherPath = "/usr/local/bin/remote"
	// resolvedDropInPath forwards *.lxd lookups to the LXD bridge.
	resolvedDropInPath = "/etc/systemd/resolved.conf.d/lxd.conf"
	// legacyIPv4HealScript is the shell sweep earlier installers wrote; the
	// timer now runs remote-infra heal-container-ipv4 instead.
	legacyIPv4HealScript = "/usr/local/sbin/lxc-ipv4-heal"
	// infraBinary is the built infra command, relative to the checkout. The
	// boot-time and timer units run it.
	infraBinary = "backend/remote-infra"

	// healthTimeout is the base backend startup deadline; registered projects
	// extend it.
	healthTimeout = 30 * time.Second
	// idmapBase is the host UID/GID project containers' root maps to.
	idmapBase = 1000000
	// idmapSize is the number of IDs each project container maps.
	idmapSize = 65536
)
