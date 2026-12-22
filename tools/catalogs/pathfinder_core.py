"""Make a smaller private Pathfinder v9 from the reviewed v8 catalog."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import shutil
import tempfile


# The v8 importer preserves bundled Monster Core keys and prefixes every other
# NPC key with its source pack. Only apply this rule to that exact roster.
V8_UNITS = '02847425309180c08c9a639d81af548df7f2904f6835b7354992f92d1b4fd314'
EXPECTED = {'pc': 189, 'monster-core': 492, 'monster-core-2': 445, 'npc-core': 271}


def build(source, output):
    dest = output / 'pathfinder-2e' / '9'
    if dest.exists():
        raise FileExistsError(f'Refusing to overwrite a pinned plugin: {dest}')
    raw = (source / 'units.json').read_bytes()
    if hashlib.sha256(raw).hexdigest() != V8_UNITS:
        raise ValueError('Expected the reviewed Pathfinder v8 roster')
    original = Path(__file__).resolve().parents[2] / 'plugins/pathfinder-2e/7/units.json'
    original_keys = {u['key'] for u in json.loads(original.read_bytes()) if u['unitType'] == 'npc'}
    counts = Counter()
    units = []
    for unit in json.loads(raw):
        key = unit['key']
        if unit['unitType'] == 'pc':
            group = 'pc'
        elif key.startswith('npc-pathfinder-monster-core-2-'):
            group = 'monster-core-2'
        elif key in original_keys or key.startswith('npc-pathfinder-monster-core-'):
            group = 'monster-core'
        elif key.startswith('npc-pathfinder-npc-core-'):
            group = 'npc-core'
        else:
            continue
        counts[group] += 1
        units.append(unit)
    if counts != EXPECTED:
        raise ValueError(f'Unexpected core roster: {counts}')
    manifest = json.loads((source / 'plugin.json').read_bytes())
    if (manifest['id'], manifest['version']) != ('pathfinder-2e', 8):
        raise ValueError('Expected Pathfinder v8')
    manifest.update(version=9, description='Monster Core, Monster Core 2 and NPC Core: 1,208 NPCs and 189 player templates.')
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent) as tmp:
        folder = Path(tmp) / 'pack'
        (folder / 'images').mkdir(parents=True)
        portraits = {}
        for unit in units:
            data = (source / unit['image']).read_bytes()
            digest = hashlib.sha256(data).digest()
            if digest not in portraits:
                (folder / unit['image']).write_bytes(data)
                portraits[digest] = unit['image']
            unit['image'] = portraits[digest]
        shutil.copytree(source / 'maps', folder / 'maps')
        for name in ('maps.json', 'statuses.json'):
            shutil.copyfile(source / name, folder / name)
        for name, obj in [('plugin.json', manifest), ('units.json', units)]:
            (folder / name).write_text(json.dumps(obj, ensure_ascii=False, indent=2) + '\n', encoding='utf-8')
        folder.rename(dest)
    print(f'{dest}: {len(units)} tokens, {len(portraits)} portrait files')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path, help='Pathfinder v8 folder')
    parser.add_argument('--output', type=Path, required=True, help='Private plugin root')
    args = parser.parse_args()
    build(args.source, args.output)
