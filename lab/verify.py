#!/usr/bin/env python3
"""P014 real-platform acceptance for the TP819 v1.4.10 isolated lab only."""
import argparse
from datetime import datetime, timezone
import hashlib
import json
import math
import os
from pathlib import Path
import re
import time
import urllib.request, urllib.error, urllib.parse
from stage import LAB, PROJECT, NETWORK, SUBNET, ROOT, assert_lab, run, atomic

URL="http://127.0.0.1:58140/api/v1/"
PLUG="energy-data"
KINDS=("tariff","carbon","solar","actual")
EXPECTED={
 "tariff":{"baseline":[0,-.05,.12],"recovery":[-.125,.08,.12],"unit":"EUR/kWh","series_type":"scheduled"},
 "carbon":{"baseline":[200,150,210],"recovery":[210,160,220],"unit":"gCO2e/kWh","series_type":"forecast"},
 "solar":{"baseline":[500,1500,2100],"recovery":[750,1600,2200],"unit":"W","series_type":"forecast"},
 "actual":{"baseline":[180,200],"recovery":[181,201],"unit":"gCO2/kWh","series_type":"actual"}
}
def voucher_for(k,ip,run_id):
    example="carbon" if k=="actual" else k
    obj=json.loads((ROOT/"examples"/(example+".json")).read_text())
    c=obj["energy_config"]
    c.update(source_id=run_id+"-"+k,provider_id="fixture-only",endpoint=f"https://{ip}:18443/api/{k}",interval_seconds=60,timeout_seconds=5,market_timezone="Europe/Berlin")
    if k=="actual": c.update(series_type="actual",input_unit="gCO2/kWh",unit_value="gCO2/kWh")
    return obj
def remote_for(k,run_id):
    return run_id+"-"+k
def number_for(k,ip,run_id):
    src="fixture-only\0"+remote_for(k,run_id)+f"\0{ip}:18443\0/api/{k}"
    return "energy-"+hashlib.sha256(src.encode()).hexdigest()[:24]

class NoRedirect(urllib.request.HTTPRedirectHandler):
    def redirect_request(self,*args,**kwargs):
        return None

OPENER=urllib.request.build_opener(urllib.request.ProxyHandler({}),NoRedirect())

def api(token,path,params=None,body=None,method=None,headers=None):
    query="?"+urllib.parse.urlencode(params) if params else ""
    h={"Content-Type":"application/json","x-token":token,**(headers or {})}
    req=urllib.request.Request(URL+path+query,
        data=json.dumps(body,separators=(",",":")).encode() if body is not None else None,
        headers=h,method=method or ("POST" if body is not None else "GET"))
    try:
        with OPENER.open(req,timeout=40) as r:
            x=json.load(r)
    except urllib.error.HTTPError as e:
        raise RuntimeError(f"{path}: HTTP {e.code}") from None
    except (urllib.error.URLError,TimeoutError,ValueError):
        raise RuntimeError(f"{path}: connection or response failed") from None
    if not isinstance(x,dict) or x.get("code")!=200:
        # Only result code, never echo API response (can contain token or vouchers).
        code=x.get("code") if isinstance(x,dict) else "invalid"
        raise RuntimeError(f"{path}: API code {code}")
    return x.get("data")

def credentials(role):
    tok=os.environ.get(f"TP819_LAB_{role.upper()}_TOKEN")
    if tok:
        return tok
    supplied=os.environ.get(f"TP819_LAB_{role.upper()}_CREDENTIALS_FILE")
    if not supplied:
        raise RuntimeError(f"{role}: isolated lab token or credentials file env missing")
    p=Path(supplied).resolve()
    if not p.is_file() or not p.is_relative_to(LAB.resolve()) or (p.stat().st_mode & 0o077):
        raise RuntimeError(f"{role}: credentials must be a private file under isolated lab")
    d=json.loads(p.read_text())
    if not isinstance(d,dict) or not all(isinstance(d.get(k),str) and d[k] for k in ("email","password")):
        raise RuntimeError(f"{role}: invalid login file")
    return api("","login",body={k:d[k] for k in ("email","password")})["token"]

