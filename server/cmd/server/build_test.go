package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// marker é a constante de internal/vuln/on.go, repetida aqui de propósito:
// o teste não pode depender do arquivo que quer provar ausente.
const marker = "FPSAC-BINARIO-DE-CONTROLE-VULNERAVEL"

func build(t *testing.T, out string, tags ...string) []byte {
	t.Helper()
	args := []string{"build", "-o", out}
	if len(tags) > 0 {
		args = append(args, "-tags", strings.Join(tags, ","))
	}
	cmd := exec.Command("go", append(args, ".")...)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go %v: %v\n%s", args, err, b)
	}
	b, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestOfficialBinaryHasNoVulnerableMode garante a Fase 3 do plano: o binário
// oficial não contém o modo vulnerável e não aceita -disable; o de controle
// contém (o que mostra que o teste detectaria a inclusão por engano).
func TestOfficialBinaryHasNoVulnerableMode(t *testing.T) {
	if testing.Short() {
		t.Skip("compila dois binários")
	}
	dir := t.TempDir()
	official := filepath.Join(dir, "server")
	control := filepath.Join(dir, "server_controle")
	if bytes.Contains(build(t, official), []byte(marker)) {
		t.Fatal("o binário oficial contém o marcador do modo vulnerável")
	}
	if !bytes.Contains(build(t, control, "vulnerable"), []byte(marker)) {
		t.Fatal("o binário de controle não contém o marcador: o teste não detectaria nada")
	}

	out, err := exec.Command(official, "-disable", "colisao").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "flag provided but not defined: -disable") {
		t.Fatalf("o binário oficial aceitou -disable: err=%v\n%s", err, out)
	}
	out, err = exec.Command(control, "-disable", "inexistente").CombinedOutput()
	if err == nil || !strings.Contains(string(out), "desconhecida") {
		t.Fatalf("o binário de controle deveria recusar uma defesa desconhecida: err=%v\n%s", err, out)
	}
}
