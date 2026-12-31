"""Offline contract tests: never execute the hosted-runner harness."""
import ast,json,pathlib,unittest,sys,subprocess,tempfile
from unittest.mock import Mock,call
HERE=pathlib.Path(__file__).resolve().parent
sys.path.insert(0,str(HERE))
from fixture import *
from prepare import generate,BASE_RUN,TEST_PATHS
class Contract(unittest.TestCase):
    def test_exact_single_voucher(self):
        c=config('GB-C');v=voucher('GB-C');obj=json.loads(v)
        self.assertEqual(json.loads(obj['energy_config']),{'profile':'D035/GB-C'})
        self.assertEqual(obj['auth_type'],'none')
        self.assertEqual(len(v.encode()),142)
        self.assertEqual(c['query_window'],{'mode':'rfc3339','start_offset_days':0,'end_offset_days':2,'start_param':'period_from','end_param':'period_to'})
        self.assertEqual(c['root_guards'],[{'path':'/next','equals':None}])
        self.assertEqual(c['record_guards'],[{'path':'/payment_method','equals':None}])
        self.assertEqual(c['input_unit'],'GBp/kWh')
        self.assertRegex(number('GB-C'),r'^energy-[a-f0-9]{24}$')
        with self.assertRaises(AssertionError):voucher('GB-A')
    def test_persisted_page(self):
        v=voucher('GB-C');a='a';p='p';t='t'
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
    def test_generate_immutability(self):
        root=HERE.parents[2];script=generate(root/'ci/v1410/run.sh')
        self.assertIn('4d2fbdcc4ad363a0afea6e5fdf79ad53966362fe',script)
        self.assertIn('package_guard.py',script)
        self.assertIn('docker pull --platform linux/amd64 "$TP819_CANDIDATE_REF"',script)
        self.assertIn('cmp "$BASE/private/base-app.bin" "$BASE/private/ca-app.bin"',script)
        self.assertNotIn('build-production-image',script)
        self.assertNotIn('runtime-source',script)
        self.assertIn('--network-alias api.oegb-kraken.energy',script)
        self.assertIn('subjectAltName=DNS:api.oegb-kraken.energy',script)
        self.assertIn('STAGE=actual-d035-readback',script)
        self.assertTrue(all(p in script for p in TEST_PATHS))
        self.assertNotIn('STAGE=actual-tempo',script)
        self.assertNotIn('docker push',script)
        self.assertNotIn('curl -k',script)
        with tempfile.TemporaryDirectory() as td:
            p=pathlib.Path(td)/'test.sh';p.write_text(script)
            subprocess.run(['bash','-n',str(p)],check=True)
            f=pathlib.Path(td)/'drift.sh';f.write_bytes((root/'ci/v1410/run.sh').read_bytes()+b'\n')
            with self.assertRaises(AssertionError):generate(f)
if __name__=='__main__':unittest.main()
