"""Run from Blender 5.3 in an empty file. Save the scene and export a vertex-painted kit."""
import bpy, math, pathlib
from math import cos, sin, pi, tau
from mathutils import Vector, Euler
root = pathlib.Path(__file__).resolve().parent
refresh = bpy.data.filepath==str(root/'Nocturne.blend') and not bpy.data.is_dirty
assert refresh or not bpy.data.objects.keys(), 'Start with an empty scene or the saved Nocturne kit'
bpy.ops.object.select_all(action='DESELECT')
verts=[]; faces=[]; colors=[]; pieces={}
ink='11162f'; night='202343'; trim='363754'; blue='465580'; glass='419baf'
brass='d88438'; gold='ffbf4d'; sun='ffed99'; mint='55f5cc'; ivory='fff5ce'
berry='b32c59'; ruby='ff4863'; jade='1c837e'; teal='25556a'
def poly(points, indices, c):
    base=len(verts)
    verts.extend(points)
    faces.extend(tuple(base+j for j in f) for f in indices)
    colors.extend([tuple(int(c[i:i+2],16)/255 for i in (0,2,4))+(1.,)]*len(points))
def finish(name, pos=(0,0,0)):
    m=bpy.data.meshes.new(name)
    m.from_pydata(verts,[],faces)
    col=m.color_attributes.new('Pigment','FLOAT_COLOR','POINT')
    col.data.foreach_set('color',[x for rgba in colors for x in rgba])
    m.update()
    if refresh:
        obj=bpy.data.objects[name]
        old=obj.data
        old.name='previous_'+name
        old.user_remap(m)
        m.name=name
        obj.location=(0,0,0)
    else:
        obj=bpy.data.objects.new(name,m)
        bpy.context.collection.objects.link(obj)
    obj.select_set(True)
    pieces[name]=(obj,pos)
    verts.clear(); faces.clear(); colors.clear()
def solid(x,z,h,profile,c,n=16,rot=(0,0,0),a=0):
    mat=Euler(rot).to_matrix()
    p=[]; f=[]
    for k,(r,s,y) in enumerate(profile):
        for i in range(n):
            t=tau*i/n+a
            p.append(mat@Vector((r*cos(t),s*sin(t),y))+Vector((x,-z,h)))
            if k:
                j=k*n+i; b=k*n+(i+1)%n
                f.append((j-n,b-n,b,j))
    f.extend([tuple(reversed(range(n))),tuple(range(len(p)-n,len(p)))])
    poly(p,f,c)
def box(x,z,h,w,d,y,c,b=0,rot=(0,0,0)):
    w*=.70710678; d*=.70710678; y/=2
    l=[(w,d,-y),(w,d,y)]
    if b: l=[(w-b,d-b,-y),(w,d,-y+b),(w,d,y-b),(w-b,d-b,y)]
    solid(x,z,h,l,c,4,rot,pi/4)
def cyl(x,z,h,r,y,c,n=16,rot=(0,0,0)):
    solid(x,z,h,[(r,r,-y/2),(r,r,y/2)],c,n,rot)
def oval(x,z,h,w,d,y,c,n=12,rot=(0,0,0)):
    solid(x,z,h,[(max(.015,cos(t))*w,max(.015,cos(t))*d,y*sin(t)) for t in [pi*i/8 for i in range(-4,5)]],c,n,rot)
def cone(x,z,h,r,y,c,n=12,rot=(0,0,0)):
    solid(x,z,h,[(r,r,-y/2),(.012,.012,y/2)],c,n,rot)
def line(a,b,r,c,n=8):
    v=Vector((b[0]-a[0],a[1]-b[1],b[2]-a[2]))
    cyl(*[(a[i]+b[i])/2 for i in range(3)],r,v.length,c,n,v.to_track_quat('Z','Y').to_euler())
front=(pi/2,0,0)
def disk(x,z,h,r,d,c,n=32): cyl(x,z,h,r,d,c,n,front)
def diamond(x,z,h,r,c): box(x,z,h,r,r,.009,c,rot=(0,0,pi/4))
def ring(x,z,h,r,t,c,n=48):
    for i in range(n):
        a=i*tau/n
        box(x+r*cos(a),z-r*sin(a),h,t,tau*r/n+.008,.012,c,rot=(0,0,a))

# Herringbone accents and a wine velvet runner on blue marble.
box(0,0,-.43,20.65,12.65,.63,ink,.10)
box(0,0,-.25,20.57,12.57,.08,brass)
box(0,0,-.112,20.45,12.45,.19,trim,.04)
for i in range(20):
    for j in range(12):
        x=i-9.5; z=j-5.5
        box(x,z,-.036,.987,.987,.07,['444568','4a4c70'][(i+j)%2])
        if i and j: diamond(x-.5,z-.5,.003,.074,'8585a2')