def ts(v):
    if isinstance(v,bool) or v is None:
        raise ValueError("bad timestamp")
    if isinstance(v,(int,float)):
        return float(v)/1000 if abs(v)>1e11 else float(v)
    try:
        return ts(float(v))
    except ValueError:
        d=datetime.fromisoformat(v.replace("Z","+00:00"))
        if d.tzinfo is None:
            raise ValueError("missing timestamp timezone")
        return d.timestamp()

def eq(v,w):
    try:
        return not isinstance(v,bool) and math.isclose(float(v),float(w),rel_tol=1e-8,abs_tol=1e-8)
    except (TypeError,ValueError):
        return False

def utcnow():
    return datetime.now(timezone.utc).isoformat()

def wait(label,pred,seconds=95):
    end=time.monotonic()+seconds
    while True:
        val=pred()
        if val:
            return val
        if time.monotonic()>=end:
            raise RuntimeError("timeout: "+label)
        time.sleep(3)

def rows(data):
    if isinstance(data,list):
        return data
    if isinstance(data,dict) and isinstance(data.get("list"),list):
        return data["list"]
    if isinstance(data,dict) and "list" in data and data["list"] is None:
        return []
    raise RuntimeError("unexpected platform list shape")

def ident(value):
    if not isinstance(value,str) or not re.fullmatch(r"[a-fA-F0-9-]{8,36}",value):
        raise RuntimeError("invalid resource ID")
    return value

def one_match(items,key,value):
    found=[i for i in items if i.get(key)==value]
    if len(found)>1:
        raise RuntimeError("ambiguous resource "+key)
    return found[0] if found else None

