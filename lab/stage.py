#!/usr/bin/env python3
"""Stage only P014's local images and one simulator in the explicitly isolated TP819 lab."""
import argparse
import hashlib
import ipaddress
import json
import os
from pathlib import Path
import re
import subprocess
import sys
import time

ROOT = Path(__file__).resolve().parents[1]
LAB = Path("/Volumes/KIOXIA/code/tp819-lab-v1410")
PROJECT = "tp819-lab-v1410"
NETWORK = PROJECT + "_thingspanel_network"
SUBNET = ipaddress.ip_network("172.31.219.0/24")
LABEL = "tp819.lab=" + PROJECT
PLUGIN_LABEL = "tp819.plugin=energy-data"

def run(*cmd, timeout=120, check=True):
    p = subprocess.run([str(i) for i in cmd], cwd=ROOT, text=True, capture_output=True,
                       timeout=timeout, check=False)
    if check and p.returncode:
        # Docker errors can include runtime config; do not include arbitrary full stdout.
        raise RuntimeError(f"Command failed: {cmd[0]} {cmd[1]}, exit={p.returncode}")
    return p.stdout.strip()

def atomic(path, doc, mode=0o644):
    tmp = path.with_suffix(".tmp")
    tmp.write_text(json.dumps(doc, ensure_ascii=False, indent=2) + "\n", encoding="utf-8")
    os.chmod(tmp, mode)
    tmp.replace(path)

def assert_lab():
    assert LAB.is_dir(), "isolated lab directory missing"
    nets = json.loads(run("docker", "network", "inspect", NETWORK))
    assert len(nets)==1 and nets[0]["Name"]==NETWORK
    assert nets[0]["Labels"].get("com.docker.compose.project")==PROJECT, "not TP819 project network"
    assert any(ipaddress.ip_network(x["Subnet"])==SUBNET for x in nets[0]["IPAM"]["Config"]), "lab subnet mismatch"
    return nets[0]

