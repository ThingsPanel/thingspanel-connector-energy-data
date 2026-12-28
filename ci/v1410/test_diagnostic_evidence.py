import contextlib
import io
import json
import os
import subprocess
import sys
import unittest
from unittest.mock import patch
from diagnostic_evidence import collect, filter_observations, filter_harness

class DiagnosticEvidence(unittest.TestCase):
    def test_fixed_observer_redaction_and_bound(self):
        lines=['P014OBS brightsky telemetry-token-ok 1 1 42 1']*3
        lines += [
            'P014OBS synthetic-secret telemetry-token-ok 1 1 42 1',
            'P014OBS brightsky secret-stage 1 1 42 1',
            'P014OBS brightsky telemetry-token-ok 1 1 42 1 synthetic-secret',
            'prefix P014OBS brightsky telemetry-token-ok 1 1 42 1',
            'P014OBS brightsky telemetry-token-ok 1000001 1 42 1',
            'P014OBS brightsky telemetry-token-ok 1 1 3601 1',
        ]
        lines += [f'P014OBS brightsky sample-valid 1 {i} 42 0' for i in range(1,20)]
        result=list(filter_observations('\n'.join(lines)))
        self.assertEqual(len(result),9)  # eight distinct seqs, one second stage
        self.assertIn('P014OBS brightsky telemetry-token-ok 1 1 42 1',result)
        self.assertNotIn('secret','\n'.join(result))
    def test_scope_and_readback_allowlist(self):
        lines='\n'.join([
            'P014SCOPE brightsky before 42 20 21',
            'P014SCOPE brightsky before 43 20 21',
            'P014SCOPE final after 50 49 50',
            'P014SCOPE brightsky after 42 20 21 synthetic-secret',
            'P014READ brightsky current 41 0',
            'P014READ brightsky current 43 1',
            'P014READ brightsky current 44 1',
            'P014READ brightsky current 43 2',
            'P014READ secret current 43 1',
        ])
        self.assertEqual(list(filter_harness(lines)),[
            'P014SCOPE brightsky before 42 20 21',
            'P014SCOPE final after 50 49 50',
            'P014READ brightsky current 41 0',
            'P014READ brightsky current 43 1',
        ])
    def test_collect_loopback_only_and_private_redaction(self):
        cid='a'*64
        name='tp-agent-prepared-'+'b'*40
        agent='tp-agent-tp819-ci-123-1'
        ledger={'instances':{'energy-data':{'container_id':cid,'container_name':name}}}
        real_check_output=subprocess.check_output
        calls=[]
        def fake_docker(args,**kwargs):
            calls.append((args,kwargs))
            if args==('docker','exec',agent,'cat','/run/agent/state/state.json.activation'):
                self.assertEqual(kwargs['stderr'],subprocess.DEVNULL)
                return json.dumps(ledger)
            if args==('docker','inspect','--format','{{.Id}}',cid):
                self.assertEqual(kwargs['stderr'],subprocess.DEVNULL)
                return cid
            self.assertEqual(args,('docker','exec',cid,'wget','-qO-','http://127.0.0.1:18082/p014-observer'))
            self.assertEqual(kwargs['stderr'],subprocess.DEVNULL)
            # Genuine child process simulates exact private loopback stdout;
            # malicious/sensitive stdout and stderr lines must not escape.
            return real_check_output((sys.executable,'-c',
                "import sys;print('stdout synthetic-secret');"
                "print('P014OBS brightsky telemetry-token-ok 1 1 42 1');"
                "print('stderr synthetic-secret',file=sys.stderr);"
                "print('P014OBS brightsky sample-valid 1 1 42 1 synthetic-secret',file=sys.stderr)"),**kwargs)
        out=io.StringIO()
        with patch.dict(os.environ,{'TP819_PROJECT':'tp819-ci-123-1'}), patch('diagnostic_evidence.subprocess.check_output',side_effect=fake_docker), contextlib.redirect_stdout(out):
            collect()
        self.assertEqual(len(calls),3)
        self.assertEqual(out.getvalue(),'P014OBS brightsky telemetry-token-ok 1 1 42 1\n')

    def test_collect_bad_ledger_fails_closed(self):
        for ledger in (None,{'instances':[]},{'instances':{'other':{}}},
                       {'instances':{'energy-data':{'container_name':'private-name','container_id':'a'*64}}}):
            out=io.StringIO()
            with patch.dict(os.environ,{'TP819_PROJECT':'tp819-ci-123-1'}), patch('diagnostic_evidence.subprocess.check_output',return_value=json.dumps(ledger)) as call, contextlib.redirect_stdout(out):
                collect()
            self.assertEqual(call.call_count,1) # never ask Docker to read arbitrary logs
            self.assertEqual(out.getvalue(),'P014 diagnostic observer: ledger-shape unavailable; no success inferred\n')
    def test_collect_identity_and_read_error_categories(self):
        cid='a'*64; name='tp-agent-prepared-'+'b'*40
        ledger=json.dumps({'instances':{'energy-data':{'container_id':cid,'container_name':name}}})
        for replies,expected in (([ledger,'wrong'], 'identity unavailable'),
                                 ([ledger,cid,subprocess.TimeoutExpired('synthetic-secret',5)],'observer-read timeout'),
                                 ([ledger,cid,subprocess.CalledProcessError(1,'synthetic-secret')],'observer-read unavailable')):
            out=io.StringIO()
            with patch.dict(os.environ,{'TP819_PROJECT':'tp819-ci-123-1'}), patch('diagnostic_evidence.subprocess.check_output',side_effect=replies) as call, contextlib.redirect_stdout(out):
                collect()
            self.assertEqual(call.call_count,len(replies))
            self.assertEqual(out.getvalue(),f'P014 diagnostic observer: {expected}; no success inferred\n')
if __name__=='__main__':unittest.main()
