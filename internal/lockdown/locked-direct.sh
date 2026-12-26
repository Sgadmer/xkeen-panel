#!/bin/sh
# XKeen Panel: the closed policy XKP-Locked (installed by the panel as
# /opt/etc/ndm/netfilter.d/zz-xkp-locked-direct.sh).
#
# Devices in the closed policy have no permitted exit: the firmware blackholes
# their traffic unless XKeen intercepts it. Only IPv4 ping and local/private
# destinations keep using the main routing table, exactly as they did before
# the closed policy; IPv6 to the internet stays closed, ping included. TCP and UDP to the internet never pass through here.
# If this hook is missing (boot before /opt), those also stay blocked.
set -u
# ndm runs hooks with its own PATH; Entware's iptables lives in /opt/sbin.
PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH
mark=@MARK@
case "$mark" in 0x*) ;; *) exit 2 ;; esac
case "${mark#0x}" in ''|*[!0-9a-fA-F]*|?????????*) exit 2 ;; esac
chain=XKP_LOCKED_DIRECT
# Only truly local ranges. No 6to4, Teredo or NAT64: those reach the internet.
v4="0.0.0.0/8 10.0.0.0/8 100.64.0.0/10 127.0.0.0/8 169.254.0.0/16 172.16.0.0/12 192.168.0.0/16 224.0.0.0/4 255.255.255.255/32"
v6="::1/128 fc00::/7 fe80::/10 ff00::/8"

apply_family() {
    tool=$1
    if [ "$tool" = ip6tables ]; then nets=$v6; else nets=$v4; fi
    command -v "$tool" >/dev/null 2>&1 || return 0
    "$tool" -w -t mangle -S >/dev/null 2>&1 || return 0
    "$tool" -w -t mangle -N "$chain" 2>/dev/null || "$tool" -w -t mangle -F "$chain" || return 1
    # IPv4 ping keeps the main table, as before the closed policy. IPv6 is
    # never let out to the internet (plan 1.8): ICMPv6 keeps only the local
    # ranges below, which carry neighbour discovery and router adverts.
    if [ "$tool" = iptables ]; then
        "$tool" -w -t mangle -A "$chain" -p icmp -j MARK --set-xmark 0x0/0xffffffff || return 1
    fi
    for net in $nets; do
        "$tool" -w -t mangle -A "$chain" -d "$net" -j MARK --set-xmark 0x0/0xffffffff || return 1
    done
    "$tool" -w -t mangle -C PREROUTING -m mark --mark "$mark" -j "$chain" 2>/dev/null ||
        "$tool" -w -t mangle -A PREROUTING -m mark --mark "$mark" -j "$chain"
}

remove_family() {
    tool=$1
    command -v "$tool" >/dev/null 2>&1 || return 0
    "$tool" -w -t mangle -S >/dev/null 2>&1 || return 0
    while "$tool" -w -t mangle -D PREROUTING -m mark --mark "$mark" -j "$chain" 2>/dev/null; do :; done
    "$tool" -w -t mangle -F "$chain" 2>/dev/null || true
    "$tool" -w -t mangle -X "$chain" 2>/dev/null || true
}

check_family() {
    tool=$1
    command -v "$tool" >/dev/null 2>&1 || return 0
    "$tool" -w -t mangle -S >/dev/null 2>&1 || return 0
    "$tool" -w -t mangle -C PREROUTING -m mark --mark "$mark" -j "$chain" 2>/dev/null
}

case "${1:-hook}" in
    hook|start)
        # Called by ndm on every netfilter rewrite, once per table and family.
        [ "${table:-}" = mangle ] || exit 0
        case "${type:-}" in iptables|ip6tables) apply_family "$type" ;; *) exit 0 ;; esac
        ;;
    apply) apply_family iptables && apply_family ip6tables ;;
    remove) remove_family iptables; remove_family ip6tables ;;
    check) check_family iptables && check_family ip6tables ;;
    *) exit 2 ;;
esac
