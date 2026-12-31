"""Offline fixture boundary check, no platform or upstream requests."""
import json
import unittest
from urllib.parse import urlsplit, parse_qs
from fixture import KINDS, original_config, voucher_for, number_for

class D012Fixture(unittest.TestCase):
    def test_contract_parity(self):
        ids=set()
        for kind in KINDS:
            original=original_config(kind)
            packed=voucher_for(kind)
            candidate=json.loads(json.loads(packed)['energy_config'])
            changed={k for k in original.keys()|candidate.keys() if original.get(k)!=candidate.get(k)}
            self.assertEqual(changed, {'source_id','endpoint','interval_seconds','rate_group','min_request_gap_seconds'})
            self.assertLessEqual(len(packed.encode()),999)
            url=urlsplit(candidate['endpoint'])
            self.assertEqual(url.netloc,'172.31.219.240:18443')
            self.assertEqual(url.query,urlsplit(original['endpoint']).query)
            self.assertEqual(url.query,'start=now&startOffset=-PT15M&filter=%7B%22PriceArea%22%3A%5B%22'+kind[-3:].upper()+'%22%5D%7D')
            self.assertEqual(parse_qs(url.query),parse_qs(urlsplit(original['endpoint']).query))
            self.assertEqual(candidate['metric'],'carbon_intensity')
            self.assertEqual(candidate['series_type'],'forecast')
            self.assertEqual(candidate['input_unit'],'gCO2/kWh')
            self.assertEqual(candidate['data_license'],'CC BY 4.0')
            self.assertEqual(candidate['attribution'],'Energinet / Energi Data Service')
            self.assertEqual(candidate['auth'],{'type':'none'})
            self.assertEqual(candidate['record_guards'],[{'path':'/PriceArea','equals':kind[-3:].upper()}])
            ids.add(number_for(kind))
        self.assertEqual(len(ids),2)

if __name__=='__main__': unittest.main()
