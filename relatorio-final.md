# Relatório Final — Ponderada S07

Esse documento reúne o processo de aprendizado, as decisões tomadas durante a implementação e a análise dos resultados do teste de carga. A ideia não é um relatório técnico formal.

## 1. O que eu precisava construir

O enunciado pedia um backend Go que:
- Recebesse leituras de sensores via HTTP
- Não processasse nada direto no endpoint (usar fila)
- Tivesse um worker consumindo essa fila
- Persistisse tudo no PostgreSQL
- Rodasse em Docker
- Fosse testado com k6 sob carga

Na prática, juntar Go + RabbitMQ + PostgreSQL + Docker com tudo se conversando foi onde apareceram as dificuldades reais.

## 2. Os conceitos que precisei entender antes de escrever uma linha

### 2.1 Por que fila? Por que não direto no banco?

Essa foi a primeira pergunta que tive. A resposta que fez sentido pra mim foi essa analogia:

> Imagina um caixa de supermercado. Se cada cliente precisasse esperar o sistema inteiro processar o pagamento, atualizar o estoque e emitir nota fiscal antes de liberar a fila, ia travar. O que acontece na prática é: o caixa registra a venda, joga numa esteira e libera o próximo. O resto acontece por baixo.

O endpoint HTTP é o caixa. A fila é a esteira. O worker é o processamento no fundo. O fluxo ficou claro assim:

```
sensor → POST /telemetria → publica na fila → 202 OK
                                    ↓
                              worker consome
                                    ↓
                            INSERT no postgres
```

O endpoint nunca toca no banco. Isso significa que mesmo se o PostgreSQL travar, a API continua aceitando requisições, as mensagens ficam acumulando na fila até o banco voltar.

### 2.2 Como o RabbitMQ realmente funciona

O RabbitMQ tem dois conceitos que confundem no começo: **exchange** e **queue**. Pra esse projeto usei o exchange padrão (vazio), onde a routing key é simplesmente o nome da fila. Ou seja:

```
publicar na fila = Publish("", "telemetria_sensores", mensagem)
```

O detalhe que demorei a entender foi o **ack manual**. Por padrão você pode configurar auto-ack, onde o RabbitMQ remove a mensagem assim que entrega pro consumer. Mas o problema é: e se o worker receber a mensagem e o banco cair antes do INSERT? A mensagem some. Com ack manual:

- Worker recebe a mensagem
- Faz o INSERT
- Se der certo → `msg.Ack()` → mensagem sai da fila
- Se der erro → `msg.Nack(requeue=true)` → mensagem volta pra fila

Isso foi um dos conceitos mais importantes da atividade inteira. A fila vira uma garantia de processamento, não só um buffer.

### 2.3 Goroutines — o jeito Go de fazer concorrência

```go
go processarMensagem(db, msg)
```

Aquela função roda em paralelo, sem bloquear nada. No worker, cada mensagem que chega da fila é processada numa goroutine separada. Isso significa que se chegarem 50 mensagens ao mesmo tempo, o worker consegue processar as 50 em paralelo, cada uma com seu próprio INSERT no banco.

O processo de compreensão aqui foi entender que goroutine não é thread. É bem mais leve. O Go pode ter milhares rodando ao mesmo tempo sem problema de memória. A linguagem gerencia isso por baixo.

### 2.4 Build em dois estágios no Docker

Esse foi um aprendizado que não estava explícito no enunciado mas apareceu durante a construção. O problema é que compilar Go exige uma imagem de ~300MB (com o compilador, as ferramentas, etc.). Mas o binário final é um arquivo estático que roda em qualquer Linux.

A solução é o multi-stage build:

```dockerfile
# Estágio 1: compila (imagem grande, ~300MB)
FROM golang:1.22-alpine AS builder
COPY . .
RUN go build -o /api ./cmd/api

# Estágio 2: imagem final (só o binário, ~10MB)
FROM alpine:3.19
COPY --from=builder /api /api
CMD ["/api"]
```

A imagem que vai pro Docker Hub tem ~10MB em vez de ~300MB. Isso acelera deploy e reduz superfície de ataque.

### 2.5 Retry com backoff na conexão

O Docker Compose sobe os containers em paralelo. O banco e o RabbitMQ demoram alguns segundos pra ficar prontos. Se a API tentar conectar antes disso, ela simplesmente falha e morre.

