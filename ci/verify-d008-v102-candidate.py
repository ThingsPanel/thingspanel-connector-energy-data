#!/usr/bin/env python3
"""Verify exact existing P014 source OCI candidate, both architectures. No device execution."""
import hashlib,json,os,pathlib,re,struct,subprocess,sys,tempfile,urllib.error,urllib.parse,urllib.request
REPO='thingspanel/thingspanel-connector-energy-data'
REGISTRY='ghcr.io/'+REPO
SOURCE='1ea8c56896980056382088bc0b9166c49cafad01'
TREE='5b2539eff428e6aabb5939fd7d3084395040551b'
ARCHES={'amd64':62,'arm64':183}
PREVIOUS_INDEX='sha256:4a5467b99abac8c6109ad3da276e8bdfa28c7c8afe87981f955c58d0f574dd01'
# Earlier immutable candidate was built before the contract expiry fix. Never
# move its unique tag or use it as the corrected 1.0.2 package.
HELD_INDEX='sha256:c06a0ead191e21af1958a7056401a10b99033c73d4b5b6c4fa2a3871325cd9ce'
HELD_TAG='candidate-1.0.2-c37b60b0b9eb7b3bfb597d3f1b9f7fe5ed4c1cbf-52430863958-1'
HELD_AMD64_CHILD='sha256:e892006f4b5b4996f7c0c6e44ed58dfaf7e11ab12e7db57bb94f37aaa416b35b'
HELD_AMD64_CONFIG='sha256:72e6245798265104c32553b4d6ee43b99365b9cd3d2f98b0d3e9de056c723284'
HELD_AMD64_APP='93344ded94d479712802982aed564020687a3ff36796deb008fc977bf5eb2902'
# The second held candidate has corrected application logic but uses an
# image UID incompatible with the official archive validator. The new
# package can legitimately contain the same app bytes; only its old image
# refs/config are forbidden.
HELD_UID_INDEX='sha256:f7d0fa01cdb45dd4df4e4769b69abd178e5500966495c14db492a38a3e440752'
HELD_UID_TAG='candidate-1.0.2-41bff6ee5375166aca9affb04eef306f6d1f6967-52433759659-1'
HELD_UID_AMD64_CHILD='sha256:d120774d5aee81d8b22031a1bb551152fa7a4fd2523b42d7f7ad24ed24a9118e'
HELD_UID_AMD64_CONFIG='sha256:f0e6bc56cb71efdbb16edcb9627b5f0a3fa9a55e8b08d43dca8474520b76d2f5'
HELD_UID_ARM64_CHILD='sha256:e7cd32704f62b008d183bbd804c718e16469202e6ff80cfed738cd06cbb1f809'
HELD_UID_ARM64_CONFIG='sha256:018cbb970935d15308bfd90c3578a6e9f4957dcd857111dd6dda9ed7f1cfe32c'
REVIEW_PATHS={
 '.github/workflows/build-d008-v102-candidate.yml',
 'ci/test_verify_d008_v102_candidate.py',
 'ci/v1410/README.md',
 'ci/verify-d008-v102-candidate.py',
}
def approved_dispatch(env):
    assert env.get('GITHUB_REPOSITORY')=='ThingsPanel/thingspanel-connector-energy-data'
    assert env.get('GITHUB_EVENT_NAME')=='workflow_dispatch' and env.get('GITHUB_REF')=='refs/heads/main'
    revision=env.get('GITHUB_SHA','')
    assert re.fullmatch(r'[0-9a-f]{40}',revision) and env.get('APPROVED_REVISION')==revision
    return revision
def reject_held_package_inputs(env):
    ref=env.get('TP819_CANDIDATE_REF','')
    config=env.get('TP819_CANDIDATE_CONFIG','')
    app=env.get('TP819_CANDIDATE_APP_SHA256','')
    if ref or config or app:
        assert ref not in {REGISTRY+'@'+x for x in (HELD_INDEX,HELD_AMD64_CHILD,HELD_UID_INDEX,HELD_UID_AMD64_CHILD,HELD_UID_ARM64_CHILD,PREVIOUS_INDEX)}
        assert config not in (HELD_AMD64_CONFIG,HELD_UID_AMD64_CONFIG,HELD_UID_ARM64_CONFIG,'sha256:64fab3c7e45f28669f549ea968347483160cda212a8dd0f220b9871e3cf701c8')
        assert app!=HELD_AMD64_APP

