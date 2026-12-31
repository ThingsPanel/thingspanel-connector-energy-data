#!/usr/bin/env python3
from lab_api import *
admin,tenant=init()
catalog=api('GET','/api/v1/plugin/catalog',admin)
entries=[c for c in catalog if c.get('id')=='energy-data']
assert len(entries)==1,'signed P014 catalog entry absent'
entry=entries[0]
expected='1.0.0' if os.environ.get('TP819_D025_KIND')=='public' else ('1.0.2' if os.environ.get('TP819_CANDIDATE_REF') else '1.0.0')
assert entry.get('version')==expected
print('Verified P014 listed from signed Agent catalog', {'id':entry.get('id'),'version':entry.get('version'),'service_identifier':entry.get('service_identifier')})
previous=entry.get('installation')
if previous:
    print('Reusing existing P014 install observation',previous.get('state'));row=previous
    if row.get('state')=='failed':
        raise RuntimeError('Fresh-run installation unexpectedly already failed')
else:
    row=api('POST','/api/v1/plugin/installs',admin,{'plugin_id':'energy-data','config':{}},headers={'Idempotency-Key':'tp819-lab-p014-install-20261227'})
    print('P014 install accepted')
assert row.get('id')
for i in range(60):
    row=api('GET','/api/v1/plugin/installs/'+row['id'],admin)
    view={k:row.get(k) for k in ('id','plugin_id','state','desired','health','version','generation','op_step','error_code')}
    print('P014 install',view,flush=True)
    if row.get('state')=='enabled' and row.get('health')=='ok':
        assert row.get('version')==expected
        save_private('p014-install-evidence.json',view)
        break
    if row.get('state') in ('failed','disabled','error'):
        raise RuntimeError('P014 installation failed: '+str(view))
    time.sleep(5)
else: raise RuntimeError('P014 install deadline reached without enabled status')
