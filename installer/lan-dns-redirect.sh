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
    start|hook)
        case "${table:-}" in nat|mangle|filter) ;; *) exit 0 ;; esac
        case "${type:-}" in iptables|ip6tables) tools="$type" ;; *) exit 0 ;; esac
        ;;
    prepare)
        [ "${table:-}" = mangle ] || exit 0
        case "${type:-}" in iptables|ip6tables) tools="$type" ;; *) exit 0 ;; esac
        ;;
    repair)
        # Periodic recovery can only restore mangle in one explicit family.
        case "${type:-}" in iptables|ip6tables) tools="$type" ;; *) exit 2 ;; esac
        ;;
    apply|check|remove|undo-udp) tools="iptables ip6tables" ;;
    *) exit 2 ;;
esac

# NDM serializes its hooks, but the panel can request repair concurrently.
# Serialize the whole check/commit, including both families for manual apply.
# /var/run belongs to the firmware and is cleared on boot. Creating the file
# takes the lock; the PID inside is only a hint. /var/run lives in the router's
# memory, and with no space left there the file is still created, but empty.
lock_file=/var/run/xkp-lan-dns.lock
tries=0
until (umask 077; set -C; : > "$lock_file") 2>/dev/null; do
    tries=$((tries + 1))
    [ "$tries" -lt 40 ] || exit 1
    # Only the serialized early NDM callback may reclaim a lock after
    # SIGKILL. Manual operations and the periodic worker only wait.
    if [ "$action" = prepare ] && [ "$tries" = 2 ] && [ -f "$lock_file" ] && [ ! -L "$lock_file" ]; then
        owner=$(cat "$lock_file" 2>/dev/null) || owner=
        case "$owner" in
            ''|*[!0-9]*) ;;
            *) [ -d "/proc/$owner" ] || rm -f "$lock_file" ;;
        esac
    fi
    # An empty lock has no owner to ask. No run takes a minute, so an older
    # one was left behind.
    if [ "$tries" = 20 ] && [ -f "$lock_file" ] && [ ! -L "$lock_file" ] && [ ! -s "$lock_file" ] &&
        [ -n "$(find "$lock_file" -mmin +1 2>/dev/null)" ]; then
        rm -f "$lock_file"
    fi
    # Entware's sleep may accept integers only.
    if command -v usleep >/dev/null 2>&1; then usleep 50000; else sleep 0.05; fi
done
trap 'rm -f "$lock_file"' EXIT
trap 'exit 1' HUP INT TERM
printf '%s\n' "$$" 2>/dev/null > "$lock_file" || :

owned_rule() {
    family_tool=$1
    tab=$2
    chain=$3
    shift 3
    case "$action" in
        remove|undo-udp)
            while "$family_tool" -w -t "$tab" -C "$chain" "$@" 2>/dev/null; do
                "$family_tool" -w -t "$tab" -D "$chain" "$@"
            done ;;
        check|repair|prepare) "$family_tool" -w -t "$tab" -C "$chain" "$@" ;;
        *)
            "$family_tool" -w -t "$tab" -C "$chain" "$@" 2>/dev/null ||
                "$family_tool" -w -t "$tab" -I "$chain" 1 "$@" ;;
    esac
}

# External UDP resolvers would otherwise hit the transparent proxy in mangle
# before the DNS redirect in nat. Cover the forwarding path first. If the
# redirect disappears, the packet must never continue out through the WAN.
udp_rule() {
    operation=$1 tool=$2 scope=$3
    set -- -i "$iface" -p udp --dport 53 -m connmark --mark "$mark" \
        -m set ! --match-set xkeen_deny_mac src -m pkttype --pkt-type unicast \
        -m comment --comment xkp-dns-udp-v1
    case "$scope" in
        link) set -- "$@" -s fe80::/10 ;;
        ula) set -- "$@" -s fc00::/7 ;;
        v4) ;;
        *) exit 2 ;;
    esac
    case "$operation" in
        remove)
            owned_rule "$tool" mangle PREROUTING "$@" -m mark --mark "$mark" -j RETURN
            owned_rule "$tool" mangle xkeen "$@" -m mark --mark "$mark" -j RETURN
            owned_rule "$tool" filter FORWARD "$@" -j DROP ;;
        legacy)
            # Migrate only the exact rule owned by the older hook.
            if "$tool" -w -t mangle -C xkeen "$@" -m mark --mark "$mark" -j RETURN 2>/dev/null; then
                "$tool" -w -t mangle -D xkeen "$@" -m mark --mark "$mark" -j RETURN
            fi ;;
        plan|check)
            if [ "$table_name" = mangle ]; then
                set -- "$@" -m mark --mark "$mark" -j RETURN
            else
                set -- "$@" -j DROP
            fi
            if [ "$operation" = check ]; then
                "$tool" -w -t "$table_name" -C "$chain_name" "$@"
                return
            fi
            # All words come from literals and the validated bridge and mark.
            if "$tool" -w -t "$table_name" -C "$chain_name" "$@" 2>/dev/null; then
                present=$((present + 1))
                deletes="$deletes
-D $chain_name $*"
            fi
            inserts="$inserts
-I $chain_name $position $*" ;;
    esac
}

