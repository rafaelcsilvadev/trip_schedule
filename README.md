# trip_schedule

API em Go para escala de viagens: recebe viagens do sistema legado, aloca motorista e veículo sem conflito, cancela, e gera a escala do dia (JSON e arquivo de largura fixa). Enunciado: [`documents/desafio-tecnico-pleno-escala-de-viagens.pdf`](documents/desafio-tecnico-pleno-escala-de-viagens.pdf).

> **Status:** specs escritas em `.specs/`. Código, migrations, testes e `docker compose` ainda não existem. As seções "Como subir" e "Como rodar os testes" serão preenchidas na implementação.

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

_A preencher na implementação._

## Como rodar os testes

_A preencher na implementação._

## O que ficou de fora e como eu faria

_A preencher ao final, com base no que sobrar do prazo._

## Tempo gasto

_A preencher ao final._
