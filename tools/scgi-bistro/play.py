"""Attach the same editable lighting replay to one isolated Bistro project."""
from pathlib import Path
import argparse, os, json, shutil, subprocess, sys
here=Path(__file__).resolve().parent
dynamic=here.parent/'scgi-dynamic'
doorway=here.parent/'scgi-doorway'
sys.path.insert(0,str(dynamic))
from install import install

def prepare(editor,root):
    scene=json.loads((root/'Provenance/source.json').read_text())['scene']
    title='Bistro'+scene
    def cli(*args,**params):
        cmd=[editor,*args,'--project',root]
        if params:cmd.extend(['--params',json.dumps(params)])
        return json.loads(subprocess.check_output(cmd,env=dict(os.environ,CGO_ENABLED='0')))
    def record(name,obj):
        (root/'Provenance'/name).write_text(json.dumps(obj,indent=1))
    check=cli('validate')
    assert check['valid'] and check['editableMaterials']==check['materials']
    if not (root/'Content/White.material').exists():
        cli('eval','return kaiju.material.open{preset="pbr"}')
        cli('eval','return {kaiju.material.library(),kaiju.material.operations()}')
        cli('run',doorway/'material.lua','--allow-save',name='White',create=True)
    mesh=root/'Content/Debris.obj'
    if not mesh.exists():
        shutil.copyfile(dynamic/'debris.obj.txt',root/'Imports/Debris.obj')
        plan=cli('eval','return kaiju.assets.plan_import(kaiju.params())',source='Imports/Debris.obj')['value']
        assert not plan['dependencies']
        cli('eval','return kaiju.assets.import(kaiju.params())','--allow-save',source=plan['source'],revision=plan['revision'])
    debris=root/'Content/Debris_mat.material'
    if not json.loads(debris.read_text()).get('Studio'):
        native=cli('eval','return kaiju.assets.get("Debris_mat.material")')['value']
        record('debris-native.json',native)
        assert native['material']['Shader']=='basic.shader' and not native['material']['Textures']
        source=(root/'Content/White.material').read_text()
        debris.write_text(source.replace(json.loads(source)['ContentID'],native['id']))
        cli('run',dynamic/'stone.lua','--allow-save')
    src=root/'src'
    play=src/'gameplay'
    play.mkdir(exist_ok=True)
    install(root)
    route=play/'route.go'
    code=route.read_text().split('//kaiju:component doorway-camera')[0]
    code=code.replace('light "kaijuengine.com/engine_entity_data/engine_entity_data_light"','').replace('"kaijuengine.com/matrix"','')
    route.write_text(code)
    for name in ['tour','sequence']:
        shutil.copyfile(here/(name+'.go.txt'),play/(name+'.go'))
    win=(doorway/'window_windows.go.txt').read_text().replace('1280,720','2560,1440' if scene!='Shared' else '1920,1080')
    (src/'window_windows.go').write_text(win)
    entry=src/'game.go'
    code=entry.read_text()
    if 'gameplay.Prepare(host)' not in code:
        code=code.replace('"game/game_host"','"game/game_host"\n "game/gameplay"')
        entry.write_text(code.replace('startStage := engine.LaunchParams.StartStage','gameplay.Prepare(host)\n startStage := engine.LaunchParams.StartStage'))
    subprocess.run(['gofmt','-w',play,entry,src/'window_windows.go'],check=True)
    if 'Light and geometry replay' not in (root/f'Content/{title}.stage').read_text():
        record('tour-save.json',cli('run',here/'tour.lua','--allow-save','--stage',title,scene=scene))
    if 'Pavement light' not in (root/f'Content/{title}.stage').read_text():
        record('framing.json',cli('run',here/'framing.lua','--allow-save','--stage',title,scene=scene))
    cli('run',doorway/'lighting.lua','--allow-save','--stage',title)
    live=cli('eval','return {summary=kaiju.stage.current():summary(),validation=kaiju.project.validate()}','--stage',title)['value']
    record('tour-reopened.json',live)
    assert live['validation']['valid']
    status=cli('validate')
    record('tour-validation.json',status)
    assert status['valid'] and status['editableMaterials']==status['materials']
    print(title,status)

if __name__=='__main__':
    p=argparse.ArgumentParser(description=__doc__)
    p.add_argument('editor',type=Path)
    p.add_argument('project',type=Path)
    args=p.parse_args()
    prepare(args.editor.resolve(),args.project.resolve())
