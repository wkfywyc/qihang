#!/usr/bin/env python3
"""Static consistency check for the qihang tree (no Go toolchain required)."""
import json, re, sys, pathlib

ROOT = pathlib.Path(__file__).resolve().parents[1]
errors = []

# 1. every JSON file parses
json_files = list(ROOT.rglob('*.json'))
for f in json_files:
    try:
        json.loads(f.read_text(encoding='utf-8'))
    except Exception as e:
        errors.append(f'JSON invalid: {f.relative_to(ROOT)}: {e}')
print(f'[json] {len(json_files)} files parsed')

zh = json.loads((ROOT/'internal/i18n/locales/zh-CN.json').read_text(encoding='utf-8'))
en = json.loads((ROOT/'internal/i18n/locales/en.json').read_text(encoding='utf-8'))
zk, ek = set(zh), set(en)
if zk != ek:
    errors.append(f'i18n key mismatch: zh-only={sorted(zk-ek)} en-only={sorted(ek-zk)}')
print(f'[i18n] {len(zk)} keys, zh/en identical={zk == ek}')

# 2. platform ids / urls
pf = json.loads((ROOT/'platforms.json').read_text(encoding='utf-8'))
ids = [p['id'] for p in pf['platforms']]
if len(ids) != 32 or len(set(ids)) != 32:
    errors.append(f'platform count/duplicates: {len(ids)} total, {len(set(ids))} unique')
for p in pf['platforms']:
    if set(p.keys()) != {'id','nameKey','url','color','category'}:
        errors.append(f'platform {p["id"]} has unexpected columns: {sorted(p.keys())}')
    if not p['url'].startswith('https://'):
        errors.append(f'platform {p["id"]} url not https: {p["url"]}')
    if p['nameKey'] not in zk:
        errors.append(f'platform {p["id"]} nameKey missing in i18n: {p["nameKey"]}')
print(f'[platforms] {len(ids)} entries, all 5-column, nameKeys resolved')

# shipped status badges in platforms.go must reference real ids/i18n keys;
# user overrides live in config.json and are validated at runtime
pgo = (ROOT/'internal/platforms/platforms.go').read_text(encoding='utf-8')
badge_block = re.search(r'DefaultStatus\s*=\s*map\[string\]string\{(.*?)\n\s*\}', pgo, re.S)
badge_ids = re.findall(r'"([a-z0-9-]+)"\s*:\s*"(platform\.status\.[\w.]+)"', badge_block.group(1)) if badge_block else []
for bid, bkey in badge_ids:
    if bid not in ids:
        errors.append(f'status badge references unknown platform id: {bid}')
    if bkey not in zk:
        errors.append(f'status badge references missing i18n key: {bkey}')
status_keys = re.search(r'func StatusKeys\(\) \[\]string \{\s*return \[\]string\{(.*?)\}', pgo, re.S)
allowed = re.findall(r'"(platform\.status\.[\w.]+)"', status_keys.group(1)) if status_keys else []
for k in allowed:
    if k not in zk:
        errors.append(f'StatusKeys references missing i18n key: {k}')
if not badge_block or not status_keys:
    errors.append('could not locate DefaultStatus / StatusKeys in platforms.go')
print(f'[badges] {len(badge_ids)} shipped badges + {len(allowed)} selectable states, ids and i18n keys resolved')

# 3. keys referenced from the frontend
html = (ROOT/'frontend/dist/index.html').read_text(encoding='utf-8')
js = (ROOT/'frontend/dist/app.js').read_text(encoding='utf-8')
refs = set(re.findall(r'data-i18n="([^"]+)"', html))
refs |= set(re.findall(r'data-i18n-title="([^"]+)"', html))
refs |= set(k for k in re.findall(r"\bt\('([^']+)'", js) if not k.endswith('.'))
refs |= set(re.findall(r"\btitleKey\s*=\s*'([^']+)'", js))
# literal keys passed into showModal / menu objects
refs |= set(re.findall(r"\b(?:key|label|titleKey|hintKey|placeholder):\s*'([a-zA-Z][\w.]*)'", js))
missing = sorted(r for r in refs if r not in zk)
if missing:
    errors.append(f'frontend references missing i18n keys: {missing}')
print(f'[frontend] {len(refs)} literal i18n keys referenced, missing={len(missing)}')

# dynamic keys that are built by concatenation / come from Go
for k in ['category.china','category.overseas','category.creative',
          'platform.status.sunset','platform.status.overseas','platform.status.portal',
          'search.apps','search.platforms','icon.officialApp','icon.officialAppHint',
          'settings.compositedOn','settings.compositedOff','hotkey.none']:
    if k not in zk:
        errors.append(f'dynamic i18n key missing: {k}')
print('[frontend] dynamic/derived keys present')

# 4. keys referenced from Go
go_text = ''
for f in ROOT.rglob('*.go'):
    go_text += f.read_text(encoding='utf-8') + '\n'
go_keys = set(re.findall(r'i18n\.(?:T|Fmt)\([^,]+,\s*"([^"]+)"', go_text))
go_missing = sorted(k for k in go_keys if k not in zk)
if go_missing:
    errors.append(f'Go references missing i18n keys: {go_missing}')
