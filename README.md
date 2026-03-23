# Ponderada S07 — Sistema de Telemetria Industrial em Go

Essa ponderada foi sobre construir um backend que recebe dados de sensores industriais e processa tudo de forma assíncrona. O enunciado pedia Go, RabbitMQ, PostgreSQL e Docker.

> Para entender os resultados do teste de carga, a análise completa e as métricas coletadas, acesse o [relatório final](./relatorio-final.md).

---

## O que o sistema faz

Dispositivos embarcados (sensores de temperatura, umidade, vibração, etc.) enviam leituras para um endpoint HTTP. O backend **não processa nada na hora,** ele só recebe, coloca na fila e responde `202 Accepted`. Um worker separado consome essa fila e salva no banco.

A lógica central é simples quando você para pra pensar assim:

```
dispositivo → API (ingere) → RabbitMQ (segura) → Worker (processa) → PostgreSQL (persiste)
```

Parece óbvio escrito assim, mas entender **por que** separar em etapas, e não só fazer o INSERT direto no endpoint, foi o ponto principal de aprendizado da atividade.

## Como subir o projeto

**Pré-requisito:** Docker instalado.

```bash
# Clona e entra na pasta
git clone <seu-repo>
cd iot-sensor-go

# Sobe tudo
docker compose up --build
```

Quando aparecer isso nos logs, está pronto:

```
telemetria_api    | [api] servidor ouvindo na porta 8080
telemetria_worker | [worker] aguardando mensagens na fila...
```

### Serviços disponíveis

| Serviço | Endereço |
|---|---|
| API HTTP | http://localhost:8080 |
| Health check | http://localhost:8080/health |
| RabbitMQ (painel) | http://localhost:15672 |
| PostgreSQL | http://localhost:5432 |

**Credenciais RabbitMQ:** `admin / admin`
**Credenciais PostgreSQL:** `postgres / postgres`, banco `telemetria_db`

> **Nota:** se a porta `5672` já estiver em uso por outro container, o Docker vai reclamar. Rode `docker stop $(docker ps -q)` antes de subir.

---

## Testando manualmente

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

Resposta esperada:

```json
{
  "mensagem": "Telemetria do sensor recebida e enfileirada para processamento",
  "job_id": "2a6abc6e-e581-4992-9bfd-5fc58d501557"
}
```

Nos logs do Docker você vai ver o `[handler]` publicando e, milissegundos depois, o `[worker]` consumindo e salvando. É satisfatório ver isso acontecendo em tempo real.

---

## Rodando o teste de carga

```bash
# Instalar o k6 (Mac)
brew install k6

# Rodar o cenário
k6 run loadtest/telemetria-k6.js
```

O script sobe até 300 dispositivos virtuais simultâneos em rampa. Dura ~3 minutos. Os resultados e a análise estão no [relatório final](./relatorio-final.md).

---

## Estrutura do projeto

```
.
├── cmd/
│   ├── api/main.go          # servidor HTTP
│   └── worker/main.go       # consumidor da fila
├── internal/
│   ├── handler/             # lógica do POST /telemetria
│   ├── model/               # structs compartilhadas
│   ├── queue/               # conexão com RabbitMQ
│   └── database/            # conexão com PostgreSQL
├── db/
│   └── init.sql             # cria a tabela na primeira subida
├── loadtest/
│   └── telemetria-k6.js     # teste de carga
├── Dockerfile.api
├── Dockerfile.worker
├── docker-compose.yml
└── README.md
```

---

## O processo de construção

Essa atividade foi feita com auxílio do Claude para compreender alguns conceitos que, sem uma explicação prática, seriam difíceis de assimilar só lendo documentação.

Os principais pontos que ficaram mais claros durante o processo:

**Desacoplamento via fila** — entender por que não fazer o INSERT direto no endpoint foi o maior desbloqueio. A resposta é: se o banco travar, o endpoint não trava junto. A fila absorve o pico e o worker processa no ritmo dele.

**Goroutines no worker** — o worker Go processa cada mensagem em uma goroutine separada, o que permite consumir várias mensagens em paralelo sem bloquear o loop principal. Isso é bem diferente de como callbacks funcionam em JavaScript.

**Ack manual no RabbitMQ** — a mensagem só sai da fila depois que o worker confirma o processamento. Se o INSERT falhar, a mensagem volta pra fila automaticamente. Esse mecanismo foi um dos mais importantes de entender.

**Build em dois estágios no Docker** — o Dockerfile compila o binário Go em uma imagem grande (com o compilador) e copia só o executável para uma imagem Alpine mínima. A imagem final fica com ~10MB em vez de ~300MB.

Para os detalhes completos sobre resultado dos testes e análise de desempenho, acesse o [relatório final](./relatorio-final.md).
