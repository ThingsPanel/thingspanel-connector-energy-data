"""Exact isolated test-ref and public OCI identity guard (read-only; no tag lookup)."""
import hashlib,json,os,re,subprocess,sys,urllib.request,urllib.parse
REPO='thingspanel/thingspanel-connector-energy-data'
GITHUB_REPO='ThingsPanel/thingspanel-connector-energy-data'
REF='refs/heads/tp819/p014-d035-combined-package-stock'
SOURCE='4d2fbdcc4ad363a0afea6e5fdf79ad53966362fe'
TREE='fd6a05faceff4250bd5b1a748c8e2bbfe4c3d2c2'
INDEX_TYPES={'application/vnd.oci.image.index.v1+json','application/vnd.docker.distribution.manifest.list.v2+json'}
MANIFEST_TYPES={'application/vnd.oci.image.manifest.v1+json','application/vnd.docker.distribution.manifest.v2+json'}
CONFIG_TYPES={'application/vnd.oci.image.config.v1+json','application/vnd.docker.container.image.v1+json'}
FIELDS=('index','amd64_child','amd64_config','amd64_app_sha256')
PIN=__import__('pathlib').Path(__file__).with_name('package-pins.json')
PATHS={'.github/workflows/acceptance-v1410.yml','ci/v1410/d035/README.md','ci/v1410/d035/acceptance.py','ci/v1410/d035/fixture.py','ci/v1410/d035/prepare.py','ci/v1410/d035/test_contract.py','ci/v1410/d035/package_guard.py','ci/v1410/d035/package-pins.json','ci/v1410/d035/test_package_guard.py','lab/d035-simulator/main.go','lab/d035-simulator/main_test.go'}
def require(ok,category):
    if not ok: raise ValueError(category)
def is_digest(s):return isinstance(s,str) and re.fullmatch(r'sha256:[0-9a-f]{64}',s) is not None
def sha(b):return 'sha256:'+hashlib.sha256(b).hexdigest()
def inputs(p):
    require(set(p)=={'state','source','tree','packaging_run','packaging_artifact','receipt_sha256',*FIELDS},'invalid package pin schema')
    require(p['state']=='VERIFIED_IMMUTABLE_PACKAGE' and p['source']==SOURCE and p['tree']==TREE and p['packaging_run']==52907672169,'unverified package evidence')
    require(type(p['packaging_artifact']) is int and p['packaging_artifact']>0 and re.fullmatch(r'[0-9a-f]{64}',p['receipt_sha256'] or '') is not None,'invalid package receipt')
    a={k:p[k] for k in FIELDS}
    for k in FIELDS[:3]:require(is_digest(a[k]) and int(a[k][7:],16)>0,'bad OCI digest input')
    require(re.fullmatch(r'[0-9a-f]{64}',a[FIELDS[3]] or '') is not None and int(a[FIELDS[3]],16)>0,'bad app sha input')
    require(len({a[k] for k in FIELDS[:3]})==3,'digest roles must be distinct')
    return a
def approved_env(env):
    require(env.get('GITHUB_ACTIONS')=='true' and env.get('RUNNER_OS')=='Linux' and env.get('RUNNER_ARCH')=='X64' and env.get('RUNNER_ENVIRONMENT')=='github-hosted','not stock hosted Linux/x64')
    require(env.get('GITHUB_REPOSITORY')==GITHUB_REPO and env.get('GITHUB_REF')==REF and env.get('GITHUB_EVENT_NAME')=='workflow_dispatch','wrong manual test ref')
    require(all(not env.get(k) for k in ('TP819_CANDIDATE_REF','TP819_CANDIDATE_CONFIG','TP819_CANDIDATE_APP_SHA256')) and env.get('TP819_RAW_PACKAGE_ONLY','false')=='false','external package override forbidden')
def source_boundary(parent,tree,paths):
    require(parent==SOURCE and tree==TREE,'wrong integrated runtime parent')
    require(set(paths)==PATHS,'unexpected test commit path list')
def source_gate():
    def git(*args):return subprocess.check_output(['git',*args],text=True).strip()
    head=git('rev-parse','HEAD')
    require(head==os.environ.get('GITHUB_SHA'),'checkout/head mismatch')
    parents=git('rev-list','--parents','-n','1','HEAD').split()
    require(len(parents)==2 and parents[0]==head,'test ref must be one direct child')
    source_boundary(parents[1],git('rev-parse','HEAD^'+'^{tree}'),git('diff','--name-only','HEAD^','HEAD').splitlines())
    require(git('status','--porcelain','--untracked-files=no')=='','dirty test checkout')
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
    idx,amd,cfg,app=(a[k] for k in FIELDS)
    raw,ctype,header=manifest(idx,INDEX_TYPES)
    by=index_check(raw,idx,amd,ctype,header)
    raw,ctype,header=manifest(amd,MANIFEST_TYPES)
    child_check(raw,by['amd64'],cfg,ctype,header)
    print('PASS immutable OCI index',idx,'amd64 child',amd,'config',cfg,'arm64 child descriptor',by['arm64']['digest'])
    print('PASS immutable package pinned app SHA256',app,'packaging run 52907672169')
if __name__=='__main__':
    try:
        p=json.loads(PIN.read_text(),object_pairs_hook=no_dups);a=inputs(p);approved_env(os.environ);source_gate();registry_gate(a)
    except (ValueError,KeyError,TypeError,AttributeError,OSError,subprocess.SubprocessError):
        # Registry transport and JSON content may contain sensitive values;
        # keep the failure category fixed. Never print token/response.
        print('FAIL combined final package identity gate',file=sys.stderr);sys.exit(1)
