#!/usr/bin/env python3
import unittest
from pull_diagnostics import classify, evidence, PINS


class DiagnosticTests(unittest.TestCase):
    def test_fixed_service_and_secret_omission(self):
        text = ('\x1b[31m ✘ backend Error Get "https://secret-token@example.invalid/v2/pull": '
                'x509: certificate signed by unknown authority\x1b[0m\r\n'
                ' ! frontend Interrupted\n'
                'Error response from daemon: Get "https://password@example.invalid": lookup registry: no such host\n')
        report = evidence(text)
        self.assertIn('service=backend ref=sha256:'+PINS['backend']+' category=tls-certificate', report)
        self.assertIn('service=frontend ref=sha256:'+PINS['frontend']+' category=context-canceled', report)
        self.assertIn('service=unattributed ref=unknown category=network-dns', report)
        self.assertNotIn('secret-token',report)
        self.assertNotIn('password',report)
        self.assertNotIn('example.invalid',report)
        self.assertNotIn('x509:',report)

    def test_classifications(self):
        for line, cat in [
            ('redis Error HTTP 429 Too Many Requests','rate-limited'),
            ('redis Error HTTP 403 Forbidden','auth-denied'),
            ('redis Error manifest unknown','manifest-or-platform'),
            ('redis Error no space left on device','storage'),
            ('redis Error net/http: TLS handshake timeout','network-timeout'),
            ('redis Error x509: certificate expired','tls-certificate'),
            ('redis Error dial tcp: lookup registry: no such host','network-dns'),
            ('redis Error dial tcp: connection refused','network-connect'),
            ('redis Error HTTP 503 Service Unavailable','registry-5xx'),
            ('redis Error context canceled','context-canceled'),
            ('redis Error unexpected raw private text','unknown'),
        ]:
            with self.subTest(cat=cat):
                self.assertEqual(classify(line),[('redis','sha256:'+PINS['redis'],cat)])

    def test_global_digest_and_no_inference(self):
        digest=PINS['backend']
        self.assertEqual(classify(f'Error response from daemon image sha256:{digest}: timeout'),
                         [('unattributed','sha256:'+digest,'network-timeout')])
        self.assertEqual(classify('Error response from daemon: unauthorized'),[('unattributed','unknown','auth-denied')])
        self.assertEqual(classify('not-a-service Error password text'),[('unattributed','unknown','unknown')])
        self.assertEqual(classify('redis Pulling\nredis Pull complete'),[('unattributed','unknown','unknown')])
        self.assertEqual(len(classify('redis Error timeout\nredis Error timeout')),1)
        self.assertEqual(len(PINS),20)
        self.assertEqual(len(set(PINS.values())),9)


if __name__ == '__main__':
    unittest.main()
