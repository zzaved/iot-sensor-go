package main

import (
	"database/sql"
	"encoding/json"
	"iot-telemetria/internal/database"
	"iot-telemetria/internal/model"
	"iot-telemetria/internal/queue"
	"log"
)

func main() {
	log.Println("[worker] iniciando consumidor de telemetria...")

	// Conecta ao banco de dados
	db, err := database.Conectar()
	if err != nil {
		log.Fatalf("[worker] falha ao conectar no banco: %v", err)
	}
	defer db.Close()

	// Conecta ao RabbitMQ
	fila, err := queue.Conectar()
	if err != nil {
		log.Fatalf("[worker] falha ao conectar na fila: %v", err)
	}
	defer fila.Fechar()

	// Começa a ouvir mensagens da fila
	mensagens, err := fila.Consumir()
	if err != nil {
		log.Fatalf("[worker] erro ao registrar consumidor: %v", err)
	}

	log.Println("[worker] aguardando mensagens na fila... (ctrl+c para parar)")

	// Esse canal vazio faz o worker rodar para sempre (até ctrl+c ou kill)
	// É uma forma idiomática em Go de manter uma goroutine de background viva
	parar := make(chan struct{})

	// Processa cada mensagem que chega na fila em uma goroutine separada.
	// Isso permite que o worker lide com múltiplas mensagens ao mesmo tempo.
	go func() {
		for msg := range mensagens {
			// Executamos o processamento em goroutine pra não bloquear o loop
			go processarMensagem(db, msg.Body, func(err error) {
				if err != nil {
					// Nack: devolve a mensagem à fila para tentar de novo
					log.Printf("[worker] erro no processamento, devolvendo à fila: %v", err)
					msg.Nack(false, true)
				} else {
					// Ack: confirma que processamos com sucesso
					msg.Ack(false)
				}
			})
		}
	}()

	// Bloqueia aqui até receber sinal de parada
	<-parar
}

// processarMensagem deserializa a mensagem e persiste no banco.
// Recebe um callback para confirmar ou rejeitar na fila após o resultado.
func processarMensagem(db *sql.DB, corpo []byte, callback func(error)) {
	var msg model.MensagemFila
	if err := json.Unmarshal(corpo, &msg); err != nil {
		log.Printf("[worker] payload inválido, descartando mensagem: %v", err)
		// Nack sem requeue para não ficar em loop infinito com mensagem corrompida
		callback(nil) // Ack mesmo com erro de parse — a mensagem é inválida mesmo
		return
	}

	log.Printf("[worker] processando | job=%s dispositivo=%d sensor=%s", msg.JobID, msg.IDDispositivo, msg.TipoSensor)

	// Persiste no banco de dados
	if err := salvarTelemetria(db, msg); err != nil {
		log.Printf("[worker] erro ao salvar telemetria (job %s): %v", msg.JobID, err)
		callback(err) // Nack com requeue
		return
	}

	log.Printf("[worker] telemetria salva com sucesso | job=%s", msg.JobID)
	callback(nil) // Ack
}

// salvarTelemetria executa o INSERT no PostgreSQL
func salvarTelemetria(db *sql.DB, msg model.MensagemFila) error {
	query := `
		INSERT INTO telemetria_sensores (
			job_id,
			id_dispositivo,
			timestamp_dispositivo,
			tipo_sensor,
			natureza_leitura,
			valor_coletado,
			hora_coleta,
			criado_em
		) VALUES ($1, $2, $3, $4, $5, $6, $7, NOW())
	`

	_, err := db.Exec(
		query,
		msg.JobID,
		msg.IDDispositivo,
		msg.Timestamp,
		msg.TipoSensor,
		string(msg.NaturezaLeitura),
		msg.ValorColetado,
		msg.HoraColeta,
	)
	return err
}
