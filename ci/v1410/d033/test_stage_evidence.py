import unittest,tempfile,subprocess,os,hashlib,json
from unittest.mock import patch
import stage_evidence
from pathlib import Path
from stage_evidence import labels,scope_membership,STAGES
from stage_prepare import build,sanitize,CANDIDATE,CANDIDATE_TREE,PARENT,PARENT_TREE,FOLLOWUP_PATHS,WORKFLOW_PARENT,WORKFLOW_TREE,CORRECTION_PATHS

class TestStage(unittest.TestCase):
    def test_labels(self):
        seen={'startup','connect-ok'}
        payload=('D033-STAGE-V1\n'+''.join(label+'='+('seen' if label in seen else 'not-seen')+'\n' for label in STAGES)).encode('ascii')
        out=labels(payload)
        self.assertEqual(out['connect-ok'],'seen')
        self.assertEqual(out['telemetry-puback'],'not-seen')
        for bad in (payload+b'PRIVATE-TOKEN',payload.replace(b'connect-ok=seen',b'connect-ok=seen PRIVATE'),
                    payload.replace(b'startup=seen',b'startup=not-seen'),
                    payload.replace(b'connect-ok=seen',b'startup=seen'),
                    payload.replace(b'\n',b'\r\n'),payload*4,b''):
            with self.assertRaises(AssertionError):labels(bad)
    def test_runtime_observer_identity_and_local_only(self):
        # Mock only Docker boundary; execute exact verifier, private app digest
        # and stamp lifecycle with synthetic opaque identities.
        with tempfile.TemporaryDirectory() as d:
            project='tp819-ci-1-1';root=Path(d)/project/'stack'
            root.mkdir(parents=True);(root.parent/'private').mkdir()
            cid='a'*64;image='sha256:'+'b'*64;app=b'synthetic-app'
            digest=hashlib.sha256(app).hexdigest()
            info={'Id':cid,'Image':image,'Running':True,'User':'65534:65534',
                  'PublishAllPorts':False,'PortBindings':{},'NetworkMode':project+'_thingspanel_network','ReadonlyRootfs':True,'LogType':'none'}
            env={'TP819_PROJECT':project,'TP819_LAB_DIR':str(root),'TP819_D033_IMAGE':image,'TP819_D033_APP_SHA':digest}
            seen={'startup','connect-ok'}
            raw=('D033-STAGE-V1\n'+''.join(x+'='+('seen' if x in seen else 'not-seen')+'\n' for x in STAGES)).encode('ascii')
            def command(*args):
                if args[1]=='exec':
                    self.assertEqual(args,('docker','exec','tp-agent-'+project,'cat','/run/agent/state/state.json.activation'))
                    return json.dumps({'instances':{'energy-data':{'container_id':cid}}})
                if args[1]=='inspect':
                    self.assertEqual(args[:3],('docker','inspect','--format'));self.assertEqual(args[-1],cid)
                    self.assertNotIn('Config.Env',args[3]);return json.dumps(info)
                if args[1]=='cp':
                    self.assertEqual(args[2],cid+':/app');Path(args[3]).write_bytes(app);return ''
                raise AssertionError('unexpected command')
            previous=Path.cwd()
            try:
                os.chdir(root)
                with patch.dict(os.environ,env,clear=False),patch.object(stage_evidence,'call',side_effect=command),patch.object(stage_evidence.subprocess,'check_output',return_value=raw) as wget:
                    self.assertEqual(stage_evidence.runtime(True)['startup'],'seen')
                    self.assertEqual(stage_evidence.runtime(False)['connect-ok'],'seen')
                    self.assertEqual(wget.call_args.args[0],['docker','exec',cid,'/bin/busybox','wget','-q','-T','3','-Y','off','-O','-','http://127.0.0.1:18763/d033-stage-v1'])
                    self.assertEqual(wget.call_args.kwargs['timeout'],8)
                    wget.reset_mock()
                    for key,value in [('PublishAllPorts',True),('PortBindings',{'18763/tcp':[{}]}),('NetworkMode','host'),('LogType','json-file')]:
                        old=info[key];info[key]=value
                        with self.assertRaises(AssertionError):stage_evidence.runtime(False)
                        info[key]=old
                    (root.parent/'private'/'d033-stage-runtime-id').write_text('c'*64)
                    with self.assertRaises(AssertionError):stage_evidence.runtime(False)
                    self.assertFalse(wget.called)
            finally:os.chdir(previous)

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
