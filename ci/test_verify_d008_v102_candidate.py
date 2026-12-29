import importlib.util,copy,json,pathlib,shutil,struct,tempfile,unittest,urllib.error
from unittest.mock import patch
from pathlib import Path
P=Path(__file__).resolve().parent
spec=importlib.util.spec_from_file_location('d008candidate',P/'verify-d008-v102-candidate.py')
m=importlib.util.module_from_spec(spec);spec.loader.exec_module(m)
class CandidateEvidence(unittest.TestCase):
 def test_exact_two_arch(self):
    a='sha256:'+'1'*64;b='sha256:'+'2'*64
    idx={'manifests':[{'platform':{'os':'linux','architecture':'amd64'},'digest':a},{'platform':{'os':'linux','architecture':'arm64'},'digest':b}]}
    self.assertEqual(m.verify_index(idx),{'amd64':a,'arm64':b})
    for mutation in ({'manifests':idx['manifests'][:1]}, {'manifests':idx['manifests']+[idx['manifests'][0]]}, {'manifests':[idx['manifests'][0],dict(idx['manifests'][1],digest=a)]}):
      with self.assertRaises(AssertionError):m.verify_index(mutation)
 def test_exact_config(self):
    d='sha256:'+'1'*64;cfg={'Id':d,'Os':'linux','Architecture':'amd64','Config':{'User':'10001','Entrypoint':['/app'],'Env':['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin']},'RootFS':{'Layers':[d]}}
    self.assertEqual(m.verify_config(cfg,'amd64',d),[d])
    for key,val in [('User','0'),('Entrypoint',['/other']),('Env',['UNEXPECTED=1']),('Labels',{'bad':'1'})]:
      bad=copy.deepcopy(cfg);bad['Config'][key]=val
      with self.assertRaises(AssertionError):m.verify_config(bad,'amd64',d)
    with self.assertRaises(AssertionError):m.verify_config(cfg,'arm64',d)
    with self.assertRaises(AssertionError):m.verify_config(cfg,'amd64','sha256:'+'2'*64)
 def test_license_and_elf(self):
    source=P.parent
    with tempfile.TemporaryDirectory() as t:
      root=pathlib.Path(t);lic=root/'licenses';lic.mkdir()
      for f in ('LICENSE','LICENSE_SCOPE.md','NOTICE'):shutil.copyfile(source/f,lic/f)
      shutil.copytree(source/'licenses',lic/'third-party')
      for arch,code in m.ARCHES.items():
        buf=bytearray(32);buf[:6]=b'\x7fELF\x02\x01';struct.pack_into('<H',buf,18,code);(root/'app').write_bytes(buf)
        h,sha=m.verify_files(root,source,arch);self.assertIn('third-party/Go-stdlib-LICENSE',h);self.assertEqual(len(sha),64)
        with self.assertRaises(AssertionError):m.verify_files(root,source,'arm64' if arch=='amd64' else 'amd64')
      (lic/'NOTICE').write_bytes(b'wrong')
      with self.assertRaises(AssertionError):m.verify_files(root,source,'arm64')
      shutil.copyfile(source/'NOTICE',lic/'NOTICE')
      (lic/'unexpected').write_bytes(b'wrong')
      with self.assertRaises(AssertionError):m.verify_files(root,source,'arm64')
 def test_approved_main_only(self):
    rev='3'*40
    env={'GITHUB_REPOSITORY':'ThingsPanel/thingspanel-connector-energy-data','GITHUB_EVENT_NAME':'workflow_dispatch','GITHUB_REF':'refs/heads/main','GITHUB_SHA':rev,'APPROVED_REVISION':rev}
    self.assertEqual(m.approved_dispatch(env),rev)
    for key,val in [('GITHUB_REPOSITORY','Outside/fork'),('GITHUB_EVENT_NAME','push'),('GITHUB_REF','refs/heads/other'),('GITHUB_SHA','bad'),('APPROVED_REVISION','4'*40)]:
      with self.assertRaises(AssertionError):m.approved_dispatch(dict(env,**{key:val}))
    with self.assertRaises(AssertionError):m.approved_dispatch({})
 def test_previous_registry_absent_tag(self):
    a='sha256:'+'1'*64;b='sha256:'+'2'*64
    raw=json.dumps({'manifests':[{'platform':{'os':'linux','architecture':'amd64'},'digest':a},{'platform':{'os':'linux','architecture':'arm64'},'digest':b}]}).encode()
    d=m.digest(raw)
    class Reply:
      headers={'Docker-Content-Digest':d}
      def read(self,n):return raw
      def __enter__(self):return self
      def __exit__(self,*args):pass
    def request(req,timeout):
      if req.full_url.endswith('/1.0.1'):raise urllib.error.HTTPError(req.full_url,404,'missing',{},None)
      return Reply()
    with patch.object(m,'PREVIOUS_INDEX',d),patch.object(m.urllib.request,'urlopen',side_effect=request):
      m.verify_previous_registry('synthetic')
    with patch.object(m,'PREVIOUS_INDEX',d),patch.object(m.urllib.request,'urlopen',return_value=Reply()):
      with self.assertRaises(RuntimeError):m.verify_previous_registry('synthetic')
if __name__=='__main__':unittest.main()
