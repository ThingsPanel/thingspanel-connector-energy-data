#!/usr/bin/env python3
"""Branch-only P014 D033 1.0.5 candidate packaging, immutable registry verification (no execution)."""
import hashlib
import json
import os
import pathlib
import re
import struct
import subprocess
import sys
import tempfile
import time
import urllib.error
import urllib.parse
import urllib.request

REPO = "thingspanel/thingspanel-connector-energy-data"
REGISTRY = "ghcr.io/" + REPO
BRANCH = "refs/heads/tp819/p014-d033-v105-package-candidate"
SOURCE = "63211447bf407658ea7cac460cc84af3b54790fb"
TREE = "8b5dde18c4a32c6473f5b4c75752415a75974eda"
DOCKERFILE_SHA = "0215b3f023bc2add4161aa69c63ea7f6c3819c024c881958ee7369f5f81e403a"
MODULE_SHA = {"go.mod":"7792c2a01830e2761d60d2a3e71a3b357ce7f4dbb4cf95a2906f9be6e03555ee","go.sum":"f81b870d0892f8876d749c79e0253d209d79a4ba4bb64159f2fc50548de35ae2"}
ARCHES = {"amd64":62, "arm64":183}
PREVIOUS_TAGS = {
 "candidate-d730507":"sha256:0ea9bc85ff980ad2ee62ab99907ede846b3a82698f5957006002fdbb4cd4ff11",
 "candidate-58c3955":"sha256:3de56605d8a51446fbc436536dafad6e0655f772f2a1e4be974b0175ac8db787",
 "candidate-1.0.1-f0f5a779909a7f6e3ea5e6125416bf285737a1f4":"sha256:4a5467b99abac8c6109ad3da276e8bdfa28c7c8afe87981f955c58d0f574dd01",
 "candidate-1.0.2-c37b60b0b9eb7b3bfb597d3f1b9f7fe5ed4c1cbf-52430863958-1":"sha256:c06a0ead191e21af1958a7056401a10b99033c73d4b5b6c4fa2a3871325cd9ce",
 "candidate-1.0.2-41bff6ee5375166aca9affb04eef306f6d1f6967-52433759659-1":"sha256:f7d0fa01cdb45dd4df4e4769b69abd178e5500966495c14db492a38a3e440752",
 "candidate-1.0.2-1ea8c56896980056382088bc0b9166c49cafad01-52438361618-1":"sha256:8e17636414f5ec329cffe3becb5f2f5d565a2de11e0e0f35fb7ad8b7e1efe059",
 "candidate-combined-197e2129a85c1a335c4b3f497a27244093461b5a-52886843907-1":"sha256:01276571aed57346059321d95cacbd3ccf9c6b207e7474cfc1bbed2610a41563",
 "candidate-combined-4d2fbdcc4ad363a0afea6e5fdf79ad53966362fe-52907672169-1":"sha256:66509dffa314e75823a3eb5fb8c27f5d61c0d9e8ae297f7807e317caafadd53f",
}
VERSION = "1.0.5"  # provisional candidate only
EXPECTED_AMD64_APP = "0449459c463353ced5983c129275ded8f7c3dddb662faa4e44cad1ae7c7526d7"
EXPECTED_TREE = "8b5dde18c4a32c6473f5b4c75752415a75974eda"
PRIOR_APPROVED = "sha256:01276571aed57346059321d95cacbd3ccf9c6b207e7474cfc1bbed2610a41563"
APPROVED = "sha256:66509dffa314e75823a3eb5fb8c27f5d61c0d9e8ae297f7807e317caafadd53f"
PRIOR_APPROVED_CHILD = {"amd64": "sha256:caf864537bfe3d8cbaa32212e50f7f3226aba605cca88afcff4b4ab90e8ff51d", "arm64": "sha256:2b071e4647af43a62f96833d8dfde9ef2d928e4567520949f3d391b039f2c538"}
PRIOR_APPROVED_CONFIG = {"amd64": "sha256:3060431789ea2a3d8c7d9d9e96ca94907c036d685102d4652733e154814b236e", "arm64": "sha256:90aadf19ff9bac01526b0cfefdf35e64374326c50ea5e7fa06e9a49c62ff2c0b"}
PRIOR_APPROVED_APP = {"amd64": "d40549b781d1acc0afdd7c5f5fddff7d0edfe7ab3d45532da0722707524df6c2", "arm64": "fa4a0cda69961e6579ff5aec304e9c49b2a6221ea727c8c7e4a3223c8722918b"}
APPROVED_CHILD = {"amd64": "sha256:65f7d994c767e82becf726b70087ef6d27e5daf8aace3b6ce77ed924f4f04919", "arm64": "sha256:394c34f4b74034402f0dfb7ae7816e496825dfbd25c3e9787761732d585139d7"}
APPROVED_CONFIG = {"amd64": "sha256:6b657b9120399fd641740b288d02d532cd0e40c75c40ead2869e1e7326786b87", "arm64": "sha256:89bebbf6cbc889db696e2046c70f83ee1500a73d5b8f6f9526524ced85dca4ac"}
APPROVED_APP = {"amd64": "e5d5538e528c3c28ff10fb310785b34e22a1fce769695df0aa17b8e1258e1e1a", "arm64": "4cfbab5559fb05f02b144dd6fa5dc1fcb624b8ad86718175736ef2faac13ef18"}
REVIEW_PATHS = {".github/workflows/build-d008-v102-candidate.yml","ci/verify-p014-d033-v105-candidate.py","ci/test_verify_p014_d033_v105_candidate.py"}
BASES = {
 "golang:1.22-alpine": {
  "repository":"library/golang", "index":"sha256:1699c10032ca2582ec89a24a1312d986a3f094aed3d5c1147b19880afe40e052",
  "children":{"amd64":"sha256:6d405dfc5fdf3a45df1529cf060b920041f52ce523487e0f36f02765af294a51","arm64":"sha256:7030196c59858ca8942e85aa2f68599240d58282ee35eb795609738a1e242c1f"},
  "configs":{"amd64":"sha256:4129f51f28c9ae5de799b958ba2aaa8f92f26cc7bf47c107891673fe4b516c03","arm64":"sha256:dc60353fc271af9976f3dac99fe351ce2471345b2ade8ee8acb70da6e39b99fe"},
 },
 "alpine:3.20": {
  "repository":"library/alpine","index":"sha256:d9e853e87e55526f6b2917df91a2115c36dd7c696a35be12163d44e6e2a4b6bc",
  "children":{"amd64":"sha256:c64c687cbea9300178b30c95835354e34c4e4febc4badfe27102879de0483b5e","arm64":"sha256:45e09956dc667c5eff3583c9d94830261fb1ca0be10a0a7db36266edf5de9e1d"},
  "configs":{"amd64":"sha256:bf8527eb54c3680e728d5b4b383a8ba730d72dae7236fbc8dff97ed6b224a731","arm64":"sha256:ab3fe4defd29ba6231229a4d41440ac8bde8218e85870e53876277faa24b35c4"},
 },
}
LICENSE_HASHES = {
 "LICENSE":"cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30",
 "LICENSE_SCOPE.md":"30f0a57aa83cc9e6cecfcd4ce35cff93532f3cbe02d2ba9312deccfb340da21a",
 "NOTICE":"0581322c39cd36c807dfcc966c7c280e1937e7eed84649b171e0a64ec096166a",
 "third-party/Go-stdlib-LICENSE":"2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067",
 "third-party/Go-stdlib-PATENTS":"96f408bfae65bf137fc2525d3ecb030271c50c1e90799f87abf8846d8dd505cc",
 "third-party/ThingsPanel-SDK-LICENSE":"cfc7749b96f63bd31c3c42b5c471bf756814053e847c10f3eb003417bc523d30",
 "third-party/ThingsPanel-SDK-LICENSE_SCOPE.md":"33bac5688a6e1e280af73815822fe749663efe1bf70e610526cef19cbbb4cbcd",
 "third-party/eclipse-paho-LICENSE.txt":"e2bcf9854f46a58b6e6f014d64e102a6b4e35a87d117094903e66fb68454a3fd",
 "third-party/eclipse-paho-NOTICE.md":"91b47f681f03af6b4b6ab9cdce0fc773e522693eca729ed9a56c6178dc1e6323",
 "third-party/golang-x-net-LICENSE.txt":"2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067",
 "third-party/golang-x-sync-LICENSE.txt":"2d36597f7117c38b006835ae7f537487207d8ec407aa9d9980794b2030cbc067",
 "third-party/gorilla-websocket-LICENSE.txt":"2be1b548b0387ca8948e1bb9434e709126904d15f622cc2d0d8e7f186e4d122d",
}
DEPENDENCIES = {
 "github.com/eclipse/paho.mqtt.golang":("v1.5.0","h1:EH+bUVJNgttidWFkLLVKaQPGmkTUfQQqjOsyvMGvD6o="),
 "github.com/gorilla/websocket":("v1.5.3","h1:saDtZ6Pbx/0u+bgYQ3q96pZgCzfhKXGPqt7kZ72aNNg="),
 "github.com/thingspanel/device-connector-sdk-go":("v1.1.0","h1:kD6ayox2ocGm7a/FW4LkwMJ5kN0dQqhQ2T4iMhX8G6g="),
 "golang.org/x/net":("v0.27.0","h1:5K3Njcw06/l2y9vpGCSdcxWOYHOUk3dVNGDXN+FvAys="),
 "golang.org/x/sync":("v0.7.0","h1:YsImfSBoP9QPYL0xyKJPq0gcaJdG3rInoqxTWbfQu9M="),
}
SDK_GRANT = "fa39f24ea7bdcbe781029ec515713e7804250134"
INDEX_ACCEPT = "application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json"
MANIFEST_ACCEPT = INDEX_ACCEPT + ", application/vnd.oci.image.manifest.v1+json, application/vnd.docker.distribution.manifest.v2+json"