box(0,.9,.008,3.30,10.2,.012,'671f49')
box(0,.9,.017,3.00,10.2,.012,'aa335f')
for s in [-1,1]:
    for x in [1.54,1.33]:
        box(s*x,.9,.026,.031,10.2,.01,'f7ac6a')
    for j in range(20):
        diamond(s*1.43,j*.5-3.85,.032,.101,gold)
for r,c in [(1.16,brass),(1.1,'84284f'),(.99,'d05670'),(.96,'84284f')]:
    cyl(0,.5,.03+(1.2-r)*.04,r,.009,c,48)
for i in range(8):
    a=i*pi/4
    box(.51*cos(a),.5-.51*sin(a),.051,.56,.105,.01,'f59a64',rot=(0,0,a))
diamond(0,.5,.058,.50,gold); diamond(0,.5,.066,.31,berry)
for side in [-1,1]:
    for dz in [-1,1]:
        for dx in [0,.124]:
            box(side*5.61,dz*(5.60-dx),.015,7.77,.024,.012,'c29869')
            box(side*(9.48-dx),dz*2.80,.015,.024,5.62,.012,'c29869')
    for z in [-2.62,3.4]:
        x=side*(8 if z<0 else 7.8)
        ring(x,z,.035,.60,.018,brass,32)
        for i in range(4):
            a=pi/2*i
            diamond(x+cos(a)*.60,z+sin(a)*.60,.047,.104,gold)
    for z in [-1.67,2.62]:
        for i in range(3):
            diamond(side*6.20,z+(i-1)*.29,.026,.126 if i==1 else .074,'c79c77')
finish('Marble')

# A cutaway bank with inset arched windows, a skyline and brass mullions.
for s in [-1,1]:
    box(6*s,-6,1.29,8.5,.52,2.75,night,.08)
    for h,w,c in [(.18,.36,trim),(.4,.045,gold),(2.54,.13,brass),(2.70,.19,blue)]:
        box(6*s,-5.96,h,8.6,.71,w,c,.012)
    for i in range(3):
        x=s*(4.11+i*2.26)
        for j,(r,c) in enumerate([(.86,brass),(.79,ink),(.72,'367bb1')]):
            disk(x,-5.70+j*.045,1.52,r,.05,c)
            box(x,-5.70+j*.045,1.06,2*r,.05,.94,c)
        disk(x+.24,-5.545,1.88,.159,.018,sun,20)
        for k in range(7):
            u=x+(k-3)*.195; y=.24+(.29*k+i*.16)%.48
            box(u,-5.52,.61+y/2,.19,.025,y,'233561')
            for v in range(int(y/.16)):
                box(u+.03,-5.50,.66+.16*v,.047,.018,.06,mint if (k+v)%2 else gold)
        for dx in [-.36,0,.36]: box(x+dx,-5.47,1.37,.04,.07,1.52,brass)
        for h in [.57,1.52]: box(x,-5.47,h,1.65,.09,.067,gold)
    for x in [2.86,5.24,7.51,9.83]:
        x*=s
        box(x,-5.63,1.4,.42,.66,2.72,teal,.06)
        for h,c in [(.26,ink),(.47,brass),(2.32,brass),(2.63,ink),(2.79,blue)]:
            box(x,-5.61,h,.61,.78,.14,c,.024)
        box(x,-5.26,1.38,.09,.07,1.65,brass)
        box(x,-5.17,1.63,.29,.24,.69,sun,.065)
        for h in [1.30,1.96]: box(x,-5.16,h,.36,.31,.104,brass,.024)
    box(10*s,0,.28,.37,12,.74,teal,.04)
    box(10*s,0,.68,.4,12,.077,brass,.015)
    box(5.9*s,6,.13,8.54,.3,.38,night,.05)
    box(5.9*s,6,.32,8.54,.29,.05,gold)
    for z in [-3,0,3,5.92]:
        box(10*s,z,.54,.61,.64,1.2,trim,.063)
        box(10*s,z,1.16,.66,.68,.13,brass,.03)
        oval(10*s,z,1.31,.20,.20,.22,sun)
    for h,c,w in [(1.04,teal,.47),(2.09,gold,.51)]:
        box(1.91*s,-4.94,h,w,2.55,2.14 if h<2 else .09,c,.035)
    box(1.91*s,-3.73,1.08,.60,.62,2.26,night,.065)
    for h in [.19,2.13]: box(1.91*s,-3.72,h,.73,.73,.18,gold,.048)
    for h in [.8,1.1,1.4]: disk(1.91*s,-3.39,h,.09,.07,mint,10)