class Trial:
    def __init__(self,runroot):
        self.path=runroot
        self.stage=json.loads((runroot/"stage.json").read_text())
        self.entry=json.loads((runroot/"entry.json").read_text())
        self.runid=self.stage["run_id"]
        assert runroot.name==self.runid and self.stage["plugin_id"]==PLUG
        assert hashlib.sha256((runroot/"entry.json").read_bytes()).hexdigest()==self.stage["entry_sha256"]
        assert self.entry["image_id"]==self.stage["local_image_id"]
        assert self.entry["version"]==self.stage["version"]
        ins=json.loads(run("docker","inspect",self.stage["simulator"]))[0]
        labels=ins["Config"]["Labels"]
        assert labels.get("tp819.lab")==PROJECT and labels.get("tp819.plugin")==PLUG
        assert labels.get("tp819.run")==self.runid
        assert set(ins["NetworkSettings"]["Networks"])=={NETWORK}
        assert ins["NetworkSettings"]["Networks"][NETWORK]["IPAddress"]==self.stage["simulator_ip"]
        self.ip=self.stage["simulator_ip"]
        self.evidence={"run_id":self.runid,"plugin_id":PLUG,"version":self.entry["version"],
            "image_id":self.entry["image_id"],"started":utcnow(),"passed":False,
            "boundary":"real isolated ThingsPanel v1.4.10; synthetic HTTPS energy source only",
            "expected":EXPECTED,"phases":{},"history":{}}
        self.ownpath=runroot/"owned.json"
        self.own=json.loads(self.ownpath.read_text()) if self.ownpath.exists() else {"run_id":self.runid,"fixtures":{}}
        assert self.own["run_id"]==self.runid
        self.admin=None
        self.tenant=credentials("tenant")
    def save(self):
        atomic(self.ownpath,self.own,0o600)
        atomic(self.path/"evidence.json",self.evidence,0o600)
    def t(self,path,**kw):
        return api(self.tenant,path,**kw)
    def a(self,path,**kw):
        if self.admin is None:
            self.admin=credentials("admin")
        return api(self.admin,path,**kw)
    def state(self,phase):
        atomic(self.path/"fixture-state"/"state.json",{"anchor":self.anchor,"phase":phase})
    def install(self):
        catalog=rows(self.a("plugin/catalog"))
        e=one_match(catalog,"id",PLUG)
        if not e or e.get("version")!=self.entry["version"]:
            raise RuntimeError("signed catalog does not contain exact staged P014 version; ask lab catalog maintainer")
        existing=one_match(rows(self.a("plugin/installs")),"plugin_id",PLUG)
        if existing and existing.get("version")!=self.entry["version"]:
            raise RuntimeError("P014 different version already installed; no mutation")
        if not existing:
            self.a("plugin/installs",body={"plugin_id":PLUG,"config":{}},
                headers={"Idempotency-Key":"tp819-p014-"+self.runid})
        def ready():
            row=one_match(rows(self.a("plugin/installs")),"plugin_id",PLUG)
            if not row:
                return None
            v={k:row.get(k) for k in ("id","state","version","health","error_code")}
            self.evidence["install"]=v
            if row.get("state")=="failed":
                raise RuntimeError("isolated plugin install failed")
            return v if row.get("state")=="enabled" and row.get("version")==self.entry["version"] and row.get("health")=="ok" else None
        self.evidence["install"]=wait("installed and healthy",ready,180)
        self.save()
        def service_ready():
            return one_match(rows(self.t("service/list",params={"page":1,"page_size":100})),"service_identifier",PLUG)
        s=wait("service registration",service_ready)
        self.serviceid=ident(s["id"])
        self.own["service_id"]=self.serviceid
        f=self.t("service/access/voucher/form",params={"service_plugin_id":self.serviceid})
        assert "energy_config" in str(f) and "auth_token" in str(f), "voucher form missing"
        self.evidence["voucher_form"]=True
        self.save()
    def access_rows(self):
        return rows(self.t("service/access/list",params={"page":1,"page_size":100,"service_plugin_id":self.serviceid}))
    def devices(self,aid):
        return rows(self.t("device",params={"page":1,"page_size":100,"service_access_id":aid}))
    def discovery(self,v):
        return rows(self.t("service/access/device/list",params={"page":1,"page_size":100,"voucher":v}))
    def bind(self,k):
        name="TP819-P014-"+self.runid+"-"+k
        voucher=json.dumps(voucher_for(k,self.ip,self.runid),separators=(",",":"))
        if one_match(self.access_rows(),"name",name):
            raise RuntimeError("access with same run name exists; no reuse of dirty trial")
        own={"name":name}
        self.own["fixtures"][k]=own
        self.save()
        self.t("service/access",body={"name":name,"service_plugin_id":self.serviceid,"voucher":voucher,
            "service_access_config":"{}","operation_key":"tp819-p014-"+self.runid+"-"+k})
        a=wait("created access",lambda:one_match(self.access_rows(),"name",name))
        own["access_id"]=aid=ident(a["id"])
        self.save()
        def found():
            found=one_match(self.discovery(voucher),"device_number",number_for(k,self.ip,self.runid))
            return found
        d=wait("validated provider discovery "+k,found)
        assert d.get("is_bind") in (None,False,0), "discovered meter already bound"
        pc=json.loads(d["protocol_config"])
        assert pc["remote_id"]==remote_for(k,self.runid)
        n=d["device_number"]
        assert pc["device_number"]==n, "connector must supply exact external discovery identity"
        own["remote_id"]=number_for(k,self.ip,self.runid)
        self.evidence.setdefault("discovery",{})[k]=dict(device_number=n,remote_id=pc["remote_id"],passed=True)
        # The v1.4.10 lab may mandate a device_config id; use only a newly created per-run config.
        config_name=name+"-config"
        own["config_name"]=config_name
        self.save()
        self.t("device_config",body={"name":config_name,"device_type":"1","protocol_type":"MQTT",
            "voucher_type":"ACCESSTOKEN","device_conn_type":"B","protocol_config":"{}","description":"TP819 P014 isolated lab only"})
        dc=wait("created device config",lambda:one_match(rows(self.t("device_config",params={"page":1,"page_size":100,"name":config_name})),"name",config_name))
        own["config_id"]=cid=ident(dc["id"]);own["config_name"]=config_name
        self.save()
        self.t("device/service/access/batch",body={"service_access_id":aid,
            "device_list":[{"device_name":name,"device_number":n,"device_config_id":cid,
                            "protocol_config":json.dumps(pc,separators=(",",":"))}]})
        d2=wait("bound platform device",lambda:one_match(self.devices(aid),"name",name))
        own["device_id"]=ident(d2["id"]); self.save()
        def isbound():
            item=found()
            return item if item and item.get("is_bind") else None
        d3=wait("backend discovery bind flag",isbound)
        assert d3.get("is_bind")
        return own
    def read(self,k):
        own=self.own["fixtures"][k]
        d=one_match(self.devices(own["access_id"]),"id",own["device_id"])
        if not d or d.get("name")!=own["name"]:
            raise RuntimeError("owned device missing or renamed")
        m={r.get("key"):r for r in rows(self.t("telemetry/datas/current/"+own["device_id"]))}
        wanted={"unit","source_timezone","market_timezone","metric","series_type","provider_id","source_id",
                "series_json","has_current","has_next","current_value","next_value","current_valid_from",
                "current_valid_to","next_valid_from","next_valid_to","latest_completed_value",
                "latest_completed_from","latest_completed_to","fetched_at","observed_at","gap_count","interval_count"}
        return {"values":{x:m[x].get("value") for x in wanted if x in m},
                "times":{x:m[x].get("ts") for x in wanted if x in m},
                "online":d.get("is_online"),"device_id":own["device_id"]}
    def online(self,k,phase,after=None):
        f=self.read(k)
        if str(f["online"]).lower() not in ("1","true"): return None
        v=f["values"];exp=EXPECTED[k];vals=exp[phase]
        try:
            if not (v.get("unit")==exp["unit"] and v.get("source_timezone")=="Europe/Berlin" and
                    v.get("market_timezone")=="Europe/Berlin" and v.get("series_type")==exp["series_type"] and
                    v.get("source_id")==remote_for(k,self.runid) and v.get("provider_id")=="fixture-only" and
                    eq(v.get("interval_count"),len(vals)) and eq(v.get("gap_count"),0)): return None
            body=v.get("series_json")
            if isinstance(body,str): body=json.loads(body)
            if not isinstance(body,list) or len(body)!=len(vals): return None
            anchor=self.anchor-(3600 if k=="actual" else 0)
            for i,(row,w) in enumerate(zip(body,vals)):
                if not (eq(row.get("value"),w) and ts(row.get("start"))==anchor+1200*i and ts(row.get("end"))==anchor+1200*(i+1)): return None
                # Go normalizer emits UTC Z, not ambiguous local timestamps.
                if not all(str(row.get(x)).endswith("Z") for x in ("start","end")):return None
            if k=="actual":
                if any(x in v for x in ("current_value","next_value")):return None
                if str(v.get("has_current")).lower() not in ("false","0") or str(v.get("has_next")).lower() not in ("false","0"):return None
                if not eq(v.get("latest_completed_value"),vals[-1]) or ts(v.get("latest_completed_from"))!=anchor+1200 or ts(v.get("latest_completed_to"))!=anchor+2400:return None
            else:
                if str(v.get("has_current")).lower() not in ("true","1") or str(v.get("has_next")).lower() not in ("true","1"):return None
                if not eq(v.get("current_value"),vals[0]) or not eq(v.get("next_value"),vals[1]):return None
                for name,w in (("current_valid_from",anchor),("current_valid_to",anchor+1200),("next_valid_from",anchor+1200),("next_valid_to",anchor+2400)):
                    if ts(v.get(name))!=w:return None
            if abs(ts(v["fetched_at"])-ts(v["observed_at"]))>.01 or abs(time.time()-ts(v["observed_at"]))>150:return None
            key="latest_completed_value" if k=="actual" else "current_value"
            if abs(time.time()-ts(f["times"][key]))>150:return None
            if after and ts(f["times"][key])<=ts(after["times"][key]):return None
        except (KeyError,TypeError,ValueError): return None
        return f
    def history(self,k,start):
        did=self.own["fixtures"][k]["device_id"]
        key="latest_completed_value" if k=="actual" else "current_value"
        data=rows(self.t("telemetry/datas/history",params={"device_id":did,"key":key,"start_time":start,"end_time":int(time.time())+1}))
        good=[{"value":r.get("value"),"ts":r.get("ts")} for r in data if r.get("device_id")==did and r.get("key")==key and r.get("ts") is not None]
        index=-1 if k=="actual" else 0
        old=[ts(x["ts"]) for x in good if eq(x["value"],EXPECTED[k]["baseline"][index])]
        new=[ts(x["ts"]) for x in good if eq(x["value"],EXPECTED[k]["recovery"][index])]
        if not old or not new or min(old)>=max(new):return None
        return {"valid":True,"point_count":len(good),"baseline_ts":min(old),"recovery_ts":max(new)}
    def counts(self):
        import subprocess
        p=subprocess.run(["docker","logs",self.stage["simulator"]],cwd=ROOT,capture_output=True,text=True,timeout=30)
        if p.returncode:raise RuntimeError("cannot read scoped fixture counters")
        return {k:len(re.findall(r"p014_fixture kind="+k+r" phase=",p.stdout+"\n"+p.stderr)) for k in KINDS}
    def guarded(self):
        # Provider configs exactly as shipped; no keys or remote source requests.
        root=ROOT/"provider-configs"/"v1"
        f=json.loads((root/"D024-fingrid-co2"/"fi.json").read_text())
        cases={"fingrid_missing_key":f,"fingrid_auth_override":{**f,"auth_type":"none"},
               "energinet_price_blocked":json.loads((root/"D013-energinet-price"/"dk1.json").read_text()),
               "awattar_de_blocked":json.loads((root/"D003-awattar"/"de.json").read_text())}
        # Explicit placeholder loopback for blocked sources; /32 CIDR excludes loopback.
        for n in ("energinet_price_blocked","awattar_de_blocked"):
            assert cases[n]["energy_config"]["endpoint"].startswith("http://127.0.0.1:")
        # No API request to real Fingrid: missing key and override fail validation before network.
        assert f["energy_config"]["lock_auth"] and f["energy_config"]["auth"]["type"]=="header"
        for name,config in cases.items():
            voucher=json.dumps(config,separators=(",",":"))
            label="TP819-P014-"+self.runid+"-guard-"+name
            if one_match(self.access_rows(),"name",label):raise RuntimeError("guard access already exists")
            own={"name":label};self.own["fixtures"]["guard-"+name]=own;self.save()
            self.t("service/access",body={"name":label,"service_plugin_id":self.serviceid,"voucher":voucher,"service_access_config":"{}","operation_key":"tp819-p014-"+self.runid+"-guard-"+name})
            a=wait("guard access created",lambda:one_match(self.access_rows(),"name",label))
            own["access_id"]=ident(a["id"]);self.save()
            try:
                data=self.discovery(voucher)
            except RuntimeError as e:
                if "API code 105001" not in str(e): raise
                self.evidence.setdefault("guards",{})[name]={"rejected":True,"result":str(e)}
            else:
                # Backend may represent a discovery error by empty list; preserve distinction.
                raise RuntimeError("expected explicit plugin discovery error (105001), got success for "+name)
            assert not self.devices(own["access_id"]),"guard access unexpectedly has bound devices"
        self.save()
    def delete_owned_device(self,k):
        own=self.own["fixtures"].get(k,{})
        if own.get("device_deleted") or own.get("device_id") is None:
            return
        did=own["device_id"]
        row=one_match(self.devices(own["access_id"]),"id",did)
        if row is not None:
            assert row.get("name")==own["name"] and row.get("id")==did,"cleanup scope mismatch"
            self.t("device/"+did,method="DELETE")
        wait("owned device deleted",lambda:not one_match(self.devices(own["access_id"]),"id",did))
        own["device_deleted"]=True
        self.save()
    def cleanup(self):
        if "service_id" not in self.own: return
        self.serviceid=ident(self.own["service_id"])
        for k,own in list(self.own["fixtures"].items()):
            self.delete_owned_device(k)
            aid=own.get("access_id")
            if aid and not own.get("access_deleted"):
                row=one_match(self.access_rows(),"id",aid)
                if row is not None:
                    assert row.get("name")==own["name"],"cleanup access scope mismatch"
                    assert not self.devices(aid),"access still has devices; refuse delete"
                    self.t("service/access/"+aid,method="DELETE")
                wait("owned access deleted",lambda:not one_match(self.access_rows(),"id",aid))
                own["access_deleted"]=True
            cid=own.get("config_id")
            if cid and not own.get("config_deleted"):
                row=one_match(rows(self.t("device_config",params={"page":1,"page_size":100,"name":own["config_name"]})),"id",cid)
                if row is not None:
                    assert row.get("name")==own["config_name"],"cleanup config scope mismatch"
                    self.t("device_config/"+cid,method="DELETE")
                wait("owned config deleted",lambda:not one_match(rows(self.t("device_config",params={"page":1,"page_size":100,"name":own["config_name"]})),"id",cid))
                own["config_deleted"]=True
            self.save()
        self.evidence["cleanup"]={"passed":True,"scope":"only trial-created device/access/config IDs; shared plugin retained"}
        self.save()
    def execute(self):
        if self.own["fixtures"]:raise RuntimeError("run already has resources; use --cleanup-only")
        start=int(time.time());self.anchor=start-60
        self.install()
        start=int(time.time());self.anchor=start-60
        self.evidence["anchor_utc_epoch"]=self.anchor
        self.state("baseline")
        for k in KINDS:self.bind(k)
        assert len({self.own["fixtures"][k]["device_id"] for k in KINDS})==len(KINDS)
        pre={k:wait("baseline "+k,lambda k=k:self.online(k,"baseline"),150) for k in KINDS}
        self.evidence["phases"]["baseline"]=pre;self.save()
        self.guarded()
        self.state("recovery")
        post={k:wait("recovery "+k,lambda k=k:self.online(k,"recovery",pre[k]),200) for k in KINDS}
        self.evidence["phases"]["recovery"]=post;self.save()
        for k in KINDS:self.evidence["history"][k]=wait("stored history "+k,lambda k=k:self.history(k,start),120)
        self.save()
        self.delete_owned_device("tariff")
        time.sleep(15)
        before=self.counts()
        time.sleep(70)
        after=self.counts()
        assert before["tariff"]>0 and after["tariff"]==before["tariff"] and after["solar"]>before["solar"],"unbind worker still polling or peer stopped"
        self.evidence["unbind"]={"passed":True,"fixture_counts_before":before,"fixture_counts_after":after}
        self.save()
        self.cleanup()
        self.evidence["passed"]=True;self.evidence["completed"]=utcnow();self.save()

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--run-id",required=True)
    p.add_argument("--confirm-isolated-lab-ready",action="store_true")
    p.add_argument("--cleanup-only",action="store_true")
    args=p.parse_args()
    if not args.confirm_isolated_lab_ready:
        p.error("lab maintainer must confirm readiness")
    assert re.fullmatch(r"[a-z0-9][a-z0-9-]{5,24}",args.run_id)
    assert_lab()
    project_ids=run("docker","ps","--filter",f"label=com.docker.compose.project={PROJECT}","--format","{{.ID}}").splitlines()
    assert project_ids, "isolated compose containers unavailable"
    ports=[p for c in json.loads(run("docker","inspect",*project_ids))
           for bindings in (c["NetworkSettings"].get("Ports") or {}).values()
           for p in (bindings or [])]
    assert sum(x["HostIp"]=="127.0.0.1" and x["HostPort"]=="58140" for x in ports)==1, "frontend port not owned by isolated compose"
    root=(LAB/"p014-runs"/args.run_id).resolve()
    assert root.is_relative_to((LAB/"p014-runs").resolve())
    try:
        trial=Trial(root)
        if args.cleanup_only:
            trial.cleanup()
        else:
            trial.execute()
    except Exception as e:
        if 'trial' in locals():
            # preserve owned resources/evidence; explicit cleanup-only is scoped.
            trial.evidence["passed"]=False
            trial.evidence["failure_type"]=type(e).__name__
            trial.evidence["failure"]=str(e)[:200] if isinstance(e,(RuntimeError,AssertionError)) else "see failure type"
            trial.evidence["completed"]=utcnow()
            trial.save()
        raise SystemExit("P014 lab incomplete; preserve scoped evidence and inspect the first failed gate") from None
    print("P014 scoped cleanup complete" if args.cleanup_only else "P014 real isolated platform checks passed (synthetic HTTPS upstream only)")

if __name__=="__main__":
    main()