def sha(raw):
    return hashlib.sha256(raw).hexdigest()

def digest(raw):
    return "sha256:" + sha(raw)

def expected_digest(s):
    return isinstance(s,str) and re.fullmatch(r"sha256:[0-9a-f]{64}",s)

def pins_ready():
    assert re.fullmatch(r"[0-9a-f]{40}", SOURCE) and TREE == EXPECTED_TREE

def approved_dispatch(env):
    pins_ready()
    assert env.get("RUNNER_ENVIRONMENT") == "github-hosted" and env.get("RUNNER_OS") == "Linux" and env.get("RUNNER_ARCH") == "X64"
    assert env.get("GITHUB_REPOSITORY") == "ThingsPanel/thingspanel-connector-energy-data"
    assert env.get("GITHUB_EVENT_NAME") == "workflow_dispatch" and env.get("GITHUB_REF") == BRANCH
    revision = env.get("GITHUB_SHA","")
    assert re.fullmatch(r"[0-9a-f]{40}",revision) and env.get("APPROVED_REVISION") == revision
    assert env.get("TP819_P014_SOURCE") == SOURCE and env.get("TP819_P014_TREE") == TREE
    assert re.fullmatch(r"[0-9]+",env.get("GITHUB_RUN_ID","")) and re.fullmatch(r"[0-9]+",env.get("GITHUB_RUN_ATTEMPT",""))
    return revision

