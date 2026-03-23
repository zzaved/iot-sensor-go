-- Script de inicialização do banco de dados
-- Executado automaticamente pelo Docker quando o container sobe pela primeira vez

-- Tabela principal que armazena toda telemetria processada pelo worker
-- Projetada para suportar qualquer tipo de sensor (temperatura, umidade, vibração, etc.)
CREATE TABLE IF NOT EXISTS telemetria_sensores (
    id                    SERIAL PRIMARY KEY,
    job_id                UUID NOT NULL UNIQUE,           -- ID gerado pelo backend para rastrear o processamento
    id_dispositivo        INTEGER NOT NULL,               -- identifica qual dispositivo enviou a leitura
    timestamp_dispositivo TIMESTAMPTZ NOT NULL,           -- quando o sensor fez a leitura
    tipo_sensor           VARCHAR(100) NOT NULL,          -- ex: temperatura, umidade, vibração, luminosidade
    natureza_leitura      VARCHAR(20) NOT NULL            -- 'discreta' ou 'analogica'
                          CHECK (natureza_leitura IN ('discreta', 'analogica')),
    valor_coletado        TEXT NOT NULL,                  -- armazenamos como texto para flexibilidade (0/1 ou 24.7)
    hora_coleta           TIMESTAMPTZ NOT NULL,           -- quando o backend recebeu e enfileirou
    criado_em             TIMESTAMPTZ NOT NULL DEFAULT NOW()
);

-- Índices para consultas futuras por dispositivo e período
-- Importantes para análises analíticas quando o volume crescer
CREATE INDEX IF NOT EXISTS idx_telemetria_dispositivo
    ON telemetria_sensores (id_dispositivo);

CREATE INDEX IF NOT EXISTS idx_telemetria_tipo_sensor
    ON telemetria_sensores (tipo_sensor);

CREATE INDEX IF NOT EXISTS idx_telemetria_hora_coleta
    ON telemetria_sensores (hora_coleta DESC);