def review_guard(path,env):
    approved=approved_dispatch(env)
    reject_held_package_inputs(env)
    def git(*args):return subprocess.check_output(['git','-C',str(path),*args])
    assert git('rev-parse','HEAD').decode().strip()==approved
    assert not git('status','--porcelain','--untracked-files=all')
    assert git('rev-parse',SOURCE+'^{tree}').decode().strip()==TREE
    subprocess.run(['git','-C',str(path),'merge-base','--is-ancestor',SOURCE,approved],check=True)
    changed=set(git('diff','--name-only','-z',SOURCE,approved).decode().rstrip('\0').split('\0'))
    assert changed==REVIEW_PATHS
    print('PASS approved main dispatch, exact reviewed checkout and only four allowed nonproduction paths')

def verify_previous_registry(token):
    accept='application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json'
    def get(ref):
        req=urllib.request.Request(f'https://ghcr.io/v2/{REPO}/manifests/{ref}',headers={'Authorization':'Bearer '+token,'Accept':accept})
        with urllib.request.urlopen(req,timeout=30) as r:return r.headers.get('Docker-Content-Digest'),r.read(2**20)
    observed,raw=get(PREVIOUS_INDEX)
    assert observed==PREVIOUS_INDEX and digest(raw)==PREVIOUS_INDEX
    verify_index(json.loads(raw))
    # The previously published 1.0.1 is digest-addressed; direct tag was
    # verified absent. Fail closed if a separate version tag appears.
    try:
        get('1.0.1')
    except urllib.error.HTTPError as e:
        if e.code!=404:raise
    else:
        raise RuntimeError('unexpected existing 1.0.1 literal tag; review required')
    print('PASS previous approved 1.0.1 immutable index unchanged; literal 1.0.1 tag remains absent')

def verify_held_registry(token):
    accept='application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json'
    def get(ref,expected):
        req=urllib.request.Request(f'https://ghcr.io/v2/{REPO}/manifests/{ref}',headers={'Authorization':'Bearer '+token,'Accept':accept})
        with urllib.request.urlopen(req,timeout=30) as r:
            raw=r.read(2**20)
            assert r.headers.get('Docker-Content-Digest')==expected and digest(raw)==expected
        verify_index(json.loads(raw))
        return raw
    for tag,index in ((HELD_TAG,HELD_INDEX),(HELD_UID_TAG,HELD_UID_INDEX)):
        assert get(tag,index)==get(index,index)
    print('PASS both earlier held candidate unique tags and immutable indexes unchanged; not reused')
def sha(raw): return hashlib.sha256(raw).hexdigest()
def digest(raw): return 'sha256:'+sha(raw)
def expected_digest(s): return isinstance(s,str) and re.fullmatch(r'sha256:[0-9a-f]{64}',s)
def verify_index(index):
    children=index['manifests']
    assert sorted((x['platform']['os'],x['platform']['architecture']) for x in children)==[('linux','amd64'),('linux','arm64')]
    assert all(expected_digest(x['digest']) for x in children) and len({x['digest'] for x in children})==2
    return {x['platform']['architecture']:x['digest'] for x in children}
def verify_config(x,arch,cfg):
    c=x['Config']
    assert x['Id']==cfg and x['Os']=='linux' and x['Architecture']==arch
    # Exact restored production UID/GID matches the official archive validator.
    assert c['User']=='65534:65534' and c['Entrypoint']==['/app'] and not c.get('Labels') and not c.get('Volumes') and not c.get('OnBuild')
    assert c.get('Env')==['PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin']
    layers=x['RootFS']['Layers']
    assert layers and all(expected_digest(d) for d in layers)
    return layers
def verify_files(root,source,arch):
    expected={f:pathlib.Path(source)/f for f in ('LICENSE','LICENSE_SCOPE.md','NOTICE')}
    expected.update({'third-party/'+f.relative_to(source/'licenses').as_posix():f for f in (source/'licenses').rglob('*') if f.is_file()})
    licenses=root/'licenses'
    actual={f.relative_to(licenses).as_posix() for f in licenses.rglob('*') if f.is_file()}
    assert actual==set(expected)
    h={}
    for name,orig in expected.items():
        raw=orig.read_bytes()
        assert raw and (licenses/name).read_bytes()==raw
        h[name]=sha(raw)
    assert {'third-party/Go-stdlib-LICENSE','third-party/Go-stdlib-PATENTS'}<=set(h)
    app=(root/'app').read_bytes()
    assert app[:4]==b'\x7fELF' and app[4:6]==bytes([2,1]) and struct.unpack_from('<H',app,18)[0]==ARCHES[arch]
    return h,sha(app)

