"""Exact isolated test-ref and public OCI identity guard (read-only; no tag lookup)."""
import hashlib,json,os,re,subprocess,sys,urllib.request,urllib.parse
REPO='thingspanel/thingspanel-connector-energy-data'
GITHUB_REPO='ThingsPanel/thingspanel-connector-energy-data'
REF='refs/heads/tp819/p014-v105-packaged-d033-smoke'
SOURCE='63211447bf407658ea7cac460cc84af3b54790fb'
TREE='8b5dde18c4a32c6473f5b4c75752415a75974eda'
INDEX_TYPES={'application/vnd.oci.image.index.v1+json','application/vnd.docker.distribution.manifest.list.v2+json'}
MANIFEST_TYPES={'application/vnd.oci.image.manifest.v1+json','application/vnd.docker.distribution.manifest.v2+json'}
CONFIG_TYPES={'application/vnd.oci.image.config.v1+json','application/vnd.docker.container.image.v1+json'}
FIELDS=('TP819_CANDIDATE_INDEX','TP819_AMD64_CHILD','TP819_CANDIDATE_CONFIG','TP819_CANDIDATE_APP_SHA256','TP819_CANDIDATE_VERSION')
# Test commit exact additions/changes; no production runtime paths allowed.
PATHS=set(['.github/workflows/acceptance-v1410.yml', 'ci/v1410/combined-artifact-README.md', 'ci/v1410/install.py', 'ci/v1410/reviewed_stock.py', 'ci/v1410/run.sh', 'ci/v1410/test_reviewed_stock.py', 'ci/v1410/test_verify_combined_package.py', 'ci/v1410/verify_combined_package.py', 'lab/simulator/main.go', 'lab/simulator/reviewed.go', 'lab/simulator/reviewed_test.go', 'reviewed_stock_legacy_form_test.go', 'ci/v1410/d033/acceptance.py', 'ci/v1410/d033/fixture.py', 'lab/d033-simulator/main.go', 'lab/d033-simulator/main_test.go'])
PIN_STATE='VERIFIED_IMMUTABLE_PACKAGE'
EXACT_PINS=('sha256:e57e9b03ff10acdf16b3670a4b6d08dbdb879141cdba3bb038d692d5476d50b9', 'sha256:c52c9336942e9f9d6cb674326a83d98717e4246719e828aa350906bbf6f6ec4e', 'sha256:91e66e901f0f0d34a2507e64ecded251e3449ab96a71b498eae95908d961ba1f', '0449459c463353ced5983c129275ded8f7c3dddb662faa4e44cad1ae7c7526d7', '1.0.5')
EXPECTED_ARM64='sha256:6db0cdf493676d2d2645c27f9ec5b35bf76263ad2df62f53c3f9305b3fcd6a61'
PACKAGE_RECEIPT_SHA256='e81537b617091cbcdc4467c50cfc2d0d3650454409312afb293fedf6962ff1b7'
def require(ok,category):
    if not ok: raise ValueError(category)
def is_digest(s):return isinstance(s,str) and re.fullmatch(r'sha256:[0-9a-f]{64}',s) is not None
def sha(b):return 'sha256:'+hashlib.sha256(b).hexdigest()
def inputs(env):
    require(PIN_STATE=='VERIFIED_IMMUTABLE_PACKAGE' and len(EXACT_PINS)==len(FIELDS) and is_digest(EXPECTED_ARM64) and isinstance(PACKAGE_RECEIPT_SHA256,str) and re.fullmatch(r'[0-9a-f]{64}',PACKAGE_RECEIPT_SHA256) is not None,'candidate package pins not released from HOLD')
    a={k:env.get(k,'') for k in FIELDS}
    for k in FIELDS[:3]:require(is_digest(a[k]),'bad OCI digest input')
    require(re.fullmatch(r'[0-9a-f]{64}',a[FIELDS[3]]) is not None,'bad app sha input')
    version=a[FIELDS[4]]
    require(re.fullmatch(r'(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})\.(0|[1-9][0-9]{0,8})',version) is not None,'bad candidate version')
    require(version=='1.0.5','wrong root-proposed fixture version')
    require(tuple(a[k] for k in FIELDS)==EXACT_PINS,'wrong actual candidate receipt digest tuple')
    require(len({a[k] for k in FIELDS[:3]})==3,'digest roles must be distinct')
    return a
def approved_env(env):
    require(env.get('GITHUB_ACTIONS')=='true' and env.get('RUNNER_OS')=='Linux' and env.get('RUNNER_ARCH')=='X64' and env.get('RUNNER_ENVIRONMENT')=='github-hosted','not stock hosted Linux/x64')
    require(env.get('GITHUB_REPOSITORY')==GITHUB_REPO and env.get('GITHUB_REF')==REF and env.get('GITHUB_EVENT_NAME')=='workflow_dispatch','wrong manual test ref')
    lane=env.get('TP819_LANE');require(lane in {'raw','reviewed','national','region13','RG41'},'unknown lane')
    require(env.get('TP819_RAW_PACKAGE_ONLY','')==('true' if lane=='raw' else 'false'),'raw/lane mismatch')
    require(env.get('TP819_CANDIDATE_REF')=='ghcr.io/'+REPO+'@'+env.get('TP819_AMD64_CHILD',''),'candidate ref must equal fixed child')
def source_boundary(parent,tree,paths):
    require(re.fullmatch(r'[0-9a-f]{40}',SOURCE) is not None and re.fullmatch(r'[0-9a-f]{40}',TREE) is not None and parent==SOURCE and tree==TREE,'wrong integrated runtime parent')
    require(set(paths)==PATHS,'unexpected test commit path list')
