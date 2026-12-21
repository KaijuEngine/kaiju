@echo off
setlocal
pushd "%~dp0..\src" || exit /b 1
go build -tags="debug,editor,filedrop,rawsrc" -o ..\kaiju-gi-lab.exe ./
if errorlevel 1 (
    popd
    exit /b 1
)
popd
pushd "%~dp0.." || exit /b 1
kaiju-gi-lab.exe -integrationtest=gi-surface
set "result=%errorlevel%"
popd
exit /b %result%
