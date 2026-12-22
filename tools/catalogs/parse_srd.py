#!/usr/bin/env python3
"""Print a JSON array of {name, tier} from the local Daggerheart SRD 2.0 PDF.

Usage: python3 parse_srd.py path/to/srd.pdf > adversaries.json
Requires Poppler's pdftotext. Fails closed on unexpected page layout or names.
No network access; no PDF text other than names is written to the manifest.
"""
import argparse
from collections import Counter
import json
from pathlib import Path
import re
import subprocess
import xml.etree.ElementTree as ET


EXPECTED = Counter({1: 86, 2: 78, 3: 55, 4: 45})
# The actual heading on p. 153 differs from the p. 96 index.
SPELLINGS = {'Outer Realms Corruptor': 'Outer Realms Corrupter'}


def extract(pdf, first, last, mode):
    return subprocess.check_output([
        'pdftotext', '-enc', 'UTF-8', mode, '-f', str(first), '-l', str(last),
        str(Path(pdf).resolve(strict=True)), '-'
    ]).decode('utf-8')


def index_entries(pdf):
    pages = extract(pdf, 95, 96, '-layout').split('\f')
    # Column starts in Poppler's monospaced layout. Tier sections continue
    # across columns and the page break, so read down before moving right.
    for page, cuts in zip(pages, [(0, 45, 84, 200), (0, 32, 65, 200)]):
        for left, right in zip(cuts, cuts[1:]):
            for row in page.splitlines():
                cell = row[left:right].strip()
                heading = re.match(r'TIER ([1-4])\b', cell)
                if heading:
                    tier = int(heading[1])
                elif cell.startswith('•'):
                    name = cell[1:].strip()
                    if name == 'Fallen Warlord: Undefeated':
                        name += ' Champion'  # single wrapped name, p. 96
                    yield tier, SPELLINGS.get(name, name)


def actual_entries(pdf):
    root = ET.fromstring(extract(pdf, 97, 158, '-bbox-layout'))
    for page in root.findall('.//{*}page'):
        lines = [(float(line.get('xMin')), float(line.get('yMin')),
                  ' '.join(word.text for word in line))
                 for line in page.findall('.//{*}line')]
        for x, y, text in lines:
            # Some pages encode tier digits as private-use glyphs.
            match = re.match(r'Tier ([1-4\ue541-\ue544]) ', text)
            if not match:
                continue
            digit = match[1]
            tier = int(digit) if digit.isdigit() else ord(digit) - 0xE540
            # One or two uppercase title lines immediately above this tier,
            # aligned to its left edge in the same column (PDF points).
            title = sorted((top, value) for left, top, value in lines
                           if abs(left - x) < 4 and 0 < y - top < 37
                           and value.isupper() and not value.startswith('TIER'))
            yield tier, ' '.join(value for _, value in title)


def manifest(pdf):
    entries = list(index_entries(pdf))
    indexed = Counter((tier, name.upper()) for tier, name in entries)
    actual = Counter(actual_entries(pdf))
    if Counter(t for t, _ in entries) != EXPECTED or len(indexed) != len(entries):
        raise ValueError('Unexpected SRD 2.0 index counts or duplicate names')
    if indexed != actual:
        raise ValueError(f'Index/heading mismatch: {sum((indexed - actual).values())} '
                         f'missing, {sum((actual - indexed).values())} unexpected')
    return [{'name': name, 'tier': tier} for tier, name in entries]


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('pdf', type=Path)
    args = parser.parse_args()
    print(json.dumps(manifest(args.pdf), indent=2, ensure_ascii=False))
