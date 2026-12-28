"""Offline checks; no lab API/Docker access."""
import ast
import json
import math
import time
import unittest
from datetime import datetime, timezone
from pathlib import Path
from fixture import *

class FixtureContract(unittest.TestCase):
    def test_exact_profiles(self):
        self.assertEqual(len(RECOVERY_KINDS),7)
        self.assertEqual(len(INITIAL_BASE),3)
        self.assertEqual(len(CANONICAL_KINDS),3)
        self.assertEqual(set(BIND_KINDS),set(KINDS))
        self.assertEqual(len({number_for(k) for k in KINDS}),13)
        for k in INITIAL_KINDS:
            if k in CANONICAL_KINDS:
                self.assertEqual(json.loads(json.loads(voucher_for(k))['energy_config']),{'profile':CANONICAL_SELECTORS[k]})
            else:
                self.assertEqual(json.loads(voucher_for(k))['energy_config'],config_for(k))
            self.assertLessEqual(len(voucher_for(k)),999)
            fields={f['data_identifier'] for f in model_fields(k)}
            self.assertTrue({'attribution','data_license','data_source_url','data_changes','region','current_value','next_value'}<=fields)
        self.assertEqual(config_for('brightsky')['interval_seconds'],3600)
        for k in ('neso-region','neso-postcode'):
            self.assertEqual(config_for(k)['interval_seconds'],600)
            self.assertEqual(config_for(k)['min_request_gap_seconds'],60)
        for k in ('energinet-dk1','energinet-dk2'):
            self.assertEqual(config_for(k)['interval_seconds'],900)
            self.assertEqual(config_for(k)['min_request_gap_seconds'],300)
        self.assertEqual(config_for('energycharts-de-lu')['interval_seconds'],3600)
        self.assertEqual(config_for('energycharts-de-lu')['min_request_gap_seconds'],60)
        self.assertNotEqual(source_for('neso-region'),source_for('neso-postcode'))

    def test_initial_readback_requires_provenance_gap_and_history(self):
        # Load only pure validation functions, never execute readback.py's real
        # tenant API initialization or main workflow. Supply mock API responses.
        tree=ast.parse(Path(__file__).with_name('readback.py').read_text())
        funcs=[n for n in tree.body if isinstance(n,ast.FunctionDef) and n.name in ('equal','initial_current','initial_history')]
        ns={'time':time,'math':math,'json':json,'EXPECTED':EXPECTED,'config_for':config_for,'parse_ts':parse_ts,'tenant':'synthetic','initial_failure':{},'anchor':int(time.time())-60}
        exec(compile(ast.Module(body=funcs,type_ignores=[]),'readback validators','exec'),ns)
        now=time.time()
        fmt=lambda x:datetime.fromtimestamp(x,timezone.utc).isoformat().replace('+00:00','Z')
        for k in INITIAL_KINDS:
            c=config_for(k);e=EXPECTED[k];duration=e['duration'];first=math.floor(now/duration)*duration
            values={'provider_id':c['provider_id'],'source_id':c['source_id'],'region':c['region'],'metric':e['metric'],'series_type':e['series_type'],'unit':e['unit'],
                'source_timezone':c['timezone'],'market_timezone':c['market_timezone'],'attribution':c['attribution'],'data_license':c['data_license'],'data_source_url':c['data_source_url'],
                'data_changes':('Forecast sources only; ended/null records omitted; source times normalized to UTC; no interpolation' if k=='brightsky' else 'Source periods normalized to UTC; values converted to canonical units; no interpolation'),
                'interval_count':len(e['baseline']),'gap_count':e['gaps'],'series_json':json.dumps([{'start':fmt(first+off*duration),'end':fmt(first+(off+1)*duration),'value':v} for v,off in zip(e['baseline'],e['offsets'])]),
                'fetched_at':fmt(now),'observed_at':fmt(now),'has_current':True,'has_next':True,'current_value':e['baseline'][0],'next_value':e['baseline'][1],
                'current_valid_from':fmt(first),'current_valid_to':fmt(first+duration),'next_valid_from':fmt(first+duration),'next_valid_to':fmt(first+2*duration)}
            rows=lambda:[{'key':key,'value':val,'ts':now,'device_id':'expected-device'} for key,val in values.items()]
            ns['api']=lambda *args,**kwargs:rows()
            info={'device_id':'expected-device'}
            observed=ns['initial_current'](k,info)
            self.assertTrue(observed,k)
            self.assertTrue(ns['initial_history'](k,info,observed))
            values['attribution']='wrong provenance'
            self.assertIsNone(ns['initial_current'](k,info))
            values['attribution']=c['attribution'];values['gap_count']+=1
            self.assertIsNone(ns['initial_current'](k,info))
            values['gap_count']=e['gaps'];values['current_value']=999
            self.assertFalse(ns['initial_history'](k,info,observed))

if __name__=='__main__':
    unittest.main()