def candidate_tag(env):
    approved_dispatch(env)
    return f"candidate-d033-v105-{SOURCE}-{env['GITHUB_RUN_ID']}-{env['GITHUB_RUN_ATTEMPT']}"

def git(path,*args):
    return subprocess.check_output(["git","-C",str(path),*args])

def review_guard(path,env):
    revision=approved_dispatch(env)
    assert git(path,"rev-parse","HEAD").decode().strip()==revision
    assert not git(path,"status","--porcelain","--untracked-files=all")
    assert git(path,"rev-parse",SOURCE+"^{tree}").decode().strip()==TREE
    assert git(path,"rev-parse",revision+"^").decode().strip()==SOURCE
    changed=set(git(path,"diff","--name-only","-z",SOURCE,revision).decode().rstrip("\0").split("\0"))
    assert changed==REVIEW_PATHS
    print("PASS branch-only authorized dispatch, exact direct source parent and three review paths")

def source_guard(source):
    pins_ready()
    assert git(source,"rev-parse","HEAD").decode().strip()==SOURCE
    assert git(source,"rev-parse","HEAD^{tree}").decode().strip()==TREE
    assert not git(source,"status","--porcelain","--untracked-files=all")
    assert sha((source/"Dockerfile").read_bytes())==DOCKERFILE_SHA
    assert {k:sha((source/k).read_bytes()) for k in MODULE_SHA}==MODULE_SHA
    expected={k:source/(k.replace("third-party/","licenses/",1) if k.startswith("third-party/") else k) for k in LICENSE_HASHES}
    actual={f.relative_to(source/"licenses").as_posix() for f in (source/"licenses").rglob("*") if f.is_file()}
    assert actual=={k.removeprefix("third-party/") for k in LICENSE_HASHES if k.startswith("third-party/")}
    assert {k:sha(f.read_bytes()) for k,f in expected.items()}==LICENSE_HASHES
    assert SDK_GRANT in (source/"licenses/ThingsPanel-SDK-LICENSE_SCOPE.md").read_text()

