"""The «block IPv6 for every device» ndm hook, run by a real POSIX shell
against a stateful ip6tables fixture that keeps an audit of every state."""
from pathlib import Path
import json
import os
import shlex
import shutil
import subprocess
import sys
import tempfile
import unittest

HOOK = Path(__file__).resolve().parents[2] / 'internal/ipv6block/ipv6-block.sh'
CHAIN = 'XKP_IPV6_BLOCK'
LOCAL = ['::1/128', 'fc00::/7', 'fe80::/10', 'ff00::/8']
GUARD = '-A FORWARD -d 2607:6bc0::/48 -j DROP'


def shell_path(path):
    path = Path(path).as_posix()
    if os.name == 'nt' and len(path) > 2 and path[1] == ':':
        return '/' + path[0].lower() + path[2:]
    return path


def mock_ip6tables(args):
    """Enough of ip6tables for the hook; every committed state is audited."""
    state_path = Path(os.environ['V6_FIXTURE'])
    state = json.loads(state_path.read_text())
    if os.environ.get('V6_ABSENT') == '1':
        return 3
    args = [a for a in args if a != '-w']
    if args[:2] != ['-t', 'filter']:
        return 2
    op, rest = args[2], args[3:]
    chains = state['chains']

    def rule_of(chain, spec):
        return ' '.join(['-A', chain] + spec)

    def save(code=0):
        state_path.write_text(json.dumps(state))
        with Path(os.environ['V6_AUDIT']).open('a') as audit:
            audit.write(json.dumps(chains['FORWARD']) + '\t' + json.dumps({k: v for k, v in chains.items() if k != 'FORWARD'}) + '\n')
        return code

    if op == '-S':
        names = rest or list(chains)
        out = []
        if not rest:
            out += ['-P INPUT ACCEPT', '-P FORWARD DROP', '-P OUTPUT ACCEPT']
        for name in names:
            if name not in chains:
                return 1
            if name not in ('INPUT', 'FORWARD', 'OUTPUT'):
                out.append('-N ' + name)
            out += chains[name]
        sys.stdout.write('\n'.join(out) + '\n')
        return 0
    if op == '-N':
        if rest[0] in chains:
            return 1
        chains[rest[0]] = []
        return save()
    if op == '-F':
        if rest[0] not in chains:
            return 1
        chains[rest[0]] = []
        return save()
    if op == '-X':
        name = rest[0]
        if name not in chains or chains[name] or any(r.endswith('-j ' + name) for c in chains.values() for r in c):
            return 1
        del chains[name]
        return save()
    if op == '-E':
        old, new = rest
        if old not in chains or new in chains:
            return 1
        chains[new] = [r.replace('-A ' + old + ' ', '-A ' + new + ' ', 1) for r in chains.pop(old)]
        for name in chains:
            chains[name] = [r[:-len(old)] + new if r.endswith('-j ' + old) else r for r in chains[name]]
        return save()
    chain, spec = rest[0], rest[1:]
    if chain not in chains:
        return 1
    if op == '-A':
        if spec[-2:] == ['-j', 'REJECT'] or (len(spec) > 1 and spec[1] == 'REJECT' and os.environ.get('V6_NO_REJECT') == '1'):
            return 1
        target = spec[spec.index('-j') + 1]
        if target not in ('RETURN', 'REJECT', 'DROP', 'ACCEPT') and target not in chains:
            return 1
        chains[chain].append(rule_of(chain, spec))
        return save()
    if op == '-I':
        pos = int(spec[0]) if spec and spec[0].isdigit() else 1
        spec = spec[1:] if spec and spec[0].isdigit() else spec
        target = spec[spec.index('-j') + 1]
        if target not in chains and target not in ('DROP', 'ACCEPT'):
            return 1
        chains[chain].insert(pos - 1, rule_of(chain, spec))
        return save()
    if op == '-C':
        return 0 if rule_of(chain, spec) in chains[chain] else 1
    if op == '-D':
        rule = rule_of(chain, spec)
        if rule not in chains[chain]:
            return 1
        chains[chain].remove(rule)
        return save()
    return 2


