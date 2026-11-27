# Roteiro de verificação manual (até a Fase 3)

Roteiro para conferir à mão o que está pronto: testes, mapa, traços, ensaio com agentes, replay, rejeição de pacotes, oráculo de integridade e controles positivos. Todos os comandos rodam na raiz do repositório. Tempo total: ~15 min (o ensaio completo leva 3).

Pré-requisitos: Go 1.27, Python 3 e um navegador.

## 1. Testes automáticos (1 min)

```sh
make check
```

**Esperado:** `go vet` sem mensagens (nas duas builds, oficial e `vulnerable`) e `ok` em todos os pacotes: `internal/geom`, `mapdata`, `nav`, `proto`, `sim`, `tracegen`, `server/cmd/server`, `server/internal/game` e `input`. O teste `game` leva ~3 s porque roda um servidor real; o de `server/cmd/server` compila o binário oficial e o de controle e verifica que o oficial não contém o modo vulnerável nem aceita `-disable`.

## 2. Mapa

```sh
go run ./tools/mapgen
git status --short maps/
python3 -I tools/mapview/mapview.py maps/arena.json /tmp/arena.svg
```

Abra `/tmp/arena.svg` no navegador.

**Esperado:**
- hashes `523b6665` (arena) e `94a16aa3` (plana);
- `git status` sem mudanças em `maps/`, porque o gerador é determinístico;
- na figura: salas de início nas laterais, torre central a 3 m com escada de blocos dos dois lados, passarela até a plataforma norte, plataformas de 1,5 m ao sul e salas fechadas ao norte.

## 3. Traços e determinismo (30 s)

```sh
make traces
cd traces/arena && sha256sum -c MANIFEST.sha256 | grep -vc ': OK$'; cd ../..
```

**Esperado:** `0`, ou seja, todos os 50 arquivos batem com o manifesto versionado. Gerar de novo em outra máquina deve dar os mesmos hashes.

`traces/arena/BEHAVIOR.json` traz, por traço, os agente-ticks em patrulha, combate, cobertura e jump-peek, e os destinos alcançados.

## 4. Ensaio curto: 4 agentes, 10 s (2 terminais)

Gere um traço curto:

```sh
bin/tracegen -agents 4 -seeds 1 -ticks 640 -out /tmp/curto
```

**Terminal 1**, o servidor, que espera os 4 agentes antes de começar:

```sh
bin/server -addr 127.0.0.1:7777 -map maps/arena.json -trace /tmp/curto/n4_s1.trace -log /tmp/run_curto
```

**Terminal 2**, os agentes:

```sh
bin/agents -server 127.0.0.1:7777 -trace /tmp/curto/n4_s1.trace -map maps/arena.json -log /tmp/run_curto
```

Os dois terminam sozinhos depois de ~11 s. Depois:

```sh
python3 -I analysis/check_run.py /tmp/run_curto /tmp/curto/n4_s1.trace
```

**Esperado:** todas as linhas `ok` e `RESULTADO: ok`, com estes valores:
- 640 comandos aplicados por agente;
- 0 rejeições, truncamentos anômalos e overflow;
- 0 ticks atrasados;
- P99 do período de envio ≈ 15,63 ms;
- latência de resposta ≈ 31,2 ms, que são os 2 ticks do pré-enchimento;
- divergência máxima ≤ 1e-06 m.

E o oráculo de integridade:

```sh
python3 -I oracles/integrity.py /tmp/run_curto maps/arena.json
```

**Esperado:** `ok` nas 7 invariantes e `INTEGRIDADE: ok`.

## 5. Ver os agentes: replay

```sh
python3 -I tools/replay/replay.py /tmp/run_curto maps/arena.json
```

Abra `/tmp/run_curto/replay.html` no navegador. Controles:
- espaço reproduz ou pausa;
- ← e → pulam 1 s;
- a barra permite arrastar;
- `#f=600` no fim da URL abre num quadro específico.

O replay mostra as posições **autoritativas do servidor**, não o traço.

**O que conferir:**
- [ ] Ninguém atravessa paredes, coberturas ou plataformas; os rastros contornam os obstáculos.
- [ ] Os agentes sobem a torre pela escada, com um anel azul a cada salto, e ficam com tom mais claro quando estão no alto.
- [ ] Há agentes passando por baixo da passarela, e outros andando sobre ela.
- [ ] Ao ver um inimigo à frente, o agente gira até ele (o traço de direção acompanha) e dispara (anel amarelo).
- [ ] Depois de combater, alguns recuam para trás de uma cobertura e outros avançam atirando.
- [ ] A cada 30 s a rodada muda (contador no topo) e todos voltam para as salas de início.
- [ ] O × cinza (Comando Nulo) só aparece no início de cada rodada, durante o pré-enchimento do buffer.

## 6. Ensaio completo: 32 agentes, 180 s (3 min)

Igual ao passo 4, com `traces/arena/n32_s1.trace` e `-log /tmp/run_32` nos dois terminais. Depois:

