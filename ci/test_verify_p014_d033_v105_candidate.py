"""Offline tests of branch-only packaging gates; no real registry/engine."""
import importlib.util
import pathlib
import sys
import unittest
from unittest import mock

sys.dont_write_bytecode=True
spec=importlib.util.spec_from_file_location("combined",pathlib.Path(__file__).with_name("verify-p014-d033-v105-candidate.py"))
v=importlib.util.module_from_spec(spec)
spec.loader.exec_module(v)

ENV={"RUNNER_ENVIRONMENT":"github-hosted","RUNNER_OS":"Linux","RUNNER_ARCH":"X64","GITHUB_REPOSITORY":"ThingsPanel/thingspanel-connector-energy-data","GITHUB_EVENT_NAME":"workflow_dispatch","GITHUB_REF":v.BRANCH,"GITHUB_SHA":"a"*40,"APPROVED_REVISION":"a"*40,"TP819_P014_SOURCE":v.SOURCE,"TP819_P014_TREE":v.TREE,"GITHUB_RUN_ID":"123","GITHUB_RUN_ATTEMPT":"1"}
D=lambda x:"sha256:"+x*64

def index(children,extra=False):
    m=[{"platform":{"os":"linux","architecture":k},"digest":d} for k,d in children.items()]
    if extra:m.append({"platform":{"os":"unknown","architecture":"unknown"},"digest":D("f")})
    return {"manifests":m}

class FakeRegistry:
    def __init__(self,new=None):
        self.new=new
        self.children={}
        self.indexes={}
        self.configs={}
        for i,idx in enumerate(v.PREVIOUS_TAGS.values()):
            if idx==v.APPROVED:
                children=v.APPROVED_CHILD
                cfgs=v.APPROVED_CONFIG
            elif idx==v.PRIOR_APPROVED:
                children=v.PRIOR_APPROVED_CHILD
                cfgs=v.PRIOR_APPROVED_CONFIG
            else:
                children={"amd64":D(str(i+1)),"arm64":D(chr(97+i))}
                cfgs={"amd64":D(chr(102-i)),"arm64":D(chr(97+i))}
            self.indexes[idx]=index(children)
            for a,c in children.items():self.children[c]={"config":{"digest":cfgs[a]}}
    def tags(self):
        return set(v.PREVIOUS_TAGS)|({self.new} if self.new else set())
    def manifest(self,ref,expected,accept=v.MANIFEST_ACCEPT):
        if ref in v.PREVIOUS_TAGS: assert v.PREVIOUS_TAGS[ref]==expected
        else:assert ref==expected
        return self.indexes[expected] if expected in self.indexes else self.children[expected]
    def absent(self,tag):
        assert tag not in self.tags()

def sample_info(arch):
    lines=["/tmp/app: go1.22.12","\tpath\tgithub.com/ThingsPanel/thingspanel-connector-energy-data","\tmod\tgithub.com/ThingsPanel/thingspanel-connector-energy-data\t(devel)"]
    lines+=["\tdep\t"+k+"\t"+"\t".join(x) for k,x in v.DEPENDENCIES.items()]
    lines += ["\tbuild\t"+k+"="+val for k,val in {"GOOS":"linux","GOARCH":arch,"CGO_ENABLED":"0","-trimpath":"true","-buildmode":"exe"}.items()]
    return "\n".join(lines)