def prepare(run_id):
    assert re.fullmatch(r"[a-z0-9][a-z0-9-]{5,24}", run_id), "use a unique 6–25 char run ID"
    assert_lab()
    gitsha = run("git","rev-parse","HEAD")
    assert not run("git","status","--porcelain"), "commit lab fixture/harness before staging images"
    runroot=LAB/"p014-runs"/run_id
    runroot.mkdir(parents=True, mode=0o700, exist_ok=False)
    state=runroot/"fixture-state"
    state.mkdir(mode=0o755)
    atomic(state/"state.json", {"anchor":int(time.time())-60,"phase":"baseline"})
    conn_tag=f"{PROJECT}/p014-connector:{run_id}-{gitsha[:12]}"
    base_tag=f"{PROJECT}/p014-base:{run_id}-{gitsha[:12]}"
    sim_tag=f"{PROJECT}/p014-simulator:{run_id}-{gitsha[:12]}"
    sim=f"{PROJECT}-p014-sim-{run_id}"
    start={"run_id":run_id,"commit":gitsha,"simulator":sim,"image":conn_tag,"sim_image":sim_tag}
    atomic(runroot/"staging.json",start)
    net=assert_lab()
    occupied={item["IPv4Address"].split("/")[0] for item in net["Containers"].values()}
    addr=next(str(ip) for ip in reversed(list(SUBNET.hosts())) if str(ip) not in occupied and int(ip)%256>200)
    # Private ephemeral CA, not a TLS bypass. No private keys copied into build context.
    cert=runroot/"cert";cert.mkdir(mode=0o700)
    run("openssl","req","-x509","-newkey","rsa:2048","-nodes","-keyout",cert/"ca.key","-out",cert/"ca.crt","-days","2","-subj","/CN=TP819-P014-Lab-Only")
    os.chmod(cert/"ca.key",0o600)
    run("openssl","req","-newkey","rsa:2048","-nodes","-keyout",state/"server.key","-out",cert/"server.csr","-subj",f"/CN={addr}")
    ext=cert/"server.ext";ext.write_text(f"subjectAltName=IP:{addr}\nextendedKeyUsage=serverAuth\n")
    run("openssl","x509","-req","-in",cert/"server.csr","-CA",cert/"ca.crt","-CAkey",cert/"ca.key","-CAcreateserial","-out",state/"server.crt","-days","2","-extfile",ext)
    # Simulator uid cannot read the parent private directory by host but mount is read-only.
    os.chmod(state/"server.key",0o444);os.chmod(state/"server.crt",0o444)
    ctx=runroot/"trust-build";ctx.mkdir(mode=0o700)
    (ctx/"lab-ca.crt").write_bytes((cert/"ca.crt").read_bytes())
    (ctx/"Dockerfile").write_text(f"FROM {base_tag}\nUSER root\nCOPY lab-ca.crt /usr/local/share/ca-certificates/tp819-p014.crt\nRUN update-ca-certificates\nUSER 10001\n")
    for tag, dockerfile in [(base_tag,"Dockerfile"),(sim_tag,"lab/Dockerfile.sim")]:
        run("docker","build","--platform","linux/arm64","--label",LABEL,"--label",PLUGIN_LABEL,
            "-f",dockerfile,"-t",tag,".",timeout=900)
    run("docker","build","--platform","linux/arm64","--label",LABEL,"--label",PLUGIN_LABEL,
        "-t",conn_tag,ctx,timeout=900)
    conn=json.loads(run("docker","image","inspect",conn_tag))[0]
    imsim=json.loads(run("docker","image","inspect",sim_tag))[0]
    for image in (conn,imsim):
        assert image["Os"]=="linux" and image["Architecture"]=="arm64"
        assert image["Config"]["Labels"].get("tp819.lab")==PROJECT
        assert re.fullmatch(r"sha256:[a-f0-9]{64}",image["Id"])
    assert_lab()
    run("docker","run","-d","--pull=never","--name",sim,"--label",LABEL,"--label",PLUGIN_LABEL,
        "--label",f"tp819.run={run_id}","--network",NETWORK,"--ip",addr,"--cap-drop=ALL",
        "--security-opt=no-new-privileges","--read-only","--restart=no",
        "--mount",f"type=bind,src={state},dst=/fixture,readonly",sim_tag)
    ins=json.loads(run("docker","inspect",sim))[0]
    assert ins["Config"]["Labels"].get("tp819.run")==run_id
    assert ins["State"]["Running"] and set(ins["NetworkSettings"]["Networks"])=={NETWORK}
    assert ins["NetworkSettings"]["Networks"][NETWORK]["IPAddress"]==addr
    e=json.loads((ROOT/"plugin-catalog-entry.example.json").read_text())
    e["version"]="1.0.0-lab."+conn["Id"][7:15]
    e["image_platform"]="linux/arm64";e["image_id"]=conn["Id"]
    e["description"]="P014 isolated TP819 energy data synthetic TLS provider"
    env={"CONNECTOR_SERVICE_IDENTIFIER":"energy-data","CONNECTOR_INSTANCE_ID":"energy-data-1",
         "THINGSPANEL_BACKEND_URL":"http://backend:9999","TP_MQTT_BROKER":"tcp://mosquitto:1883",
         "SERVICE_SYNC_INTERVAL":"5s","ENERGY_DATA_ALLOWED_CIDRS":addr+"/32"}
    e["env"]=[f"{k}={v}" for k,v in env.items()]
    atomic(runroot/"entry.json",e)
    atomic(runroot/"stage.json",{**start,"simulator_ip":addr,"local_image_id":conn["Id"],
                               "local_sim_image_id":imsim["Id"],"plugin_id":e["id"],
                               "version":e["version"],"entry_sha256":hashlib.sha256((runroot/"entry.json").read_bytes()).hexdigest(),
                               "network":NETWORK})
    print(f"P014 entry ready for root lab catalog merge/sign: {runroot/'entry.json'}")
    print(f"Local image ID: {conn['Id']}; lab version: {e['version']}; sim: {sim}; domain: {addr}")
    print("No catalog mutation, install, push or production operation performed.")

def main():
    p=argparse.ArgumentParser()
    p.add_argument("--run-id",required=True)
    p.add_argument("--confirm-isolated-lab-ready",action="store_true",help="ONLY after TP819 lab maintainer confirms ready")
    args=p.parse_args()
    if not args.confirm_isolated_lab_ready:
        p.error("lab maintainer must confirm readiness before staging")
    prepare(args.run_id)

if __name__=="__main__":
    main()
