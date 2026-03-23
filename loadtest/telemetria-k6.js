import http from "k6/http";
import { check, sleep } from "k6";

// Configuração do cenário de carga
// Simula dispositivos embarcados enviando telemetria simultaneamente
export const options = {
  // Rampa de carga: começa devagar, sobe, mantém, cai
  stages: [
    { duration: "30s", target: 50 },   // aquecimento — sobe para 50 VUs
    { duration: "1m", target: 100 },   // carga moderada — 100 dispositivos simultâneos
    { duration: "1m", target: 300 },   // estresse — 300 dispositivos simultâneos
    { duration: "30s", target: 0 },    // resfriamento — volta ao zero
  ],

  // Critérios de aceitação — o teste "falha" se esses thresholds forem violados
  thresholds: {
    http_req_failed: ["rate<0.01"],           // menos de 1% de erros HTTP
    http_req_duration: ["p(95)<2000"],        // 95% das requisições abaixo de 2s
    checks: ["rate>0.99"],                    // mais de 99% dos checks devem passar
  },
};

// Tipos de sensor disponíveis no sistema
const TIPOS_SENSOR = [
  "temperatura",
  "umidade",
  "presenca",
  "vibracao",
  "luminosidade",
  "nivel_reservatorio",
];

// Simula a natureza da leitura — cada tipo tem uma distribuição realista
function escolherNatureza(tipoSensor) {
  // Presença é discreta (tem ou não tem), os outros são analógicos
  if (tipoSensor === "presenca") return "discreta";
  return "analogica";
}

// Gera um valor realista para cada tipo de sensor
function gerarValor(tipoSensor, natureza) {
  if (natureza === "discreta") {
    return Math.random() > 0.5 ? "1" : "0"; // presença/ausência
  }

  // Valores analógicos por tipo de sensor
  const faixas = {
    temperatura: [15, 85],
    umidade: [20, 95],
    vibracao: [0, 10],
    luminosidade: [0, 1000],
    nivel_reservatorio: [0, 100],
  };

  const faixa = faixas[tipoSensor] || [0, 100];
  const valor = Math.random() * (faixa[1] - faixa[0]) + faixa[0];
  return valor.toFixed(2);
}

// Gera um ID de dispositivo aleatório simulando uma frota de 500 dispositivos
function idDispositivo() {
  return Math.floor(Math.random() * 500) + 1;
}

// Função principal executada por cada VU (Virtual User) a cada iteração
export default function () {
  const tipoSensor = TIPOS_SENSOR[Math.floor(Math.random() * TIPOS_SENSOR.length)];
  const natureza = escolherNatureza(tipoSensor);
  const valor = gerarValor(tipoSensor, natureza);

  const payload = JSON.stringify({
    id_dispositivo: idDispositivo(),
    timestamp: new Date().toISOString(),
    tipo_sensor: tipoSensor,
    natureza_leitura: natureza,
    valor_coletado: valor,
  });

  const params = {
    headers: { "Content-Type": "application/json" },
    timeout: "10s",
  };

  const res = http.post("http://localhost:8080/telemetria", payload, params);

  // Verificações em cada resposta
  check(res, {
    "status 202 Accepted": (r) => r.status === 202,
    "retornou job_id": (r) => {
      try {
        const body = JSON.parse(r.body);
        return body.job_id && body.job_id.length > 0;
      } catch {
        return false;
      }
    },
    "resposta em menos de 2s": (r) => r.timings.duration < 2000,
  });

  // Pequena pausa entre requisições — simula o intervalo de coleta do sensor
  sleep(Math.random() * 0.5 + 0.1); // entre 100ms e 600ms
}

// Resumo customizado exibido ao final do teste
export function handleSummary(data) {
  return {
    "loadtest/resultado-k6.json": JSON.stringify(data, null, 2),
    stdout: resumoTexto(data),
  };
}

function resumoTexto(data) {
  const dur = data.metrics.http_req_duration;
  const reqs = data.metrics.http_reqs;
  const falhas = data.metrics.http_req_failed;

  return `
========================================
  RESULTADO DO TESTE DE CARGA - k6
========================================
  Total de requisições : ${reqs.values.count}
  Taxa média           : ${reqs.values.rate.toFixed(2)} req/s
  Taxa de erro         : ${(falhas.values.rate * 100).toFixed(2)}%

  Latência (ms):
    média    : ${dur.values.med.toFixed(2)}
    p(90)    : ${dur.values["p(90)"].toFixed(2)}
    p(95)    : ${dur.values["p(95)"].toFixed(2)}
    máximo   : ${dur.values.max.toFixed(2)}
========================================
`;
}