def pinned_recipe(raw):
    assert sha(raw)==DOCKERFILE_SHA
    for tag,base in BASES.items():
        old=("FROM "+tag).encode()
        new=("FROM docker.io/"+base["repository"]+"@"+base["index"]).encode()
        assert raw.count(old)==1
        raw=raw.replace(old,new,1)
    # The only two FROM lines were replaced; everything else is byte-identical.
    assert raw.count(b"FROM docker.io/")==2
    return raw

def verify_index(index,strict=True):
    children=index["manifests"]
    eligible=[x for x in children if x["platform"]["os"]=="linux" and x["platform"]["architecture"] in ARCHES]
    if strict: assert len(children)==2
    assert sorted(x["platform"]["architecture"] for x in eligible)==sorted(ARCHES)
    assert all(expected_digest(x["digest"]) for x in eligible)
    assert len({x["digest"] for x in eligible})==2
    return {x["platform"]["architecture"]:x["digest"] for x in eligible}

def anonymous_token(endpoint,repo,service):
    query=urllib.parse.urlencode({"scope":f"repository:{repo}:pull","service":service})
    _,raw=bounded_get(urllib.request.Request(endpoint+"?"+query,method="GET"),maximum=2**20)
    token=json.loads(raw)["token"]
    assert isinstance(token,str) and token
    return token

class SafeRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,req,fp,code,msg,headers,newurl):
        old=urllib.parse.urlsplit(req.full_url)
        target=urllib.parse.urlsplit(newurl)
        assert target.scheme=="https" and target.hostname and not target.username and not target.password
        redirected=super().redirect_request(req,fp,code,msg,headers,newurl)
        if redirected is not None and target.netloc!=old.netloc:
            redirected.remove_header("Authorization")
        return redirected

REGISTRY_OPENER=urllib.request.build_opener(SafeRedirect())

def bounded_get(req,maximum):
    # Read-only transport retries, only on transient network failures.
    # HTTP statuses including 404 and 429 are never retried or converted.
    for attempt in range(3):
        try:
            with REGISTRY_OPENER.open(req,timeout=30) as r:
                raw=r.read(maximum+1)
                assert r.status==200 and len(raw)<=maximum
                return r.headers,raw
        except urllib.error.HTTPError:
            raise
        except (urllib.error.URLError,TimeoutError):
            if attempt==2: raise
            time.sleep(1+attempt)
    raise AssertionError("unreachable")

