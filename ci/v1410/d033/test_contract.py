"""Offline contract tests: never execute the hosted-runner harness."""
import ast,json,pathlib,unittest,sys,subprocess,tempfile,os
from unittest.mock import Mock,call
HERE=pathlib.Path(__file__).resolve().parent
sys.path.insert(0,str(HERE))
from fixture import *
from prepare import generate,sanitize,BASE_RUN,TEST_PATHS,RUNTIME,RUNTIME_TREE,RELEASE_PARENT,SCOPED_PARENT,SCOPED_TREE,COMBINED_PATHS
class Contract(unittest.TestCase):
    def test_all_vouchers(self):
        ids=set()
        for k in PROFILES:
            c=config(k);v=voucher(k);obj=json.loads(v)
            self.assertEqual(json.loads(obj['energy_config']),c)
            self.assertEqual(obj['auth_type'],'none')
            self.assertEqual(len(v.encode()),{'national':843,'region13':938,'RG41':954}[k])
            self.assertEqual(c['interval_seconds'],3600 if k=='national' else 600)
            self.assertEqual(PROFILES[k][-1][0],{'national':0,'region13':130,'RG41':410}[k])
            ids.add(number(k))
        self.assertEqual(len(ids),3)
    def test_persisted_page(self):
        v=voucher('RG41');a='a';p='p';t='t'
        good={'total':1,'list':[{'id':a,'tenant_id':t,'service_plugin_id':p,'voucher':v}]}
        access_page(good,t,p,a,v)
        for bad in ('tenant_id','service_plugin_id','id','voucher'):
            row=dict(good['list'][0]);row[bad]='foreign'
            with self.assertRaises(AssertionError):access_page({'total':1,'list':[row]},t,p,a,v)
        for x in ({'total':0,'list':[]},{'total':True,'list':good['list']},{'total':2,'list':good['list']}):
            with self.assertRaises(AssertionError):access_page(x,t,p,a,v)
    def test_paginated_device_positive_negative(self):
        device_page({'total':0,'list':[]})
        device_page({'total':1,'list':[{'id':'known'}]},'known')
        for x in ([],{'total':0,'list':None},{'total':False,'list':[]},{'total':1,'list':[]}):
            with self.assertRaises((AssertionError,KeyError)):device_page(x)
        with self.assertRaises(AssertionError):device_page({'total':1,'list':[{'id':'foreign'}]},'known')
    def test_server_authenticated_stock_tenant_detail(self):
        tid='1234abcd';uid='12345678-1234-1234-1234-123456789abc'
        good={'tenant_id':tid,'id':uid,'authority':'TENANT_ADMIN','status':'N','email':LAB_TENANT_EMAIL}
        self.assertEqual(verify_tenant_detail(tid,good),(tid,uid))
        for field,val in [('authority','TENANT_USER'),('authority','SYS_ADMIN'),('status','F'),('email','different@example.invalid'),('id','abcd1234'),('id','bad-uuid'),('tenant_id','deadbeef'),('tenant_id',uid),('tenant_id',None)]:
            bad=dict(good);bad[field]=val
            with self.assertRaises(AssertionError):verify_tenant_detail(tid,bad)
        for foreign in ('deadbeef',uid,'ABCDEF12','',None,1234):
            with self.assertRaises(AssertionError):verify_tenant_detail(foreign,good)
        with self.assertRaises(AssertionError):verify_tenant_detail(tid,[])
    def test_identity_uses_two_authenticated_server_endpoints_only(self):
        # Execute exact helper without importing hosted-only main/guard,
        # and without a real or constructed JWT.
        path=HERE/'acceptance.py'
        tree=ast.parse(path.read_text())
        functions=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='tenant_identity']
        self.assertEqual(len(functions),1)
        tid='1234abcd';uid='12345678-1234-1234-1234-123456789abc';opaque=object()
        detail={'tenant_id':tid,'id':uid,'authority':'TENANT_ADMIN','status':'N','email':LAB_TENANT_EMAIL}
        api=Mock(side_effect=[tid,detail])
        env={'api':api,'verify_tenant_detail':verify_tenant_detail}
        exec(compile(ast.Module(body=functions,type_ignores=[]),str(path),'exec'),env)
        self.assertEqual(env['tenant_identity'](opaque),(tid,uid))
        self.assertEqual(api.call_args_list,[call('GET','/api/v1/user/tenant/id',opaque),call('GET','/api/v1/user/detail',opaque)])
        api.reset_mock();api.side_effect=[tid,dict(detail,tenant_id='deadbeef')]
        with self.assertRaises(AssertionError):env['tenant_identity'](opaque)
        api.reset_mock();api.side_effect=RuntimeError('server denied')
        with self.assertRaises(RuntimeError):env['tenant_identity'](opaque)
        self.assertEqual(api.call_args_list,[call('GET','/api/v1/user/tenant/id',opaque)])
    def test_diagnostics_finite_labels(self):
        # Counts classify full fixture log, and runtime logs only indicate
        # generic warnings. No raw fixture value or credential can be emitted.
        self.assertEqual(fixture_marker_classes(''),{'fixture-accepted-count':'zero','fixture-rejected-count':'zero'})
        self.assertEqual(fixture_marker_classes('ts D033 fixture baseline-accepted\nprivate-dummy\n'),{'fixture-accepted-count':'one','fixture-rejected-count':'zero'})
        self.assertEqual(fixture_marker_classes('D033 fixture baseline-accepted\nD033 fixture baseline-accepted\nD033 fixture request-rejected\n'),{'fixture-accepted-count':'multiple','fixture-rejected-count':'one'})
        self.assertEqual(runtime_warning_classes(''),{'runtime-publish-warning':'not-seen-in-tail','runtime-upstream-warning':'not-seen-in-tail'})
        self.assertEqual(runtime_warning_classes('private-dummy MQTT telemetry/status publish failed\nupstream poll or mapping unavailable'),{'runtime-publish-warning':'seen-in-tail','runtime-upstream-warning':'seen-in-tail'})
        self.assertEqual(matching_rows([], 'd'),'no-matched-rows')
        self.assertEqual(matching_rows({'list':[]},'d'),'unavailable')
        self.assertEqual(matching_rows([None],'d'),'unavailable')
        self.assertEqual(matching_rows([{'device_id':'other','ts':1,'key':'current_value'}],'d'),'no-matched-rows')
        self.assertEqual(matching_rows([{'device_id':'d','ts':None,'key':'current_value'}],'d'),'no-matched-rows')
        self.assertEqual(matching_rows([{'device_id':'d','ts':1,'key':'next_value'}],'d','current_value'),'no-matched-rows')
        self.assertEqual(matching_rows([{'device_id':'d','ts':1,'key':'current_value','value':0}],'d','current_value'),'matched-rows')
    def test_diagnostics_no_binding_state_no_api(self):
        # Run exact diagnostics function in isolation with mocked subprocess
        # and no binding state. No login or provider request is permitted.
        import io,contextlib
        path=HERE/'acceptance.py';tree=ast.parse(path.read_text())
        f=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='diagnostics']
        self.assertEqual(len(f),1)
        api=Mock();login=Mock();read=Mock(side_effect=FileNotFoundError)
        fake=subprocess.__dict__.copy()
        fake_call=Mock(side_effect=RuntimeError('opaque dummy secret'))
        fake['check_output']=Mock(return_value='D033 fixture baseline-accepted\nprivate-dummy')
        from types import SimpleNamespace
        env={'kind':'region13','project':'fixture','subprocess':SimpleNamespace(**fake),'fixture_marker_classes':fixture_marker_classes,'runtime_warning_classes':runtime_warning_classes,'call':fake_call,'json':json,'re':re,'read_private':read,'login':login,'api':api}
        exec(compile(ast.Module(body=f,type_ignores=[]),str(path),'exec'),env)
        out=io.StringIO()
        with contextlib.redirect_stdout(out):env['diagnostics']()
        self.assertFalse(api.called);self.assertFalse(login.called)
        text=out.getvalue()
        self.assertIn('fixture-accepted-count=one',text)
        self.assertIn('runtime-publish-warning=unavailable',text)
        self.assertIn('mqtt-stage=not-instrumented',text)
        self.assertIn('stock-current=unavailable',text)
        self.assertNotIn('private-dummy',text);self.assertNotIn('opaque dummy secret',text)
    def test_diagnostics_bound_read_only_and_sanitized(self):
        import io,contextlib,time
        from types import SimpleNamespace
        path=HERE/'acceptance.py';tree=ast.parse(path.read_text())
        f=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name=='diagnostics']
        self.assertEqual(len(f),1)
        for kind in ('national','region13','RG41'):
            with self.subTest(kind=kind):
                ids=['12345678-1234-1234-1234-123456789ab'+c for c in 'cdef']
                aid,did,pid,uid=ids;tid='1234abcd';v=voucher(kind);opaque=object()
                st={'kind':kind,'voucher':v,'tenant_id':tid,'user_id':uid,'access_id':aid,'device_id':did,'plugin_id':pid,'started':1}
                reads=Mock(side_effect=[st,{'tenant':object()}]);login=Mock(return_value=opaque)
                access=Mock(return_value={'total':1,'list':[{'id':aid,'tenant_id':tid,'service_plugin_id':pid,'voucher':v}]})
                device=Mock(return_value={'total':1,'list':[{'id':did}]})
                api=Mock(side_effect=[[{'device_id':did,'ts':1,'key':'current_value','value':PROFILES[kind][-1][0]}],[],{'is_online':1,'device_status':1}])
                fake_call=Mock(return_value=json.dumps({'instances':{'energy-data':{'container_id':'a'*64}}}))
                check=Mock(side_effect=['D033 fixture baseline-accepted\n','dummy raw MQTT telemetry/status publish failed\n'])
                env={'kind':kind,'project':'fixture','subprocess':SimpleNamespace(check_output=check,STDOUT=-1),'fixture_marker_classes':fixture_marker_classes,'runtime_warning_classes':runtime_warning_classes,'matching_rows':matching_rows,'valid_uuid':valid_uuid,'voucher':voucher,'call':fake_call,'json':json,'re':re,'read_private':reads,'login':login,'tenant_identity':Mock(return_value=(tid,uid)),'accesses':access,'devices':device,'access_page':access_page,'device_page':device_page,'api':api,'time':time}
                exec(compile(ast.Module(body=f,type_ignores=[]),str(path),'exec'),env)
                out=io.StringIO()
                with contextlib.redirect_stdout(out):env['diagnostics']()
                text=out.getvalue()
                for label in ('fixture-accepted-count=one','fixture-rejected-count=zero','runtime-publish-warning=seen-in-tail','mqtt-stage=not-instrumented','stock-scope=matching-bound','stock-current=matched-rows','stock-history=no-matched-rows','stock-online=online'):
                    self.assertIn('DIAG D033 '+kind+' '+label+'\n',text)
                self.assertNotIn('dummy raw',text);self.assertNotIn(did,text);self.assertNotIn(v,text)
                self.assertEqual([c.args[:3] for c in api.call_args_list],[('GET','/api/v1/telemetry/datas/current/'+did,opaque),('GET','/api/v1/telemetry/datas/history',opaque),('GET','/api/v1/device/online/status/'+did,opaque)])
                self.assertEqual(login.call_count,1)
                self.assertEqual(access.call_args_list,[call(opaque,pid)]);self.assertEqual(device.call_args_list,[call(opaque,aid)])
    def test_script_diagnostic_filter_exact_scope_and_finite_labels(self):
        # Extract only the pure grep reducer; never execute stock harness.
        root=HERE.parents[2];script=generate(root/'ci/v1410/run.sh')
        reducer=script[script.index('save_d033_diag(){'):script.index('STAGE=actual-d033-bind')]
        with tempfile.TemporaryDirectory() as td:
            p=pathlib.Path(td);src=p/'raw';out=p/'receipt'
            for kind,foreign in (('national','region13'),('region13','RG41'),('RG41','national')):
                valid='DIAG D033 '+kind+' fixture-accepted-count=one'
                src.write_text('\n'.join((valid,'DIAG D033 '+foreign+' fixture-accepted-count=one','DIAG D033 '+kind+' fixture-accepted-count=one private-dummy','DIAG D033 '+kind+' mqtt-stage=CONNECT','private-dummy'))+'\n')
                out.write_text('')
                subprocess.run(['bash','-c',reducer+'\nTP819_D033_KIND="$1"; E="$2"; save_d033_diag "$3"','filter',kind,str(out),str(src)],check=True)
                self.assertEqual(out.read_text(),valid+'\n')
    def test_generate_immutability(self):
        root=HERE.parents[2];script=generate(root/'ci/v1410/run.sh')
        self.assertIn('git -C "$REPO" archive --format=tar '+RUNTIME,script)
        self.assertIn('--network-alias api.carbonintensity.org.uk',script)
        self.assertIn('subjectAltName=DNS:api.carbonintensity.org.uk',script)
        self.assertIn('STAGE=actual-d033-readback',script)
        self.assertIn(RUNTIME_TREE,script)
        self.assertIn(RELEASE_PARENT,script)
        self.assertTrue(all(p in script for p in TEST_PATHS))
        self.assertIn('[[ "${TP819_D033_KIND:-}" =~ ^(national|region13|RG41)$ ]]',script)
        self.assertIn('save_d033_diag',script)
        self.assertIn('mqtt-stage=not-instrumented',script)
        self.assertIn("git status --porcelain",script)
        self.assertNotIn('docker pull --platform linux/amd64 "$TP819_CANDIDATE_REF"',script)
        workflow=(root/'.github/workflows/acceptance-v1410.yml').read_text()
        self.assertIn('TP819_D033_KIND: ${{ matrix.kind }}',workflow)
        self.assertIn('refs/heads/tp819/p014-d033-v104-combined-uninstrumented-smoke',workflow)
        self.assertIn('ubuntu-24.04',workflow)
        self.assertIn('kind: [national, region13, RG41]',workflow)
        self.assertIn('max-parallel: 1',workflow)
        self.assertIn('github.event.repository.private == false',workflow)
        self.assertIn('sudo env -i',workflow)
        self.assertIn('--sanitize "$TP819_D033_KIND"',workflow)
        self.assertIn('-exact-stock-evidence/acceptance.txt',workflow)
        self.assertIn(SCOPED_PARENT,workflow)
        self.assertIn(SCOPED_TREE,workflow)
        self.assertTrue(all(p in script for p in COMBINED_PATHS))
        self.assertNotIn('d033_stage_lab.go',script)
        self.assertNotIn('stage_evidence.py',script)
        self.assertNotIn('git -C "$REPO" show',script)
        self.assertNotIn('HEAD^^{tree}',script)
        self.assertIn('fail-fast: false',workflow)
        self.assertIn('name: D033-${{ matrix.kind }}-v104-stock-',workflow)
        self.assertIn('permissions:\n  contents: read',workflow)
        self.assertIn('github.event.inputs.approved_revision == github.sha',workflow)
        self.assertIn(RUNTIME_TREE,workflow)
        self.assertIn(RELEASE_PARENT,workflow)
        self.assertNotIn('STAGE=actual-tempo',script)
        self.assertNotIn('docker push',script)
        self.assertNotIn('curl -k',script)
        with tempfile.TemporaryDirectory() as td:
            p=pathlib.Path(td)/'test.sh';p.write_text(script)
            subprocess.run(['bash','-n',str(p)],check=True)
            f=pathlib.Path(td)/'drift.sh';f.write_bytes((root/'ci/v1410/run.sh').read_bytes()+b'\n')
            with self.assertRaises(AssertionError):generate(f)
    def test_final_receipt_scope_isolation(self):
        for kind,foreign in (('national','region13'),('region13','RG41'),('RG41','national')):
            good=['runtime source '+RUNTIME+' tree '+RUNTIME_TREE,
                  'PASS D033 '+kind+' current forecast and provenance',
                  'PASS D033 '+kind+' single source GET',
                  'DIAG D033 '+kind+' fixture-accepted-count=one',
                  'PASS D033 exact source single-scope synthetic stock first-sequence acceptance '+kind+'; NOT 503/recovery or real provider']
            bad=['PASS D033 '+foreign+' single source GET',
                 'DIAG D033 '+foreign+' fixture-accepted-count=one',
                 'DIAG D033 '+kind+' fixture-accepted-count=one private-dummy',
                 'STAGE D033 runtime startup=seen',
                 'DIAG D033 '+kind+' runtime-publish-warning=not-seen-in-tail',
                 'private-dummy']
            self.assertEqual(sanitize(kind,'\n'.join(good+bad)),'\n'.join(good))
    def test_exact_guard_and_scope_selection(self):
        root=HERE.parents[2]
        script=generate(root/'ci/v1410/run.sh')
        prefix=script.split('STAGE=initialization\n',1)[0]
        self.assertNotIn('docker ',prefix)
        sha=subprocess.check_output(['git','rev-parse','HEAD'],cwd=root,text=True).strip()
        with tempfile.TemporaryDirectory() as d:
            tmp=pathlib.Path(d);bin=tmp/'bin';bin.mkdir();shim=bin/'id'
            shim.write_text('#!/bin/sh\n[ "$1" = -u ] && printf "0\\n"\n');shim.chmod(0o700)
            f=tmp/'init.sh';f.write_text(prefix)
            # Each scope uses an independent project on its disposable runner.
            for i,kind in enumerate(('national','region13','RG41'),1):
                project='tp819-ci-1-'+str(i)
                env={'PATH':str(bin)+':'+os.environ['PATH'],'HOME':'/root',
                     'GITHUB_ACTIONS':'true','GITHUB_REPOSITORY':'ThingsPanel/thingspanel-connector-energy-data',
                     'GITHUB_REF':'refs/heads/tp819/p014-d033-v104-combined-uninstrumented-smoke',
                     'GITHUB_EVENT_NAME':'workflow_dispatch','GITHUB_SHA':sha,
                     'RUNNER_ENVIRONMENT':'github-hosted','RUNNER_OS':'Linux','RUNNER_ARCH':'X64',
                     'RUNNER_TEMP':d,'TP819_PROJECT':project,'TP819_D033_KIND':kind,
                     'TP819_LAB_DIR':str(tmp/project/'stack'),'TP819_EVIDENCE':str(tmp/project/'evidence'),
                     'GIT_CONFIG_COUNT':'1','GIT_CONFIG_KEY_0':'safe.directory','GIT_CONFIG_VALUE_0':str(root),
                     'GIT_TEST_ASSUME_DIFFERENT_OWNER':'1'}
                p=subprocess.run(['bash','-e',str(f)],cwd=root,env=env,capture_output=True,text=True,check=True)
                self.assertEqual(sum(line.endswith('=pass') for line in p.stdout.splitlines()),13)
                self.assertIn('INIT D033 receipt=pass',p.stdout)
                self.assertTrue((tmp/project/'evidence'/'acceptance.txt').is_file())
            for key,value,label in [('GITHUB_SHA','0'*40,'ancestry'),('GITHUB_REF','refs/heads/main','lane'),
                                    ('TP819_D033_KIND','foreign','kind'),
                                    ('TP819_LAB_DIR',str(tmp/'unrelated'),'isolation')]:
                p=subprocess.run(['bash','-e',str(f)],cwd=root,env=dict(env,**{key:value}),capture_output=True,text=True)
                self.assertNotEqual(p.returncode,0)
                self.assertIn('INIT D033 '+label+'=fail',p.stdout)
                self.assertNotIn('INIT D033 receipt=pass',p.stdout)
if __name__=='__main__':unittest.main()