box(0,-6.14,1.22,3.63,.42,2.64,jade,.08)
for i in range(-5,6):
    box(.28*i,-5.9,1.27,.06,.07,2.46,brass)
for i in range(3):
    box(0,6.23+.22*i,-.11-.13*i,3.55+.24*i,.42,.16,trim,.04)
    box(0,6.4+.22*i,-.036-.13*i,3.55+.24*i,.04,.02,gold)
finish('Gallery')
box(0,0,1.26,3.46,.32,2.59,trim,.10)
for i,(r,c) in enumerate([(1.58,ink),(1.48,gold),(1.36,brass),(1.27,blue),(1.13,night),(.95,'45688b'),(.59,ink),(.48,gold),(.28,brass)]):
    disk(0,.17+i*.052,1.44,r,.095,c,48)
for side in [-1,1]:
    for y in [.19,2.32]:
        for j in range(3):
            disk(side*(1.56-j*.112),.21,y,.035,.05,gold,8)
for i in range(16):
    a=i*tau/16; x=1.31*cos(a); y=1.44+1.31*sin(a)
    disk(x,.41,y,.065,.09,sun,8)
    if i%2==0: line((.36*cos(a),.52,1.44+.36*sin(a)),(.84*cos(a),.52,1.44+.84*sin(a)),.072,gold)
disk(0,.65,1.51,.143,.06,ink)
box(0,.65,1.3,.132,.072,.24,ink)
finish('Vault',(0,-3.86,0))

# Museum exhibits double as solid cover.
for h,w,d,y,c in [(.12,3,1.30,.22,ink),(.25,2.94,1.25,.06,gold),(.57,2.83,1.18,.62,teal),(.91,3,1.33,.11,brass),(1,2.87,1.22,.12,'57adac'),(1.07,2.58,.95,.025,'21425a')]:
    box(0,0,h,w,d,y,c,.025 if y>.05 else 0)
for x in [-1.26,-.48,.48,1.26]: box(x,.59,.58,.067,.09,.60,gold)
for x in [-.83,0,.83]:
    for i in range(3):
        for j in range(3-i):
            box(x+(j-(2-i)/2)*.213,0,1.17+i*.152,.21,.53,.155,gold if i<2 else sun,.032)
for s in [-1,1]:
    for z in [-.51,.51]:
        cyl(s*1.315,z,1.066,.057,.035,sun,8)
    box(s*.855,.609,.58,.585,.027,.30,night,.012)
    box(s*.855,.631,.58,.15,.03,.15,gold,rot=(0,pi/4,0))
box(0,.614,.58,.42,.032,.42,brass,rot=(0,pi/4,0))
box(0,.64,.58,.272,.032,.272,night,rot=(0,pi/4,0))
disk(0,.68,.58,.079,.05,mint,8)
finish('Bullion',(-4,-1.65,0))
for h,w,c in [(.14,1.32,ink),(.31,1.19,gold),(.62,1.12,teal),(.94,1.26,brass)]:
    box(0,0,h,w,w,.61 if h==.62 else .15,c,.05)
for i in range(10):
    a=i*2.4
    oval(.31*cos(a),-.31*sin(a),1.22+(i%3)*.14,.159,.178,.56,[jade,mint,'1bae9b'][i%3],7,(0,.92-(i%3)*.31,a))
finish('Palm',(-8.81,4.81,0))

