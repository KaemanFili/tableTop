"""Stage a creature-art review outside the installed packs. Never guess a species."""
import argparse
from collections import Counter
import json
from pathlib import Path
import re
import shutil
import tempfile

from PIL import Image, ImageOps

HERE = Path(__file__).resolve().parent
ROOT = HERE.parents[1] / 'plugins'
ART = HERE / 'reviewed'
# Public roster first, optionally followed by the expanded private build stage.
VERSIONS = {'builtin': (4,), 'dnd-5e': (5,), 'daggerheart': (9, 8), 'pathfinder-2e': (7, 8)}


def unique(pairs):
    result = {}
    for key, value in pairs:
        if key in result:
            raise ValueError(f'Duplicate assignment: {key}')
        result[key] = value
    return result


def assignments(file, folder, keys):
    data = json.loads(file.read_text(encoding='utf-8'), object_pairs_hook=unique)
    if data.keys() - keys:
        raise ValueError(f'Unknown keys in {file}: {sorted(data.keys() - keys)[:5]}')
    for name in set(data.values()):
        if not re.fullmatch(r'[a-zA-Z0-9_-]+\.jpg', name):
            raise ValueError(f'Invalid portrait name: {name}')
        with Image.open(folder / name) as image:
            if image.format != 'JPEG' or image.width != image.height or image.width < 160:
                raise ValueError(f'Invalid master: {name}')
            image.load()
    return {key: folder / name for key, name in data.items()}


def matching_name(name):
    # Only remove known source, age and spellcasting suffixes. In particular,
    # retain visual distinctions such as (Black, BB) and (Undead).
    return re.sub(r' \((?:legacy|bb|pfs (?:season |intro |q)?\d+(?:-\d+)?|'
                  r'(?:young|adult|ancient)(?:, spellcaster)?|spellcaster|t[1-4])\)$',
                  '', name.casefold())


def stage(system, version, output, private=None, *, root=ROOT):
    if version not in VERSIONS[system]:
        raise ValueError(f'Unsupported roster: {system}/{version}')
    source = root / system / str(version)
    folder = ART / system
    units = json.loads((source / 'units.json').read_text(encoding='utf-8'))
    keys = {u['key'] for u in units}
    images = {u['image'] for u in units}
    if len(keys) != len(units) or len(images) != len(units) or not all(
            re.fullmatch(r'images/[a-f0-9]{24}\.jpg', name) for name in images):
        raise ValueError('Expected unique keys and individual portrait paths')
    selected = assignments(folder / 'assignments.json', folder, keys)
    if private:
        if version != 8:
            raise ValueError('Private assignments require an expanded roster')
        extra = assignments(private, folder, keys)
        for key, path in extra.items():
            if selected.setdefault(key, path) != path:
                raise ValueError(f'Conflicting assignment for {key}')
    common = json.loads((ART / 'shared.json').read_text(encoding='utf-8'), object_pairs_hook=unique)
    for unit in units:
        key = unit['key']
        match = common.get(matching_name(unit['name']))
        if match and key not in selected:
            pack, name = match.split('/')
            if pack not in (*VERSIONS, 'shared') or not re.fullmatch(r'[a-zA-Z0-9_-]+\.jpg', name):
                raise ValueError(f'Invalid shared master: {match}')
            selected[key] = ART / match

    if system == 'dnd-5e':
        # The correction batch covers exactly the gaps left by the first review.
        missing = keys - selected.keys()
        selected.update(assignments(folder / 'corrections.json', folder, missing))
        if keys != selected.keys():
            raise ValueError(f'D&D portrait corrections incomplete: {len(keys - selected.keys())} missing')

    # Drafts are never installed. Preserve old pixels for outstanding entries;
    # record each one so partial work cannot be mistaken for reviewed coverage.
    target = output / system / str(version)
    if target.exists():
        raise FileExistsError(target)
    target.parent.mkdir(parents=True, exist_ok=True)
    report = []
    with tempfile.TemporaryDirectory(dir=target.parent) as tmp:
        draft = Path(tmp) / 'draft'
        shutil.copytree(source, draft)
        manifest = draft / 'plugin.json'
        metadata = json.loads(manifest.read_text(encoding='utf-8'))
        if (metadata['id'], metadata['version']) != (system, version):
            raise ValueError(f'Expected {system}/{version}')
        metadata['description'] = f'Art review: {len(selected):,} of {len(units):,} tokens matched.'
        manifest.write_text(json.dumps(metadata, indent=2) + '\n', encoding='utf-8')
        for unit in units:
            master = selected.get(unit['key'])
            path = draft / unit['image']
            if master:
                with Image.open(master) as image:
                    if image.width != image.height or image.format != 'JPEG':
                        raise ValueError(master)
                    if image.size == (224, 224):
                        shutil.copyfile(master, path)
                    else:
                        ImageOps.fit(image, (224, 224), Image.Resampling.LANCZOS).save(
                            path, quality=95, subsampling=0)
            report.append(dict(key=unit['key'], name=unit['name'], image=unit['image'],
                               master=master.relative_to(ART).as_posix() if master else None))
        draft.rename(target)
    (target.parent / f'{version}-review.json').write_text(
        json.dumps(report, indent=2, ensure_ascii=False) + '\n', encoding='utf-8')
    counts = Counter(row['master'] for row in report)
    print(f'{system}/{version}: {len(selected)} matched, {counts[None]} outstanding')
    return report


def release(system, folder):
    """Finalize a staged copy, never the installed predecessor."""
    manifest = folder / 'plugin.json'
    metadata = json.loads(manifest.read_text(encoding='utf-8'))
    if metadata['id'] != system or not metadata['description'].startswith('Art review: '):
        raise ValueError('Expected a staged art review')
    metadata['description'] = metadata['description'].replace('Art review:', 'Reviewed portraits:')
    manifest.write_text(json.dumps(metadata, indent=2) + '\n', encoding='utf-8')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', choices=VERSIONS)
    parser.add_argument('--source', type=Path, default=ROOT, help='Root containing the input packs')
    parser.add_argument('--expanded', action='store_true', help='Use a private v8 build under --source')
    parser.add_argument('--private', type=Path, help='Local-only additional assignments for --expanded')
    parser.add_argument('--output', type=Path, required=True)
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(ROOT.resolve()):
        parser.error('Use a review directory outside plugins/')
    if args.expanded and (8 not in VERSIONS[args.system] or args.source == ROOT):
        parser.error('--expanded requires Daggerheart or Pathfinder and a private --source root')
    if args.private and not args.expanded:
        parser.error('--private requires --expanded')
    version = 8 if args.expanded else VERSIONS[args.system][0]
    stage(args.system, version, args.output, args.private, root=args.source)
