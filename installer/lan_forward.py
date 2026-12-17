"""Optional, narrowly scoped safety net for managed XKeen 2.1 Hybrid LANs.

No policy in this module can ACCEPT traffic or alter the router's own sockets.
Install only on a reviewed interface with the existing LAN DNS protection.
"""
import ipaddress
import os
import re
import subprocess
import sys
from pathlib import Path

CHAIN = 'XKP_UDP21'
TAG = 'xkp-forward-v1'
DNS = Path('/opt/etc/ndm/netfilter.d/zz-xkp-lan-dns.sh')
ENV = {'PATH': '/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin'}


def require(ok):
    if not ok:
        raise ValueError('unsupported firewall layout')


def policy(raw):
    bridge = re.findall(r'^iface=\$\{2:-(br[0-9]{1,3})\}$', raw, re.M)
    mark = re.findall(r'^mark=\$\{3:-(0x[1-9a-fA-F][a-fA-F0-9]{0,7})\}$', raw, re.M)
    require(len(bridge) == len(mark) == 1)
    return bridge[0], mark[0]


def local_bypasses(tool, lines, mark):
    # Do not infer exclusions from subscriber addresses. Accept only the
    # installed all-port policy with a complete Hybrid chain. Reuse live sets.
    family = 4 if tool == 'iptables' else 6
    suffix = '' if family == 4 else '6'
    comment = ' -m comment --comment xkeen_rule'
    jumps = [x for x in lines if x.startswith('-A PREROUTING ') and x.endswith(' -j xkeen')]
    require(jumps == [
        '-A PREROUTING -p udp -m conntrack ! --ctstate INVALID -m dscp --dscp 0x3f' + comment + ' -j xkeen',
        '-A PREROUTING -m connmark --mark ' + mark + ' -m conntrack ! --ctstate INVALID' + comment + ' -j xkeen'])
    rules = [x[9:] for x in lines if x.startswith('-A xkeen ')]
    returns = ['-m dscp --dscp 0x3e',
               f'-m set --match-set geo_exclude{suffix} dst -m set ! --match-set geo_override{suffix} dst',
               f'-m set --match-set user_exclude{suffix} src',
               f'-m set --match-set user_exclude{suffix} dst',
               f'-m set --match-set ext_exclude{suffix} dst',
               '-m conntrack --ctstate INVALID', '-m conntrack --ctstate DNAT']
    for name in returns:
        require(rules and rules.pop(0) == name + comment + ' -j RETURN')
    require(rules and rules.pop(0) == '-p udp -m conntrack --ctstate RELATED,ESTABLISHED' +
            comment + ' -j CONNMARK --restore-mark --nfmask 0xffffffff --ctmask 0xffffffff')
    ranges = []
    while rules and rules[0].startswith('-d '):
        row = rules.pop(0)
        network = ipaddress.ip_network(row.split()[1])
        require(network.version == family and network.prefixlen > 0 and
                row == f'-d {network}' + comment + ' -j RETURN')
        ranges.append(str(network))
    needed = {'10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '224.0.0.0/4'} if family == 4 else {'fe80::/10', 'ff00::/8'}
    require(needed.issubset(ranges) and len(ranges) <= 128)
    require(len(rules) == 3 and rules[0].startswith('-p udp -m socket --transparent' + comment + ' -j MARK ') and
            rules[1].startswith('-p udp -m mark ! --mark 0x0' + comment + ' -j CONNMARK --save-mark ') and
            rules[2].startswith('-p udp' + comment + ' -j TPROXY --on-port '))
    return returns + ['-d ' + x for x in ranges]


def layout(lines, bridge, mark, family):
    forward = [r[11:] for r in lines if r.startswith('-A FORWARD ')]
    installed = [r for r in forward if TAG in r or CHAIN in r]
    jump = (f'-i {bridge} -p udp -m connmark --mark {mark} -m set ! --match-set xkeen_deny_mac src'
            f' -m pkttype --pkt-type unicast -m comment --comment {TAG} -j {CHAIN}')
    require(installed in ([], [jump]))
    index = 0
    for row in forward:
        if not re.fullmatch(r'-d [a-fA-F0-9:./]+ -j DROP', row):
            break
        index += 1
    first = index
    for row in forward[first:]:
        if ' --comment xkp-dns-udp-v1 ' not in row or not row.endswith(' -j DROP'):
            break
        require(f'-i {bridge} ' in row and f'--mark {mark} ' in row)
        index += 1
    require(index - first == (1 if family == 4 else 2))
    require(any('ESTABLISHED' in r for r in forward[index:]))
    return index + 1, jump, bool(installed), bool(installed and forward[index] == jump)


def plan(tool, mangle, filters, bridge, mark, action):
    family = 4 if tool == 'iptables' else 6
    old = [r for r in filters if r.startswith('-A ' + CHAIN + ' ')]
    exists = '-N ' + CHAIN in filters
    if action == 'remove' and not exists and not any(TAG in r for r in filters):
        return ''
    pos, jump, linked, placed = layout(filters, bridge, mark, family)
    require(exists == linked and (not exists or (old and all(' --comment ' + TAG + ' ' in r for r in old))))
    require(not any(r.endswith(' -j ' + CHAIN) and not r.startswith('-A FORWARD ') for r in filters))
    body = []
    if action != 'remove':
        paths = local_bypasses(tool, mangle, mark)
        body = [f'-A {CHAIN} {path} -m comment --comment {TAG} -j RETURN' for path in paths]
        # The last RETURN of count mode deliberately has no blocking effect.
        end = 'RETURN' if action == 'count' else 'DROP'
        body.append(f'-A {CHAIN} -m comment --comment {TAG} -j {end}')
        if placed and old == body:
            return ''
        require(action != 'check')
    changes = ['*filter']
    if linked:
        changes += ['-D FORWARD ' + jump, '-F ' + CHAIN]
    if action == 'remove':
        changes.append('-X ' + CHAIN)
    else:
        if not exists:
            changes.append('-N ' + CHAIN)
        changes += body + [f'-I FORWARD {pos} {jump}']
    return '\n'.join(changes + ['COMMIT', ''])


def call(args, data=None):
    return subprocess.run(args, input=data, capture_output=True, text=True, check=True,
                          timeout=4, env=ENV).stdout


def limited(mangle, mark):
    # A new per-port policy belongs to XKeen. Do not keep a broad drop
    # after the owner narrows the list of captured ports.
    return any(row.startswith('-A PREROUTING ') and ' -p udp ' in row and
               f'--mark {mark} ' in row and ' -m multiport --dports ' in row and
               ' --comment xkeen_rule ' in row and row.endswith((' -j xkeen', ' -j RETURN'))
               for row in mangle)


def sync(tool, action):
    require(tool in ('iptables', 'ip6tables') and action in ('remove', 'apply', 'check', 'count'))
    require(DNS.is_file() and not DNS.is_symlink() and DNS.stat().st_uid == 0 and not DNS.stat().st_mode & 0o022)
    bridge, mark = policy(DNS.read_text())
    def snapshot():
        m = [] if action == 'remove' else call([tool, '-w', '-t', 'mangle', '-S']).splitlines()
        f = call([tool, '-w', '-t', 'filter', '-S']).splitlines()
        if action == 'apply' and limited(m, mark):
            return plan(tool, m, f, bridge, mark, 'remove')
        return plan(tool, m, f, bridge, mark, action)
    data = snapshot()
    if data:
        require(action != 'check')
        call([tool + '-restore', '--noflush'], data)
        require(not snapshot())


def main(action, tools):
    import fcntl
    with open('/var/run/xkp-forward.lock', 'a') as lock:
        fcntl.flock(lock, fcntl.LOCK_EX)
        if action == 'apply':
            hook = DNS.with_name('zzz-xkp-forward.sh')
            require(hook.is_file() and not hook.is_symlink() and os.access(hook, os.X_OK))
        for tool in tools:
            sync(tool, action)


if __name__ == '__main__':
    try:
        main(sys.argv[1], sys.argv[2:] or ['iptables', 'ip6tables'])
    except (ValueError, IndexError, OSError, subprocess.SubprocessError):
        sys.exit(1)
