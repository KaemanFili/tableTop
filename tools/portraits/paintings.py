"""Select and grade painted atlas cells for the current plugin editions."""
from functools import lru_cache
import hashlib
from pathlib import Path
import random
import re

import numpy as np
from PIL import Image, ImageOps

from subjects import classify

ART = Path(__file__).resolve().parent / 'painted'
# Each row contains six alternative paintings of one subject.
ROWS = {
    'heroes': 'knight warrior mage rogue archer priest',
    'court': 'bard druid barbarian noble dwarf elf',
    'village': 'villager monk villager warrior rogue mage',
    'wyrms': 'dragon serpent dinosaur demon goblin orc',
    'grave': 'giant troll undead vampire ghost cyclops',
    'wild': 'wolf bear feline boar horse stag',
    'hunt': 'rodent ape bat bird owl fish',
    'deep': 'shark spider insect crab frog octopus',
    'magic': 'golem plant mushroom fire ice storm',
    'spirit': 'water earth ooze celestial faerie aberration',
    'objects': 'trap hazard ship cart army hazard',
    'perils': 'inferno haunt pit rune poison door',
}
CHOICES = {}
for sheet, rows in ROWS.items():
    for row, kind in enumerate(rows.split()):
        CHOICES.setdefault(kind, []).append((sheet, row))

CLASSES = '''alchemist animist barbarian bard champion cleric
commander druid exemplar fighter guardian gunslinger
inventor investigator kineticist magus monk necromancer
oracle psychic ranger rogue runesmith sorcerer
summoner swashbuckler thaumaturge witch wizard assassin
brawler seraph warlock warrior knight goblin'''.split()
SPECIES = '''fox hyena jackal bulldog husky corgi
lion tiger panther leopard cat lynx
raven eagle parrot rooster vulture swan
crocodile turtle chameleon tyrannosaurus triceratops brontosaurus
bull rhinoceros elephant hippopotamus bison minotaur
unicorn zebra camel donkey goat ram'''.split()
DRAGONS = 'red blue green gold black white'.split()
PERILS = {'inferno': 'fire|lava|flame|burn|magma', 'haunt': 'ghost|haunt|spirit|dead|phantom',
          'pit': 'pit|fall|collaps|bridge|chasm', 'rune': 'rune|sigil|glyph|crystal|symbol',
          'poison': 'poison|gas|toxic|acid|spore', 'door': 'door|gate|portal'}


def select(unit, rng):
    name = unit['name'].casefold().split(' (')[0]
    if name in CLASSES:
        row, column = divmod(CLASSES.index(name), 6)
        return 'classes', row, column
    words = re.findall('[a-z]+', name)
    kind = classify(unit, rng)
    if kind in ('trap', 'hazard'):
        for subject, pattern in PERILS.items():
            if re.search(r'\b(?:' + pattern + ')', name):
                kind = subject
                break
        else:
            for i, pattern in enumerate(('spike', 'gear', 'blade|axe', 'bear trap', 'plate', 'dart|bolt|arrow')):
                if re.search(pattern, name):
                    return 'objects', 0, i
            for i, pattern in enumerate(('frost|cold|ice', 'shock|thunder|lightning|electric'), 1):
                if re.search(r'\b(?:' + pattern + ')', name):
                    return 'objects', rng.choice([1, 5]), i
    elif kind == 'dragon':
        for i, color in enumerate(DRAGONS):
            if color in words:
                return 'wyrms', 0, i
    elif kind not in ('ship', 'cart', 'army'):
        if name in ('polar bear', 'black bear', 'brown bear'):
            return 'wild', 1, {'polar bear': 2, 'black bear': 1, 'brown bear': 0}[name]
        for word in reversed(words):
            if word in SPECIES:
                row, column = divmod(SPECIES.index(word), 6)
                return 'bestiary', row, column
    sheet, row = rng.choice(CHOICES[kind])
    return sheet, row, rng.randrange(6)


@lru_cache(maxsize=16)
def atlas(sheet):
    with Image.open(ART / (sheet + '.jpg')) as image:
        return image.convert('RGB')


def paint(system, unit):
    seed = hashlib.sha256(f"{system}/{unit['key']}".encode()).digest()
    rng = random.Random(seed)
    sheet, row, column = select(unit, rng)
    image = atlas(sheet)
    # Crop inside the joins. Preserve centered faces even when the board clips
    # the corners, and vary framing and lighting between related encounters.
    cell = image.width / 6
    inset = rng.uniform(.025, .089) * cell
    x, y = column * cell + inset, row * cell + inset
    side = cell - 2 * inset
    tile = image.resize((224, 224), Image.Resampling.LANCZOS, (x, y, x + side, y + side))
    if rng.randrange(2):
        tile = ImageOps.mirror(tile)
    # A colored sidelight strongest at the edges; keep the face in natural light.
    light = rng.choice([(1,.51,.18), (.28,.7,1), (.12,1,.8), (.74,.35,1), (1,.22,.32)])
    y, x = np.ogrid[-1:1:224j, -1:1:224j]
    distance = (x - rng.choice([-1, 1]))**2 + (y - rng.uniform(-1,.4))**2
    glow = np.exp(-distance * 1.65)[:, :, None] * rng.uniform(.32,.76) * light
    rgb = np.asarray(tile, dtype=np.float32) / 255
    rgb = rgb ** rng.uniform(.86, 1.12)
    lit = rgb + glow * (1 - rgb)
    return Image.fromarray((lit * 255).astype('uint8'))