class RegistryRead:
    def __init__(self,host,repo,token):
        self.host,self.repo,self.token=host,repo,token
    def get(self,path,accept="application/json",maximum=2**20):
        req=urllib.request.Request(f"https://{self.host}/v2/{self.repo}{path}",headers={"Authorization":"Bearer "+self.token,"Accept":accept},method="GET")
        return bounded_get(req,maximum)
    def manifest(self,ref,expected,accept=MANIFEST_ACCEPT):
        headers,raw=self.get("/manifests/"+ref,accept)
        assert headers.get("Docker-Content-Digest")==expected and digest(raw)==expected
        return json.loads(raw)
    def absent(self,ref):
        try:self.get("/manifests/"+ref,MANIFEST_ACCEPT)
        except urllib.error.HTTPError as exc:
            assert exc.code==404
        else:raise RuntimeError("candidate or literal release tag already exists")
    def tags(self):
        h,b=self.get("/tags/list?n=1000")
        assert not h.get("Link")
        j=json.loads(b); assert j["name"]==self.repo and type(j["tags"]) is list
        assert len(j["tags"])==len(set(j["tags"]))
        return set(j["tags"])

def ghcr_read():
    return RegistryRead("ghcr.io",REPO,anonymous_token("https://ghcr.io/token",REPO,"ghcr.io"))

def verify_preserved(api,new_tag=None):
    expected=set(PREVIOUS_TAGS)
    if new_tag:expected.add(new_tag)
    assert api.tags()==expected
    old_children=set();old_configs=set()
    for tag,index_digest in PREVIOUS_TAGS.items():
        by_tag=api.manifest(tag,index_digest,INDEX_ACCEPT)
        assert by_tag==api.manifest(index_digest,index_digest,INDEX_ACCEPT)
        children=verify_index(by_tag)
        if index_digest==APPROVED:assert children==APPROVED_CHILD
        if index_digest==PRIOR_APPROVED:assert children==PRIOR_APPROVED_CHILD
        for arch,child in children.items():
            m=api.manifest(child,child)
            cfg=m["config"]["digest"];assert expected_digest(cfg)
            if index_digest==APPROVED:assert cfg==APPROVED_CONFIG[arch]
            if index_digest==PRIOR_APPROVED:assert cfg==PRIOR_APPROVED_CONFIG[arch]
            old_children.add(child);old_configs.add(cfg)
    for tag in ("1.0.2","v1.0.2","1.0.3","v1.0.3","1.0.4","v1.0.4","1.0.5","v1.0.5"):api.absent(tag)
    print("PASS eight preserved prior tags/indexes and children, approved 1.0.3 and 1.0.4 exact children/configs; no literal release tags")
    return old_children,old_configs

def verify_bases():
    out={}
    for tag,b in BASES.items():
        repo=b["repository"]
        api=RegistryRead("registry-1.docker.io",repo,anonymous_token("https://auth.docker.io/token",repo,"registry.docker.io"))
        index=api.manifest(b["index"],b["index"],INDEX_ACCEPT)
        assert verify_index(index,strict=False)==b["children"]
        configs={};versions=set()
        for arch,child in b["children"].items():
            m=api.manifest(child,child);cfg=m["config"]["digest"];assert expected_digest(cfg)
            _,raw=api.get("/blobs/"+cfg,"application/octet-stream")
            assert digest(raw)==cfg
            data=json.loads(raw);assert data["architecture"]==arch and data["os"]=="linux"
            assert cfg==b["configs"][arch]
            configs[arch]=cfg
            if tag.startswith("golang:"):
                env=data["config"]["Env"]
                versions.update(e.removeprefix("GOLANG_VERSION=") for e in env if e.startswith("GOLANG_VERSION="))
        out[tag]={**b,"configs":configs}
        if tag.startswith("golang:"):
            assert versions=={"1.22.12"}
            out[tag]["toolchain_version"]="go"+next(iter(versions))
    return out

def prepare(source,output,env):
    source_guard(source)
    tag=candidate_tag(env)
    api=ghcr_read();verify_preserved(api);api.absent(tag)
    bases=verify_bases()
    recipe=pinned_recipe((source/"Dockerfile").read_bytes())
    assert not output.exists()
    output.mkdir(mode=0o700)
    (output/"Dockerfile.pinned").write_bytes(recipe)
    proof={"source":SOURCE,"tree":TREE,"candidate_tag":tag,"candidate_version":VERSION,"source_acceptance_amd64_app_sha256":EXPECTED_AMD64_APP,"original_dockerfile_sha256":DOCKERFILE_SHA,"derived_dockerfile_sha256":sha(recipe),"bases":bases,"module_hashes":MODULE_SHA,"prior_sdk_grant":SDK_GRANT}
    (output/"base-proof.json").write_text(json.dumps(proof,indent=2,sort_keys=True)+"\n")
    print("PASS exact public base indexes/children and deterministic derived two-FROM pin")

