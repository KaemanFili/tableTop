"""Rebuild the bundled packs from their current rosters and original art masters."""
import argparse
from concurrent.futures import ProcessPoolExecutor
import hashlib
import json
import math
import os
from pathlib import Path
import random
import shutil
import tempfile

import cairo
import numpy as np
from PIL import Image

import arcana
import beasts
import monsters
import people
from review import ROOT as PLUGINS, VERSIONS, release, stage
from subjects import FAMILY, classify, palette, tint

HERE = Path(__file__).resolve().parent
ARTISTS = dict(people=people, monsters=monsters, beasts=beasts, arcana=arcana)
EDITIONS = {system: versions[0] for system, versions in VERSIONS.items()}
SIZE = 224


def rgb(color):
    return tuple(bytes.fromhex(color[1:])[i]/255 for i in range(3))


def backdrop(ctx, rng, colors):
    hue = rng.choice((13, 30, 42, 95, 162, 185, 207, 224, 256, 306, 348))
    sky = cairo.RadialGradient(116, 108, 16, 128, 110, 177)
    for t, s, l in [(0,.53,.86), (.55,.45,.5), (1,.37,.13)]:
        sky.add_color_stop_rgb(t, *rgb(tint(hue, s, l)))
    ctx.set_source(sky)
    ctx.paint()
    # Silhouettes in receding mist, with broken brush strokes of backlight.
    for depth in range(3):
        y = 40 + 36*depth
        ctx.move_to(-4, 260)
        for x in range(-4, 266, 6):
            y = min(177, max(24, y + rng.uniform(-17,17)))
            ctx.line_to(x, y)
        ctx.line_to(264, 260)
        ctx.set_source_rgba(.06, .05, .14, .16 + .07*depth)
        ctx.fill()
    for _ in range(42):
        x, y = rng.uniform(0,256), rng.uniform(0,256)
        ctx.arc(x, y, rng.uniform(.35,2), 0, math.tau)
        ctx.set_source_rgba(*rgb(colors['light']), rng.uniform(.1,.7))
        ctx.fill()


def portrait(system, unit, subject=None):
    seed = int.from_bytes(hashlib.sha256(f"{system}/{unit['key']}".encode()).digest()[:8], 'big')
    rng = random.Random(seed)
    kind = subject or classify(unit, rng)
    colors = palette(kind, unit['name'], rng)
    surface = cairo.ImageSurface(cairo.FORMAT_RGB24, 384, 384)
    ctx = cairo.Context(surface)
    ctx.scale(1.5, 1.5)
    if rng.randrange(2):
        ctx.translate(256, 0)
        ctx.scale(-1, 1)
    backdrop(ctx, rng, colors)
    ctx.save()
    ctx.translate(128, 128)
    ctx.rotate(rng.uniform(-.065,.065))
    zoom = rng.uniform(1.01, 1.09)
    ctx.scale(zoom, zoom)
    ctx.translate(-128,-128)
    ARTISTS[FAMILY[kind]].draw(ctx, rng, kind, colors)
    ctx.restore()
    shade = cairo.RadialGradient(117,110,68,128,128,178)
    shade.add_color_stop_rgba(0,.07,.035,.1,0)
    shade.add_color_stop_rgba(1,.045,.013,.11,.68)
    ctx.set_source(shade)
    ctx.paint()
    img = Image.frombytes('RGB', (384,384), surface.get_data(), 'raw', 'BGRX' if os.sys.byteorder == 'little' else 'XRGB')
    pixels = np.asarray(img.resize((SIZE,SIZE), Image.Resampling.LANCZOS), dtype=np.int16)
    grain = np.random.default_rng(seed).normal(0, 3.2, (SIZE,SIZE,1)).astype(np.int16)
    return Image.fromarray((pixels+grain).clip(0,255).astype('uint8'))


def render_one(job):
    system, unit, folder, artist = job
    # Hash names avoid path length limits and non-portable characters.
    filename = hashlib.sha256(unit['key'].encode()).hexdigest()[:24] + '.jpg'
    image = artist(system, unit)
    image.save(folder / 'images' / filename, quality=89, subsampling=0)
    return 'images/' + filename


def illustrate(system, units, folder, traits=None, *, painted=True):
    if painted:
        from paintings import paint
        artist, maps = paint, HERE/'painted'/'maps'
    else:
        artist, maps = portrait, HERE/'maps'
    (folder/'images').mkdir()
    base = PLUGINS/system/str(EDITIONS[system])
    shutil.copyfile(base/'maps.json', folder/'maps.json')
    if json.loads((base/'maps.json').read_text()):
        shutil.copytree(maps, folder/'maps', ignore=shutil.ignore_patterns('*.prompt'))
    jobs = ((system, dict(u, traits=(traits or {}).get(u['key'], ())), folder, artist) for u in units)
    with ProcessPoolExecutor(max_workers=min(8, os.cpu_count() or 1)) as pool:
        for unit, image in zip(units, pool.map(render_one, jobs, chunksize=24), strict=True):
            unit['image'] = image
    if len(set(u['image'] for u in units)) != len(units):
        raise ValueError('Duplicate image path')
    (folder/'units.json').write_text(json.dumps(units, ensure_ascii=False, indent=2)+'\n', encoding='utf-8')


def publish(system, output, *, painted_only=False):
    version = EDITIONS[system]
    relative = Path(system) / str(version)
    base = PLUGINS / relative
    dest = output / relative
    if dest.exists():
        raise FileExistsError(f'Refusing to overwrite a pinned plugin: {dest}')
    units = json.loads((base / 'units.json').read_bytes())
    manifest = json.loads((base / 'plugin.json').read_bytes())
    manifest['description'] = f'Automatic portrait draft: {len(units):,} tokens.'
    dest.parent.mkdir(parents=True, exist_ok=True)
    with tempfile.TemporaryDirectory(dir=dest.parent, prefix='.painting-') as tmp:
        root = Path(tmp)
        folder = root / relative
        folder.mkdir(parents=True)
        illustrate(system, units, folder)
        for key in ('statuses', 'dice'):
            if key in manifest:
                shutil.copyfile(base / manifest[key], folder / manifest[key])
        (folder / 'plugin.json').write_text(json.dumps(manifest, indent=2) + '\n', encoding='utf-8')
        if not painted_only:
            stage(system, version, root / 'review', root=root)
            folder = root / 'review' / relative
            release(system, folder)
        folder.rename(dest)
    print(f'{dest}: {len(units):,} portraits', flush=True)


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('system', choices=EDITIONS)
    parser.add_argument('--output', type=Path, required=True)
    parser.add_argument('--painted-only', action='store_true', help='Skip reviewed assignments')
    args = parser.parse_args()
    if args.output.resolve().is_relative_to(PLUGINS.resolve()):
        parser.error('Use an output directory outside plugins/')
    publish(args.system, args.output, painted_only=args.painted_only)
