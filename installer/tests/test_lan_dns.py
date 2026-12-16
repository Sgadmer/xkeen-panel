"""Exercise the opt-in NDM hook without executing host networking tools."""
import os
from pathlib import Path
import shutil
import subprocess
import tempfile
import unittest


class LanDnsHookTests(unittest.TestCase):
    def setUp(self):
        self.sh = shutil.which('sh')
        if not self.sh:
            self.skipTest('no POSIX shell')
        self.tmp = tempfile.TemporaryDirectory()
        self.addCleanup(self.tmp.cleanup)
        self.cwd = Path(self.tmp.name)
        source = (Path(__file__).resolve().parents[1] / 'lan-dns-redirect.sh').read_text()
        self.assertIn('export PATH', source)
        self.shim = source.replace('export PATH', r"""
ip() { echo '5: br1    inet6 fe80::2/64 scope link'; }
mock() {
    echo "$*" >>trace
    case "$4" in
        -C) [ "${MOCK_EXISTS:-no}" = yes ] && [ ! -e removed ] ;;
        -I) [ "$3" != "${MOCK_FAIL:-}" ] ;;
        -D) touch removed ;;
        *) exit 99 ;;
    esac
}
iptables() { mock v4 "$@"; }
ip6tables() { mock v6 "$@"; }
""").replace('PATH=/opt/sbin:/opt/bin:/usr/sbin:/usr/bin:/sbin:/bin', ':')
        self.script = self.shim.replace('@BRIDGE@', 'br1').replace('@MARK@', '0x123')

    def run_hook(self, action, ok=True, **values):
        (self.cwd / 'trace').write_text('')
        result = subprocess.run([self.sh, '-s', '--', action], cwd=self.cwd, input=self.script,
                                text=True, env=dict(os.environ, **values), capture_output=True, timeout=8)
        self.assertEqual(result.returncode == 0, ok, result.stderr)
        return (self.cwd / 'trace').read_text().splitlines()

    def test_scope_and_order(self):
        rows = [r for r in self.run_hook('apply') if ' -I ' in r]
        self.assertEqual(len(rows), 12)
        for i in (0, 4, 8):
            a,b,c,d = rows[i:i+4]
            self.assertIn('nat -I PREROUTING 1', a)
            self.assertIn('-p udp', a)
            self.assertIn('-p tcp', b)
            self.assertIn('filter -I FORWARD 1', c)
            self.assertTrue(c.endswith('-j DROP'))
            self.assertIn('mangle -I xkeen 1', d)
            self.assertTrue(d.endswith('-m mark --mark 0x123 -j RETURN'))
        for row in rows:
            for key in ('-i br1', '--dport 53', '--mark 0x123', '! --match-set xkeen_deny_mac src'):
                self.assertIn(key, row)
            self.assertNotIn('OUTPUT', row)
        self.assertIn('-s fe80::/10 -j DNAT --to-destination [fe80::2]:11553', rows[4])
        self.assertIn('-s fc00::/7 -j REDIRECT --to-ports 11553', rows[8])

    def test_missing_guards_stop_before_early_return(self):
        for table in ('nat', 'filter'):
            trace = self.run_hook('apply', False, MOCK_FAIL=table)
            self.assertFalse(any('mangle -I' in line for line in trace))
        self.assertFalse(any(' -I ' in r for r in self.run_hook('apply', MOCK_EXISTS='yes')))
        self.assertTrue(all(' -C ' in r for r in self.run_hook('check', MOCK_EXISTS='yes')))
        self.assertEqual(self.run_hook('hook', table='raw', type='iptables'), [])
        self.assertTrue(all(r.startswith('v6 ') for r in self.run_hook('hook', table='nat', type='ip6tables')))
        removal = self.run_hook('undo-udp', MOCK_EXISTS='yes')
        self.assertIn('mangle -D xkeen', removal[1])
        self.assertFalse(any(' -t nat ' in r for r in removal))
