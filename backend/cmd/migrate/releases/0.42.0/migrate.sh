#!/bin/sh
set -eu
cd /workspace

regular() { [ ! -L "$1" ] && [ -f "$1" ]; }
exists() { [ -e "$1" ] || [ -L "$1" ]; }

# Both publishers used .skill.sha256. Match the marker against the historical
# core assets for this path, then verify the bytes before retiring either file.
retire() {
    file=$1 marker=$2
    shift 2
    regular "$marker" || return 0
    expected=$(cat -- "$marker")
    [ "${#expected}" = 64 ] || return 0
    case " $* " in
        *" $expected "*) ;;
        *) return 0 ;;
    esac
    staged=$file.remote-retire-0.42.0
    if ! exists "$staged" && exists "$file"; then
        regular "$file" || return 0
        actual=$(sha256sum < "$file")
        [ "${actual%% *}" = "$expected" ] || return 0
        mv -nT -- "$file" "$staged"
    fi
    if exists "$staged"; then
        # A retry can find the staged copy. Preserve any replacement at the
        # live path, and never unlink a staged edit or symlink.
        if ! regular "$staged"; then echo "Unexpected file at $staged" >&2; return 1; fi
        actual=$(sha256sum < "$staged")
        if [ "${actual%% *}" != "$expected" ]; then
            if ! exists "$file"; then mv -nT -- "$staged" "$file"; fi
            if exists "$staged"; then echo "Conflicting file at $staged" >&2; return 1; fi
            return 0
        fi
        rm -- "$staged"
    fi
    if ! exists "$file" && regular "$marker" && [ "$(cat -- "$marker")" = "$expected" ]; then
        rm -- "$marker"
    fi
}

# These SHA-256 values cover the core wrapper's historical revisions,
# including the version-substituted scripts produced by its renderer.
if [ ! -L .agents ] && [ ! -L scripts ]; then
    retire scripts/browser.mjs .agents/.browser-mjs.sha256 \
        7120992185ef6c85e60ea801ce5bf245f4551331c0c606c1317d5240144ba0ee \
        f92303c1a60e3fa4ee0b1d330c25641a275c533a895105a0256e0d5b095ff6f9 \
        7f19904974e5076516796e27352b49ed471f5a1c03e18b86edd5126ffb2eba0d \
        7051950c44059c7429a932ba6353983ff348dd6094221429a6df824ef4091755 \
        fed378e8dbc7a3bb7c6821c4b5545379ff1a52dfc97c80433c1ca70aa5c3f485 \
        ef098e197681340be99c30eab32bf7aadb68d5286e2696ad42a27ca5e67fee4e \
        3f285a64ac7dffaf6c9e55e5ccad87d43a917cc53c79871bf5ea63df7d181a45 \
        def10321a02c12e303a80a151bc5c46a5feab22986f0d27de8bd902b9c18e01f
fi

if [ ! -L .agents ] && [ ! -L .agents/skills ] && [ ! -L .agents/skills/browser ]; then
    retire .agents/skills/browser/SKILL.md .agents/skills/browser/.skill.sha256 \
        78f1ff4cf5b17df3156d6b797ae15255d92be49b2ea0e8193e4c3a44e2b44ee9 \
        f0a545871a0e1202fe87e7d84fec8400dc43bde65bae5a2fb11d432b49ff7269 \
        0ec8ce31f4df5823908bef441e51e04b74e19574ec342a36d3f06d3267faeb33 \
        33eeadf52c38e296b1c119de706a9ae615905c6fd13d5bff525e41ed46321339
fi
