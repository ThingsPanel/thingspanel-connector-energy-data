#!/usr/bin/env python3
"""Isolated test-harness acquisition only. Pull each exact active stock ref once.

Do not echo Compose config or Docker stderr; only fixed known refs/categories
reach acceptance evidence. Never retry, change a pin, skip a failed ref, or build.
"""
import json
import pathlib
import subprocess
import sys
import tempfile
import time
from pull_diagnostics import PINS, classify

REG = 'registry.cn-hangzhou.aliyuncs.com/thingspanel/'
NAMES = {
    'eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281': REG+'thingspanel-go',
    'b3aee8860fbbd9d1141ae1ddd9af16b572abc2176f102af0f09250e057f9586c': REG+'thingspanel-encore',
    '6524a7dd80b3885f95b8f16e5879303b38dc7485a97876f97453b760cf47cecd': REG+'thingspanel-mosquitto',
    '4ec8ec0b245727ffcae6dbb29b2aeb8a38a9415b935fec6d07ddb3883f2f99b2': REG+'thingspanel-vue',
    '6066d80f3dd1c74d871220d0610f1f76cd682450728586592a61986e4476f570': REG+'timescaledb',
    '6c1bfe51a01964eb6b18e5d93548ca998fcbd4533ffc0f9ff7191c4de0b5763f': REG+'redis',
    '417e88dc078fe14663593dafcda861acba357cb89043d955152f4f582a5d7cd9': REG+'thingsvis-server',
    '38a843026448301dc5d5864f254cd29b2242dca0f7ccf5c773952772e60bc448': REG+'thingsvis-studio',
    'bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab': 'alpine',
}
EXPECTED = {service: NAMES[digest]+'@sha256:'+digest for service,digest in PINS.items()}
PLATFORM='linux/amd64'
MAX_TOTAL=1800
MAX_PULL=300
MAX_CHECK=30
MAX_LOG=1024*1024
INSPECT_FORMAT='{"digests":{{json .RepoDigests}},"os":{{json .Os}},"arch":{{json .Architecture}}}'

class GateError(Exception):
    def __init__(self, category, digest='unknown'):
        self.category=category
        self.digest=digest

def plan(config):
    """Fail closed on missing/extra services, changed refs, build or platform."""
    if not isinstance(config,dict) or not isinstance(config.get('services'),dict):
        raise GateError('invalid-compose-config')
    services=config['services']
    if set(services)!=set(EXPECTED):
        raise GateError('unexpected-active-service-set')
    for name, expected in EXPECTED.items():
        s=services[name]
        if not isinstance(s,dict) or s.get('image')!=expected or s.get('build') is not None or s.get('platform') not in (None,'',PLATFORM) or s.get('profiles') or s.get('pull_policy') in ('never','build'):
            raise GateError('unexpected-compose-image-contract')
    # backend first, thereafter exact deterministic order. Each distinct ref once.
    refs=sorted(set(EXPECTED.values()),key=lambda ref:(ref!=EXPECTED['backend'],ref))
    if len(refs)!=9 or len(EXPECTED)!=20:
        raise GateError('unexpected-ref-count')
    return refs

def run(argv, timeout):
    # Read only bounded tail; full compose config is separately capped.
    with tempfile.TemporaryFile() as out, tempfile.TemporaryFile() as err:
        p=subprocess.run(argv,stdout=out,stderr=err,timeout=timeout,check=False)
        if argv[1:3]==['compose','config']:
            if out.tell()>8*MAX_LOG:
                raise GateError('compose-config-size-limit')
            out.seek(0)
        else:
            out.seek(max(0,out.tell()-MAX_LOG))
        err.seek(max(0,err.tell()-MAX_LOG))
        return p.returncode,out.read().decode('utf-8','replace'),err.read().decode('utf-8','replace')

def bounded(run_cmd, argv, budget, clock, per_command, digest='unknown'):
    remaining=budget-clock()
    if remaining<=0:
        raise GateError('total-timeout',digest)
    try:
        return run_cmd(argv, min(per_command,remaining))
    except subprocess.TimeoutExpired:
        raise GateError('command-timeout',digest) from None
    except OSError:
        raise GateError('command-unavailable',digest) from None

def read_plan(run_cmd, budget, clock):
    rc,out,_=bounded(run_cmd,['docker','compose','config','--format','json'],budget,clock,MAX_CHECK)
    if rc:
        raise GateError('compose-config-failed')
    try:
        cfg=json.loads(out)
    except (ValueError,TypeError):
        raise GateError('invalid-compose-config') from None
    return plan(cfg)

def category(out,err):
    # Require one recognized root category; never echo raw stdout/stderr.
    cats={c for _,_,c in classify(out+'\n'+err) if c not in ('unknown','context-canceled')}
    return next(iter(cats)) if len(cats)==1 else 'unclassified-pull-failure'

def verify_local(ref, out):
    try:
        data=json.loads(out)
    except (ValueError,TypeError):
        return False
    if not isinstance(data,dict) or data.get('os')!='linux' or data.get('arch')!='amd64' or not isinstance(data.get('digests'),list):
        return False
    accepted={ref}
    # Docker canonicalizes the short official alpine repository. These are the
    # same Docker Hub library name, not a mirror or a replacement source.
    if ref.startswith('alpine@'):
        accepted.update({'docker.io/library/'+ref,'library/'+ref})
    return any(d in accepted for d in data['digests'] if isinstance(d,str))

def execute(run_cmd=run,clock=time.monotonic,emit=print):
    budget=clock()+MAX_TOTAL
    refs=read_plan(run_cmd,budget,clock)
    emit('PASS official-image-plan active-services=20 unique-pinned-refs=9 platform=linux/amd64')
    for ref in refs:
        digest=ref.split('@',1)[1]
        emit('START official-pinned-image ref='+digest)
        rc,out,err=bounded(run_cmd,['docker','image','pull','--platform',PLATFORM,ref],budget,clock,MAX_PULL,digest)
        if rc:
            raise GateError(category(out,err),digest)
        rc,out,_=bounded(run_cmd,['docker','image','inspect','--format',INSPECT_FORMAT,ref],budget,clock,MAX_CHECK,digest)
        if rc or not verify_local(ref,out):
            raise GateError('local-exact-digest-platform-not-verified',digest)
        emit('PASS official-pinned-image ref='+digest)
    if read_plan(run_cmd,budget,clock)!=refs:
        raise GateError('changed-compose-image-plan')
    emit('PASS official-image-plan unchanged-after-pull verified-refs=9')

def main():
    try:
        execute()
    except GateError as e:
        print(f'DIAG official-pinned-image ref={e.digest} category={e.category}')
        return 1
    except Exception:
        # Do not leak unknown command/config contents or environment in traces.
        print('DIAG official-pinned-image ref=unknown category=unexpected-harness-error')
        return 1
    return 0

if __name__=='__main__':
    sys.exit(main())
