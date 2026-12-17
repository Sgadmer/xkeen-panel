"""Exercise the opt-in NDM hook without executing host networking tools."""
import os
from pathlib import Path
import shlex
import shutil
import subprocess
import sys
import tempfile
import unittest


INSTALLER = Path(__file__).resolve().parents[1]
FAMILIES = ('iptables', 'ip6tables')
MANGLE = """-P PREROUTING ACCEPT
-A PREROUTING -j ndm_policy
-A PREROUTING -i br1 -j CONNMARK --restore-mark
-A PREROUTING -p tcp -j xkeen
-A PREROUTING -p udp -j xkeen
-A xkeen -p udp -j TPROXY --on-port 12345
"""


def shell_path(path):
    path = Path(path).as_posix()
    if os.name == 'nt' and len(path) > 2 and path[1] == ':':
        return '/' + path[0].lower() + path[2:]
    return path


def mock_restore(family, option):
    """Apply only owned DNS entries, by chain-relative index, all or nothing."""
    assert family in FAMILIES and option == '--noflush'
    batch = sys.stdin.read().splitlines()
    assert batch[0] in ('*filter', '*mangle') and batch[-1] == 'COMMIT'
    table = batch[0][1:]
    chain, target = ('FORWARD', 'DROP') if table == 'filter' else ('PREROUTING', 'RETURN')
    path = Path(family + '.' + table)
    rules = path.read_text().splitlines()
    with open('trace', 'a') as trace:
        for line in batch[1:-1]:
            assert ' --comment xkp-dns-udp-v1 ' in line and line.endswith(' -j ' + target)
            print(family, '-t', table, line, file=trace)
            if line.startswith(f'-D {chain} '):
                rules.remove('-A' + line[2:])
            else:
                assert line.startswith(f'-I {chain} ')
                _, _, position, spec = line.split(' ', 3)
                indices = [i for i, row in enumerate(rules) if row.startswith(f'-A {chain} ')]
                indices.append(indices[-1] + 1 if indices else len(rules))
                assert 1 <= int(position) <= len(indices)
                rules.insert(indices[int(position) - 1], f'-A {chain} ' + spec)
        if os.environ.get('MOCK_FAIL') in (table, family):
            return 1
        path.write_text('\n'.join(rules) + '\n')
        print(family, table, 'COMMIT', file=trace)
    return 0


# Use the same filter state for the DNS hook and the actual check-api script.
MOCK = r"""
ip() { echo '5: br1    inet6 fe80::2/64 scope link'; }
mock() {
    echo "$*" >>trace
    file="$1.$3" tabname=$3 op=$4
    shift 4
    case "$op" in
        -S)
            [ "$MOCK_FAIL" != listing ] || return 1
            awk -v chain="${1:-}" 'chain == "" || $2 == chain' "$file" |
                sed 's/--comment xkp-dns-udp-v1/--comment "xkp-dns-udp-v1"/' ;;
        -C) grep -Fxq -- "-A $*" "$file" ;;
        -I)
            [ "$tabname" = nat ] && [ "$tabname" != "$MOCK_FAIL" ] || return 1
            chainname=$1
            shift 2
            echo "-A $chainname $*" >>"$file" ;;
        -D)
            grep -Fxv -- "-A $*" "$file" >next || [ "$?" = 1 ]
            mv next "$file" ;;
        *) exit 99 ;;
    esac
}
iptables() { mock iptables "$@"; }
ip6tables() { mock ip6tables "$@"; }
"""