def source_gate():
    def git(*args):return subprocess.check_output(['git',*args],text=True).strip()
    head=git('rev-parse','HEAD')
    require(head==os.environ.get('GITHUB_SHA')==os.environ.get('REVIEWED_SHA'),'checkout/head mismatch')
    parents=git('rev-list','--parents','-n','1','HEAD').split()
    require(len(parents)==2 and parents[0]==head,'test ref must be one direct child')
    source_boundary(parents[1],git('rev-parse',parents[1]+'^{tree}'),git('diff','--name-only','HEAD^','HEAD').splitlines())
    require(git('status','--porcelain')=='','dirty test checkout')
    print('PASS candidate runtime parent',SOURCE,'tree',TREE,'test head',head)
def no_dups(pairs):
    out={}
    for k,v in pairs:
        require(k not in out,'duplicate manifest JSON key')
        out[k]=v
    return out
def decode(raw,digest,types,content_type,header_digest):
    require(is_digest(digest) and sha(raw)==digest and header_digest==digest,'manifest digest mismatch')
    require(0<len(raw)<=2**20,'unexpected manifest length')
    v=json.loads(raw,object_pairs_hook=no_dups)
    require(isinstance(v,dict) and v.get('schemaVersion')==2,'unsupported manifest schema')
    require(v.get('mediaType') in types and content_type==v.get('mediaType'),'unexpected manifest media type')
    return v
def descriptor(d,types=None):
    require(isinstance(d,dict) and is_digest(d.get('digest')),'invalid manifest descriptor digest')
    require(type(d.get('size')) is int and d['size']>0,'invalid descriptor size')
    if types is not None: require(d.get('mediaType') in types,'invalid descriptor media type')
def index_check(raw,idx,amd,ctype,header_digest):
    v=decode(raw,idx,INDEX_TYPES,ctype,header_digest)
    children=v.get('manifests');require(isinstance(children,list) and len(children)==2,'expected exactly two platform children')
    by={}
    for d in children:
        descriptor(d,MANIFEST_TYPES)
        p=d.get('platform');require(isinstance(p,dict) and p.get('os')=='linux','unexpected platform')
        arch=p.get('architecture');require(arch in ('amd64','arm64') and arch not in by,'unexpected or duplicate platform')
        require(p.get('variant','') in (('',) if arch=='amd64' else ('','v8')),'unexpected platform variant')
        by[arch]=d
    require(set(by)=={'amd64','arm64'} and by['amd64']['digest']==amd,'AMD64 child mismatch')
    require(by['amd64']['digest']!=by['arm64']['digest'] and idx not in [d['digest'] for d in by.values()],'index/child digests must be distinct')
    return by
def child_check(raw,d,config,ctype,header_digest):
    require(len(raw)==d['size'] and ctype==d['mediaType'],'child descriptor mismatch')
    v=decode(raw,d['digest'],MANIFEST_TYPES,ctype,header_digest)
    descriptor(v.get('config'),CONFIG_TYPES)
    require(v['config']['digest']==config,'AMD64 manifest config mismatch')
    layers=v.get('layers');require(isinstance(layers,list) and layers,'manifest has no layers')
    for layer in layers:descriptor(layer)
class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):return None
def registry_gate(a):
    # Public anonymously-scoped pull; never forwards auth on redirects or loads
    # credentials from disk. Digests only; no mutable tags or vendor endpoints.
    opener=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect())
    q=urllib.parse.urlencode({'service':'ghcr.io','scope':'repository:'+REPO+':pull'})
    with opener.open('https://ghcr.io/token?'+q,timeout=30) as r:
        token=json.loads(r.read(65536))['token']
    require(isinstance(token,str) and 0<len(token)<65536 and '\n' not in token and '\r' not in token,'invalid anonymous pull token')
    def manifest(d,types):
        request=urllib.request.Request('https://ghcr.io/v2/'+REPO+'/manifests/'+d,headers={'Accept':', '.join(sorted(types)),'Authorization':'Bearer '+token})
        with opener.open(request,timeout=30) as r:
            return r.read(2**20+1),r.headers.get_content_type(),r.headers.get('Docker-Content-Digest')
    idx,amd,cfg,app,version=(a[k] for k in FIELDS)
    raw,ctype,header=manifest(idx,INDEX_TYPES)
    by=index_check(raw,idx,amd,ctype,header)
    require(by["arm64"]["digest"]==EXPECTED_ARM64,"wrong packaged ARM64 descriptor")
    raw,ctype,header=manifest(amd,MANIFEST_TYPES)
    child_check(raw,by['amd64'],cfg,ctype,header)
    print('PASS actual reviewed package receipt binding',PACKAGE_RECEIPT_SHA256)
    print('PASS immutable OCI index',idx,'amd64 child',amd,'config',cfg,'arm64 child descriptor',by['arm64']['digest'])
    print('PASS pinned acceptance inputs candidate version',version,'expected app SHA256',app,'lane',os.environ['TP819_LANE'])
if __name__=='__main__':
    try:
        a=inputs(os.environ);approved_env(os.environ);source_gate();registry_gate(a)
    except (ValueError,KeyError,TypeError,AttributeError,OSError,subprocess.SubprocessError):
        # Registry transport and JSON content may contain sensitive values;
        # keep the failure category fixed. Never print token/response.
        print('FAIL combined final package identity gate',file=sys.stderr);sys.exit(1)
