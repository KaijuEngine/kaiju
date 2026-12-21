@echo off
setlocal
pushd "%~dp0..\src" || exit /b 1
go build -tags="debug,editor,filedrop,rawsrc" -o ..\kaijuengine.com.exe ./
if errorlevel 1 (
    popd
    exit /b 1
)
popd
pushd "%~dp0.." || exit /b 1
kaijuengine.com.exe -integrationtest=gi-lab
set "result=%errorlevel%"
popd
exit /b %result%
