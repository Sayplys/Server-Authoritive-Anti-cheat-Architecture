# Mapas

Fonte única da geometria estática, lida pelo servidor, pelo gerador de traços, pelos agentes e pelos oráculos. Gerados por `go run ./tools/mapgen` (não editar à mão); vista de cima: `python3 tools/mapview/mapview.py maps/arena.json arena.svg`.

| Arquivo | Uso |
|---|---|
| `arena.json` | Mapa principal: três níveis (0; 1,5; 3,0 m), salas, corredores, coberturas, blocos de acesso, plataformas e passarela |
| `arena_flat.json` | Variante plana (campanha de relevo): mesma planta, elementos elevados viram paredes de 5 m, sem passarela; agentes não saltam |

## Formato (versão 1)

```json
{
  "name": "arena", "version": 1, "flat": false,
  "levels": [0, 1.5, 3],
  "boxes":  [{"name": "outer_n", "tag": "wall", "min": [x, y, z], "max": [x, y, z]}],
  "spawns": [{"team": 0, "pos": [x, y, z], "yaw": 90}]
}
```

- Metros; Y vertical; o chão é o plano y = 0 mais o topo das caixas.
- `tag`: `wall`, `cover`, `block` (bloco de acesso), `platform`, `walkway` (espessura ≥ 0,3 m).
- `spawns` na ordem do id de jogador (pares = time 0, ímpares = time 1); `yaw` em graus (0 = +Z, 90 = +X).
- Todas as coordenadas em ±32,767 m (quantização de 1 mm do snapshot).
- `map_hash` do WELCOME = CRC-32 (IEEE) dos bytes do arquivo.

Regras validadas ao carregar (`internal/mapdata`): caixas não degeneradas e acima do chão, nomes únicos, passarela com espessura ≥ 0,3 m, posições de início fora da geometria, apoiadas e sem sobreposição.
