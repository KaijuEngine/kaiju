@echo off
setlocal
set "KAIJU_GI_MESH_PERSISTENT=0"
set "KAIJU_GI_MESH_ENERGY=0"
set "KAIJU_GI_MESH_DIFFERENTIAL=0"
set "KAIJU_GI_MESH_SELECTIVE=0"
set "KAIJU_GI_MESH_INDEXED=0"
if /i "%~1"=="-persistent" (
    set "KAIJU_GI_MESH_PERSISTENT=1"
    shift /1
) else if /i "%~1"=="-energy" (
    set "KAIJU_GI_MESH_ENERGY=1"
    shift /1
) else if /i "%~1"=="-differential" (
    set "KAIJU_GI_MESH_DIFFERENTIAL=1"
    shift /1
) else if /i "%~1"=="-selective" (
    set "KAIJU_GI_MESH_SELECTIVE=1"
    shift /1
) else if /i "%~1"=="-indexed" (
    set "KAIJU_GI_MESH_INDEXED=1"
    shift /1
)
pushd "%~dp0..\src" || exit /b 1
go build -tags="debug,editor,filedrop,rawsrc" -o "%TEMP%\kaiju-gi-mesh.exe" ./
if errorlevel 1 (
    popd
    exit /b 1
)
popd
pushd "%~dp0.." || exit /b 1
if not "%~1"=="" set "KAIJU_GI_MESH_CAPTURE=%~f1"
"%TEMP%\kaiju-gi-mesh.exe" -integrationtest=gi-mesh
set "result=%errorlevel%"
popd
exit /b %result%