def verify_config(x,arch,cfg):
    c=x["Config"]
    assert x["Id"]==cfg and x["Os"]=="linux" and x["Architecture"]==arch
    assert c["User"]=="65534:65534" and c["Entrypoint"]==["/app"] and not c.get("Labels") and not c.get("Volumes") and not c.get("OnBuild")
    assert c.get("Env")==["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]
    layers=x["RootFS"]["Layers"]
    assert layers and all(expected_digest(d) for d in layers)
    return layers

def verify_buildinfo(text,arch):
    lines=text.splitlines()
    gover=lines[0].split(": ")[-1]
    assert gover=="go1.22.12"
    deps={};settings={};paths=[]
    for line in lines[1:]:
        row=line.strip().split("\t")
        if row[0]=="dep":
            assert len(row)==4 and row[1] not in deps
            deps[row[1]]=tuple(row[2:])
        elif row[0]=="build":
            k,v=row[1].split("=",1);assert k not in settings
            settings[k]=v
        elif row[0]=="path":paths.append(row[1])
        elif row[0]=="=>":raise AssertionError("replacement not permitted")
    assert paths==["github.com/ThingsPanel/thingspanel-connector-energy-data"]
    assert deps==DEPENDENCIES
    assert settings["GOOS"]=="linux" and settings["GOARCH"]==arch and settings["CGO_ENABLED"]=="0"
    assert settings["-trimpath"]=="true" and settings["-buildmode"]=="exe"
    return {"go_version":gover,"dependencies":{k:list(v) for k,v in deps.items()},"build_settings":settings}

def verify_app_hash(app_sha,arch):
    assert arch in ARCHES and re.fullmatch(r"[0-9a-f]{64}",app_sha)
    assert app_sha not in (APPROVED_APP[arch],PRIOR_APPROVED_APP[arch])
    if arch=="amd64":
        assert app_sha==EXPECTED_AMD64_APP, "AMD64 app differs from all three exact uninstrumented source acceptance lanes"

def verify_files(root,arch):
    licenses=root/"licenses"
    actual={f.relative_to(licenses).as_posix() for f in licenses.rglob("*") if f.is_file()}
    assert actual==set(LICENSE_HASHES)
    h={k:sha((licenses/k).read_bytes()) for k in actual}
    assert h==LICENSE_HASHES and SDK_GRANT in (licenses/"third-party/ThingsPanel-SDK-LICENSE_SCOPE.md").read_text()
    app=(root/"app").read_bytes()
    assert app[:4]==b"\x7fELF" and app[4:6]==bytes([2,1]) and struct.unpack_from("<H",app,18)[0]==ARCHES[arch]
    app_sha=sha(app);verify_app_hash(app_sha,arch)
    info=verify_buildinfo(subprocess.check_output(["go","version","-m",str(root/"app")],text=True),arch)
    return h,app_sha,info

def verify_image(source,output,env):
    source_guard(source)
    tag=candidate_tag(env);index_digest=env["DIGEST"]
    assert expected_digest(index_digest) and index_digest not in PREVIOUS_TAGS.values()
    assert env["CANDIDATE_TAG"]==REGISTRY+":"+tag
    assert (output/"Dockerfile.pinned").read_bytes()==pinned_recipe((source/"Dockerfile").read_bytes())
    base_proof=json.loads((output/"base-proof.json").read_text())
    assert base_proof=={"source":SOURCE,"tree":TREE,"candidate_tag":tag,"candidate_version":VERSION,"source_acceptance_amd64_app_sha256":EXPECTED_AMD64_APP,"original_dockerfile_sha256":DOCKERFILE_SHA,"derived_dockerfile_sha256":sha((output/"Dockerfile.pinned").read_bytes()),"bases":verify_bases(),"module_hashes":MODULE_SHA,"prior_sdk_grant":SDK_GRANT}
    api=ghcr_read();old_children,old_configs=verify_preserved(api,tag)
    index=api.manifest(tag,index_digest,INDEX_ACCEPT)
    assert api.manifest(index_digest,index_digest,INDEX_ACCEPT)==index
    children=verify_index(index);assert not set(children.values()) & old_children
    out={**base_proof,"status":"test-candidate-only; not formal version, stock, signer or marketplace","tag":REGISTRY+":"+tag,"index_digest":index_digest,"image":REGISTRY+"@"+index_digest,"preserved_prior_tags":PREVIOUS_TAGS,"approved_previous_digest":APPROVED,"prior_approved_digest":PRIOR_APPROVED,"architectures":{}}
    for arch,child in children.items():
        m=api.manifest(child,child);cfg=m["config"]["digest"];assert expected_digest(cfg) and cfg not in old_configs
        _,raw=api.get("/blobs/"+cfg,"application/octet-stream");assert digest(raw)==cfg
        actual=json.loads(raw);assert actual["architecture"]==arch and actual["os"]=="linux"
        child_ref=REGISTRY+"@"+child
        subprocess.run(["docker","pull","--platform","linux/"+arch,child_ref],check=True)
        image=json.loads(subprocess.check_output(["docker","image","inspect",child_ref]))[0]
        layers=verify_config(image,arch,cfg)
        assert actual["rootfs"]["diff_ids"]==layers and len(m["layers"])==len(layers)
        # Verify unpacked runtime base layers are the exact prefix of the candidate.
        base=BASES["alpine:3.20"]; ba=RegistryRead("registry-1.docker.io",base["repository"],anonymous_token("https://auth.docker.io/token",base["repository"],"registry.docker.io"))
        bm=ba.manifest(base["children"][arch],base["children"][arch]);bcfg=bm["config"]["digest"]
        _,br=ba.get("/blobs/"+bcfg,"application/octet-stream");assert digest(br)==bcfg
        bd=json.loads(br)["rootfs"]["diff_ids"];assert layers[:len(bd)]==bd
        cid=subprocess.check_output(["docker","create","--platform","linux/"+arch,child_ref],text=True).strip()
        assert re.fullmatch(r"[0-9a-f]{64}",cid)
        try:
            with tempfile.TemporaryDirectory() as dest:
                p=pathlib.Path(dest)
                subprocess.run(["docker","cp",cid+":/licenses",str(p/"licenses")],check=True)
                subprocess.run(["docker","cp",cid+":/app",str(p/"app")],check=True)
                licenses,app,info=verify_files(p,arch)
                assert info["go_version"]==base_proof["bases"]["golang:1.22-alpine"]["toolchain_version"]
        finally:subprocess.run(["docker","rm",cid],check=True,stdout=subprocess.DEVNULL)
        out["architectures"][arch]={"child_digest":child,"config_digest":cfg,"diff_ids":layers,"runtime_base_diff_ids":bd,"user":"65534:65534","entrypoint":["/app"],"licenses_sha256":licenses,"app_sha256":app,"buildinfo":info,"pulled_exact":True}
        print("PASS",arch,"exact child/config/base diffIDs, ELF/buildinfo, all 12 license bytes")
    assert len({v["buildinfo"]["go_version"] for v in out["architectures"].values()})==1
    pathlib.Path("candidate-evidence.json").write_text(json.dumps(out,indent=2,sort_keys=True)+"\n")

if __name__=="__main__":
    assert not sys.flags.optimize
    if len(sys.argv)==3 and sys.argv[1]=="--review-guard":
        review_guard(pathlib.Path(sys.argv[2]),os.environ)
    elif len(sys.argv)==4 and sys.argv[1]=="--prepare":
        prepare(pathlib.Path(sys.argv[2]),pathlib.Path(sys.argv[3]),os.environ)
    elif len(sys.argv)==4 and sys.argv[1]=="--verify":
        verify_image(pathlib.Path(sys.argv[2]),pathlib.Path(sys.argv[3]),os.environ)
    else:raise SystemExit("invalid verification mode")
