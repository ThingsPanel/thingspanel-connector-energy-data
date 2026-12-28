#!/usr/bin/env python3
"""Classify the existing private Compose pull stderr without revealing its text.

No pulls, registry queries, service changes, or credentials access. Unattributed
messages remain unattributed; canceled sibling pulls are not diagnosed as cause.
Only fixed service names, reviewed immutable digest and category are emitted.
"""
import re
import sys

# Exact active default v1.4.10 pins from prepare_stack.py. Optional TDengine
# profile is not active and is deliberately not attributed to a pinned ref.
PINS = {
    'frontend': '4ec8ec0b245727ffcae6dbb29b2aeb8a38a9415b935fec6d07ddb3883f2f99b2',
    'postgres': '6066d80f3dd1c74d871220d0610f1f76cd682450728586592a61986e4476f570',
    'redis': '6c1bfe51a01964eb6b18e5d93548ca998fcbd4533ffc0f9ff7191c4de0b5763f',
    'thingsvis-server': '417e88dc078fe14663593dafcda861acba357cb89043d955152f4f582a5d7cd9',
    'thingsvis-studio': '38a843026448301dc5d5864f254cd29b2242dca0f7ccf5c773952772e60bc448',
    'notification-gateway': 'bc21487101ae47172509130ee1092cc273a831968d64b617776d1f69c81e42ab',
}
for name in ('backend', 'notification-smtp', 'notification-unipush',
             'notification-webhook', 'notification-dingtalk', 'notification-aliyunsms',
             'notification-aliyunvoice', 'notification-wecom', 'notification-manager',
             'automation-scheduler'):
    PINS[name] = 'eb1409e8804845420f634a74c314ffc6debd580e52c19d4e6ce8cb8d8e7b0281'
for name in ('broker-owner', 'mosquitto'):
    PINS[name] = '6524a7dd80b3885f95b8f16e5879303b38dc7485a97876f97453b760cf47cecd'
for name in ('encore-api', 'notification-core'):
    PINS[name] = 'b3aee8860fbbd9d1141ae1ddd9af16b572abc2176f102af0f09250e057f9586c'
SERVICES = re.compile(r'(?<![\w./-])(' + '|'.join(sorted(map(re.escape, PINS), key=len, reverse=True))
                      + r')\s+(?:error|failed|interrupted|canceled|cancelled)\b', re.I)
ANSI = re.compile(r'\x1b\[[0-?]*[ -/]*[@-~]')
CATEGORY_PATTERNS = (
    ('rate-limited', r'(?:http(?: status)?|status(?: code)?|response(?: status)?)\s*[:=]?\s*429\b|toomanyrequests|too many requests|rate limit'),
    ('auth-denied', r'(?:http(?: status)?|status(?: code)?|response(?: status)?)\s*[:=]?\s*(?:401|403)\b|unauthorized|authentication required|pull access denied|access forbidden|requested access .* denied'),
    ('manifest-or-platform', r'manifest unknown|manifest[^\n]*not found|no matching manifest|no match for platform|repository does not exist'),
    ('storage', r'no space left on device|disk quota exceeded|read-only file system'),
    ('network-timeout', r'context deadline exceeded|i/o timeout|tls handshake timeout|timed out|timeout'),
    ('tls-certificate', r'x509:|certificate[^\n]*(?:unknown authority|expired|verify|verification|not valid)|tls:'),
    ('network-dns', r'no such host|temporary failure in name resolution|server misbehaving|\blookup\s+[^\n]+:'),
    ('network-connect', r'connection refused|connection reset by peer|network is unreachable|unexpected eof|\beof\b|no route to host|\bdial tcp\b'),
    ('registry-5xx', r'(?:http(?: status)?|status(?: code)?|response(?: status)?)\s*[:=]?\s*(?:500|502|503|504)\b|bad gateway|service unavailable|gateway timeout|internal server error'),
    ('context-canceled', r'context cancel(?:l)?ed|\binterrupted\b'),
)
PATTERNS = tuple((category, re.compile(pat, re.I)) for category, pat in CATEGORY_PATTERNS)
KNOWN_DIGESTS = frozenset(PINS.values())


def classify(text):
    """Return fixed categories only; never expose arbitrary log fragments."""
    out = []
    for raw in text.replace('\r', '\n').splitlines():
        line = ANSI.sub('', raw)
        match = SERVICES.search(line)
        category = next((name for name, pattern in PATTERNS if pattern.search(line)), None)
        if match:
            service = match.group(1).lower()
            # A Compose progress-line label is evidence about that service's
            # pull, not independent proof of the underlying registry cause.
            row = (service, 'sha256:' + PINS[service], category or 'unknown')
        elif category:
            digests = {d.lower() for d in re.findall(r'sha256:([a-f0-9]{64})\b', line, re.I)}
            known = digests & KNOWN_DIGESTS
            # Only use directly stated, single known digest; no inferred service.
            ref = 'sha256:' + next(iter(known)) if len(digests) == len(known) == 1 else 'unknown'
            row = ('unattributed', ref, category)
        else:
            continue
        if row not in out:
            out.append(row)
    return out or [('unattributed', 'unknown', 'unknown')]


def evidence(text):
    return '\n'.join(f'DIAG official-image-pull service={service} ref={ref} category={category}'
                     for service, ref, category in classify(text))


def main(path):
    # Compose progress logs can be large. Read at most the final 1 MiB only.
    with open(path, 'rb') as f:
        f.seek(0, 2)
        f.seek(max(f.tell() - 1024 * 1024, 0))
        text = f.read().decode('utf-8', errors='replace')
    print(evidence(text))


if __name__ == '__main__':
    if len(sys.argv) != 2:
        raise SystemExit(2)
    main(sys.argv[1])
