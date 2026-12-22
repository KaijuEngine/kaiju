@echo off
setlocal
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
