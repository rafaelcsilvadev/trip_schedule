# trip_schedule

API em Go para escala de viagens: recebe viagens do sistema legado, aloca motorista e veículo sem conflito, cancela, e gera a escala do dia (JSON e arquivo de largura fixa). Enunciado: [`documents/desafio-tecnico-pleno-escala-de-viagens.pdf`](documents/desafio-tecnico-pleno-escala-de-viagens.pdf).

## Como foi planejado

Spec-driven (`tlc-spec-driven`). Cada feature tem uma spec com critérios em EARS e IDs rastreáveis:

| Feature | Spec | Cobre |
|---|---|---|
| Sincronização | [`.specs/features/trip-sync`](.specs/features/trip-sync/spec.md) | `POST /sync/trips` |
| Alocação e cancelamento | [`.specs/features/trip-allocation`](.specs/features/trip-allocation/spec.md) | `POST /trips/{id}/allocate`, `POST /trips/{id}/cancel`, concorrência |
| Escala do dia | [`.specs/features/daily-schedule`](.specs/features/daily-schedule/spec.md) | `GET /garages/{code}/daily-schedule` |
| Exportação | [`.specs/features/schedule-export`](.specs/features/schedule-export/spec.md) | `GET /garages/{code}/export` |

As decisões de projeto (ADs) ficam em [`.specs/STATE.md`](.specs/STATE.md). As decisões de comportamento ficam na tabela "Assumptions & Open Questions" de cada spec. O resumo está abaixo.

## Decisões principais

### Arquitetura

| # | Decisão | Por quê | O que se perde |
|---|---|---|---|
| AD-001 | Go 1.22 `net/http` (mux com método), `pgx/v5` com SQL puro, `golang-migrate`, camadas handler → service → repository, `docker compose` | O desafio avalia controle de transação e lock. Stack fina deixa isso visível, e não há framework novo para aprender em 3h30 | Mais SQL e plumbing manual que com ORM ou router de terceiros |
| AD-002 | Regras de alocação dentro de uma transação com `SELECT ... FOR UPDATE` em trip → motorista → veículo, nessa ordem fixa | Dois despachantes no mesmo motorista serializam na linha dele, então check-then-write não corre. Ordem fixa evita deadlock. Fácil de testar com goroutines | Regra garantida pela aplicação, não pelo banco. Exclusion constraint (`btree_gist`) foi descartada: descanso de 8h e substituição de alocação a complicam |
| AD-003 | `departure` e `arrival` guardados como `timestamptz` (UTC). A hora local do legado é convertida com o fuso do terminal na entrada e na saída | Origem e destino têm fusos diferentes (CBA é UTC-4, GYN é UTC-3). Comparar hora local geraria sobreposição e descanso errados | O "dia" da viagem na escala sai do fuso da origem, convertido por linha na consulta |
| AD-004 | O legado é a fonte da verdade dos dados da viagem. Só aplica o item cujo `updated_at` é **estritamente maior** que o gravado | Reenvio idempotente e tolerância a ordem com uma única comparação | Veja "Limitações conhecidas" |

### Comportamento

| Tema | Decisão |
|---|---|
| Chave de upsert | `external_id`. O `id` público das rotas é um UUID interno |
| `updated_at` igual ou menor | Igual vira `unchanged`, menor vira `stale`. Nenhum dos dois altera a viagem |
| Resposta do sync | `200` com `summary` e um resultado por item (`created`, `updated`, `unchanged`, `stale`, `failed` com erros por campo). `400` só para JSON inválido ou lote vazio ou acima de 1000 |
| Cada item do lote | Roda em transação própria, então uma falha não desfaz as outras |
| Formato de data/hora | `departure` e `arrival` são locais, sem offset (`YYYY-MM-DDTHH:MM:SS`). Valor com `Z` ou offset é rejeitado. `updated_at` é RFC 3339 |
| Sobreposição de veículo | Intervalos semiabertos: o veículo pode sair no instante exato em que outra viagem chega |
| Descanso do motorista | `MIN_REST_HOURS` (padrão 8). Intervalo de **exatamente** 8h é permitido. A regra vale nos dois sentidos e também proíbe sobreposição |
| Viagens consideradas no conflito | Só `scheduled`, do mesmo motorista ou veículo, excluindo a própria viagem |
| Substituição de alocação | Atômica. Se o novo par conflita, a alocação antiga fica intacta |
| Alocar o mesmo par de novo | `200`, sem mudança |
| Motorista/veículo de outra garagem | `422 garage_mismatch` |
| Motorista ou veículo inexistente | `422 driver_not_found` / `vehicle_not_found` |
| Conflito de alocação | `409` com a lista de viagens em conflito e o motivo (`driver_overlap`, `driver_rest`, `vehicle_overlap`) |
| Cancelar | Limpa motorista e veículo e mantém a viagem no histórico. Cancelar de novo é `200`. O cancelamento local não altera `updated_at` |
| Dia da escala | A viagem pertence ao dia local do terminal de **origem** da partida |
| Ordem da escala e do arquivo | Instante de partida crescente, desempate por `external_id` |
| Canceladas | Aparecem na escala e no arquivo, com status `C` e sem alocação |
| Arquivo de largura fixa | Toda linha tem 80 caracteres e termina com `\n`, inclusive a última. Dia vazio gera cabeçalho e rodapé com contagens `000000`. Hora de geração vem de um relógio injetável |