# Keep the initial destination-only DROP rules (including the API guard) at
# the head. Ignore our old DNS rules while counting those drops, but never
# step over an ACCEPT, jump or any other rule. Only count a tag here; exact
# membership is checked independently with -C before changing anything.
forward_layout() {
    snapshot=$("$1" -w -t filter -S FORWARD) || return 1
    printf '%s\n' "$snapshot" | awk '
        $1 == "-A" && $2 == "FORWARD" {
            if ($0 ~ / --comment "?xkp-dns-udp-v1"? / && $0 ~ / -j DROP$/) {
                dns++
                if (other) misplaced = 1
            } else if (!other && NF == 6 && $3 == "-d" && $5 == "-j" && $6 == "DROP") {
                leading++
                if (dns) misplaced = 1
            } else other = 1
        }
        END { print leading + 1, dns + 0, misplaced + 0 }
    '
}

# XKeen recreates its own chain on a schedule, independently of NDM.
# Return to NAT immediately before the trailing XKeen jumps. No firmware
# rule may be skipped, and RETURN must retain the built-in ACCEPT policy.
# The rule of the closed policy is the panel's own and stands before or after
# the jumps, as the firmware happens to call the hooks. It clears the mark of
# packets for the router itself, so the DNS rules must precede it too.
prerouting_layout() {
    snapshot=$("$1" -w -t mangle -S PREROUTING) || return 1
    printf '%s\n' "$snapshot" | awk -v early="$action" -v family="$1" -v locked="-A PREROUTING -m mark --mark $mark -j XKP_LOCKED_DIRECT" '
        BEGIN {
            if (early == "prepare") {
                # Recognize only a complete firmware rebuild before proxy.sh.
                if (family == "iptables") {
                    expected[1] = "-d 224.0.0.0/4 -j _NDM_PREROUTING_MC"
                    expected[2] = "-j _NDM_IPSEC_PREROUTING"
                    expected[3] = "-j _NDM_VPN_PREROUTING"
                    expected[4] = "-j _NDM_PREROUTING_TTL"
                    expected[5] = "-j _NDM_HOTSPOT_PREROUTING_MANGL"
                    expected[6] = "-m mark --mark 0x0 -j _NDM_DNSRT_PREROUTING_MANGLE"
                    total = 6
                } else {
                    expected[1] = "-j _NDM_HOTSPOT_PRERT"
                    expected[2] = "-m mark --mark 0x0 -j _NDM_DNSRT_PRERT"
                    total = 2
                }
            }
        }
        $0 == "-P PREROUTING ACCEPT" { policy = 1 }
        $0 == locked { closed++; next }
        $1 == "-A" && $2 == "PREROUTING" {
            if ($0 ~ / --comment "?xkp-dns-udp-v1"? / && $0 ~ / -j RETURN$/) {
                dns++
                if (jumps || closed) misplaced = 1
            } else if ($(NF-1) == "-j" && $NF == "xkeen") {
                jumps++
            } else {
                if (jumps || closed) unsafe = 1
                if (dns) misplaced = 1
                leading++
                if (total && $0 != "-A PREROUTING " expected[leading]) unsafe = 1
            }
        }
        END {
            if (total) {
                if (!policy || jumps || closed || unsafe || leading != total || misplaced) {
                    print "skip"
                    exit
                }
            } else if (!policy || !jumps || unsafe) exit 1
            print leading + 1, dns + 0, misplaced + 0
        }
    '
}

ensure_dns_rules() {
    table_name=$2 chain_name=$3 layout_function=$4
    layout=$("$layout_function" "$1")
    [ "$layout" != skip ] || return 0
    position=${layout%% *}
    tool=$1 present=0 wanted=0 deletes= inserts=
    for scope in $scopes; do
        wanted=$((wanted + 1))
        udp_rule plan "$tool" "$scope"
    done
    # A foreign configuration, duplicate or contended -C must not cause
    # deletion by index or insertion of another copy.
    case "$layout" in "$position $present "*) ;; *) return 1 ;; esac
    [ "$layout" != "$position $wanted 0" ] || return 0
    case "$action:$table_name" in check:*|repair:filter|prepare:filter) return 1 ;; esac
    # Move only the exact tagged rules in a single table transaction.
    printf '*%s%s%s\nCOMMIT\n' "$table_name" "$deletes" "$inserts" | "$tool-restore" --noflush
    [ "$("$layout_function" "$tool")" = "$position $wanted 0" ] || return 1
    for scope in $scopes; do
        udp_rule check "$tool" "$scope"
    done
}

# Match the mark of the connection, not of the packet: the closed policy clears
# the packet mark on the way to the router's own address, and a question asked
# there over TCP would pass by the redirect.
redirect_dns() {
    tool=$1
    protocol=$2
    scope=$3
    set -- -i "$iface" -p "$protocol" --dport 53 -m "${4:-connmark}" --mark "$mark" \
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

# Rules of the previous version match the packet mark. They redirect to the
# same place, so they are removed only after the new ones are in place.
drop_packet_mark_rules() {
    kept=$action action=remove
    for old in $scopes; do
        redirect_dns "$1" udp "$old" mark
        redirect_dns "$1" tcp "$old" mark
    done
    action=$kept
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
            remove|undo-udp) udp_rule remove "$family" "$scope" ;;
        esac
        [ "$action" != undo-udp ] || continue
        redirect_dns "$family" udp "$scope"
        redirect_dns "$family" tcp "$scope"
    done
    case "$action" in
        remove) drop_packet_mark_rules "$family"; continue ;;
        undo-udp) continue ;;
    esac
    ensure_dns_rules "$family" filter FORWARD forward_layout
    ensure_dns_rules "$family" mangle PREROUTING prerouting_layout
    if [ "$action" = apply ]; then
        for scope in $scopes; do udp_rule legacy "$family" "$scope"; done
        drop_packet_mark_rules "$family"
    fi
done
