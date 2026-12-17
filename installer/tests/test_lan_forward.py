import importlib.util
from pathlib import Path
import unittest

file = Path(__file__).resolve().parents[1] / 'lan_forward.py'
spec = importlib.util.spec_from_file_location('lan_forward', file)
guard = importlib.util.module_from_spec(spec)
spec.loader.exec_module(guard)


def fixture(v6):
    s = '6' if v6 else ''
    tool = 'ip6tables' if v6 else 'iptables'
    comments = ' -m comment --comment xkeen_rule'
    m = ['-A PREROUTING -p udp -m conntrack ! --ctstate INVALID -m dscp --dscp 0x3f' + comments + ' -j xkeen',
         '-A PREROUTING -m connmark --mark 0x123 -m conntrack ! --ctstate INVALID' + comments + ' -j xkeen']
    def add(x, target='RETURN'):
        m.append('-A xkeen ' + x + comments + ' -j ' + target)
    add('-m dscp --dscp 0x3e')
    add(f'-m set --match-set geo_exclude{s} dst -m set ! --match-set geo_override{s} dst')
    add(f'-m set --match-set user_exclude{s} src')
    add(f'-m set --match-set user_exclude{s} dst')
    add(f'-m set --match-set ext_exclude{s} dst')
    add('-m conntrack --ctstate INVALID')
    add('-m conntrack --ctstate DNAT')
    add('-p udp -m conntrack --ctstate RELATED,ESTABLISHED', 'CONNMARK --restore-mark --nfmask 0xffffffff --ctmask 0xffffffff')
    for dest in (['::/128', 'fe80::/10', 'ff00::/8'] if v6 else
                 ['10.0.0.0/8', '172.16.0.0/12', '192.168.0.0/16', '224.0.0.0/4', '192.0.2.1/32']):
        add('-d ' + dest)
    add('-p udp -m socket --transparent', 'MARK --set-xmark 0x111/0xffffffff')
    add('-p udp -m mark ! --mark 0x0', 'CONNMARK --save-mark --nfmask 0xffffffff --ctmask 0xffffffff')
    add('-p udp', 'TPROXY --on-port 5001')
    dns = '-A FORWARD -i br1 -p udp -m udp --dport 53 -m connmark --mark 0x123 -m comment --comment xkp-dns-udp-v1 -j DROP'
    f = ['-A FORWARD -d 192.0.2.0/24 -j DROP'] + [dns] * (2 if v6 else 1) + ['-A FORWARD -m state --state RELATED,ESTABLISHED -j ACCEPT']
    return tool, m, f


class ForwardChecks(unittest.TestCase):
    def test_count_and_enforce(self):
        for v6 in (False, True):
            tool, m, f = fixture(v6)
            plan = lambda action: guard.plan(tool, m, f, 'br1', '0x123', action)
            audit = plan('count')
            self.assertNotIn('DROP', audit)
            self.assertNotIn('ACCEPT', audit)
            self.assertNotIn('OUTPUT', audit)
            self.assertNotIn('INPUT', audit)
            enforce = plan('apply')
            self.assertEqual(enforce.count('DROP'), 1)
            self.assertIn('--match-set geo_override', enforce)
            self.assertIn('--match-set xkeen_deny_mac src', enforce)
            self.assertIn('--ctstate DNAT', enforce)
            self.assertIn('--dscp 0x3e', enforce)
            self.assertIn('-I FORWARD ' + ('4' if v6 else '3') + ' -i br1 -p udp -m connmark --mark 0x123 ', enforce)
            f.insert(-1, '-A FORWARD ' + enforce.splitlines()[-2].split(' ', 3)[3])
            f.extend(enforce.splitlines()[1:-2])
            self.assertEqual(plan('check'), '')
            self.assertEqual(plan('apply'), '')
            self.assertIn('-X XKP_UDP21', plan('remove'))
            f.append('-A XKP_UDP21 -j ACCEPT')
            with self.assertRaises(ValueError):
                plan('apply')

    def test_unsupported(self):
        tool,m,f = fixture(False)
        for rows, chain in [(m[1:], f), (m[:-1], f), (m, f[::2]), (m[:3]+m[4:], f),
                            ([x.replace('0x123','0x321') for x in m], f),
                            ([x.replace('-p udp','-p udp --dport 443') for x in m], f),
                            ([x.replace('192.0.2.1/32','0.0.0.0/0') for x in m], f)]:
            with self.assertRaises(ValueError):
                guard.plan(tool,rows,chain,'br1','0x123','apply')
        for bad in ('', 'eth1','br1\n-A INPUT -j DROP'):
            with self.assertRaises(ValueError):
                guard.policy('iface=$'+'{2:-'+bad+'}\nmark=$'+'{3:-0x123}\n')

    def test_limited_policy(self):
        limited = '-A PREROUTING -p udp -m connmark --mark 0x123 -m conntrack ! --ctstate INVALID -m multiport --dports 80,443 -m comment --comment xkeen_rule -j xkeen'
        self.assertTrue(guard.limited([limited], '0x123'))
        self.assertFalse(guard.limited([limited], '0x321'))
        self.assertFalse(guard.limited([limited.replace('udp', 'tcp')], '0x123'))
        self.assertFalse(guard.limited(fixture(False)[1], '0x123'))
