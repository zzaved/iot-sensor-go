package model

import "time"

// TipoNatureza representa se a leitura é discreta ou analógica
type TipoNatureza string

const (
	NaturezaDiscreta  TipoNatureza = "discreta"
	NaturezaAnalogica TipoNatureza = "analogica"
)

// TelemetriaInput é o payload que chega via HTTP
// Aqui mapeamos exatamente o que o dispositivo embarcado envia
type TelemetriaInput struct {
	IDDispositivo  int          `json:"id_dispositivo"`
	Timestamp      time.Time    `json:"timestamp"`
	TipoSensor     string       `json:"tipo_sensor"`
	NaturezaLeitura TipoNatureza `json:"natureza_leitura"`
	ValorColetado  string       `json:"valor_coletado"`
}

// MensagemFila é o que publicamos no RabbitMQ
// Inclui o JobID gerado pelo backend para rastrear o processamento
type MensagemFila struct {
	JobID          string       `json:"job_id"`
	IDDispositivo  int          `json:"id_dispositivo"`
	Timestamp      time.Time    `json:"timestamp"`
	TipoSensor     string       `json:"tipo_sensor"`
	NaturezaLeitura TipoNatureza `json:"natureza_leitura"`
	ValorColetado  string       `json:"valor_coletado"`
	HoraColeta     time.Time    `json:"hora_coleta"`
}

// RespostaRecebimento é o JSON devolvido ao dispositivo
type RespostaRecebimento struct {
	Mensagem string `json:"mensagem"`
	JobID    string `json:"job_id"`
}
