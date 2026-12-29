import importlib.util,copy,json,os,pathlib,shutil,struct,subprocess,sys,tempfile,unittest,urllib.error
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
    d='sha256:'+'1'*64;cfg={'Id':d,'Os':'linux','Architecture':'amd64','Config':{'User':'65534:65534','Entrypoint':['/app'],'Env':['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin']},'RootFS':{'Layers':[d]}}
    self.assertEqual(m.verify_config(cfg,'amd64',d),[d])
    for key,val in [('User','0'),('User','10001'),('Entrypoint',['/other']),('Env',['UNEXPECTED=1']),('Labels',{'bad':'1'})]:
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
 def test_raw_running_identity_strict(self):
    with tempfile.TemporaryDirectory() as temp:
      root=Path(temp);docker=root/'docker'
      script="""#!%s
import json,os,pathlib,sys
a=sys.argv[1:];cid='a'*64
if a[:2]==['exec','tp-agent-tp819-ci-1-1']:
 print(json.dumps({'instances':{'energy-data':{'container_id':cid,'container_name':'tp-agent-prepared-'+'b'*40,'generation':1,'start_intent':True,'started':True,'stop_intent':False,'revoked':False}}}))
elif a[:3]==['inspect','--format','{{json .State}}']:
 print(json.dumps({'Running':True,'StartedAt':'synthetic'}))
elif a[:3]==['inspect','--format','{{.Id}}']:
 print(cid)
elif a[:3]==['inspect','--format','{{.Image}}']:
 print(os.environ['MOCK_IMAGE'])
elif a[:2]==['exec',cid]:
 print(json.dumps({'status':'ok','serviceIdentifier':'energy-data'}))
elif a[:2]==['cp',cid+':/app']:
 pathlib.Path(a[2]).write_bytes(b'synthetic-app')
else:raise SystemExit(1)
"""%sys.executable
      docker.write_text(script);docker.chmod(0o700)
      image='sha256:'+'1'*64;app=m.sha(b'synthetic-app')
      env={**os.environ,'PATH':str(root)+os.pathsep+os.environ['PATH'],'TP819_PROJECT':'tp819-ci-1-1','MOCK_IMAGE':image}
      args=[sys.executable,str(P/'v1410'/'activation_evidence.py'),'--require-raw',image,app]
      r=subprocess.run(args,env=env,capture_output=True,text=True)
      self.assertEqual(r.returncode,0,r.stderr);self.assertIn('PASS actual running original image config and app bytes exactly match',r.stdout)
      self.assertNotEqual(subprocess.run(args,env=dict(env,MOCK_IMAGE='sha256:'+'9'*64),capture_output=True).returncode,0)
      self.assertNotEqual(subprocess.run(args[:-1]+['0'*64],env=env,capture_output=True).returncode,0)
 def test_held_candidate_reads_tag_and_exact_index(self):
    def make(a,b):
      return json.dumps({'manifests':[{'platform':{'os':'linux','architecture':'amd64'},'digest':'sha256:'+a*64},{'platform':{'os':'linux','architecture':'arm64'},'digest':'sha256:'+b*64}]}).encode()
    raw1=make('1','2');raw2=make('3','4');d1=m.digest(raw1);d2=m.digest(raw2);seen=[]
    class Reply:
      def __init__(self,d,raw):self.headers={'Docker-Content-Digest':d};self.raw=raw
      def read(self,n):return self.raw
      def __enter__(self):return self
      def __exit__(self,*args):pass
    def request(req,timeout):
      ref=req.full_url.rsplit('/',1)[1];seen.append(ref)
      return Reply(d1,raw1) if ref in (m.HELD_TAG,d1) else Reply(d2,raw2)
    with patch.object(m,'HELD_INDEX',d1),patch.object(m,'HELD_UID_INDEX',d2),patch.object(m.urllib.request,'urlopen',side_effect=request):
      m.verify_held_registry('synthetic')
    self.assertEqual(seen,[m.HELD_TAG,d1,m.HELD_UID_TAG,d2])
    with patch.object(m,'HELD_INDEX',d1),patch.object(m,'HELD_UID_INDEX',d2),patch.object(m.urllib.request,'urlopen',return_value=Reply(d1,raw1)):
      with self.assertRaises(AssertionError):m.verify_held_registry('synthetic')
 def test_held_package_inputs_can_never_enter_stock_gate(self):
    base={'TP819_CANDIDATE_REF':m.REGISTRY+'@sha256:'+'1'*64,'TP819_CANDIDATE_CONFIG':'sha256:'+'2'*64,'TP819_CANDIDATE_APP_SHA256':'3'*64}
    m.reject_held_package_inputs(base)
    # Packaging-only correction legitimately retains the prior corrected app.
    m.reject_held_package_inputs(dict(base,TP819_CANDIDATE_APP_SHA256='02815dc70e65936ffb0fa6bb084bdf08a777203f91bf501e7937395a557072d4'))
    for key,value in [('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.HELD_INDEX),('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.HELD_AMD64_CHILD),('TP819_CANDIDATE_CONFIG',m.HELD_AMD64_CONFIG),('TP819_CANDIDATE_APP_SHA256',m.HELD_AMD64_APP),('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.PREVIOUS_INDEX),('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.HELD_UID_INDEX),('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.HELD_UID_AMD64_CHILD),('TP819_CANDIDATE_CONFIG',m.HELD_UID_AMD64_CONFIG),('TP819_CANDIDATE_REF',m.REGISTRY+'@'+m.HELD_UID_ARM64_CHILD),('TP819_CANDIDATE_CONFIG',m.HELD_UID_ARM64_CONFIG)]:
      with self.assertRaises(AssertionError):m.reject_held_package_inputs(dict(base,**{key:value}))
if __name__=='__main__':unittest.main()