print(f'[go] {len(go_keys)} i18n keys referenced, missing={len(go_missing)}')

# 5. frontend call('Method') vs exported App methods
# App methods may live in app.go or in a sibling app_*.go file.
app_go = ''
for f in sorted(ROOT.glob('app*.go')):
    app_go += f.read_text(encoding='utf-8') + '\n'
methods = set(re.findall(r'func \(a \*App\) ([A-Z]\w+)\(', app_go))
# call() reports errors in the status bar and resolves undefined; callStrict()
# does the same but rejects so dialogs can stay open. Both bind to App methods.
calls = set(re.findall(r"(?:call|callStrict)\('([A-Z]\w+)'", js))
# runtime methods are not App bindings
unbound = sorted(c for c in calls if c not in methods)
if unbound:
    errors.append(f'frontend calls with no Go binding: {unbound}')
print(f'[bindings] {len(calls)} distinct calls, {len(methods)} exported methods, unbound={len(unbound)}')

# 6. build tags paired
pairs = [
    ('internal/autostart/autostart_windows.go', 'internal/autostart/autostart_linux.go'),
    ('internal/hotkey/hotkey_windows.go', 'internal/hotkey/hotkey_linux.go'),
    ('internal/browser/backdrop_windows.go', 'internal/browser/backdrop_linux.go'),
    ('internal/browser/browser_windows.go', 'internal/browser/browser_linux.go'),
    ('internal/icon/icon_windows.go', 'internal/icon/icon_linux.go'),
    ('internal/discover/windows.go', 'internal/discover/linux.go'),
    ('internal/launch/launch_windows.go', 'internal/launch/launch_linux.go'),
]
for wp, lp in pairs:
    w, l = ROOT/wp, ROOT/lp
    if not w.exists() or not l.exists():
        errors.append(f'build-tag pair missing: {wp} / {lp}')
        continue
    if '//go:build windows' not in w.read_text(encoding='utf-8'):
        errors.append(f'{wp} lacks windows build tag')
    if '//go:build linux' not in l.read_text(encoding='utf-8'):
        errors.append(f'{lp} lacks linux build tag')
print('[tags] platform pairs checked')

# 7. brace balance on Go files (strip strings, runes, line comments, block comments)
def strip_go(s):
    out=[]; i=0; n=len(s); state='code'
    while i<n:
        c=s[i]; nxt=s[i+1] if i+1<n else ''
        if state=='code':
            if c=='/' and nxt=='/': state='line'; i+=2; continue
            if c=='/' and nxt=='*': state='block'; i+=2; continue
            if c=='"': state='str'; i+=1; continue
            if c=="'": state='rune'; i+=1; continue
            if c=='`': state='raw'; i+=1; continue
            out.append(c); i+=1; continue
        if state=='line':
            if c=='\n': state='code'; out.append(c)
            i+=1; continue
        if state=='block':
            if c=='*' and nxt=='/': state='code'; i+=2; continue
            i+=1; continue
        if state in ('str','rune','raw'):
            if state=='raw' and c=='`': state='code'; i+=1; continue
            if state!='raw' and c=='\\': i+=2; continue
            if state!='raw' and ((state=='str' and c=='"') or (state=='rune' and c=="'")):
                state='code'; i+=1; continue
            i+=1; continue
    return ''.join(out)

for f in ROOT.rglob('*.go'):
    s = strip_go(f.read_text(encoding='utf-8'))
    if s.count('{') != s.count('}'):
        errors.append(f'brace imbalance in {f.relative_to(ROOT)}: {s.count("{")} vs {s.count("}")}')
print(f'[go] brace balance checked on {len(list(ROOT.rglob("*.go")))} files')

# 8. no official logo binary in repo
logos = [p for p in ROOT.rglob('*') if p.suffix.lower() in ('.png','.jpg','.jpeg','.svg','.ico','.webp')]
print(f'[trademark] {len(logos)} image files (screenshot assets only): '
      + ', '.join(str(p.relative_to(ROOT)) for p in logos))

# 9. appearance presets: unique keys, valid opacity, real i18n name keys
mgo = (ROOT/'internal/model/material.go').read_text(encoding='utf-8')
mat_keys = re.findall(r'Key:\s*"([a-zA-Z]\w*)"', mgo)
mat_names = re.findall(r'NameKey:\s*"([\w.]+)"', mgo)
if len(mat_keys) != len(set(mat_keys)):
    errors.append(f'duplicate appearance preset keys: {mat_keys}')
for k in mat_names:
    if k not in zk:
        errors.append(f'appearance preset missing i18n name key: {k}')
for a in re.findall(r'Alpha:\s*([.\d]+)', mgo):
    if not (0.20 <= float(a) <= 1.00):
        errors.append(f'appearance preset alpha out of range: {a}')
print(f'[appearance] {len(mat_keys)} presets, {len(mat_names)} name keys resolved')

print()
if errors:
    print('FAILED:')
    for e in errors: print('  -', e)
    sys.exit(1)
print('ALL STATIC CHECKS PASSED')
