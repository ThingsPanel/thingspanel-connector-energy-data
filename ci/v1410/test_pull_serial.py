import copy
import json
import pathlib
import subprocess
import unittest
from pull_serial import EXPECTED, PLATFORM, GateError, execute, plan, verify_local, MAX_PULL, MAX_TOTAL, INSPECT_FORMAT

def stock_config():
    return {'services':{name:{'image':ref} for name,ref in EXPECTED.items()}}

class Fake:
    def __init__(self,cfg=None,fail=None,elapsed=0,after=None):
        self.cfg=cfg or stock_config()
        self.fail=fail
        self.after=after
        self.elapsed=elapsed
        self.t=0
        self.calls=[]
        self.config_count=0
    def clock(self):return self.t
    def run(self,args,timeout):
        self.calls.append((args,timeout))
        if args[1:3]==['compose','config']:
            self.config_count+=1
            return 0,json.dumps(self.after if self.config_count==2 and self.after else self.cfg),'PRIVATE-CONFIG-SECRET'
        if args[1:3]==['image','pull']:
            if self.fail=='timeout':raise subprocess.TimeoutExpired(args,timeout,output='PRIVATE-SECRET')
            if self.fail=='network':return 1,'','dial tcp PRIVATE-SECRET connection refused'
            if self.fail=='auth':return 1,'','unauthorized PRIVATE-SECRET'
            self.t+=self.elapsed
            return 0,'PRIVATE-PULL-LOG',''
        if args[1:3]==['image','inspect']:
            if self.fail=='inspect':return 0,json.dumps({'digests':['different@sha256:bad'],'os':'linux','arch':'amd64'}),''
            return 0,json.dumps({'digests':[args[-1]],'os':'linux','arch':'amd64'}),''
        raise AssertionError('unexpected command')

class SerialTests(unittest.TestCase):
    def test_exact_unique_serial_pins(self):
        f=Fake();out=[]
        execute(f.run,f.clock,out.append)
        calls=[args for args,t in f.calls if args[1:3]==['image','pull']]
        self.assertEqual(len(calls),9)
        self.assertEqual(set(c[-1] for c in calls),set(EXPECTED.values()))
        self.assertEqual(calls[0][-1],EXPECTED['backend'])
        self.assertTrue(all(c[3:5]==['--platform',PLATFORM] for c in calls))
        self.assertEqual(f.config_count,2)
        self.assertEqual([a[1:3] for a,_ in f.calls][1:-1],[['image','pull'],['image','inspect']]*9)
        self.assertTrue(all(0<t<=MAX_PULL for _,t in f.calls))
        self.assertNotIn('PRIVATE',' '.join(out))
    def test_changed_or_extra_service_fails_before_any_pull(self):
        for field,value in [('image','registry.example/alternative:latest'),('platform','linux/arm64'),('build',{}),('profiles',['extra']),('pull_policy','never')]:
            cfg=stock_config();cfg['services']['backend'][field]=value
            f=Fake(cfg)
            with self.assertRaises(GateError):execute(f.run,f.clock,lambda _:None)
            self.assertEqual(len(f.calls),1)
        cfg=stock_config();cfg['services']['tdengine']={'image':'unpinned'}
        with self.assertRaises(GateError):plan(cfg)
        cfg=stock_config();del cfg['services']['notification-webhook']
        with self.assertRaises(GateError):plan(cfg)
    def test_stop_on_failed_pull_no_retry_no_next_ref(self):
        for failure,expected in [('network','network-connect'),('auth','auth-denied'),('timeout','command-timeout'),('inspect','local-exact-digest-platform-not-verified')]:
            f=Fake(fail=failure);out=[]
            with self.assertRaises(GateError) as e:execute(f.run,f.clock,out.append)
            self.assertEqual(e.exception.category,expected)
            self.assertEqual(e.exception.digest,EXPECTED['backend'].split('@')[1])
            self.assertEqual(sum(a[1:3]==['image','pull'] for a,_ in f.calls),1)
            self.assertNotIn('PRIVATE',' '.join(out)+str(e.exception.category))
    def test_total_budget_stops(self):
        f=Fake(elapsed=MAX_PULL)
        with self.assertRaises(GateError) as e:execute(f.run,f.clock,lambda _:None)
        self.assertEqual(e.exception.category,'total-timeout')
        self.assertLess(sum(a[1:3]==['image','pull'] for a,_ in f.calls),9)
    def test_digest_platform_and_postplan_failclosed(self):
        ref=EXPECTED['notification-gateway']
        self.assertTrue(verify_local(ref,json.dumps({'digests':['docker.io/library/'+ref],'os':'linux','arch':'amd64'})))
        self.assertFalse(verify_local(ref,json.dumps({'digests':['other/'+ref],'os':'linux','arch':'amd64'})))
        self.assertFalse(verify_local(ref,json.dumps({'digests':[ref],'os':'linux','arch':'arm64'})))
        cfg=stock_config();cfg['services']['backend']['image']='tag:latest'
        f=Fake(after=cfg)
        with self.assertRaises(GateError):execute(f.run,f.clock,lambda _:None)
        self.assertEqual(f.config_count,2)

if __name__=='__main__':unittest.main()