class CandidateGates(unittest.TestCase):
    def test_dispatch(self):
        if v.SOURCE.startswith("UNPINNED"):
            with self.assertRaises(AssertionError):v.approved_dispatch(ENV)
        with mock.patch.object(v,"SOURCE","c"*40), mock.patch.object(v,"TREE",v.EXPECTED_TREE):
            self.check_dispatch({**ENV,"TP819_P014_SOURCE":v.SOURCE,"TP819_P014_TREE":v.TREE})

    def check_dispatch(self,env):
        self.assertEqual(v.approved_dispatch(env),env["GITHUB_SHA"])
        self.assertEqual(v.candidate_tag(env),"candidate-d033-v105-"+v.SOURCE+"-123-1")
        for k,bad in (("GITHUB_REPOSITORY","other"),("GITHUB_EVENT_NAME","push"),("GITHUB_REF","refs/heads/main"),("APPROVED_REVISION","b"*40),("GITHUB_RUN_ID","bad"),("GITHUB_RUN_ATTEMPT","bad"),("TP819_P014_SOURCE","b"*40),("TP819_P014_TREE","b"*40),("RUNNER_ENVIRONMENT","self-hosted"),("RUNNER_OS","Windows"),("RUNNER_ARCH","ARM64")):
            with self.assertRaises(AssertionError):v.approved_dispatch({**env,k:bad})
    def test_recipe_exact_two_from(self):
        raw=(pathlib.Path(__file__).resolve().parent.parent/"Dockerfile").read_bytes()
        result=v.pinned_recipe(raw)
        self.assertEqual(v.sha(raw),v.DOCKERFILE_SHA)
        for tag,b in v.BASES.items():
            fixed=("FROM docker.io/"+b["repository"]+"@"+b["index"]).encode()
            self.assertEqual(result.count(fixed),1)
            result=result.replace(fixed,("FROM "+tag).encode())
        self.assertEqual(result,raw)
        with self.assertRaises(AssertionError):v.pinned_recipe(raw+b"\n")
    def test_index_architecture(self):
        children={"amd64":D("1"),"arm64":D("2")}
        self.assertEqual(v.verify_index(index(children)),children)
        self.assertEqual(v.verify_index(index(children,True),strict=False),children)
        for bad in (index(children,True),index({"amd64":D("1")}),index({"amd64":D("1"),"arm64":D("1")})):
            with self.assertRaises(AssertionError):v.verify_index(bad)
    def test_prior_registry(self):
        r=FakeRegistry()
        old_children,old_configs=v.verify_preserved(r)
        self.assertTrue(set(v.APPROVED_CHILD.values())<=old_children)
        self.assertTrue(set(v.APPROVED_CONFIG.values())<=old_configs)
        self.assertTrue(set(v.PRIOR_APPROVED_CHILD.values())<=old_children)
        self.assertTrue(set(v.PRIOR_APPROVED_CONFIG.values())<=old_configs)
        v.verify_preserved(FakeRegistry("candidate-new"),"candidate-new")
        with self.assertRaises(AssertionError):v.verify_preserved(FakeRegistry("unexpected"))
        r.indexes[v.PRIOR_APPROVED]=index({"amd64":D("1"),"arm64":D("2")})
        with self.assertRaises(AssertionError):v.verify_preserved(r)
        r=FakeRegistry()
        r.indexes[v.APPROVED]=index({"amd64":D("1"),"arm64":D("2")})
        with self.assertRaises(AssertionError):v.verify_preserved(r)
    def test_rootless_config(self):
        c={"Id":D("1"),"Os":"linux","Architecture":"arm64","Config":{"User":"65534:65534","Entrypoint":["/app"],"Env":["PATH=/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"]},"RootFS":{"Layers":[D("2")]}}
        self.assertEqual(v.verify_config(c,"arm64",D("1")),[D("2")])
        for bad in ("0:0","10001"):
            c["Config"]["User"]=bad
            with self.assertRaises(AssertionError):v.verify_config(c,"arm64",D("1"))
    def test_exact_buildinfo_closure(self):
        text=sample_info("arm64")
        self.assertEqual(v.verify_buildinfo(text,"arm64")["go_version"],"go1.22.12")
        for bad in (text.replace("go1.22.12","go1.23.1"),text.replace("go1.22.12","go1.22.11"),text.replace("v1.1.0","v1.1.1"),text.replace("CGO_ENABLED=0","CGO_ENABLED=1"),text.replace("GOARCH=arm64","GOARCH=amd64"),text+"\n\tdep\tunreviewed\tv1.0.0\th1:foo",text+"\n\t=>\t../local"):
            with self.assertRaises(AssertionError):v.verify_buildinfo(bad,"arm64")
    def test_app_hash_parity(self):
        v.verify_app_hash(v.EXPECTED_AMD64_APP,"amd64")
        v.verify_app_hash("e"*64,"arm64")  # no prior ARM64 source acceptance hash
        for arch,bad in (("amd64","e"*64),("amd64",v.APPROVED_APP["amd64"]),("arm64",v.APPROVED_APP["arm64"]),("arm64","bad")):
            with self.assertRaises(AssertionError):v.verify_app_hash(bad,arch)
    def test_redirect_strips_cross_host_bearer(self):
        req=v.urllib.request.Request("https://ghcr.io/v2/x",headers={"Authorization":"Bearer fake","Accept":"application/json"})
        new=v.SafeRedirect().redirect_request(req,None,302,"",{},"https://cdn.invalid/blob")
        self.assertIsNone(new.get_header("Authorization"))
        with self.assertRaises(AssertionError):v.SafeRedirect().redirect_request(req,None,302,"",{},"http://cdn.invalid/blob")

if __name__=="__main__":unittest.main()
