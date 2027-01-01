import unittest,tempfile,subprocess,os
from pathlib import Path
from stage_evidence import labels,scope_membership
from stage_prepare import build,sanitize,CANDIDATE,CANDIDATE_TREE,PARENT,PARENT_TREE,FOLLOWUP_PATHS,WORKFLOW_PARENT,WORKFLOW_TREE,CORRECTION_PATHS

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
        self.assertIn('git -C "$REPO" show "'+CANDIDATE+':$f"',script)
        self.assertNotIn('show "$GITHUB_SHA:$f"',script)
        self.assertIn(CANDIDATE_TREE,script)
        self.assertIn(PARENT,script)
        self.assertIn('refs/heads/tp819/p014-d033-v104-stage-review',script)
        self.assertNotIn('refs/heads/tp819/p014-d033-v104-national-smoke',script)
        self.assertTrue(all(p in script for p in FOLLOWUP_PATHS+CORRECTION_PATHS))
        self.assertIn(WORKFLOW_TREE,script)
        self.assertNotIn('HEAD^^{tree}',script)
        self.assertLess(script.index('stage_evidence.py" preflight'),script.index('STAGE=actual-d033-bind'))
        self.assertNotIn('|mqtt-stage=not-instrumented|',script)
        self.assertEqual(script.count('STAGE=actual-d033-bind'),1)
        self.assertNotIn('docker push',script)
        with tempfile.TemporaryDirectory() as d:
            f=Path(d)/'stage.sh';f.write_text(script);subprocess.run(['bash','-n',str(f)],check=True)
    def test_branch_guard_executable(self):
        script=build(Path(__file__).resolve().parents[3])
        line=next(x for x in script.splitlines() if x.startswith('[[ "${GITHUB_REPOSITORY:-}"'))
        env=dict(os.environ,GITHUB_REPOSITORY='ThingsPanel/thingspanel-connector-energy-data',
                 GITHUB_REF='refs/heads/tp819/p014-d033-v104-stage-review',
                 RUNNER_ENVIRONMENT='github-hosted',GITHUB_EVENT_NAME='workflow_dispatch')
        self.assertEqual(subprocess.run(['bash','-c',line],env=env).returncode,0)
        for key,val in [('GITHUB_REPOSITORY','foreign/repo'),
                        ('GITHUB_REF','refs/heads/main'),
                        ('RUNNER_ENVIRONMENT','self-hosted'),
                        ('GITHUB_EVENT_NAME','push')]:
            self.assertNotEqual(subprocess.run(['bash','-c',line],env=dict(env,**{key:val})).returncode,0)
    def test_real_git_revision_regression(self):
        root=Path(__file__).resolve().parents[3]
        read=lambda ref:subprocess.check_output(['git','rev-parse',ref],cwd=root,text=True).strip()
        self.assertEqual(read(WORKFLOW_PARENT+'^^'),PARENT)
        # Previous generated HEAD^^{tree} resolved HEAD^1^{tree},
        # not the stock grandparent. Reproduce against exact failed CI head.
        self.assertEqual(read(WORKFLOW_PARENT+'^^{tree}'),CANDIDATE_TREE)
        self.assertNotEqual(read(WORKFLOW_PARENT+'^^{tree}'),PARENT_TREE)
        self.assertEqual(read(PARENT+'^{tree}'),PARENT_TREE)
        # Run exact generated git guard lines against real checkout. This
        # test is intentionally suitable only after committing the correction;
        # wrong SHA or any unexpected paths must make the test fail.
        script=build(root)
        lines=[x for x in script.splitlines() if x.startswith('[[ "$(git rev-parse HEAD)') or x.startswith('[[ "$(git diff --name-only')]
        self.assertEqual(len(lines),4)
        env=dict(os.environ,GITHUB_SHA=read('HEAD'))
        subprocess.run(['bash','-e','-c','\n'.join(lines)],cwd=root,env=env,check=True)
        self.assertNotEqual(subprocess.run(['bash','-e','-c','\n'.join(lines)],cwd=root,env=dict(env,GITHUB_SHA='0'*40)).returncode,0)
    def test_final_receipt_strict_allowlist(self):
        good=['STAGE D033 runtime startup=seen',
              'STAGE D033 before protocol=absent',
              'STAGE D033 after broker-owner-epoch=changed',
              'STAGE D033 runtime telemetry-puback=seen',
              'DIAG D033 national stock-current=no-matched-rows',
              'FAIL actual-d033-readback exit=1 (private logs withheld; no later acceptance gates claimed)']
        bad=['STAGE D033 runtime startup=seen PRIVATE-TOKEN',
             'STAGE D033 runtime startup=seen\tPRIVATE-TOKEN',
             'STAGE D033 after mount=PRIVATE-TOKEN',
             'STAGE D033 after device-id=private',
             'DIAG D033 national mqtt-stage=not-instrumented',
             'PRIVATE-TOKEN',
             'FAIL PRIVATE-TOKEN exit=1 (private logs withheld; no later acceptance gates claimed)']
        self.assertEqual(sanitize('\n'.join(good+bad)), '\n'.join(good))
    def test_workflow_gates(self):
        w=(Path(__file__).resolve().parents[3]/'.github/workflows/acceptance-v1410.yml').read_text()
        for gate in ('workflow_dispatch:', 'github.event.repository.private == false',
                     'github.event.inputs.approved_revision == github.sha',
                     'refs/heads/tp819/p014-d033-v104-stage-review',
                     'ubuntu-24.04','RUNNER_ENVIRONMENT','github-hosted',
                     'permissions:\n  contents: read','persist-credentials: false',
                     CANDIDATE,CANDIDATE_TREE,WORKFLOW_PARENT,WORKFLOW_TREE,'git diff --name-only HEAD^ HEAD',
                     'sudo env -i','>"$console/run.log" 2>&1',
                     '--sanitize "$TP819_EVIDENCE/acceptance.txt"',
                     '-stage-evidence/acceptance.txt','INIT D033 receipt=pass','INIT D033 observer=unavailable',"trap 'rm -rf -- \"$console\"' EXIT"):
            self.assertIn(gate,w)
        for denied in ('pull_request:', 'push:', 'schedule:', 'self-hosted', 'secrets.',
                       'docker push','contents: write','packages: write','cat "$console/run.log"'):
            self.assertNotIn(denied,w)
        self.assertEqual(w.count('actions/upload-artifact@'),1)
        self.assertEqual(w.count('actions/checkout@'),1)
if __name__=='__main__':unittest.main()