A solução foi implementar retry com espera:

```go
for tentativa := 1; tentativa <= 10; tentativa++ {
    conn, err = amqp.Dial(url)
    if err != nil {
        log.Printf("tentativa %d/10...", tentativa)
        time.Sleep(3 * time.Second)
        continue
    }
    break
}
```

O `depends_on` com `condition: service_healthy` no compose ajuda, mas não é suficiente, o healthcheck passa antes do serviço estar completamente pronto pra aceitar conexões de aplicação. O retry no código é a solução robusta.

## 3. Decisões de implementação

**Por que `net/http` e não Gin ou Fiber?**
O enunciado não exigia framework. O `net/http` padrão do Go é suficiente pra esse caso e deixa o código mais didático, fica evidente o que cada parte faz sem magia por baixo.

**Por que `valor_coletado` é TEXT no banco?**
Sensores discretos retornam `"0"` ou `"1"`. Sensores analógicos retornam `"28.3"` ou `"1013.25"`. Forçar um tipo numérico no banco significaria fazer conversão no worker, o que adiciona complexidade sem ganho real. TEXT aceita tudo e as consultas analíticas podem fazer o cast quando precisar.

**Por que limitar recursos no Docker Compose?**
Sem limites, cada máquina que rodar o projeto vai ter um ambiente diferente, quem tem 16GB de RAM vai ver resultados melhores que quem tem 8GB. Com `deploy.resources.limits` no compose, todo mundo parte da mesma linha de base, e os resultados do k6 ficam comparáveis.

## 4. Teste de carga

### Cenário

O script k6 simula uma frota de até 500 dispositivos embarcados diferentes (IDs gerados aleatoriamente) enviando telemetria de 6 tipos de sensor:

| Fase | Duração | VUs simultâneos |
|---|---|---|
| Aquecimento | 30s | 0 → 50 |
| Carga moderada | 1 min | 50 → 100 |
| Estresse | 1 min | 100 → 300 |
| Resfriamento | 30s | 300 → 0 |

Thresholds definidos:
- Taxa de erro HTTP < 1%
- p(95) de latência < 2000ms
- Taxa de checks > 99%

### Resultados

```
========================================
  RESULTADO DO TESTE DE CARGA - k6
========================================
  Total de requisições : 44.649
  Taxa média           : 247,78 req/s
  Taxa de erro         : 19,06%

  Latência (ms):
    média    : 0,97
    p(90)    : 19,23
    p(95)    : 45,37
    máximo   : 10.007,25
========================================
```

## 5. Análise dos resultados

### O que foi bem

O throughput foi surpreendente. **247 req/s** com Go puro contra os ~45 req/s que vi no projeto do colega em NestJS. Isso não é porque Go é magicamente melhor, é porque o caminho da requisição aqui é muito leve: valida JSON, gera UUID, serializa, publica na fila, responde. Sem banco, sem espera.

Os percentis de latência confirmam isso: p(90) em 19ms e p(95) em 45ms estão bem dentro do threshold de 2000ms. Ou seja, **95% das requisições foram respondidas em menos de 45ms,** mesmo com os containers limitados a 0,5 core de CPU.

### O que não foi bem

A taxa de erro de **19,06%** é o problema. Os timeouts aparecem todos concentrados em torno do segundo 155 do teste, exatamente quando chegou em 300 VUs simultâneos. O valor máximo de 10.007ms é exatamente o timeout configurado no k6 (10s), o que significa que nesses casos o servidor simplesmente parou de responder.

A causa mais provável é a **contenção no canal AMQP**. A biblioteca `amqp091-go` tem um `Channel` que não é thread-safe, ou seja, não foi projetado pra ser usado por várias goroutines ao mesmo tempo. O handler atual compartilha um único canal entre todas as requisições concorrentes. Quando chegam 300 requisições simultâneas, todas tentando publicar no mesmo canal, isso vira uma disputa que pode resultar em bloqueio ou erro.

## 6. Conclusão

O teste de carga mostrou que funcionamento correto e bom desempenho sob pressão são coisas diferentes. O sistema funciona. Sob pressão extrema, tem um gargalo claro e identificado. Isso já é um ponto de partida muito melhor do que não saber onde o problema está.
