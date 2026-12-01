@echo off
REM Lilith build script.
REM Builds build\lilith.exe and copies config, assets and tools next to it.
REM Produces build\ with lilith.exe + config + tools + licenses.
REM USER STATE IS PRESERVED ACROSS REBUILDS: config/, logs/, screenshots/, history/
REM and stats/ are stashed before the wipe and restored over the fresh copies.
cd /d %~dp0
echo Building Lilith

if exist build (
    if exist "%TEMP%\lilith-state-backup" rmdir /s /q "%TEMP%\lilith-state-backup"
    mkdir "%TEMP%\lilith-state-backup" 2> nul
    for %%D in (config logs screenshots history stats) do (
        if exist "build\%%D" move "build\%%D" "%TEMP%\lilith-state-backup\%%D" > nul
    )
)
if exist build rmdir /s /q build
mkdir build

set PATH=C:\Program Files\Go\bin;%PATH%
go build -trimpath -tags static -ldflags "-s -w -H windowsgui -X 'd2rm.local/lilith/internal/config.Version=lilith-dev'" -o build/lilith.exe ./cmd/lilith
if errorlevel 1 goto :error

xcopy /q /E /I /y config build\config > nul
if not exist build\config\lilith.yaml (
    copy config\lilith.yaml.dist build\config\lilith.yaml > nul
    echo lilith.yaml created from the dist template
)
xcopy /q /E /I /y tools build\tools > nul
xcopy /q /E /I /y assets build\assets > nul
if exist build\tools\parity rmdir /s /q build\tools\parity

if exist "%TEMP%\lilith-state-backup" (
    for %%D in (config logs screenshots history stats) do (
        if exist "%TEMP%\lilith-state-backup\%%D" xcopy /q /E /I /y "%TEMP%\lilith-state-backup\%%D" "build\%%D" > nul
    )
    rmdir /s /q "%TEMP%\lilith-state-backup"
    echo User settings restored from the previous build
)

copy LICENSE build > nul
copy NOTICE.md build > nul
copy README.md build > nul
echo Done! Artifacts are in build directory.
exit /b 0

:error
echo Error occurred #%errorlevel%.
exit /b %errorlevel%
