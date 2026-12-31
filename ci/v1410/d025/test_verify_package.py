"""Mocked exact identity gate; no network or Docker calls."""
import copy,json,unittest
from pathlib import Path
import verify_package as v
from unittest.mock import patch
IDX='application/vnd.oci.image.index.v1+json'
MAN='application/vnd.oci.image.manifest.v1+json'
CFG='application/vnd.oci.image.config.v1+json'
def pack(x):return json.dumps(x,separators=(',',':')).encode()
def desc(digest,sz,typ):return {'digest':digest,'size':sz,'mediaType':typ}
class TestGate(unittest.TestCase):
    def setUp(self):
        self.config='sha256:'+'3'*64
        self.child=pack({'schemaVersion':2,'mediaType':MAN,'config':desc(self.config,40,CFG),'layers':[desc('sha256:'+'4'*64,11,'application/vnd.oci.image.layer.v1.tar+gzip')]})
        self.amd=v.sha(self.child)
        a=desc(self.amd,len(self.child),MAN);a['platform']={'os':'linux','architecture':'amd64'}
        b=desc('sha256:'+'2'*64,500,MAN);b['platform']={'os':'linux','architecture':'arm64','variant':'v8'}
        self.model={'schemaVersion':2,'mediaType':IDX,'manifests':[a,b]}
        self.raw=pack(self.model);self.index=v.sha(self.raw)
        self.env=dict(zip(v.FIELDS,(self.index,self.amd,self.config,'a'*64,'1.0.0')))
        self.env.update(GITHUB_ACTIONS='true',RUNNER_OS='Linux',RUNNER_ARCH='X64',GITHUB_REPOSITORY=v.GITHUB_REPO,GITHUB_REF=v.REF,GITHUB_EVENT_NAME='workflow_dispatch',TP819_D025_KIND='public',RUNNER_ENVIRONMENT='github-hosted',TP819_RAW_PACKAGE_ONLY='false',TP819_CANDIDATE_REF='ghcr.io/'+v.REPO+'@'+self.amd)
    def test_success(self):
        pins={k:self.env[k] for k in v.FIELDS}
        with patch.object(v,'PIN',pins):self.assertEqual(v.inputs(self.env)['TP819_CANDIDATE_VERSION'],'1.0.0')
        v.approved_env(self.env);v.source_boundary(v.SOURCE,v.TREE,v.PATHS)
        by=v.index_check(self.raw,self.index,self.amd,IDX,self.index)
        v.child_check(self.child,by['amd64'],self.config,MAN,self.amd)
        with patch.object(v,'PIN',None),self.assertRaises(ValueError):v.inputs(self.env)
    def test_actual_package_inputs_locked(self):
        self.assertIsNotNone(v.PIN)
        self.assertEqual(v.inputs(v.PIN),v.PIN)
        self.assertTrue(v.is_digest(v.ARM_CHILD))
        with self.assertRaises(ValueError):v.inputs(dict(v.PIN,TP819_CANDIDATE_APP_SHA256='0'*64))
    def test_missing_or_arbitrary_input(self):
        pins={k:self.env[k] for k in v.FIELDS}
        with patch.object(v,'PIN',pins):
            for key in v.FIELDS:
                with self.subTest(key=key):
                    env=dict(self.env);env.pop(key)
                    with self.assertRaises(ValueError):v.inputs(env)
            for key,value in [
                ('TP819_CANDIDATE_INDEX','latest'),('TP819_CANDIDATE_INDEX','sha256:'+'9'*64),('TP819_AMD64_CHILD','ghcr.io/evil:tag'),('TP819_CANDIDATE_CONFIG','sha256:'+'Z'*64),
                ('TP819_CANDIDATE_APP_SHA256','a'*63),('TP819_CANDIDATE_APP_SHA256','b'*64),('TP819_CANDIDATE_VERSION','1.0.2'),('TP819_CANDIDATE_VERSION','1.0.4'),
                ('TP819_CANDIDATE_VERSION','v1.0.0'),('TP819_CANDIDATE_VERSION','01.0.0'),('TP819_AMD64_CHILD',self.index)]:
                with self.subTest(key=key,value=value):
                    with self.assertRaises(ValueError):v.inputs(dict(self.env,**{key:value}))
    def test_wrong_context(self):
        for key,val in [('GITHUB_REPOSITORY','other/repo'),('GITHUB_REF','refs/heads/main'),('GITHUB_EVENT_NAME','push'),('RUNNER_ARCH','ARM64'),('TP819_D025_KIND','unknown'),('TP819_RAW_PACKAGE_ONLY','true'),('TP819_CANDIDATE_REF','ghcr.io/other/repo@'+self.amd)]:
            with self.subTest(key=key):
                with self.assertRaises(ValueError):v.approved_env(dict(self.env,**{key:val}))
        for parent,tree,paths in [('bad',v.TREE,v.PATHS),(v.SOURCE,'bad',v.PATHS),(v.SOURCE,v.TREE,v.PATHS|{'config.go'})]:
            with self.assertRaises(ValueError):v.source_boundary(parent,tree,paths)
    def test_bad_index(self):
        for a in ('digest','platform','duplicate','size','media','extra'):
            m=copy.deepcopy(self.model)
            if a=='digest':m['manifests'][0]['digest']='sha256:'+'9'*64
            elif a=='platform':m['manifests'][0]['platform']['os']='windows'
            elif a=='duplicate':m['manifests'][1]['platform']['architecture']='amd64'
            elif a=='size':m['manifests'][0]['size']=True
            elif a=='media':m['manifests'][0]['mediaType']='bad'
            else:m['manifests'].append(m['manifests'][0])
            raw=pack(m);digest=v.sha(raw)
            with self.subTest(a=a):
                with self.assertRaises(ValueError):v.index_check(raw,digest,self.amd,IDX,digest)
        with self.assertRaises(ValueError):v.index_check(self.raw,self.index,self.amd,IDX,'sha256:'+'0'*64)
        with self.assertRaises(ValueError):v.index_check(self.raw+b' ',self.index,self.amd,IDX,self.index)
        raw=b'{"schemaVersion":2,"schemaVersion":2,"mediaType":"'+IDX.encode()+b'"}';digest=v.sha(raw)
        with self.assertRaises(ValueError):v.index_check(raw,digest,self.amd,IDX,digest)
    def test_bad_child_config(self):
        d=self.model['manifests'][0]
        with self.assertRaises(ValueError):v.child_check(self.child,d,'sha256:'+'8'*64,MAN,self.amd)
        with self.assertRaises(ValueError):v.child_check(self.child,dict(d,size=5),self.config,MAN,self.amd)
        with self.assertRaises(ValueError):v.child_check(self.child,d,self.config,MAN,'sha256:'+'0'*64)
    def test_workflow_static(self):
        root=Path(__file__).resolve().parents[3]
        flow=(root/'.github/workflows/acceptance-v1410.yml').read_text()
        self.assertIn('permissions:\n  contents: read',flow)
        self.assertIn(v.REF,flow)
        self.assertNotIn('pull_request:',flow)
        self.assertNotIn('push:',flow)
        self.assertNotIn('docker login',flow)
        self.assertIn('verify_package.py',flow)
if __name__=='__main__':unittest.main()
