#!/bin/sh
# Compila os scripts de client/Assets/Scripts contra as DLLs do Unity instalado
# (sem abrir o Editor). Exige que o projeto já tenha sido aberto uma vez no
# Unity (Library/ScriptAssemblies com o Input System).
set -e
cd "$(dirname "$0")/UnityCheck"
ED=${UNITY_EDITOR:-$(ls -d "$HOME"/Unity/Hub/Editor/*/Editor 2>/dev/null | tail -1)}
export DOTNET_CLI_TELEMETRY_OPTOUT=1 DOTNET_NOLOGO=1
"$ED/Data/DotNetSdk/dotnet" build -v q -nologo -p:UnityManaged="$ED/Data/Managed" -p:UnityProject="$(cd ../.. && pwd)" -o bin/out
