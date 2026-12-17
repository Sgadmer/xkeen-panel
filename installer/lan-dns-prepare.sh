#!/bin/sh
# Install as 98-xkp-lan-dns.sh, before proxy.sh. The late hook also works
# on its own, including on firmware with a different PREROUTING layout.
set -eu
case "${1:-hook}" in start|hook) ;; *) exit 0 ;; esac
[ "${table:-}" = mangle ] || exit 0
case "${type:-}" in iptables|ip6tables) ;; *) exit 0 ;; esac
hook=/opt/etc/ndm/netfilter.d/zz-xkp-lan-dns.sh
[ -f "$hook" ] && [ -x "$hook" ] && [ ! -L "$hook" ] || exit 0
exec /opt/bin/sh "$hook" prepare