# Chibi cat burglar and canine sentry. Positive depth faces the player.
for cat in [True,False]:
    suit='282642' if cat else '374f9d'
    fur='24223c' if cat else 'cb7746'
    for s in [-1,1]:
        oval(s*.18,.044,.169,.157,.23,.159,ink)
        oval(s*.354,0,.538,.138,.167,.288,suit,rot=(0,-.27*s,0))
        oval(s*.375,.137,.416,.138,.146,.14,ink)
    oval(0,0,.54,.356,.302,.39,suit)
    cyl(0,0,.477,.359,.12,ink)
    box(0,.351,.494,.17,.072,.122,gold,.028)
    if cat:
        for h in [.61,.71]: cyl(0,0,h,.355-(h-.61)*.48,.056,ivory)
        line((0,-.15,.34),(.36,-.52,.51),.082,suit)
        line((.36,-.52,.51),(.44,-.48,.76),.084,suit)
        oval(.435,-.48,.79,.092,.09,.102,ivory)
        box(-.196,-.47,.71,.221,.62,.093,mint,.023,(.28,0,.26))
    else:
        disk(-.169,.301,.683,.091,.057,gold,6)
        cyl(.39,.29,.6,.144,.45,ink,12,front)
        disk(.39,.52,.6,.127,.04,sun,12)
    cyl(0,0,.824,.397,.154,mint if cat else ink)
    oval(0,0,1.204,.51,.459,.467,fur,16)
    if cat:
        for s in [-1,1]:
            cone(s*.325,-.032,1.603,.24,.525,suit,5,(0,.32*s,0))
            cone(s*.338,.082,1.631,.131,.312,ruby,5,(0,.32*s,0))
        oval(0,.129,1.261,.517,.37,.266,ink)
        for s in [-1,1]:
            oval(s*.194,.466,1.287,.127,.051,.147,sun)
            oval(s*.188,.512,1.291,.044,.023,.103,ink)
            oval(s*.169,.528,1.35,.023,.015,.034,ivory,8)
            for dh in [0,.074]:
                line((s*.302,.38,1.102+dh),(s*.592,.41,1.026+dh*2),.016,ivory)
        oval(0,.471,1.104,.074,.048,.049,ruby)
    else:
        for s in [-1,1]:
            oval(.464*s,0,1.18,.14,.214,.30,'65384a')
            oval(s*.18,.407,1.28,.065,.058,.092,ink)
            oval(s*.113,.401,1.085,.176,.155,.149,'ffd599')
        oval(0,.567,1.133,.112,.069,.078,ink)
        cyl(0,0,1.524,.515,.164,ink)
        oval(0,.313,1.49,.468,.335,.079,ink)
        cyl(0,0,1.57,.528,.054,gold)
        solid(0,0,1.654,[(.51,.51,-.062),(.584,.584,.077),(.518,.518,.138)],ruby,16)
        disk(0,.56,1.685,.107,.055,sun,6)
        cyl(0,0,1.80,.435,.022,'df284f',16)
        cyl(0,0,1.818,.183,.025,gold,6)
        cyl(0,0,1.835,.10,.024,night,6)
    finish('Velvet' if cat else 'Sentry',(0,4.95,0) if cat else (-2,.5,0))

# Floating collectables
for i in range(12):
    a=i*tau/12; b=a+tau/12
    line((-.28+.244*cos(a),0,.91+.244*sin(a)),(-.28+.244*cos(b),0,.91+.244*sin(b)),.086,gold)
box(.272,0,.91,.738,.16,.161,gold,.033)
for x in [.32,.56]: box(x,0,.80,.126,.16,.27,sun,.025)
finish('Key',(-8,-2.62,0))
for name,r,c in [('Opal',.536,mint),('Ruby',.307,ruby)]:
    solid(0,0,.94,[(.022,.022,-r),(r,r,.08),(.59*r,.59*r,r*.72)],c,7)
    cyl(0,0,1.032,r*1.02,.037,sun,7)
    finish(name,(0,-5,0) if name=='Opal' else (0,.5,0))
for h,w,c in [(.09,.691,brass),(.29,.55,night),(.52,.643,gold)]:
    cyl(0,0,h,w,.375 if h==.29 else .12,c)
finish('Plinth',(0,-5,0))
cyl(0,0,.082,.527,.013,'1b1937',24)
finish('Shade',(0,4.95,0))
ring(0,0,.102,.639,.049,mint)
finish('Halo',(0,4.95,0))
for s in [-1,1]:
    line((0,0,.105),(s*.372,-.3,.105),.059,mint)
    line((0,.31,.105),(s*.372,.01,.105),.059,mint)
finish('Exit',(0,5.52,0))
for i in range(4):
    a=i*pi/2
    cone(.109*cos(a),0,.109*sin(a),.053,.25,sun,5,(0,pi/2-a,0))
finish('Glimmer',(0,-5,2))

bpy.context.view_layer.update()
bpy.ops.export_scene.gltf(filepath=str(root/'Nocturne.glb'),export_format='GLB',use_selection=True,export_vertex_color='ACTIVE',export_active_vertex_color_when_no_material=True,export_materials='NONE',export_yup=True)
for obj,(x,z,h) in pieces.values(): obj.location=(x,-z,h)
for name,spots in [('Bullion',[(4,-1.65),(-4,2.62),(4,2.62)]),('Palm',[(8.81,4.81),(-8.81,-4.55),(8.81,-4.55)]),('Sentry',[(2,.5)]),('Key',[(8,-2.62)])]:
    if refresh: continue
    for x,z in spots:
        obj=pieces[name][0].copy()
        bpy.context.collection.objects.link(obj)
        obj.location=(x,-z,0)
for area in bpy.context.screen.areas:
    if area.type=='VIEW_3D':
        space=area.spaces.active
        space.shading.color_type='VERTEX'
        space.overlay.show_overlays=False
        space.region_3d.view_distance=17
        space.region_3d.view_rotation=Euler((.72,0,0)).to_quaternion()
        space.region_3d.view_perspective='ORTHO'
bpy.ops.object.select_all(action='DESELECT')
bpy.ops.wm.save_as_mainfile(filepath=str(root/'Nocturne.blend'))
