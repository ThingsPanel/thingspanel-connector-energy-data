import unittest
from diagnostic_evidence import filter_observations, filter_harness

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
if __name__=='__main__':unittest.main()
