#!/usr/bin/env python3
"""Lightweight production decoder + real synthetic TLS fixture smoke test. No Docker/lab."""
import json, os, pathlib, socket, subprocess, tempfile, time, sys
from verify import EXPECTED, KINDS, voucher_for, eq, ts

ROOT=pathlib.Path(__file__).resolve().parents[1]

def cmd(*args, env=None, check=True):
    return subprocess.run([str(a) for a in args],cwd=ROOT,env=env,capture_output=True,text=True,check=check,timeout=90)

def main():
    with tempfile.TemporaryDirectory(prefix="p014-lab-smoke-") as d:
        path=pathlib.Path(d)
        cmd("go","build","-o",path/"connector",".")
        cmd("go","build","-o",path/"sim","./lab/simulator")
        cmd("openssl","req","-x509","-newkey","rsa:2048","-nodes","-keyout",path/"ca.key","-out",path/"ca.crt","-days","1","-subj","/CN=TP819-Local-Test")
        cmd("openssl","req","-newkey","rsa:2048","-nodes","-keyout",path/"server.key","-out",path/"server.csr","-subj","/CN=127.0.0.1")
        (path/"server.ext").write_text("subjectAltName=IP:127.0.0.1\nextendedKeyUsage=serverAuth\n")
        cmd("openssl","x509","-req","-in",path/"server.csr","-CA",path/"ca.crt","-CAkey",path/"ca.key","-CAcreateserial","-out",path/"server.crt","-days","1","-extfile",path/"server.ext")
        with socket.socket() as sock:
            sock.bind(("127.0.0.1",0));port=sock.getsockname()[1]
        env={**os.environ,"P014_FIXTURE_DIR":d,"P014_FIXTURE_ADDR":f"127.0.0.1:{port}"}
        sim=subprocess.Popen([str(path/"sim")],env=env,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        try:
            anchor=int(time.time())-60
            (path/"state.json").write_text(json.dumps({"anchor":anchor,"phase":"baseline"}))
            for _ in range(50):
                try:
                    with socket.create_connection(("127.0.0.1",port),timeout=.1): break
                except OSError: time.sleep(.1)
            else: raise RuntimeError("fixture did not start")
            trusted={**os.environ,"SSL_CERT_FILE":str(path/"ca.crt"),"ENERGY_DATA_ALLOWED_CIDRS":"127.0.0.1/32"}
            # Probe's TLS verification must remain enabled; local ephemeral CA only.
            untrusted={**trusted,"SSL_CERT_FILE":"/nonexistent-tp819-ca"}
            for phase in ("baseline","recovery"):
                (path/"state.json").write_text(json.dumps({"anchor":anchor,"phase":phase}))
                for k in KINDS:
                    obj=voucher_for(k,"127.0.0.1","smoke-test")
                    obj["energy_config"]["endpoint"]=f"https://127.0.0.1:{port}/api/{k}"
                    (path/"voucher.json").write_text(json.dumps(obj))
                    if sys.platform=="darwin":
                        # Darwin uses Keychain trust rather than SSL_CERT_FILE. Avoid changing
                        # host trust store: exercise real production client + decoder in Go test.
                        e={**os.environ,"P014_TEST_VOUCHER":str(path/"voucher.json"),"P014_TEST_CA":str(path/"ca.crt"),"P014_TEST_OUT":str(path/"output.json")}
                        check=cmd("go","test","-count=1","-run","^TestLabTLSFixtureProbe$",".",env=e,check=False)
                        assert check.returncode==0,check.stdout
                        result=json.loads((path/"output.json").read_text())
                    else:
                        if k=="tariff" and phase=="baseline":
                            assert cmd(path/"connector","-probe-config",path/"voucher.json",env=untrusted,check=False).returncode!=0
                        result=json.loads(cmd(path/"connector","-probe-config",path/"voucher.json",env=trusted).stdout)["values"]
                    exp=EXPECTED[k]; vals=exp[phase]; series=json.loads(result["series_json"])
                    assert result["unit"]==exp["unit"] and result["source_timezone"]==result["market_timezone"]=="Europe/Berlin"
                    assert len(series)==len(vals) and all(eq(row["value"],v) for row,v in zip(series,vals))
                    base=anchor-(3600 if k=="actual" else 0)
                    assert all(ts(row["start"])==base+1200*i and ts(row["end"])==base+1200*(i+1) for i,row in enumerate(series))
                    if k=="actual":
                        assert not result["has_current"] and not result["has_next"] and eq(result["latest_completed_value"],vals[-1])
                    else:
                        assert result["has_current"] and result["has_next"] and eq(result["current_value"],vals[0]) and eq(result["next_value"],vals[1])
                    print(f"PASS {k} {phase}: {exp['unit']} {vals}")
        finally:
            sim.terminate();sim.wait(timeout=5)
    print("PASS real synthetic TLS fixture, CA restriction, production decoder; no platform acceptance.")

if __name__=="__main__":main()