class IPv6BlockHookTests(unittest.TestCase):
    def setUp(self):
        shell = shutil.which('sh')
        if not shell and os.name == 'nt' and shutil.which('git'):
            git_shell = Path(shutil.which('git')).parents[1] / 'usr/bin/sh.exe'
            if git_shell.is_file():
                shell = str(git_shell)
        if not shell:
            self.skipTest('POSIX shell unavailable')
        self.shell = shell
        temp = tempfile.TemporaryDirectory()
        self.addCleanup(temp.cleanup)
        root = Path(temp.name)
        bin_dir = root / 'bin'
        bin_dir.mkdir()
        tool = bin_dir / 'ip6tables'
        cmd = [shell_path(sys.executable), shell_path(__file__), 'mock']
        tool.write_bytes(('#!/bin/sh\nexec ' + shlex.join(cmd) + ' "$@"\n').encode())
        tool.chmod(0o755)
        self.state, self.audit = root / 'state.json', root / 'audit'
        self.forward = [GUARD,
                        '-A FORWARD -s fc00::/7 -i br0 -p udp -m udp --dport 53 -j DROP',
                        '-A FORWARD -m conntrack --ctstate RELATED,ESTABLISHED -j ACCEPT',
                        '-A FORWARD -i br0 -j ACCEPT']
        self.state.write_text(json.dumps({'chains': {'INPUT': [], 'FORWARD': list(self.forward), 'OUTPUT': []}}))
        self.env = dict(os.environ, V6_FIXTURE=str(self.state), V6_AUDIT=str(self.audit))
        # The hook sets its own PATH; put the fixture first through /opt/sbin's
        # position by prepending, which the hook's PATH keeps after its own.
        self.hook = root / 'hook.sh'
        prefix = shell_path(bin_dir) + ':' + shell_path(Path(shell).parent) + ':'
        text = HOOK.read_text().replace('PATH=/opt/sbin:', 'PATH=' + shlex.quote(prefix) + '/opt/sbin:', 1)
        self.hook.write_bytes(text.encode())

    def run_hook(self, *args, **env):
        return subprocess.run([self.shell, shell_path(self.hook), *args], env=dict(self.env, **env), capture_output=True, timeout=30)

    def chains(self):
        return json.loads(self.state.read_text())['chains']

    def expected_chain(self):
        return [f'-A {CHAIN} -d {net} -j RETURN' for net in LOCAL] + [f'-A {CHAIN} -j REJECT --reject-with icmp6-adm-prohibited']

    def test_apply_installs_below_guard_and_reapply_is_a_noop(self):
        self.assertNotEqual(self.run_hook('check').returncode, 0)
        res = self.run_hook('apply')
        self.assertEqual(res.returncode, 0, res.stderr)
        chains = self.chains()
        self.assertEqual(chains['FORWARD'][0], GUARD, 'the Anthropic filter stays first')
        self.assertEqual(chains['FORWARD'][1], f'-A FORWARD -j {CHAIN}')
        self.assertEqual(chains['FORWARD'][2:], self.forward[1:])
        self.assertEqual(chains[CHAIN], self.expected_chain())
        self.assertEqual(self.run_hook('check').returncode, 0)
        commits = self.audit.read_text()
        self.assertEqual(self.run_hook('apply').returncode, 0)
        self.assertEqual(self.audit.read_text(), commits, 'a ready hook changes nothing')

    def test_never_a_jump_into_an_incomplete_chain(self):
        # Damage the chain so apply rebuilds it, then inspect every state.
        self.assertEqual(self.run_hook('apply').returncode, 0)
        st = json.loads(self.state.read_text())
        st['chains'][CHAIN] = st['chains'][CHAIN][:2]
        self.state.write_text(json.dumps(st))
        self.audit.write_text('')
        self.assertNotEqual(self.run_hook('check').returncode, 0)
        self.assertEqual(self.run_hook('apply').returncode, 0)
        full = {CHAIN: self.expected_chain(), CHAIN + '_N': [r.replace(CHAIN, CHAIN + '_N', 1) for r in self.expected_chain()]}
        for line in self.audit.read_text().splitlines():
            forward, others = (json.loads(part) for part in line.split('\t'))
            for rule in forward:
                if rule.startswith('-A FORWARD -j XKP_IPV6_BLOCK'):
                    target = rule.split()[-1]
                    if target == CHAIN + '_N':
                        self.assertEqual(others.get(target), full[target], 'jump into an incomplete new chain')
        self.assertEqual(self.chains()[CHAIN], self.expected_chain())
        self.assertEqual(self.run_hook('check').returncode, 0)

    def test_drop_fallback_without_reject(self):
        res = self.run_hook('apply', V6_NO_REJECT='1')
        self.assertEqual(res.returncode, 0, res.stderr)
        self.assertEqual(self.chains()[CHAIN][-1], f'-A {CHAIN} -j DROP')
        self.assertEqual(self.run_hook('check', V6_NO_REJECT='1').returncode, 0)

    def test_hook_only_for_ipv6_filter_and_remove_cleans_up(self):
        for table, typ in [('nat', 'ip6tables'), ('filter', 'iptables'), ('mangle', 'ip6tables')]:
            self.assertEqual(self.run_hook('hook', table=table, type=typ).returncode, 0)
            self.assertFalse(self.audit.exists(), f'{table}/{typ} must change nothing')
        self.assertEqual(self.run_hook('hook', table='filter', type='ip6tables').returncode, 0)
        self.assertEqual(self.run_hook('check').returncode, 0)
        self.assertEqual(self.run_hook('remove').returncode, 0)
        chains = self.chains()
        self.assertNotIn(CHAIN, chains)
        self.assertEqual(chains['FORWARD'], self.forward)
        self.assertNotEqual(self.run_hook('check').returncode, 0)
        self.assertEqual(self.run_hook('remove').returncode, 0, 'removing twice is harmless')

    def test_misplaced_jump_is_not_ready(self):
        self.assertEqual(self.run_hook('apply').returncode, 0)
        st = json.loads(self.state.read_text())
        fwd = st['chains']['FORWARD']
        fwd.remove(f'-A FORWARD -j {CHAIN}')
        fwd.append(f'-A FORWARD -j {CHAIN}')
        self.state.write_text(json.dumps(st))
        self.assertNotEqual(self.run_hook('check').returncode, 0, 'a jump after ACCEPT protects nothing')
        self.assertEqual(self.run_hook('apply').returncode, 0)
        fwd = self.chains()['FORWARD']
        self.assertEqual(fwd[1], f'-A FORWARD -j {CHAIN}')
        self.assertEqual(fwd.count(f'-A FORWARD -j {CHAIN}'), 1)

    def test_no_ip6tables_is_a_quiet_noop(self):
        self.assertEqual(self.run_hook('apply', V6_ABSENT='1').returncode, 0)
        self.assertNotEqual(self.run_hook('check', V6_ABSENT='1').returncode, 0)


if __name__ == '__main__':
    if len(sys.argv) > 1 and sys.argv[1] == 'mock':
        sys.exit(mock_ip6tables(sys.argv[2:]))
    unittest.main()
