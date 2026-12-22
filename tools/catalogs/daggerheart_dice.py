"""Build a private Daggerheart v10 from reviewed v8 plus the bundled Duality preset."""

import argparse
import json
from pathlib import Path
import shutil
import tempfile

PLUGINS = Path(__file__).resolve().parents[2] / 'plugins'


def build(source, output):
    manifest = json.loads((source / 'plugin.json').read_text(encoding='utf-8'))
    if (manifest['schemaVersion'], manifest['id'], manifest['version']) != (2, 'daggerheart', 8):
        raise ValueError('Expected a reviewed Daggerheart v8 catalog')
    dest = output / 'daggerheart' / '10'
    if dest.exists():
        raise FileExistsError(f'Refusing to overwrite a pinned plugin: {dest}')
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix='.building-') as tmp:
        folder = Path(tmp) / '10'
        shutil.copytree(source, folder)
        shutil.copyfile(PLUGINS / 'daggerheart' / '9' / 'dice.json', folder / 'dice.json')
        manifest.update(version=10, dice='dice.json')
        (folder / 'plugin.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
        folder.rename(dest)
    print(f'{dest}: Daggerheart with Duality Dice')


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('source', type=Path, help='Reviewed Daggerheart v8 directory')
    parser.add_argument('--output', type=Path, required=True, help='Private plugin root')
    args = parser.parse_args()
    build(args.source, args.output)
