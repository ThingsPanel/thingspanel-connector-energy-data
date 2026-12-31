"""Offline contract tests: never execute the hosted-runner harness."""
import json,pathlib,unittest,sys,subprocess,tempfile
HERE=pathlib.Path(__file__).resolve().parent
sys.path.insert(0,str(HERE))
from fixture import *
from prepare import generate,BASE_RUN,TEST_PATHS
class Contract(unittest.TestCase):
    def test_all_vouchers(self):
        ids=set()
        for k in PROFILES:
            c=config(k);v=voucher(k);obj=json.loads(v)
            self.assertEqual(json.loads(obj['energy_config']),c)
            self.assertEqual(obj['auth_type'],'none')
            self.assertEqual(len(v.encode()),{'national':843,'region13':938,'RG41':954}[k])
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
    def test_generate_immutability(self):
        root=HERE.parents[2];script=generate(root/'ci/v1410/run.sh')
        self.assertIn('git -C "$REPO" archive --format=tar 68c313a',script)
        self.assertIn('--network-alias api.carbonintensity.org.uk',script)
        self.assertIn('subjectAltName=DNS:api.carbonintensity.org.uk',script)
        self.assertIn('STAGE=actual-d033-readback',script)
        self.assertNotIn('STAGE=actual-tempo',script)
        self.assertNotIn('docker push',script)
        self.assertNotIn('curl -k',script)
        with tempfile.TemporaryDirectory() as td:
            p=pathlib.Path(td)/'test.sh';p.write_text(script)
            subprocess.run(['bash','-n',str(p)],check=True)
            f=pathlib.Path(td)/'drift.sh';f.write_bytes((root/'ci/v1410/run.sh').read_bytes()+b'\n')
            with self.assertRaises(AssertionError):generate(f)
if __name__=='__main__':unittest.main()
