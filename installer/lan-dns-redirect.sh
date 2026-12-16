#!/bin/sh
# Optional local hook for Keenetic NDM. Install only with a tested LAN DNS
# listener, interface and mark. Do not alter the system resolver or OUTPUT.
set -eu
PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin
export PATH
action=${1:-hook}
iface=${2:-@BRIDGE@}
mark=${3:-@MARK@}
case "$iface" in br[0-9]|br[0-9][0-9]|br[0-9][0-9][0-9]) ;; *) exit 2 ;; esac
case "$mark" in 0x[1-9a-fA-F]*) ;; *) exit 2 ;; esac
case "${mark#0x}" in *[!0-9a-fA-F]*|?????????*) exit 2 ;; esac
case "$action" in
    hook)
        case "${table:-}" in nat|mangle|filter) ;; *) exit 0 ;; esac
        case "${type:-}" in iptables|ip6tables) tools="$type" ;; *) exit 0 ;; esac
        ;;
    apply|check|remove|undo-udp) tools="iptables ip6tables" ;;
    *) exit 2 ;;
esac

owned_rule() {
    family_tool=$1
    tab=$2
    chain=$3
    shift 3
    case "$action" in
        remove|undo-udp)
            while "$family_tool" -t "$tab" -C "$chain" "$@" 2>/dev/null; do
                "$family_tool" -t "$tab" -D "$chain" "$@"
            done ;;
        check) "$family_tool" -t "$tab" -C "$chain" "$@" ;;
        *)
            "$family_tool" -t "$tab" -C "$chain" "$@" 2>/dev/null ||
                "$family_tool" -t "$tab" -I "$chain" 1 "$@" ;;
    esac
}

# External UDP resolvers would otherwise hit the transparent proxy in mangle
# before the DNS redirect in nat. Cover the forwarding path first. If the
# redirect disappears, the packet must never continue out through the WAN.
protect_udp() {
    tool=$1
    scope=$2
    set -- -i "$iface" -p udp --dport 53 -m connmark --mark "$mark" \
        -m set ! --match-set xkeen_deny_mac src -m pkttype --pkt-type unicast \
        -m comment --comment xkp-dns-udp-v1
    case "$scope" in
        link) set -- "$@" -s fe80::/10 ;;
        ula) set -- "$@" -s fc00::/7 ;;
        v4) ;;
        *) exit 2 ;;
    esac
    case "$action" in
        remove|undo-udp)
            owned_rule "$tool" mangle xkeen "$@" -m mark --mark "$mark" -j RETURN
            owned_rule "$tool" filter FORWARD "$@" -j DROP ;;
        *)
            owned_rule "$tool" filter FORWARD "$@" -j DROP
            owned_rule "$tool" mangle xkeen "$@" -m mark --mark "$mark" -j RETURN ;;
    esac
}

redirect_dns() {
    tool=$1
    protocol=$2
    scope=$3
    set -- -i "$iface" -p "$protocol" --dport 53 -m mark --mark "$mark" \
        -m set ! --match-set xkeen_deny_mac src -m pkttype --pkt-type unicast \
        -m comment --comment xkp-lan-dns-v1
    case "$scope" in
        # REDIRECT can pick the bridge's ULA for a link-local datagram.
        # Its reply would then have a different source than the client expects.
        link) set -- "$@" -s fe80::/10 -j DNAT --to-destination "[$link]:11553" ;;
        ula) set -- "$@" -s fc00::/7 -j REDIRECT --to-ports 11553 ;;
        v4) set -- "$@" -j REDIRECT --to-ports 11553 ;;
        *) exit 2 ;;
    esac
    owned_rule "$tool" nat PREROUTING "$@"
}

if [ "$tools" != iptables ] && [ "$action" != undo-udp ]; then
    link=$(ip -o -6 addr show dev "$iface" scope link | awk '/inet6 / && !/tentative|dadfailed/ { split($4,a,"/"); print a[1]; exit }')
    case "$link" in fe80:*) ;; *) exit 3 ;; esac
    case "$link" in *[!0-9a-fA-F:]*) exit 3 ;; esac
fi
for family in $tools; do
    case "$family" in
        ip6tables) scopes="link ula" ;;
        iptables) scopes=v4 ;;
    esac
    for scope in $scopes; do
        case "$action" in
            remove|undo-udp) protect_udp "$family" "$scope" ;;
        esac
        [ "$action" != undo-udp ] || continue
        redirect_dns "$family" udp "$scope"
        redirect_dns "$family" tcp "$scope"
        [ "$action" = remove ] || protect_udp "$family" "$scope"
    done
done
