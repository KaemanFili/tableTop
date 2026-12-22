"""Make a local, offline before/after gallery for a review.py output directory."""
import argparse
import json
import shutil
from pathlib import Path

from review import ROOT, VERSIONS


def gallery(drafts, previous=None):
    rows = []
    for system, versions in VERSIONS.items():
        for version in versions:
            edition = version + (2 if version in (5, 6) else 1)
            report = Path(system) / f'{edition}-review.json'
            if not (drafts / report).is_file():
                continue
            prior = {}
            if previous:
                baseline = previous / report
                if not baseline.is_file():
                    baseline = previous / system / f'{version}-review.json'
                if baseline.is_file():
                    prior = {item['key']: item['master'] for item in json.loads(
                        baseline.read_text(encoding='utf-8'))}
            for item in json.loads((drafts / report).read_text(encoding='utf-8')):
                old = ROOT / system / str(version) / item['image']
                new = Path(system) / str(edition) / item['image']
                if not old.is_file() or not (drafts / new).is_file():
                    raise FileNotFoundError(new)
                status = ('Pending' if not item['master'] else
                          'Matched' if prior.get(item['key']) else 'New match')
                # Firefox restricts file:// resources outside the gallery tree.
                original = new
                if item['master']:
                    original = Path('originals') / system / str(version) / item['image']
                    (drafts / original).parent.mkdir(parents=True, exist_ok=True)
                    shutil.copyfile(old, drafts / original)
                rows.append([f'{system} v{edition}', item['name'], status,
                             original.as_posix(), new.as_posix()])
    if not rows:
        raise ValueError('No staged reports found')
    # Only write alongside the local drafts. Expanded rosters are private.
    data = json.dumps(rows).replace('<', r'\u003c')
    (drafts / 'index.html').write_text(PAGE.replace('/*ROWS*/', data), encoding='utf-8')


PAGE = '''<!doctype html><html lang="en"><meta charset="utf-8">
<meta name="viewport" content="width=device-width, initial-scale=1">
<title>Creature art review</title>
<style>
body{background:#10161e;color:#eee;font:16px system-ui;margin:0 auto;max-width:1500px;padding:16px}
header{position:sticky;top:0;background:#10161ef5;padding:8px 0}h1{font-size:22px;margin:0 0 10px}
select,input,button{font:inherit;color:inherit;background:#243141;border:1px solid #455469;padding:6px;border-radius:6px;margin:3px}
main{display:grid;grid-template-columns:repeat(auto-fit,minmax(min(100%,360px),1fr));gap:12px}
article{background:#1c2531;padding:12px;border-radius:10px}h2{font-size:17px;margin:0 0 8px}
figure{display:inline-grid;width:50%;margin:0}img{width:100%;aspect-ratio:1;object-fit:contain}
.round img{border-radius:50%}small,figcaption{color:#b6c4da}figcaption{font-size:14px;margin:4px 0}
button:disabled{opacity:.45}output{margin:0 6px}button:enabled{cursor:pointer}
</style><header><h1>Creature art review</h1>
<select id="pack" aria-label="Pack"><option value="">All drafts</option></select>
<select id="status" aria-label="Review status"><option>New match</option><option>Matched</option><option>Pending</option><option value="">All entries</option></select>
<input type="search" id="query" placeholder="Creature name" aria-label="Creature name">
<label><input type="checkbox" id="round">Circular tokens</label><br>
<button id="prev">Previous</button><output id="count"></output><button id="next">Next</button>
</header><main></main><script>
const rows=/*ROWS*/;
const byId=id=>document.getElementById(id), pack=byId('pack'), state=byId('status'), query=byId('query');
for(const label of new Set(rows.map(r=>r[0]))) pack.add(new Option(label,label));
const grid=document.querySelector('main'), limit=36;
function node(type,text){const n=document.createElement(type);n.textContent=text;return n}
let page=0;
function render(){
 const term=query.value.trim().toLowerCase();
 const items=rows.filter(([p,n,s])=>(!pack.value||p===pack.value)&&(!state.value||s===state.value)&&n.toLowerCase().includes(term));
 const start=page*limit; grid.replaceChildren();
 for(const [p,name,s,before,after] of items.slice(start,start+limit)){
  const card=node('article','');card.append(node('small',p+' · '+s),node('h2',name));
  for(const [label,path] of [['Original',before],[s==='Pending'?'Unchanged':'Draft',after]]){
   const f=node('figure',''),image=new Image();image.alt=name+' '+label;image.src=path;
   f.append(image,node('figcaption',label));card.append(f);
  }
  grid.append(card);
 }
 byId('prev').disabled=page===0;byId('next').disabled=start+limit>=items.length;
 byId('count').textContent=items.length?`${start+1}–${Math.min(start+limit,items.length)} of ${items.length}`:'No matches';
 window.scrollTo(0,0);
}
for(const control of [pack,state,query])control.oninput=()=>{page=0;render()};
byId('prev').onclick=()=>{page--;render()};byId('next').onclick=()=>{page++;render()};
byId('round').onchange=e=>grid.classList.toggle('round',e.target.checked);render();
</script></html>'''


if __name__ == '__main__':
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('drafts', type=Path)
    parser.add_argument('--previous', type=Path)
    args = parser.parse_args()
    gallery(args.drafts, args.previous)
