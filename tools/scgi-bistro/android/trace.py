"""Add optional startup accounting to a generated budget.py overlay."""
from pathlib import Path
import json,sys
folder=Path(sys.argv[1]).resolve()
render=Path("src/rendering").resolve()
replace=json.loads((folder/"memory.json").read_text())["Replace"]
def add(src,body):
    out=folder/src.name
    out.write_text(body, encoding="utf8")
    replace[str(src)]=str(out)
def inject(name,edits):
    src=render/name
    s=src.read_text(encoding="utf8")
    for k,v in edits:
        assert s.count(k)==1,k
        s=s.replace(k,v)
    add(src,s)
add(render/"resident_trace.go",Path(__file__).with_name("residency.go.txt").read_text())
inject("gpu_device_image_vulkan.go",[("id.Memory.Handle = unsafe.Pointer(tidMemory)","""id.Memory.Handle = unsafe.Pointer(tidMemory)
    class:=0
    if req.MipLevels>1{class=1}
    recordAllocation(id.Memory.Handle,class,uint64(aInfo.AllocationSize))""")])
inject("gpu_device_vulkan.go",[("bufferMemory.Handle = unsafe.Pointer(localBufferMemory)","""bufferMemory.Handle = unsafe.Pointer(localBufferMemory)
    class:=2
    if usage==gpu_types.BufferUsageTransferSrcBit{class=3}
    recordAllocation(bufferMemory.Handle,class,uint64(aInfo.AllocationSize))"""),("vk.FreeMemory(","recordAllocation(memory.Handle,0,0)\n vk.FreeMemory(")])
inject("gpu_logical_device_vulkan.go",[("vk.FreeMemory(","recordAllocation(texId.Memory.Handle,0,0)\n vk.FreeMemory(")])
inject("texture_cache.go",[("batch := t.device.BeginTextureUploadBatch()", """ReportResidency("pending")
    defer ReportResidency("published")
    batch := t.device.BeginTextureUploadBatch()""")])
inject("surface_patches_vulkan.go",[('runtime.GOOS == "android"','runtime.GOOS == "android" || runtime.GOOS == "windows"'),("var count int","""if old==nil {ReportResidency("first-bvh");defer ReportResidency("first-packed")}
    var count int""")])
report=folder/"report.go"
report.write_text(report.read_text().replace('n++\n','n++\n        if n==1||n==48{ rendering.ReportResidency(fmt.Sprintf("warmup%d",n)) }\n'))
source=next(Path(src) for src in replace if src.endswith("memory_android.go"))
body=(folder/"memory_android.go").read_text().replace('"fmt"','''"fmt"
    "kaijuengine.com/rendering"
    "runtime"
    "time"
    "os"
    "strings"''').replace('sampleHeap(-1)','''sampleHeap(-1)
    rendering.ResidencyLog=func(s string){
        if runtime.GOOS!="android"{fmt.Fprintln(os.Stderr,s);return}
        if b,e:=os.ReadFile("/proc/self/status");e==nil{
            for _,line:=range strings.Split(string(b),"\\n"){
                if strings.HasPrefix(line,"VmRSS:")||strings.HasPrefix(line,"RssAnon:")||strings.HasPrefix(line,"VmSwap:"){s+=" "+strings.Join(strings.Fields(line)," ")}
            }
        }
        logging.ExtPlatformLogInfo(s)
    }
    go func(){for i:=0;i<60;i++ {time.Sleep(2*time.Second);rendering.ReportResidency("tick")}}()''')
if "desktop" in sys.argv:
    del replace[str(source)]
    source=source.with_name("memory_trace.go")
add(source,body)
if "draws" in sys.argv:
    inject("gpu_device_drawing_vulkan.go",[("t := tex\n\t\t\tif t != nil && t.stream != nil", """t := tex
            if t!=nil && t.Width>=32{
                TraceDrawImage(t, material.renderPass.construction.Name, j)
            }
            if t != nil && t.stream != nil""")])
    with (folder/"resident_trace.go").open("a") as f:
        f.write("""
var drawImageTrace=make(map[string]bool)
func TraceDrawImage(t *Texture, pass string,slot int){
    key:=fmt.Sprintf("%s %d %s %d %d",pass,slot,t.Key,t.Width,t.Height)
    drawImageTrace[key]=true
}
func FinishImageTrace(n int){
    for key:=range drawImageTrace{ResidencyLog(fmt.Sprintf("SCGI_DRAW %d %s",n,key))}
    clear(drawImageTrace)
}
""")
    assert report.read_text().count("n++\n")==1
    report.write_text(report.read_text().replace("n++\n","n++\n        rendering.FinishImageTrace(n)\n"))
(folder/"trace.json").write_text(json.dumps({"Replace":replace}, indent=2))
