package handler

import (
	"encoding/json"
	"iot-telemetria/internal/model"
	"iot-telemetria/internal/queue"
	"log"
	"net/http"
	"time"

	"github.com/google/uuid"
)

// TelemetriaHandler guarda a referência da fila para publicar as mensagens.
// Em Go é comum injetar dependências via struct em vez de variáveis globais.
type TelemetriaHandler struct {
	Fila *queue.Conexao
}

// NovoTelemetriaHandler cria o handler com a fila injetada
func NovoTelemetriaHandler(fila *queue.Conexao) *TelemetriaHandler {
	return &TelemetriaHandler{Fila: fila}
}

// ReceberTelemetria processa o POST /telemetria.
// O fluxo é simples de propósito: valida o JSON, gera um JobID,
// monta a mensagem e publica na fila — sem tocar no banco aqui.
// Isso mantém o endpoint rápido mesmo sob alta carga.
func (h *TelemetriaHandler) ReceberTelemetria(w http.ResponseWriter, r *http.Request) {
	// Só aceita POST
	if r.Method != http.MethodPost {
		escreverErro(w, "método não permitido", http.StatusMethodNotAllowed)
		return
	}

	// Decodifica o JSON do corpo da requisição
	var input model.TelemetriaInput
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		escreverErro(w, "payload inválido: "+err.Error(), http.StatusBadRequest)
		return
	}

	// Validações básicas — dispositivo e tipo são obrigatórios
	if input.IDDispositivo == 0 {
		escreverErro(w, "campo id_dispositivo é obrigatório", http.StatusBadRequest)
		return
	}
	if input.TipoSensor == "" {
		escreverErro(w, "campo tipo_sensor é obrigatório", http.StatusBadRequest)
		return
	}
	if input.NaturezaLeitura != model.NaturezaDiscreta && input.NaturezaLeitura != model.NaturezaAnalogica {
		escreverErro(w, "natureza_leitura deve ser 'discreta' ou 'analogica'", http.StatusBadRequest)
		return
	}

	// Se o dispositivo não enviou timestamp, usamos o momento atual
	if input.Timestamp.IsZero() {
		input.Timestamp = time.Now().UTC()
	}

	// Gera um ID único para rastrear esse job de processamento
	jobID := uuid.New().String()

	// Monta a mensagem que vai para a fila
	mensagem := model.MensagemFila{
		JobID:           jobID,
		IDDispositivo:   input.IDDispositivo,
		Timestamp:       input.Timestamp,
		TipoSensor:      input.TipoSensor,
		NaturezaLeitura: input.NaturezaLeitura,
		ValorColetado:   input.ValorColetado,
		HoraColeta:      time.Now().UTC(),
	}

	// Serializa para JSON antes de publicar
	payload, err := json.Marshal(mensagem)
	if err != nil {
		log.Printf("[handler] erro ao serializar mensagem: %v", err)
		escreverErro(w, "erro interno ao processar mensagem", http.StatusInternalServerError)
		return
	}

	// Publica na fila — se falhar, avisamos o cliente
	if err := h.Fila.Publicar(payload); err != nil {
		log.Printf("[handler] erro ao publicar na fila (job %s): %v", jobID, err)
		escreverErro(w, "erro ao enfileirar mensagem", http.StatusInternalServerError)
		return
	}

	log.Printf("[handler] telemetria enfileirada | job=%s dispositivo=%d sensor=%s", jobID, input.IDDispositivo, input.TipoSensor)

	// Retorna 202 Accepted — a mensagem foi aceita mas ainda não processada
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusAccepted)
	json.NewEncoder(w).Encode(model.RespostaRecebimento{
		Mensagem: "Telemetria do sensor recebida e enfileirada para processamento",
		JobID:    jobID,
	})
}

// HealthCheck é um endpoint simples pra o Docker/k6 verificar se o serviço está vivo
func HealthCheck(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{"status": "ok"})
}

// escreverErro padroniza as respostas de erro em JSON
func escreverErro(w http.ResponseWriter, mensagem string, codigo int) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(codigo)
	json.NewEncoder(w).Encode(map[string]string{"erro": mensagem})
}
