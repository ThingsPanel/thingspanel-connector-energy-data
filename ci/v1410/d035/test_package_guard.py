"""Mocked immutable evidence and OCI checks only; no network or Docker."""
import copy,json,unittest
import package_guard as v
IDX='application/vnd.oci.image.index.v1+json'
MAN='application/vnd.oci.image.manifest.v1+json'
CFG='application/vnd.oci.image.config.v1+json'
def pack(x):return json.dumps(x,separators=(',',':')).encode()
def desc(digest,sz,typ):return {'digest':digest,'size':sz,'mediaType':typ}
class Gate(unittest.TestCase):
 def setUp(self):
    self.config='sha256:'+'3'*64
    self.child=pack({'schemaVersion':2,'mediaType':MAN,'config':desc(self.config,40,CFG),'layers':[desc('sha256:'+'4'*64,11,'application/vnd.oci.image.layer.v1.tar+gzip')]})
    self.amd=v.sha(self.child)
    a=desc(self.amd,len(self.child),MAN);a['platform']={'os':'linux','architecture':'amd64'}
    b=desc('sha256:'+'2'*64,500,MAN);b['platform']={'os':'linux','architecture':'arm64','variant':'v8'}
    self.model={'schemaVersion':2,'mediaType':IDX,'manifests':[a,b]};self.raw=pack(self.model);self.index=v.sha(self.raw)
    self.p={'state':'VERIFIED_IMMUTABLE_PACKAGE','source':v.SOURCE,'tree':v.TREE,'packaging_run':52907672169,'packaging_artifact':1,'receipt_sha256':'b'*64,'index':self.index,'amd64_child':self.amd,'amd64_config':self.config,'amd64_app_sha256':'a'*64}
    self.env=dict(GITHUB_ACTIONS='true',RUNNER_OS='Linux',RUNNER_ARCH='X64',RUNNER_ENVIRONMENT='github-hosted',GITHUB_REPOSITORY=v.GITHUB_REPO,GITHUB_REF=v.REF,GITHUB_EVENT_NAME='workflow_dispatch')
 def test_expected_hold_and_mocked_complete_evidence(self):
    if json.loads(v.PIN.read_text())['state']!='VERIFIED_IMMUTABLE_PACKAGE':
        with self.assertRaises(ValueError):v.inputs(json.loads(v.PIN.read_text()))
    self.assertEqual(v.inputs(self.p)['index'],self.index)
    for k,bad in [('state','HOLD'),('source','x'),('tree','x'),('packaging_run',1),('packaging_artifact',None),('receipt_sha256',None),('amd64_app_sha256','0'*64),('amd64_child',self.index),('index','latest')]:
        with self.subTest(k=k),self.assertRaises(ValueError):v.inputs(dict(self.p,**{k:bad}))
 def test_scope_and_override(self):
    v.approved_env(self.env);v.source_boundary(v.SOURCE,v.TREE,v.PATHS)
    for k,bad in [('RUNNER_ENVIRONMENT','self-hosted'),('GITHUB_REF','refs/heads/main'),('GITHUB_REPOSITORY','other/repo'),('GITHUB_EVENT_NAME','push'),('TP819_CANDIDATE_REF','arbitrary'),('TP819_CANDIDATE_CONFIG','override'),('TP819_CANDIDATE_APP_SHA256','override'),('TP819_RAW_PACKAGE_ONLY','true')]:
        with self.subTest(k=k),self.assertRaises(ValueError):v.approved_env(dict(self.env,**{k:bad}))
    with self.assertRaises(ValueError):v.source_boundary(v.SOURCE,v.TREE,v.PATHS|{'config.go'})
 def test_identity_and_negatives(self):
    by=v.index_check(self.raw,self.index,self.amd,IDX,self.index);v.child_check(self.child,by['amd64'],self.config,MAN,self.amd)
    with self.assertRaises(ValueError):v.index_check(self.raw,self.index,'sha256:'+'9'*64,IDX,self.index)
    with self.assertRaises(ValueError):v.child_check(self.child,by['amd64'],'sha256:'+'5'*64,MAN,self.amd)
    m=copy.deepcopy(self.model);m['manifests'][1]['platform']['architecture']='amd64';raw=pack(m)
    with self.assertRaises(ValueError):v.index_check(raw,v.sha(raw),self.amd,IDX,v.sha(raw))
if __name__=='__main__':unittest.main()
