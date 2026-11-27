#!/bin/sh
# Compila e roda os testes do cliente com o .NET embutido no Unity.
# Uso: client/Tests/run.sh [argumentos do fpsac-tests]
set -e
cd "$(dirname "$0")"
DOTNET=${DOTNET:-$(ls -d "$HOME"/Unity/Hub/Editor/*/Editor/Data/DotNetSdk/dotnet 2>/dev/null | tail -1)}
[ -x "$DOTNET" ] || { echo "dotnet do Unity não encontrado; defina DOTNET" >&2; exit 2; }
export DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1 DOTNET_SKIP_FIRST_TIME_EXPERIENCE=1
out=$("$DOTNET" build -c Release -v q -nologo -o bin/out 2>&1) || { echo "$out" | grep -E "error|Error" >&2; exit 1; }
exec "$DOTNET" bin/out/fpsac-tests.dll "$@"
