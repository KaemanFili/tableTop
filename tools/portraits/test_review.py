import json
from pathlib import Path
import shutil
import tempfile
import unittest

from PIL import Image

import gallery
import review


class ReviewTests(unittest.TestCase):
    def test_matching_uses_whole_names(self):
        self.assertEqual(review.matching_name('Hippogriff (Legacy)'), 'hippogriff')
        self.assertEqual(review.matching_name('Mimic (BB)'), 'mimic')
        self.assertEqual(review.matching_name('Lion (PFS 2-13)'), 'lion')
        self.assertNotEqual(review.matching_name('Kobold Mage (Black, BB)'), 'kobold mage')
        self.assertNotEqual(review.matching_name('Hippogriff'), 'griffon')
        self.assertNotEqual(review.matching_name('Two-Headed Owlbear'), 'owlbear')
        self.assertNotEqual(review.matching_name('Cockatrice (Undead)'), 'cockatrice')

    def test_reject_invalid_assignments(self):
        with tempfile.TemporaryDirectory() as tmp:
            file = Path(tmp) / 'assignments.json'
            for invalid in ('{"bad":"foo.jpg"}', '{"key":"../foo.jpg"}',
                            '{"key":"one.jpg","key":"two.jpg"}'):
                file.write_text(invalid)
                with self.assertRaises(ValueError):
                    review.assignments(file, file.parent, {'key'})

    def test_review_gallery(self):
        with tempfile.TemporaryDirectory() as tmp:
            drafts = Path(tmp)
            rows = review.stage('builtin', 4, drafts)
            gallery.gallery(drafts, drafts)
            page = (drafts / 'index.html').read_text(encoding='utf-8')
            self.assertNotIn('/*ROWS*/', page)
            for row in rows:
                image = Path('originals/builtin/4') / row['image']
                self.assertIn(image.as_posix(), page)
                self.assertEqual((drafts / image).read_bytes(),
                                 (review.ROOT / 'builtin/4' / row['image']).read_bytes())

    def test_shared_masters(self):
        shared = json.loads((review.ART / 'shared.json').read_text(), object_pairs_hook=review.unique)
        for name, master in shared.items():
            self.assertEqual(name, review.matching_name(name))
            with Image.open(review.ART / master) as img:
                self.assertEqual(img.width, img.height)
                self.assertGreaterEqual(img.width, 160)
                img.verify()

    def test_dnd_portrait_corrections(self):
        source = review.ROOT / 'dnd-5e/5'
        catalog = json.loads((review.HERE.parent / 'catalogs/dnd-5e.json').read_bytes())['entries']
        self.assertEqual(len(catalog), 3617)
        units = json.loads((source / 'units.json').read_bytes())
        self.assertEqual({u['key']: (u['name'], u['size']) for u in units},
                         {e['key']: (e['displayName'], e['tokenSize']) for e in catalog})
        corrections = json.loads((review.ART / 'dnd-5e/corrections.json').read_bytes())
        self.assertEqual(len(corrections), 2377)
        with tempfile.TemporaryDirectory() as tmp:
            # Start without any portraits so copying the installed art cannot mask a gap.
            root = Path(tmp) / 'input'
            blank = root / 'dnd-5e/5'
            (blank / 'images').mkdir(parents=True)
            for file in ('units.json', 'plugin.json'):
                shutil.copyfile(source / file, blank / file)
            report = review.stage('dnd-5e', 5, Path(tmp), root=root)
            draft = Path(tmp) / 'dnd-5e/5'
            by_name = {}
            self.assertEqual(len(report), 3617)
            self.assertEqual({row['key'] for row in report}, {entry['key'] for entry in catalog})
            for row in report:
                self.assertIsNotNone(row['master'], row['name'])
                with Image.open(draft / row['image']) as image:
                    self.assertEqual(image.size, (224, 224))
                    image.verify()
                if row['key'] in corrections:
                    self.assertEqual(row['master'], 'dnd-5e/' + corrections[row['key']])
                by_name[row['name']] = row['master']
            for name, master in [('Aartuk Elder', 'craft-aartuk-elder'),
                                 ('Abyssal Chicken', 'craft-abyssal-chicken'),
                                 ('Adult Blue Dracolich (Legacy)', 'und-adult-blue-dracolich'),
                                 ('Animated Ballista', 'craft-animated-ballista'),
                                 ('Zorbo', 'portrait-monster-33290')]:
                self.assertEqual(by_name[name], f'dnd-5e/{master}.jpg')

    def test_stage_bundled_packs(self):
        with tempfile.TemporaryDirectory() as tmp:
            for system, versions in review.VERSIONS.items():
                v = versions[0]
                source = review.ROOT / system / str(v)
                report = review.stage(system, v, Path(tmp))
                draft = Path(tmp) / system / str(v)
                review.release(system, draft)
                for file in source.glob('*.json'):
                    self.assertEqual(file.read_bytes(), (draft / file.name).read_bytes(), file)
                matched = {}
                for row in report:
                    path = draft / row['image']
                    if row['master']:
                        with Image.open(path) as img:
                            self.assertEqual(img.size, (224, 224))
                        matched[row['name']] = Path(row['master']).stem
                    else:
                        self.assertEqual(path.read_bytes(), (source / row['image']).read_bytes())
                self.assertEqual(len(report) - len(matched), 2 if system == 'pathfinder-2e' else 0)
                if system in ('dnd-5e', 'pathfinder-2e'):
                    for name in ('Chimera', 'Cockatrice', 'Hippogriff', 'Giant Scorpion', 'Hydra'):
                        self.assertEqual(matched[name], name.lower().replace(' ', '-'))
                if system == 'dnd-5e':
                    for name in ('Mimic', 'Owlbear', 'Rust Monster', 'Bulette', 'Displacer Beast'):
                        self.assertEqual(matched[name], name.lower().replace(' ', '-'))
                with self.assertRaises(FileExistsError):
                    review.stage(system, v, Path(tmp))
