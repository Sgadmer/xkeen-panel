#!/bin/sh
# Optional local deployment. Run after XKeen and LAN DNS on filter rebuilds.
set -eu
case "${1:-hook}" in hook|start) ;; *) exit 0 ;; esac
case "${type:-}" in iptables|ip6tables) ;; *) exit 0 ;; esac
case "${table:-}" in
    mangle)
        # Only an approximate timestamp. /var/run is volatile.
        if [ "$type" = iptables ]; then
            touch /var/run/xkp-mangle-reload
        fi ;;
    filter)
        exec /opt/bin/python3 -IB /opt/sbin/xkp-lan-forward.py apply "$type" ;;
esac
