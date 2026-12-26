#!/bin/sh
# XKeen Panel: «Блокировать IPv6 — для всех устройств» (installed by the panel
# as /opt/etc/ndm/netfilter.d/zz-xkp-ipv6-block.sh only in that mode).
#
# Refuses forwarded IPv6 to anything but local addresses, for every device.
# Devices behind the VPN are refused in the core already; this adds the
# devices outside every policy. Local IPv6 (loopback, fc00::/7, fe80::/10,
# multicast) keeps working. The router's own traffic is not touched.
set -u
PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH
chain=XKP_IPV6_BLOCK
local6="::1/128 fc00::/7 fe80::/10 ff00::/8"
tool=ip6tables

available() {
    command -v "$tool" >/dev/null 2>&1 && "$tool" -w -t filter -S >/dev/null 2>&1
}

# The Anthropic filter must stay the first rules of FORWARD (its own check
# requires that). The jump goes right below its leading destination drops.
position() {
    "$tool" -w -t filter -S FORWARD | awk '
        /^-A FORWARD / {
            if (!stop && $0 ~ /^-A FORWARD -d [0-9A-Fa-f:.]+\/[0-9]+ -j DROP$/) n++
            else stop = 1
        }
        END { print n + 1 }'
}

fill() {
    for net in $local6; do
        "$tool" -w -t filter -A "$1" -d "$net" -j RETURN || return 1
    done
    # A refusal lets apps fall back to IPv4 at once; plain drop if the
    # firmware has no REJECT target.
    "$tool" -w -t filter -A "$1" -j REJECT --reject-with icmp6-adm-prohibited 2>/dev/null ||
        "$tool" -w -t filter -A "$1" -j DROP
}

# A rebuilt chain is filled completely before anything jumps to it, so the
# refusal never has a gap, even when ndm calls the hook again.
apply_rules() {
    available || return 0
    if check_rules; then return 0; fi
    next="${chain}_N"
    remove_chain "$next"
    "$tool" -w -t filter -N "$next" || return 1
    fill "$next" || { remove_chain "$next"; return 1; }
    "$tool" -w -t filter -I FORWARD "$(position)" -j "$next" || { remove_chain "$next"; return 1; }
    remove_chain "$chain"
    "$tool" -w -t filter -E "$next" "$chain"
}

remove_chain() {
    while "$tool" -w -t filter -D FORWARD -j "$1" 2>/dev/null; do :; done
    "$tool" -w -t filter -F "$1" 2>/dev/null || true
    "$tool" -w -t filter -X "$1" 2>/dev/null || true
}

remove_rules() {
    available || return 0
    remove_chain "${chain}_N"
    remove_chain "$chain"
}

# Ready: exactly one jump, below the Anthropic filter's head, into a chain
# that returns only local ranges and refuses the rest.
check_rules() {
    available || return 1
    [ "$("$tool" -w -t filter -S FORWARD | grep -c -- "-j $chain\$")" = 1 ] || return 1
    "$tool" -w -t filter -S FORWARD | awk -v want="-A FORWARD -j $chain" -v pos="$(position)" '
        /^-A FORWARD / { i++; if ($0 == want) found = i }
        END { exit !(found == pos) }' || return 1
    body=$("$tool" -w -t filter -S "$chain" 2>/dev/null | grep -- "^-A $chain ") || return 1
    expected=""
    for net in $local6; do expected="$expected-A $chain -d $net -j RETURN
"; done
    [ "$(printf '%s\n' "$body" | sed '$d')
" = "$expected" ] || return 1
    printf '%s\n' "$body" | tail -n 1 | grep -qE -- "^-A $chain -j (REJECT --reject-with icmp6-adm-prohibited|DROP)\$"
}

case "${1:-hook}" in
    hook)
        # Called by ndm on every netfilter rewrite, once per table and family.
        [ "${table:-}" = filter ] || exit 0
        [ "${type:-}" = ip6tables ] || exit 0
        apply_rules
        ;;
    apply) apply_rules ;;
    remove) remove_rules ;;
    check) check_rules ;;
    *) exit 2 ;;
esac
