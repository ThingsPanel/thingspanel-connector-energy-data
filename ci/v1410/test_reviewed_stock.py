"""Offline tests of verifier only, never a substitute for stock acceptance."""
import os
import json
import pathlib
import tempfile
import time
import unittest
from unittest.mock import patch

os.environ.setdefault('TP819_LAB_DIR',str(pathlib.Path(tempfile.gettempdir())/'tp819-review-not-running'))
import reviewed_stock as s

class TestReview(unittest.TestCase):
    def test_exact_selector_string(self):
        self.assertEqual(len(s.make_voucher('DE-LU').encode()),143)
        for k in s.KINDS:
            v=json.loads(s.make_voucher(k))
            self.assertEqual(json.loads(v['energy_config']),{'profile':s.profile(k)})
            self.assertLess(len(s.make_voucher(k).encode()),999)
        self.assertEqual(len(set(map(s.number_for,s.KINDS))),3)
        neg=json.loads(s.make_voucher('DE-LU',invalid_probe=True)); self.assertEqual(json.loads(neg['energy_config']),{'profile':'D014/DE-LU','timeout_seconds':11})
        self.assertNotEqual(s.make_voucher('DE-LU',True),s.make_voucher('DE-LU'))
        self.assertEqual(s.number_for('DK1'),'energy-3fb12b3655a2dc8df5121198')
        self.assertEqual(s.number_for('DK2'),'energy-ba2a8127807391660db99cce')
    def test_form_legacy_svcr_dialect(self):
        prop={'dataKey':'energy_config','type':'input','placeholder':'D014/DE-LU', 'validate':{'type':'string','required':True}}
        self.assertTrue(s.validate_legacy_svcr_form([prop]))
        self.assertFalse(s.validate_legacy_svcr_form([prop,prop]))
        self.assertFalse(s.validate_legacy_svcr_form({'properties':{'energy_config':{'type':'string','description':'D014/DE-LU'}}}))
        for bad in ({**prop,'type':'select'},{**prop,'placeholder':'wrong'},{**prop,'validate':{'type':'number','required':True}},{**prop,'validate':{'type':'string','required':False}}):
            self.assertFalse(s.validate_legacy_svcr_form([bad]))
    def test_provenance_and_history_candidate_gate(self):
        from datetime import datetime,timezone
        did='synthetic-id'
        for k in s.KINDS:
            p,source,host,path,unit,metric,series,tz,market,n,period,license,attribution,url=s.settings(k)
            now=int(time.time());a=now//period*period;b=a+period
            stamp=lambda x:datetime.fromtimestamp(x,timezone.utc).isoformat().replace('+00:00','Z')
            vals=dict(provider_id=p,source_id=source,unit=unit,metric=metric,series_type=series,source_timezone=tz,market_timezone=market,region=k,data_license=license,attribution=attribution,data_source_url=url,data_changes='Source periods normalized to UTC; values converted to canonical units; no interpolation',current_value=n,has_current=True,current_valid_from=stamp(a),current_valid_to=stamp(b),fetched_at=stamp(now),observed_at=stamp(now),interval_count=1,gap_count=0,series_json=json.dumps([{'start':stamp(a),'end':stamp(b),'value':n}]))
            def rows():
                return [dict(key=key,value=v,device_id=did,ts=now) for key,v in vals.items()]
            with patch.object(s,'api',side_effect=lambda *a,**kw:rows()):
                self.assertEqual(s.current('unused',k,{'device_id':did})['value'],n)
                vals['data_license']='wrong';self.assertIsNone(s.current('unused',k,{'device_id':did}))
                vals['data_license']=license;vals['current_value']=n+1;self.assertIsNone(s.current('unused',k,{'device_id':did}))

if __name__=='__main__':unittest.main()