### Limitações conhecidas (decididas, não esquecidas)

- Um sync mais novo que muda o horário de uma viagem já alocada é aplicado **sem rechecar conflitos**. A alocação pode passar a violar sobreposição ou descanso. Com mais tempo: detectar, desalocar ou sinalizar a viagem como `needs_review`.
- Um `scheduled` mais novo do legado pode reativar uma viagem cancelada localmente. Aceito porque o legado é a fonte da verdade.
- Sem autenticação, paginação ou endpoints de cadastro (o enunciado permite seed).

## Como subir

Requer Docker com Compose.

```bash
docker compose up --build
```

A API sobe em `http://localhost:8080`. As migrations (schema e seed) rodam sozinhas na partida, com nova tentativa enquanto o Postgres fica pronto. `GET /healthz` responde `200`.

Variáveis (já definidas no `docker-compose.yml`): `DATABASE_URL` (obrigatória), `PORT` (padrão `8080`), `MIN_REST_HOURS` (padrão `8`).

Dados de seed: garagens `GAR01` e `GAR02`, terminais `BSB`, `GYN`, `FOR`, `CBA`, `PVH`, `MAO`, 8 motoristas (matrículas `12345`..`12348` na `GAR01`, `22345`..`22348` na `GAR02`) e 8 veículos (prefixos `40512`..`40515` na `GAR01`, `50512`..`50515` na `GAR02`).

Rotas:

| Rota | Função |
|---|---|
| `POST /sync/trips` | Recebe o lote do legado |
| `POST /trips/{id}/allocate` | Aloca motorista e veículo |
| `POST /trips/{id}/cancel` | Cancela e libera a alocação |
| `GET /garages/{code}/daily-schedule?date=YYYY-MM-DD` | Escala do dia em JSON |
| `GET /garages/{code}/export?date=YYYY-MM-DD` | Escala do dia em largura fixa |
| `GET /healthz` | Saúde |

## Como rodar os testes

Testes unitários não precisam de banco:

```bash
go test ./internal/...
```

Testes de integração e de concorrência precisam de Postgres. Sem `TEST_DATABASE_URL` eles são pulados (`t.Skip`):

```bash
docker compose up -d db
export TEST_DATABASE_URL='postgres://trip:trip@localhost:5432/trip_schedule?sslmode=disable'
go test -race ./...
go test -race -count=10 ./tests/... -run Conc   # corridas de alocação
```

Os testes de integração aplicam as migrations e esvaziam a tabela `trips` a cada teste. Use um banco descartável, não o de produção.

## O que ficou de fora e como eu faria

- **Revalidar conflito no sync.** Hoje um sync mais novo que muda horário não rechecka a alocação (veja "Limitações conhecidas"). Eu detectaria o conflito e desalocaria ou marcaria a viagem como `needs_review`.
- **Autenticação, paginação e cadastro de motoristas, veículos e garagens.** O enunciado permite seed. Eu adicionaria cadastro e paginação na escala.
- **Garantia no banco.** A regra de conflito é da aplicação (AD-002). Uma exclusion constraint cobriria a sobreposição de veículo, mas não o descanso do motorista.
- **Observabilidade.** Só log JSON estruturado. Faltam métricas e rastreio.
- **CI.** Os testes de integração rodam local. Eu rodaria `go test -race ./...` com um serviço Postgres no pipeline.

## Decisões mudadas na implementação

Nenhuma AD (AD-001 a AD-004) mudou. Único ajuste de estrutura: os erros tipados foram movidos para o pacote `apperr` (commit `6fedf94`) para evitar import circular entre domínio e handler. Nenhum marcador `SPEC_DEVIATION` no código.

## Tempo gasto

Pelo histórico do git, a implementação (migrations até Dockerfile) ocorreu entre 05:47 e 06:36 de 2026-12-03, cerca de 50 minutos de commits. Specs, design e tasks vieram antes, na sessão de planejamento. O tempo total declarado ao avaliador deve ser conferido por quem fez o desafio.
