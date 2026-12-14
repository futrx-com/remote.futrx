package antigravity

import "errors"

// ErrOnlyPlugins means an extension call named a kind other than a plugin,
// the only kind agy lists as JSON.
var ErrOnlyPlugins = errors.New("antigravity manages only plugins")

// ErrPluginNotInstalled means `agy plugin install` reported success but no
// matching plugin appeared in the list.
var ErrPluginNotInstalled = errors.New("antigravity installed no matching plugin")

// ErrNotAntigravityLogin means a saved account's login is not agy's login
// file with Google tokens.
var ErrNotAntigravityLogin = errors.New("not an Antigravity login")

// ErrNoMachine means a call needed agy but the platform gave the adapter
// nowhere to run it.
var ErrNoMachine = errors.New("nowhere to run agy")
