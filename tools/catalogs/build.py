"""Build a reviewed private tabletop plugin from an operator-supplied local source."""
import argparse
from collections import Counter
import hashlib
import json
from pathlib import Path
import re
import shutil
import sys
import tarfile
import tempfile
import unicodedata

import daggerheart_dice
import parse_srd
import pathfinder_core

HERE = Path(__file__).resolve().parent
sys.path.insert(0, str(HERE.parent / 'portraits'))
from render import EDITIONS, PLUGINS, illustrate
from review import release, stage

PF_COMMIT = '0cf240e8178cf06afbbe57c2814a76982578be81'
# Version bindings depend on the exact expanded roster bytes, not just counts.
UNIT_HASHES = {
    'daggerheart': '92145170767dbcd35d285edb95a2d71c7bc79efcae0a0f555f6056a1c72fa296',
    'pathfinder-2e': pathfinder_core.V8_UNITS,
}
CURRENT = {'daggerheart': 10, 'pathfinder-2e': 9}
MATCHES = {'daggerheart': 341, 'pathfinder-2e': 1933}
PF_COUNTS = {'class': 29, 'character': 160, 'npc': 6567, 'familiar': 5,
             'army': 22, 'vehicle': 103, 'hazard': 1264}
SIZES = {'tiny': 'tiny', 'sm': 'small', 'med': 'medium', 'lg': 'large',
         'huge': 'huge', 'grg': 'gargantuan'}


def slug(name):
    ascii_name = unicodedata.normalize('NFKD', name).encode('ascii', 'ignore').decode()
    return re.sub('[^a-z0-9]+', '-', ascii_name.lower()).strip('-')


def daggerheart(source, originals):
    units = list(originals)
    for row in parse_srd.manifest(source):
        tier, name = row['tier'], row['name']
        key = f'srd-t{tier}-{slug(name)}'
        units.append(dict(key=key, name=f'{name} (T{tier})', unitType='npc', size='medium'))
    return units


def actors(source):
    prefix = f'pf2e-{PF_COMMIT}/packs/pf2e/'
    # Read regular JSON entries directly. Never extract archive paths to disk.
    with tarfile.open(source, 'r|gz') as archive:
        for entry in archive:
            if not entry.isfile() or not entry.name.startswith(prefix) or not entry.name.endswith('.json'):
                continue
            if entry.size > 16 << 20:
                raise ValueError(f'Oversized JSON file: {entry.name}')
            actor = json.load(archive.extractfile(entry))
            if isinstance(actor, dict) and actor.get('type') in PF_COUNTS:
                yield entry.name[len(prefix):], actor


def pathfinder(source, originals, artwork_traits):
    # Keep bundled Monster Core identifiers and names, including when
    # adventure-specific entries share their names. Disambiguate other variants.
    old = {(u['unitType'], u['name']): u for u in originals}
    units = []
    counts = Counter()
    names = {u['name'].casefold() for u in originals}
    for path, actor in actors(source):
        kind = actor['type']
        counts[kind] += 1
        name = actor['name'].strip()
        unit_type = 'pc' if kind in ('class', 'character') else 'npc'
        pack = path.split('/')[0]
        traits = actor['system'].get('traits', {})
        if pack in ('classes', 'pathfinder-monster-core') and (unit_type, name) in old:
            units.append(old.pop((unit_type, name)))
            continue
        size = SIZES[traits.get('size', {}).get('value', 'tiny' if kind == 'familiar' else 'med')]
        key = f'{kind}-{slug(path[:-5])}'
        artwork_traits[key] = traits.get('value', [])
        label = name
        if kind in ('army', 'vehicle', 'hazard', 'familiar'):
            label += f' ({kind.title()})'
        if label.casefold() in names:
            suffix = pack.removesuffix('-bestiary').replace('-', ' ').title()
            label = f'{name} ({suffix})'
        if len(label) > 80 or label.casefold() in names:
            label = f'{name} ({actor["_id"][:8]})'
        names.add(label.casefold())
        units.append(dict(key=key, name=label, unitType=unit_type, size=size))
    if counts != PF_COUNTS or old:
        raise ValueError(f'Unexpected Pathfinder release: {counts}, {len(old)} missing originals')
    return sorted(units, key=lambda u: (u['unitType'] != 'pc', u['name'].casefold()))


def expanded(system, source, root, private):
    """Prepare the complete reviewed roster in a temporary build root."""
    base = PLUGINS / system / str(EDITIONS[system])
    originals = json.loads((base / 'units.json').read_bytes())
    traits = {}
    units = daggerheart(source, originals) if system == 'daggerheart' else pathfinder(source, originals, traits)
    if len({u['name'].casefold() for u in units}) != len(units) or len({u['key'] for u in units}) != len(units):
        raise ValueError('Duplicate token names or identifiers')
    manifest = json.loads((base / 'plugin.json').read_bytes())
    manifest['version'] = 8
    manifest.pop('dice', None)  # Duality is added only when finalizing Daggerheart v10.
    painted = root / 'painted'
    folder = painted / system / '8'
    folder.mkdir(parents=True)
    illustrate(system, units, folder, traits)
    if hashlib.sha256((folder / 'units.json').read_bytes()).hexdigest() != UNIT_HASHES[system]:
        raise ValueError('Unexpected expanded roster. Check the source version and public pack.')
    shutil.copyfile(base / 'statuses.json', folder / 'statuses.json')
    (folder / 'plugin.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
    report = stage(system, 8, root, private, root=painted)
    if sum(row['master'] is not None for row in report) != MATCHES[system]:
        raise ValueError('Unexpected portrait coverage. Check the private assignments.')
    reviewed = root / system / '8'
    release(system, reviewed)
    return reviewed


def build(system, source, output, version, private):
    if version not in (8, CURRENT[system]):
        raise ValueError(f'Unsupported release: {system}/{version}')
    if output.resolve().is_relative_to(PLUGINS.resolve()):
        raise ValueError('Use a private output directory outside plugins/')
    dest = output / system / str(version)
    if dest.exists():
        raise FileExistsError(f'Refusing to overwrite a pinned plugin: {dest}')
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix='.building-') as tmp:
        reviewed = expanded(system, source, Path(tmp), private)
        if version == 8:
            reviewed.rename(dest)
            print(f'{dest}: reviewed catalog')
        elif system == 'daggerheart':
            daggerheart_dice.build(reviewed, output)
        else:
            pathfinder_core.build(reviewed, output)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', choices=CURRENT)
    parser.add_argument('source', type=Path, help='SRD 2.0 PDF or pinned PF2e tar.gz')
    parser.add_argument('--output', type=Path, required=True, help='Private plugin root')
    parser.add_argument('--version', type=int, choices=[8, 9, 10],
                        help='Default: Daggerheart v10 or Pathfinder v9. Use 8 for the expanded review stage.')
    parser.add_argument('--private', type=Path, required=True, help='Local portrait assignments JSON')
    args = parser.parse_args()
    build(args.system, args.source, args.output, args.version or CURRENT[args.system], args.private)
