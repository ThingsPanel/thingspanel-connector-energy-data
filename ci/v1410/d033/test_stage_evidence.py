import unittest,tempfile,subprocess
from pathlib import Path
from stage_evidence import labels,scope_membership
from stage_prepare import build

class TestStage(unittest.TestCase):
    def test_labels(self):
        start='2027/01/01 01:01:10 INFO D033STAGE startup\n'
        x=labels(start+'2027/01/01 01:01:11 INFO D033STAGE connect-ok\n'
                 +'2027/01/01 01:01:12 INFO D033STAGE telemetry-puback dummy-secret\n'
                 +'untrusted D033STAGE status-puback\n')
        self.assertEqual(x['startup'],'seen')
        self.assertEqual(x['connect-ok'],'seen')
        self.assertEqual(x['telemetry-puback'],'not-seen')
        self.assertEqual(x['status-puback'],'not-seen')
        self.assertNotIn('dummy-secret',str(x))
        with self.assertRaises(AssertionError):labels('random log only')
        self.assertEqual(labels('time=2027-01-01T01:00:00Z level=INFO msg="D033STAGE startup"\n')['startup'],'seen')
    def test_scope(self):
        a=[{'principal':{'device_id':'community-backend'},'allowed_device_ids':['own']},
           {'principal':{'device_id':'community-protocols'},'allowed_device_ids':['other']}]
        self.assertEqual(scope_membership(a,'own'),{'platform':'present','protocol':'absent'})
        with self.assertRaises(AssertionError):scope_membership(a+a,'own')
    def test_generator(self):
        script=build(Path(__file__).resolve().parents[3])
        self.assertIn('diagnostic-logging-preflight',script)
        self.assertIn('git -C "$REPO" show "$GITHUB_SHA:$f"',script)
        self.assertEqual(script.count('STAGE=actual-d033-bind'),1)
        self.assertNotIn('docker push',script)
        with tempfile.TemporaryDirectory() as d:
            f=Path(d)/'stage.sh';f.write_text(script);subprocess.run(['bash','-n',str(f)],check=True)
if __name__=='__main__':unittest.main()
