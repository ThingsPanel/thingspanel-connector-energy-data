"""Mocked exact identity gate; no network or Docker calls."""
import copy,json,unittest
from unittest.mock import patch
from pathlib import Path
import verify_combined_package as v
IDX='application/vnd.oci.image.index.v1+json'
MAN='application/vnd.oci.image.manifest.v1+json'
CFG='application/vnd.oci.image.config.v1+json'
def pack(x):return json.dumps(x,separators=(',',':')).encode()
def desc(digest,sz,typ):return {'digest':digest,'size':sz,'mediaType':typ}
class TestGate(unittest.TestCase):
    def setUp(self):
        pins=('sha256:'+'a'*64,'sha256:'+'b'*64,'sha256:'+'c'*64,'d'*64,'1.0.5')
        mocks=dict(EXACT_PINS=pins,EXPECTED_ARM64='sha256:'+'e'*64,PACKAGE_RECEIPT_SHA256='f'*64,PIN_STATE='VERIFIED_IMMUTABLE_PACKAGE',SOURCE='a'*40,TREE='b'*40)
        for field,value in mocks.items():
            p=patch.object(v,field,value);p.start();self.addCleanup(p.stop)

        self.config='sha256:'+'3'*64
        self.child=pack({'schemaVersion':2,'mediaType':MAN,'config':desc(self.config,40,CFG),'layers':[desc('sha256:'+'4'*64,11,'application/vnd.oci.image.layer.v1.tar+gzip')]})
        self.amd=v.sha(self.child)
        a=desc(self.amd,len(self.child),MAN);a['platform']={'os':'linux','architecture':'amd64'}
        b=desc('sha256:'+'2'*64,500,MAN);b['platform']={'os':'linux','architecture':'arm64','variant':'v8'}
        self.model={'schemaVersion':2,'mediaType':IDX,'manifests':[a,b]}
        self.raw=pack(self.model);self.index=v.sha(self.raw)
        self.env=dict(zip(v.FIELDS,v.EXACT_PINS))
        self.env.update(GITHUB_ACTIONS='true',RUNNER_OS='Linux',RUNNER_ARCH='X64',RUNNER_ENVIRONMENT='github-hosted',GITHUB_REPOSITORY=v.GITHUB_REPO,GITHUB_REF=v.REF,GITHUB_EVENT_NAME='workflow_dispatch',TP819_LANE='raw',TP819_RAW_PACKAGE_ONLY='true',TP819_CANDIDATE_REF='ghcr.io/'+v.REPO+'@'+v.EXACT_PINS[1])
    def test_success(self):
        self.assertEqual(v.inputs(self.env)['TP819_CANDIDATE_VERSION'],'1.0.5')
        v.approved_env(self.env);v.source_boundary(v.SOURCE,v.TREE,v.PATHS)
        by=v.index_check(self.raw,self.index,self.amd,IDX,self.index)
        v.child_check(self.child,by['amd64'],self.config,MAN,self.amd)
        for lane in ('reviewed','national','region13','RG41'):
            env=dict(self.env,TP819_LANE=lane,TP819_RAW_PACKAGE_ONLY='false');v.approved_env(env)
    def test_missing_or_arbitrary_input(self):
        for key in v.FIELDS:
            with self.subTest(key=key):
                env=dict(self.env);env.pop(key)
                with self.assertRaises(ValueError):v.inputs(env)
        for key,value in [
            ('TP819_CANDIDATE_INDEX','sha256:'+'9'*64),('TP819_CANDIDATE_INDEX','latest'),('TP819_AMD64_CHILD','ghcr.io/evil:tag'),('TP819_CANDIDATE_CONFIG','sha256:'+'Z'*64),
            ('TP819_CANDIDATE_APP_SHA256','a'*63),('TP819_CANDIDATE_VERSION','1.0.2'),('TP819_CANDIDATE_VERSION','1.0.3'),
            ('TP819_CANDIDATE_VERSION','v1.0.4'),('TP819_CANDIDATE_VERSION','01.0.4'),('TP819_AMD64_CHILD',self.index)]:
            with self.subTest(key=key,value=value):
                with self.assertRaises(ValueError):v.inputs(dict(self.env,**{key:value}))
    def test_exact_d033_profile_vouchers(self):
        from d033.fixture import config,voucher,number,PROFILES
        self.assertEqual(set(PROFILES),{'national','region13','RG41'})
        self.assertEqual(len({number(k) for k in PROFILES}),3)
        for k in PROFILES:
            c=config(k)
            self.assertLessEqual(len(voucher(k).encode()),999)
            self.assertEqual(c['source_id'],PROFILES[k][1])
            self.assertEqual(c['unit_value'] if 'unit_value' in c else c['input_unit'],'gCO2/kWh')
    def test_unpinned_package_hold(self):
        with patch.object(v,'PIN_STATE','HOLD_NO_VERIFIED_PACKAGE'):
            with self.assertRaises(ValueError):v.inputs(self.env)
    def test_wrong_context(self):
        for key,val in [('GITHUB_REPOSITORY','other/repo'),('GITHUB_REF','refs/heads/main'),('GITHUB_EVENT_NAME','push'),('RUNNER_ARCH','ARM64'),('TP819_LANE','unknown'),('TP819_LANE','d006'),('TP819_RAW_PACKAGE_ONLY','false'),('TP819_CANDIDATE_REF','ghcr.io/other/repo@'+self.amd)]:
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
    def test_workflow_and_shell_static(self):
        root=Path(__file__).resolve().parents[2]
        flow=(root/'.github/workflows/acceptance-v1410.yml').read_text()
        shell=(root/'ci/v1410/run.sh').read_text()
        self.assertIn('matrix:\n        lane: [raw, reviewed, national, region13, RG41]',flow)
        self.assertIn('permissions:\n  contents: read',flow)
        self.assertIn('fail-fast: false',flow)
        self.assertIn('fetch-depth: 0',flow)
        self.assertEqual(flow.count('required: true'),6)
        self.assertNotIn('pull_request:',flow);self.assertNotIn('push:',flow)
        self.assertIn(v.REF,flow);self.assertIn(v.REF,shell)
        self.assertNotIn('build-production-image',shell)
        self.assertNotIn('docker push',shell);self.assertNotIn('docker login',shell)
        self.assertIn('if ((!RAW_ONLY)); then',shell)
        self.assertIn('activation_evidence.py" --require-raw',shell)
        self.assertIn('cmp "$BASE/private/base-app.bin" "$BASE/private/ca-app.bin"',shell)
        self.assertNotIn('actual-d006-single-readback',shell)
        self.assertIn('actual-tempo-readback-unbind',shell)
        self.assertIn('actual-reviewed-readback-unbind',shell)
        self.assertNotIn('actual-tenant-discovery-bind',shell)
if __name__=='__main__':unittest.main()