def main():
    approved_dispatch(os.environ)
    source=pathlib.Path('source')
    assert subprocess.check_output(['git','-C',source,'rev-parse','HEAD'],text=True).strip()==SOURCE
    assert subprocess.check_output(['git','-C',source,'rev-parse','HEAD^{tree}'],text=True).strip()==TREE
    assert os.environ['TP819_P014_SOURCE']==SOURCE and os.environ['TP819_P014_TREE']==TREE
    index_digest=os.environ['DIGEST'];tag=os.environ['CANDIDATE_TAG']
    assert expected_digest(index_digest) and index_digest not in (PREVIOUS_INDEX,HELD_INDEX,HELD_UID_INDEX)
    assert tag==f'{REGISTRY}:candidate-1.0.2-{SOURCE}-{os.environ["GITHUB_RUN_ID"]}-{os.environ["GITHUB_RUN_ATTEMPT"]}'
    q=urllib.parse.urlencode({'scope':f'repository:{REPO}:pull','service':'ghcr.io'})
    with urllib.request.urlopen('https://ghcr.io/token?'+q,timeout=20) as r: token=json.load(r)['token']
    verify_previous_registry(token)
    verify_held_registry(token)
    accept=', '.join(('application/vnd.oci.image.index.v1+json','application/vnd.docker.distribution.manifest.list.v2+json','application/vnd.oci.image.manifest.v1+json','application/vnd.docker.distribution.manifest.v2+json'))
    def manifest(ref,expected):
        req=urllib.request.Request(f'https://ghcr.io/v2/{REPO}/manifests/{ref}',headers={'Authorization':'Bearer '+token,'Accept':accept})
        with urllib.request.urlopen(req,timeout=30) as r:
            raw=r.read(2**20)
            assert r.headers['Docker-Content-Digest']==expected
        assert digest(raw)==expected
        return json.loads(raw)
    index=manifest(tag.split(':',1)[1],index_digest)
    assert manifest(index_digest,index_digest)==index
    children=verify_index(index)
    out={'version':'1.0.2','source':SOURCE,'tree':TREE,'tag':tag,'index_digest':index_digest,'image':REGISTRY+'@'+index_digest,'verification':'actual registry digest, child pull, image config/diffids/app/license bytes; not stock/hardware/market release','architectures':{}}
    for arch,child in children.items():
        m=manifest(child,child);cfg=m['config']['digest'];assert expected_digest(cfg)
        child_ref=REGISTRY+'@'+child
        req=urllib.request.Request(f'https://ghcr.io/v2/{REPO}/blobs/{cfg}',headers={'Authorization':'Bearer '+token})
        with urllib.request.urlopen(req,timeout=30) as r:raw=r.read(2**20)
        assert digest(raw)==cfg
        actual_cfg=json.loads(raw)
        assert actual_cfg['architecture']==arch and actual_cfg['os']=='linux'
        subprocess.run(['docker','pull','--platform','linux/'+arch,child_ref],check=True)
        image=json.loads(subprocess.check_output(['docker','image','inspect',child_ref]))[0]
        layers=verify_config(image,arch,cfg)
        assert actual_cfg['rootfs']['diff_ids']==layers and len(m['layers'])==len(layers)
        cid=subprocess.check_output(['docker','create','--platform','linux/'+arch,child_ref],text=True).strip()
        assert re.fullmatch(r'[0-9a-f]{64}',cid)
        try:
            with tempfile.TemporaryDirectory() as dest:
                p=pathlib.Path(dest)
                subprocess.run(['docker','cp',cid+':/licenses',str(p/'licenses')],check=True)
                subprocess.run(['docker','cp',cid+':/app',str(p/'app')],check=True)
                licenses,app=verify_files(p,source,arch)
        finally:subprocess.run(['docker','rm',cid],check=True,stdout=subprocess.DEVNULL)
        out['architectures'][arch]={'child_digest':child,'config_digest':cfg,'diff_ids':layers,'user':image['Config']['User'],'entrypoint':['/app'],'licenses_sha256':licenses,'app_sha256':app,'pulled_exact':True}
        print('PASS',arch,'actual child/config, diff_ids, ELF and all license bytes')
    pathlib.Path('candidate-evidence.json').write_text(json.dumps(out,indent=2,sort_keys=True)+'\n')
if __name__=='__main__':
    if len(sys.argv)==3 and sys.argv[1]=='--review-guard':
        review_guard(pathlib.Path(sys.argv[2]),os.environ)
    elif sys.argv[1:]==['--previous-registry']:
        q=urllib.parse.urlencode({'scope':f'repository:{REPO}:pull','service':'ghcr.io'})
        with urllib.request.urlopen('https://ghcr.io/token?'+q,timeout=20) as r:token=json.load(r)['token']
        verify_previous_registry(token)
        verify_held_registry(token)
    elif len(sys.argv)==1:main()
    else:raise SystemExit('invalid verification mode')