class LanDnsHookTests(unittest.TestCase):
    def setUp(self):
        self.sh = shutil.which('sh')
        if not self.sh and os.name == 'nt' and shutil.which('git'):
            git_shell = Path(shutil.which('git')).parents[1] / 'usr/bin/sh.exe'
            if git_shell.is_file():
                self.sh = str(git_shell)
        if not self.sh:
            self.skipTest('no POSIX shell')
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.cwd = Path(self.tmp.name)
        self.env = dict(os.environ, MOCK_FAIL='')
        self.env['PATH'] = os.pathsep.join([str(self.cwd), str(Path(self.sh).parent), os.environ['PATH']])
        for family in FAMILIES:
            tool = self.cwd / (family + '-restore')
            command = shlex.join([shell_path(sys.executable), shell_path(__file__), 'restore', family])
            tool.write_bytes(('#!/bin/sh\nexec ' + command + ' "$@"\n').encode())
            tool.chmod(0o755)
            for table in ('filter', 'mangle', 'nat'):
                (self.cwd / (family + '.' + table)).write_text(MANGLE if table == 'mangle' else '')
        source = (INSTALLER / 'lan-dns-redirect.sh').read_text()
        self.assertIn('export PATH', source)
        self.script = source.replace('export PATH', MOCK).replace(
            'PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin', ':'
        ).replace('@BRIDGE@', 'br1').replace('@MARK@', '0x123')
        self.guard = MOCK + (INSTALLER / 'strict-guard.sh').read_text().replace('/opt/etc/', './')

    def run_hook(self, action, ok=True, **values):
        (self.cwd / 'trace').write_text('')
        args = [self.sh, '-s', '--', action]
        if action == 'repair':
            args.extend(['br1', '0x123'])
        result = subprocess.run(args, cwd=self.cwd,
                                input=self.guard if action == 'check-api' else self.script,
                                text=True, env=dict(self.env, **values), capture_output=True, timeout=20)
        self.assertEqual(result.returncode == 0, ok, result.stderr)
        return (self.cwd / 'trace').read_text().splitlines()

    def seed_filter(self, guard=True):
        for family in FAMILIES:
            ranges = ['160.79.104.0/23', '153.61.224.0/22'] if family == 'iptables' else ['2607:6bc0::/48']
            rows = [f'-A {chain} -d {cidr} -j DROP' for chain in ('FORWARD', 'OUTPUT')
                    for cidr in ranges if guard]
            rows += ['-A FORWARD -m conntrack --ctstate ESTABLISHED -j ACCEPT', '-A OUTPUT -j ACCEPT']
            (self.cwd / (family + '.filter')).write_text('\n'.join(rows) + '\n')

    def snapshot(self):
        return {p.name: p.read_text() for p in self.cwd.glob('*.*') if p.suffix in ('.filter', '.mangle', '.nat')}

    def test_scope_and_order(self):
        self.seed_filter()
        rows = [r for r in self.run_hook('apply') if ' -I ' in r]
        self.assertEqual(len(rows), 12)
        for row in rows:
            for key in ('-i br1', '--dport 53', '--mark 0x123', '! --match-set xkeen_deny_mac src'):
                self.assertIn(key, row)
            self.assertNotIn('OUTPUT', row)
        for family, index, count in [('iptables', 3, 1), ('ip6tables', 2, 2)]:
            rules = [r for r in rows if r.startswith(family + ' ')]
            for i in range(count):
                a, b = rules[i*2:i*2+2]
                self.assertIn('nat -I PREROUTING 1', a)
                self.assertIn('-p udp', a)
                self.assertIn('-p tcp', b)
                c, d = rules[2*count+i], rules[3*count+i]
                self.assertIn(f'filter -I FORWARD {index}', c)
                self.assertTrue(c.endswith('-j DROP'))
                self.assertIn('mangle -I PREROUTING 3', d)
                self.assertTrue(d.endswith('-m mark --mark 0x123 -j RETURN'))
            mangle = (self.cwd / (family + '.mangle')).read_text().splitlines()
            self.assertEqual(mangle[:3] + mangle[3+count:], MANGLE.splitlines())
            self.assertTrue(all(r.endswith('-j RETURN') for r in mangle[3:3+count]))
        self.assertIn('-s fe80::/10 -j DNAT --to-destination [fe80::2]:11553', rows[4])
        self.assertIn('-s fc00::/7 -j REDIRECT --to-ports 11553', rows[6])
        self.run_hook('check-api')
        self.run_hook('check')
        self.assertFalse(any(' -I ' in r for r in self.run_hook('apply')))
        self.assertEqual(self.run_hook('hook', table='raw', type='iptables'), [])
        self.assertTrue(all(r.startswith('ip6tables ') for r in self.run_hook('hook', table='nat', type='ip6tables')))

    def test_hook_after_xkeen_recreated_mangle(self):
        self.seed_filter()
        self.run_hook('apply')
        expected = self.snapshot()
        for family in FAMILIES:
            # XKeen recreates its own chain without a firmware callback.
            path = self.cwd / (family + '.mangle')
            path.write_text(path.read_text().replace('--on-port 12345', '--on-port 12346'))
        self.run_hook('check')
        for family in FAMILIES:
            # A full table rebuild also removes our rules from PREROUTING.
            (self.cwd / (family + '.mangle')).write_text(MANGLE)
        self.run_hook('check', False)
        for family in FAMILIES:
            trace = self.run_hook('hook', table='mangle', type=family)
            self.assertIn(family + ' -t mangle -S PREROUTING', trace)
            self.assertEqual(trace.count(family + ' mangle COMMIT'), 1)
            changes = [row for row in trace if ' -I ' in row]
            self.assertEqual(len(changes), 1 if family == 'iptables' else 2)
            self.assertTrue(all('mangle -I PREROUTING 3 ' in row for row in changes))
        self.assertEqual(self.snapshot(), expected)
        self.run_hook('check')
        self.run_hook('check-api')

    def test_repair_handles_only_selected_family_and_preserves_legacy(self):
        self.seed_filter()
        self.run_hook('apply')
        expected = self.snapshot()
        for family in FAMILIES:
            key = family + '.mangle'
            old = ''.join(row.replace('PREROUTING', 'xkeen') for row in expected[key].splitlines(True)
                          if 'xkp-dns-udp-v1' in row)
            (self.cwd / key).write_text(MANGLE + old)
            expected[key] += old
        before = self.snapshot()
        for invalid in ('', 'iptables ip6tables'):
            self.assertEqual(self.run_hook('repair', False, type=invalid), [])
        for family in FAMILIES:
            trace = self.run_hook('repair', type=family)
            self.assertTrue(all(row.startswith(family + ' ') for row in trace))
            self.assertEqual([row for row in trace if 'COMMIT' in row], [family + ' mangle COMMIT'])
            before[family + '.mangle'] = expected[family + '.mangle']
            self.assertEqual(self.snapshot(), before)
            repeat = self.run_hook('repair', type=family)
            self.assertFalse(any(' -I ' in row or ' -D ' in row or 'COMMIT' in row for row in repeat))
            self.assertEqual(self.snapshot(), before)
        self.run_hook('check')

    def test_repair_requires_existing_nat_and_forward(self):
        self.seed_filter()
        self.run_hook('apply')
        for family in FAMILIES:
            (self.cwd / (family + '.mangle')).write_text(MANGLE)
            for table, key in [('nat', '-p tcp'), ('nat', '-p udp'), ('filter', 'xkp-dns-udp-v1')]:
                with self.subTest(family=family, missing=key):
                    path = self.cwd / (family + '.' + table)
                    intact = path.read_text()
                    rows = intact.splitlines(True)
                    rows.remove(next(row for row in rows if key in row))
                    path.write_text(''.join(rows))
                    before = self.snapshot()
                    trace = self.run_hook('repair', False, type=family)
                    self.assertFalse(any(' -t mangle ' in row for row in trace))
                    self.assertEqual(self.snapshot(), before)
                    path.write_text(intact)

    def test_legacy_return_survives_until_prerouting_is_verified(self):
        self.seed_filter()
        self.run_hook('apply')
        expected = self.snapshot()
        for family in FAMILIES:
            path = self.cwd / (family + '.mangle')
            old = [row.replace('PREROUTING', 'xkeen') for row in path.read_text().splitlines()
                   if 'xkp-dns-udp-v1' in row]
            path.write_text(MANGLE.replace('-A xkeen ', '\n'.join(old) + '\n-A xkeen '))
        legacy = self.snapshot()
        self.run_hook('check', False)
        self.run_hook('apply', False, MOCK_FAIL='mangle')
        self.assertEqual(self.snapshot(), legacy)
        trace = self.run_hook('apply')
        for family in FAMILIES:
            committed = trace.index(family + ' mangle COMMIT')
            checks = [i for i, row in enumerate(trace)
                      if i > committed and row.startswith(family + ' -t mangle -C PREROUTING ')]
            deletes = [i for i, row in enumerate(trace) if row.startswith(family + ' -t mangle -D xkeen ')]
            self.assertEqual(len(checks), 1 if family == 'iptables' else 2)
            self.assertEqual(len(deletes), len(checks))
            self.assertLess(max(checks), min(deletes))
        self.assertEqual(self.snapshot(), expected)
        self.run_hook('check')

    def test_prerouting_reorders_only_owned_returns(self):
        self.seed_filter()
        self.run_hook('apply')
        path = self.cwd / 'ip6tables.mangle'
        expected = self.snapshot()
        rows = path.read_text().splitlines()
        # One rule before firmware policy and one below a jump.
        path.write_text('\n'.join([rows[0], rows[3], *rows[1:3], rows[5], rows[4], *rows[6:]]) + '\n')
        misplaced = self.snapshot()
        self.run_hook('check', False)
        self.run_hook('hook', False, table='mangle', type='ip6tables', MOCK_FAIL='mangle')
        self.assertEqual(self.snapshot(), misplaced)
        trace = self.run_hook('hook', table='mangle', type='ip6tables')
        self.assertEqual(trace.count('ip6tables mangle COMMIT'), 1)
        self.assertEqual(sum('mangle -D PREROUTING ' in row for row in trace), 2)
        self.assertEqual(self.snapshot(), expected)

    def test_unsafe_prerouting_layout_is_refused(self):
        self.seed_filter()
        self.run_hook('apply')
        path = self.cwd / 'iptables.mangle'
        good = path.read_text()
        for changed in (
            good.replace('-P PREROUTING ACCEPT', '-P PREROUTING DROP'),
            good.replace('-P PREROUTING ACCEPT\n', ''),
            good.replace('-j xkeen', '-j other'),
            good.replace('-p udp -j xkeen', '-p udp -j foreign'),
            good.replace('-A xkeen ', '-A PREROUTING -j ACCEPT\n-A xkeen '),
            good.replace('-m mark --mark 0x123', '-m mark --mark 0x456'),
        ):
            with self.subTest(changed=changed):
                path.write_text(changed)
                before = self.snapshot()
                self.run_hook('check', False)
                self.run_hook('hook', False, table='mangle', type='iptables')
                self.assertEqual(self.snapshot(), before)

    def test_upgrade_and_rollback(self):
        self.seed_filter()
        original = self.snapshot()
        self.run_hook('apply')
        expected = self.snapshot()
        for family in FAMILIES:
            path = self.cwd / (family + '.filter')
            rows = path.read_text().splitlines()
            rows.sort(key=lambda row: 'xkp-dns-udp-v1' not in row)
            path.write_text('\n'.join(rows) + '\n')
        old = self.snapshot()
        self.run_hook('check-api', False)
        self.run_hook('check', False)
        self.run_hook('apply', False, MOCK_FAIL='iptables')
        self.assertEqual(self.snapshot(), old)
        for family in FAMILIES:
            trace = self.run_hook('hook', table='filter', type=family)
            self.assertEqual(trace.count(family + ' filter COMMIT'), 1)
            self.assertFalse(any('mangle -D' in r for r in trace))
        self.assertEqual(self.snapshot(), expected)
        self.run_hook('check-api')
        self.run_hook('check')
        for family in FAMILIES:
            path = self.cwd / (family + '.mangle')
            old = [row.replace('PREROUTING', 'xkeen') for row in path.read_text().splitlines()
                   if 'xkp-dns-udp-v1' in row]
            path.write_text(path.read_text() + '\n'.join(old) + '\n')
        removal = self.run_hook('undo-udp')
        for chain in ('PREROUTING', 'xkeen'):
            self.assertEqual(sum(f'mangle -D {chain} ' in r for r in removal), 3)
        self.assertFalse(any(' -t nat ' in r for r in removal))
        self.run_hook('remove')
        self.assertEqual(self.snapshot(), original)
        self.run_hook('check-api')

    def test_partial_failure_and_ambiguous_tag(self):
        self.seed_filter()
        original = self.snapshot()
        self.run_hook('apply', False, MOCK_FAIL='ip6tables')
        for key in ('ip6tables.filter', 'ip6tables.mangle'):
            self.assertEqual(self.snapshot()[key], original[key])
        self.run_hook('check', False)
        self.run_hook('apply')
        self.run_hook('check-api')
        self.run_hook('check')
        path = self.cwd / 'iptables.filter'
        good = path.read_text()
        dns = next(row for row in good.splitlines() if 'xkp-dns-udp-v1' in row)
        for duplicate in (dns, dns.replace('br1', 'br2')):
            path.write_text(good + duplicate + '\n')
            before = self.snapshot()
            self.run_hook('check', False)
            self.run_hook('apply', False)
            self.assertEqual(self.snapshot(), before)
        path.write_text(good)
        self.run_hook('remove')
        self.assertEqual(self.snapshot(), original)

    def test_no_guard_and_preceding_accept(self):
        self.seed_filter(guard=False)
        disabled = self.cwd / 'xkeen-panel-guard-api.disabled'
        disabled.touch()
        self.run_hook('apply')
        self.assertTrue(disabled.exists())
        for family in FAMILIES:
            path = self.cwd / (family + '.filter')
            self.assertNotIn(' -d ', path.read_text())
            path.write_text('-A FORWARD -j ACCEPT\n' + path.read_text())
        self.run_hook('check', False)
        self.run_hook('apply')
        self.run_hook('check')
        for family in FAMILIES:
            lines = (self.cwd / (family + '.filter')).read_text().splitlines()
            self.assertIn('xkp-dns-udp-v1', lines[0])
            self.assertIn('-A FORWARD -j ACCEPT', lines)

    def test_missing_guards_stop_before_early_return(self):
        for table in ('nat', 'listing', 'filter'):
            trace = self.run_hook('apply', False, MOCK_FAIL=table)
            self.assertFalse(any('mangle -I' in line for line in trace))


if __name__ == '__main__':
    if sys.argv[1:2] == ['restore']:
        sys.exit(mock_restore(*sys.argv[2:]))
    unittest.main()
