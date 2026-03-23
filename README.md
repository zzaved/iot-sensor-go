# Ponderada Semana 07 — Módulo 09

Sistema de recebimento de telemetria de sensores industriais desenvolvido em Go, com arquitetura desacoplada usando RabbitMQ como broker de mensagens e PostgreSQL para persistência.

## Contexto

Dispositivos embarcados distribuídos em ambientes industriais enviam leituras periódicas de sensores (temperatura, umidade, presença, vibração, luminosidade, nível de reservatório) para um backend central. O backend precisa lidar com alto volume de requisições simultâneas sem perder dados.

A solução separa o recebimento da requisição HTTP do processamento dos dados: o endpoint apenas enfileira a mensagem no RabbitMQ e devolve `202 Accepted` imediatamente. Um worker separado consome a fila e persiste no banco de dados de forma assíncrona.

## Arquitetura

```
Dispositivos IoT
      │
      │ POST /telemetria
      ▼
┌─────────────┐    publica     ┌─────────────┐    consome    ┌─────────────┐
│  Go API     │ ──────────────▶│  RabbitMQ   │ ─────────────▶│  Go Worker  │
│  (HTTP)     │                │  (fila)     │               │             │
└─────────────┘                └─────────────┘               └──────┬──────┘
                                                                     │ INSERT
                                                                     ▼
                                                              ┌─────────────┐
                                                              │ PostgreSQL  │
                                                              └─────────────┘
```

**Por que essa arquitetura?**
- O endpoint retorna imediatamente sem esperar o banco — latência baixa mesmo sob carga
- O worker processa no seu próprio ritmo — sem gargalo no path da requisição
- Se o banco estiver lento, as mensagens ficam na fila sem derrubar a API

## Tecnologias

- **Go 1.22** — backend e worker
- **net/http** — servidor HTTP sem framework externo
- **RabbitMQ 3.13** — broker de mensagens
- **PostgreSQL 16** — persistência
- **Docker + Docker Compose** — infraestrutura
- **k6** — teste de carga

## Estrutura do projeto

```
.
├── cmd/
│   ├── api/main.go        # entrypoint do servidor HTTP
│   └── worker/main.go     # entrypoint do consumidor da fila
├── internal/
│   ├── handler/           # lógica do endpoint HTTP
│   ├── model/             # structs de telemetria
│   ├── queue/             # conexão e operações com RabbitMQ
│   └── database/          # conexão com PostgreSQL
├── db/
│   └── init.sql           # schema do banco (roda na primeira subida)
├── loadtest/
│   └── telemetria-k6.js   # script de teste de carga
├── Dockerfile.api
├── Dockerfile.worker
└── docker-compose.yml
```

## Como executar

**Requisitos:** Docker e Docker Compose instalados.

```bash
# Sobe todos os serviços (postgres, rabbitmq, api, worker)
docker compose up --build

# Para rodar em background
docker compose up --build -d

# Ver os logs
docker compose logs -f api
docker compose logs -f worker
```

Os serviços ficam disponíveis em:

| Serviço | Endereço |
|---|---|
| API HTTP | http://localhost:8080 |
| Health check | http://localhost:8080/health |
| RabbitMQ (painel) | http://localhost:15672 |
| PostgreSQL | localhost:5432 |

**Credenciais RabbitMQ:** `admin / admin`
**Credenciais PostgreSQL:** `postgres / postgres`, banco `telemetria_db`

## Endpoint

### POST /telemetria

Recebe uma leitura de sensor e enfileira para processamento assíncrono.

**Payload:**

```json
{
  "id_dispositivo": 42,
  "timestamp": "2025-03-22T10:30:00Z",
  "tipo_sensor": "temperatura",
  "natureza_leitura": "analogica",
  "valor_coletado": "24.7"
}
```

Campos de `natureza_leitura`: `"discreta"` (ligado/desligado, presença/ausência) ou `"analogica"` (valores contínuos).

**Resposta (202 Accepted):**

```json
{
  "mensagem": "Telemetria do sensor recebida e enfileirada para processamento",
  "job_id": "550e8400-e29b-41d4-a716-446655440000"
}
```

**Teste rápido com curl:**

```bash
curl -X POST http://localhost:8080/telemetria \
  -H "Content-Type: application/json" \
  -d '{
    "id_dispositivo": 1,
    "tipo_sensor": "temperatura",
    "natureza_leitura": "analogica",
    "valor_coletado": "28.3"
  }'
```

## Teste de carga com k6

**Instalar k6:** https://k6.io/docs/get-started/installation/

```bash
# Rodar o teste
k6 run loadtest/telemetria-k6.js

# Exportar resultado em JSON
k6 run loadtest/telemetria-k6.js --summary-export=loadtest/resultado-k6.json
```

O cenário simula uma frota de até 300 dispositivos simultâneos enviando telemetria:

| Fase | Duração | VUs |
|---|---|---|
| Aquecimento | 30s | 0 → 50 |
| Carga moderada | 1m | 50 → 100 |
| Estresse | 1m | 100 → 300 |
| Resfriamento | 30s | 300 → 0 |

**Thresholds definidos:**
- Taxa de erro HTTP < 1%
- p(95) de latência < 2000ms
- Taxa de checks > 99%

## Modelo de dados

```sql
CREATE TABLE telemetria_sensores (
    id                    SERIAL PRIMARY KEY,
    job_id                UUID NOT NULL UNIQUE,
    id_dispositivo        INTEGER NOT NULL,
    timestamp_dispositivo TIMESTAMPTZ NOT NULL,
    tipo_sensor           VARCHAR(100) NOT NULL,
    natureza_leitura      VARCHAR(20) NOT NULL CHECK (natureza_leitura IN ('discreta', 'analogica')),
    valor_coletado        TEXT NOT NULL,
    hora_coleta           TIMESTAMPTZ NOT NULL,
    criado_em             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);
```

`valor_coletado` é armazenado como `TEXT` para suportar tanto leituras discretas (`"0"`, `"1"`) quanto analógicas (`"24.7"`, `"1013.25"`) sem forçar conversão de tipo no backend.
