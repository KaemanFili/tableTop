"""Build a private tabletop plugin from an operator-supplied local source."""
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

import parse_srd

HERE = Path(__file__).resolve().parent
PLUGINS = HERE.parents[1] / 'plugins'
PF_COMMIT = '0cf240e8178cf06afbbe57c2814a76982578be81'
# Version bindings depend on exact bytes, not just record counts.
UNIT_HASHES = {
    'daggerheart': '222e9f0d40bc25521b7c31bad23adc7df9cf77c73758b975ee3b5740056ee5da',
    'pathfinder-2e': 'b37dc4471b336e8585d4972ef4785d2c94ef44c4098498956e9a02ef11a5b0ae',
}
PF_COUNTS = {'class': 29, 'character': 160, 'npc': 6567, 'familiar': 5,
             'army': 22, 'vehicle': 103, 'hazard': 1264}
SIZES = {'tiny': 'tiny', 'sm': 'small', 'med': 'medium', 'lg': 'large',
         'huge': 'huge', 'grg': 'gargantuan'}


def slug(name):
    ascii_name = unicodedata.normalize('NFKD', name).encode('ascii', 'ignore').decode()
    return re.sub('[^a-z0-9]+', '-', ascii_name.lower()).strip('-')


def badge(key, kind, traits, name):
    # Reuse original illustrated symbols rather than publishing source artwork.
    symbols = {'army': 'shield', 'vehicle': 'helm', 'hazard': 'eye', 'familiar': 'paw'}
    for trait, icon in [('undead', 'skull'), ('dragon', 'dragon'), ('fiend', 'fiend'),
                        ('construct', 'rock'), ('plant', 'leaf'), ('celestial', 'wing'),
                        ('fire', 'fire'), ('aquatic', 'fish'), ('animal', 'paw'),
                        ('beast', 'wolf'), ('humanoid', 'helm'), ('fey', 'star')]:
        if trait in traits:
            symbols.setdefault(kind, icon)
            break
    for pattern, icon in [('dragon|drake|wyrm', 'dragon'), ('spider|swarm|insect', 'spider'),
                          ('snake|serpent|viper', 'snake'), ('wolf|hound', 'wolf'),
                          ('skeleton|zombie|ghost|undead', 'skull'), ('archer|hunter', 'bow'),
                          ('mage|witch|sorcerer', 'star'), ('assassin|rogue|bandit', 'hood'),
                          ('guard|knight|soldier', 'shield'), ('warrior|fighter', 'sword')]:
        if re.search(pattern, name, re.I):
            symbols.setdefault(kind, icon)
            break
    symbol = symbols.get(kind, 'star' if kind in ('class', 'character') else 'eye')
    color = 8 if kind in ('class', 'character') else hashlib.sha256(key.encode()).digest()[0] % 8
    return f'badges/{symbol}-{color}.png'


def daggerheart(source, originals):
    units = list(originals)
    for row in parse_srd.manifest(source):
        tier, name = row['tier'], row['name']
        key = f'srd-t{tier}-{slug(name)}'
        units.append(dict(key=key, name=f'{name} (T{tier})', unitType='npc', size='medium',
                          image=badge(key, 'npc', [], name)))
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
    # Keep the v1 Monster Core identifiers, names and art, including when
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
        units.append(dict(key=key, name=label, unitType=unit_type, size=size,
                          image=badge(key, kind, traits.get('value', []), name)))
    if counts != PF_COUNTS or old:
        raise ValueError(f'Unexpected Pathfinder release: {counts}, {len(old)} missing originals')
    return sorted(units, key=lambda u: (u['unitType'] != 'pc', u['name'].casefold()))


def build(system, source, output, version, private=None):
    base = PLUGINS / system / '1'
    dest = output / system / str(version)
    if dest.exists():
        raise FileExistsError(f'Refusing to overwrite a pinned plugin: {dest}')
    if version == 8:
        if not private:
            raise ValueError('Version 8 requires --private assignments')
        sys.path.insert(0, str(HERE.parent / 'portraits'))
        from review import release, stage
        dest.parent.mkdir(parents=True, exist_ok=True)
        with tempfile.TemporaryDirectory(dir=dest.parent, prefix='.building-') as tmp:
            root = Path(tmp)
            build(system, source, root, 6)
            stage(system, 6, root, private, root=root)
            folder = root / system / '8'
            release(system, folder)
            folder.rename(dest)
        print(f'{dest}: reviewed catalog')
        return
    originals = json.loads((base / 'units.json').read_text(encoding='utf-8'))
    traits = {}
    units = daggerheart(source, originals) if system == 'daggerheart' else pathfinder(source, originals, traits)
    if len({u['name'].casefold() for u in units}) != len(units) or len({u['key'] for u in units}) != len(units):
        raise ValueError('Duplicate token names or identifiers')
    manifest = json.loads((base / 'plugin.json').read_text(encoding='utf-8'))
    manifest['version'] = version
    manifest['description'] = f'Local catalog: {len(units):,} tokens, conditions and encounter maps.'
    catalog = (json.dumps(units, ensure_ascii=False, indent=2) + '\n').encode('utf-8')
    if hashlib.sha256(catalog).hexdigest() != UNIT_HASHES[system]:
        raise ValueError('Catalog differs from v2. Check the source version and v1 files.')
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix='.building-') as tmp:
        folder = Path(tmp)
        if version == 2:
            for directory in ('images', 'maps'):
                shutil.copytree(base / directory, folder / directory)
            shutil.copyfile(base / 'maps.json', folder / 'maps.json')
            (folder / 'badges').mkdir()
            for image in sorted({u['image'] for u in units}):
                if image.startswith('badges/'):
                    shutil.copyfile(HERE / image, folder / image)
            (folder / 'units.json').write_bytes(catalog)
        else:
            sys.path.insert(0, str(HERE.parent / 'portraits'))
            from render import illustrate
            illustrate(system, units, folder, traits, painted=version == 6)
        statuses = base / 'statuses.json' if version == 2 else HERE / 'statuses' / f'{system}.json'
        shutil.copyfile(statuses, folder / 'statuses.json')
        (folder / 'plugin.json').write_bytes((json.dumps(manifest, indent=2) + '\n').encode('utf-8'))
        folder.chmod(0o755)
        folder.rename(dest)
    print(f'{dest}: {len(units)} tokens')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', choices=['daggerheart', 'pathfinder-2e'])
    parser.add_argument('source', type=Path, help='SRD 2.0 PDF or pinned PF2e tar.gz')
    parser.add_argument('--output', type=Path, default=PLUGINS, help='plugin root')
    parser.add_argument('--version', type=int, choices=[2, 4, 6, 8], default=6)
    parser.add_argument('--private', type=Path, help='Local assignments for version 8')
    args = parser.parse_args()
    if (args.version == 8) != bool(args.private):
        parser.error('--private is required for version 8 only')
    build(args.system, args.source, args.output, args.version, args.private)