```sh
python3 -I analysis/check_run.py /tmp/run_32 traces/arena/n32_s1.trace
python3 -I tools/replay/replay.py /tmp/run_32 maps/arena.json
```

**Esperado:**
- `RESULTADO: ok`;
- 11.508 comandos aplicados por agente: os 12 restantes são os 2 últimos de cada uma das 6 rodadas, descartados na virada;
- P99 do tick ≈ 0,3 ms no modo global;
- 0 ticks atrasados;
- divergência ≤ ~1e-06 m;
- `oracles/integrity.py /tmp/run_32 maps/arena.json`: `INTEGRIDADE: ok` em ~369 mil passos.

## 7. Rejeição de pacotes inválidos

Com o servidor rodando por 3 s (`bin/server -addr 127.0.0.1:7777 -ticks 192 -log /tmp/run_bad`), envie em outro terminal:

```sh
python3 -I -c '
import socket, struct
s = socket.socket(socket.AF_INET, socket.SOCK_DGRAM); dst = ("127.0.0.1", 7777)
cmd = lambda mx: struct.pack("<HBBIIIffffB", 0x5746, 1, 3, 1, 1, 0, mx, 0, 0, 0, 0)
s.sendto(cmd(float("nan")), dst)                  # A7: NaN
s.sendto(cmd(0.0) + struct.pack("<f", 0.5), dst)  # A1: comando com campo dt
s.sendto(cmd(0.0)[:20], dst)                      # truncado
s.sendto(b"\x00\x00\x01\x03" + bytes(29), dst)    # magic errado
'
```

Ao fim, `python3 -I -c "import json; print(json.load(open('/tmp/run_bad/summary.json'))['rejects'])"`.

**Esperado:** `{'LEN': 2, 'MAGIC': 1, 'NONFINITE': 1}`.

## 8. Controles positivos e servidor oficial sob ataque (Fase 3, ~2 min)

```sh
make controls
cat runs/controls/RESULTADO.md
```

Roda as 18 variantes de ataque (A1–A7, A9, A10, em todas as magnitudes) duas vezes: no binário de controle, com a defesa correspondente desativada, e no oficial. O agente 0 é o atacante.

**Esperado:** em todas as linhas, o controle `detectado` na invariante exigida (Tabela 3.4) e o oficial `passa, FP 0`; no fim, `todos os controles detectados e o oficial passa em todas as variantes`.

Para ver um ataque funcionando, gere o replay de um controle e o do oficial lado a lado:

```sh
python3 -I tools/replay/replay.py runs/controls/A5_controle maps/arena.json
python3 -I tools/replay/replay.py runs/controls/A5_oficial maps/arena.json
```

No controle de A5 (colisão desativada), o jogador 0 anda reto e atravessa paredes; no oficial, para na primeira parede. Outros bons para ver: `A10_controle` (o jogador 0 sobe no ar, anel azul em todo quadro), `A9_controle` (o traço de direção gira sem parar) e `A4_controle` (saltos de 2 m). Os logs de cada execução ficam em `runs/controls/<variante>/`, com `integrity.out` e `check_run.out`.

Um ataque à mão, para conferir um caso:

```sh
make controls-bin
bin/server_controle -addr 127.0.0.1:7777 -map maps/arena.json -trace /tmp/curto/n4_s1.trace -log /tmp/run_a9 -disable limite-angular
# outro terminal:
bin/agents -server 127.0.0.1:7777 -trace /tmp/curto/n4_s1.trace -map maps/arena.json -log /tmp/run_a9 -attack A9
python3 -I oracles/integrity.py /tmp/run_a9 maps/arena.json
```

**Esperado:** o servidor de controle imprime `FPSAC-BINARIO-DE-CONTROLE-VULNERAVEL: defesas desativadas = [limite-angular]`, e o oráculo acusa a invariante 6 para o jogador 0. Repetindo com `bin/server` (sem `-disable`), tudo `ok`.

## 9. Opcional: rede degradada no loopback (precisa de sudo)

Afeta **todo** o tráfego local enquanto estiver ativo.

```sh
sudo tc qdisc add dev lo root netem delay 25ms 5ms distribution normal loss 3%
# repita o passo 4 com -log /tmp/run_rede
python3 -I analysis/check_run.py /tmp/run_rede /tmp/curto/n4_s1.trace --rede
sudo tc qdisc del dev lo root
```

**Esperado, comparado ao passo 4:**
- latência de resposta maior: ≈ 31 ms do buffer + ~50 ms de ida e volta;
- truncamentos por rede e descartes tardios diferentes de zero;
- divergência acima de 1 cm em parte dos ticks, porque perdas viram Comando Nulo e o agente fica para trás até a rodada seguinte;
- no replay, × cinza espalhados durante a rodada.

Esse é o efeito que a Divergência de Trajetória mede. Como o servidor aplica perda e atraso no mesmo loopback dos dois sentidos, os números não são os dos perfis P1–P3: a bancada com netem por sentido e IFB é a Fase 6.
