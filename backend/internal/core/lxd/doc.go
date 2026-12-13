// Package lxd drives the local LXD daemon through the lxc command-line client.
//
// It holds the mechanics every feature that touches containers shares: running
// lxc and capturing its output, publishing files into a container behind a hash
// marker, and parsing the socket listings containers report. It is policy-free:
// what to run in which container belongs to the features.
package lxd
