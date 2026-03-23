package queue

import (
	"fmt"
	"log"
	"os"
	"time"

	amqp "github.com/rabbitmq/amqp091-go"
)

const NomeFila = "telemetria_sensores"

// Conexao encapsula o canal do RabbitMQ.
// Usamos uma struct pra deixar mais fácil mockar nos testes depois.
type Conexao struct {
	Canal *amqp.Channel
	conn  *amqp.Connection
}

// Conectar abre a conexão com o RabbitMQ e declara a fila.
// Igual ao banco, tenta várias vezes porque o broker pode demorar a subir.
func Conectar() (*Conexao, error) {
	url := fmt.Sprintf(
		"amqp://%s:%s@%s:%s/",
		getEnv("RABBITMQ_USER", "admin"),
		getEnv("RABBITMQ_PASSWORD", "admin"),
		getEnv("RABBITMQ_HOST", "localhost"),
		getEnv("RABBITMQ_PORT", "5672"),
	)

	var conn *amqp.Connection
	var err error

	for tentativa := 1; tentativa <= 10; tentativa++ {
		conn, err = amqp.Dial(url)
		if err != nil {
			log.Printf("[queue] RabbitMQ ainda não está pronto (tentativa %d/10): %v", tentativa, err)
			time.Sleep(3 * time.Second)
			continue
		}
		break
	}

	if err != nil {
		return nil, fmt.Errorf("não foi possível conectar ao RabbitMQ: %w", err)
	}

	canal, err := conn.Channel()
	if err != nil {
		return nil, fmt.Errorf("erro ao abrir canal: %w", err)
	}

	// Declara a fila como durável — as mensagens sobrevivem a restart do broker
	_, err = canal.QueueDeclare(
		NomeFila,
		true,  // durable
		false, // auto-delete
		false, // exclusive
		false, // no-wait
		nil,
	)
	if err != nil {
		return nil, fmt.Errorf("erro ao declarar fila: %w", err)
	}

	log.Printf("[queue] conectado ao RabbitMQ, fila '%s' pronta", NomeFila)
	return &Conexao{Canal: canal, conn: conn}, nil
}

// Publicar envia um payload JSON para a fila.
// Marcamos como persistente (DeliveryMode 2) para não perder mensagens
// se o broker reiniciar enquanto ainda há itens na fila.
func (c *Conexao) Publicar(payload []byte) error {
	return c.Canal.Publish(
		"",       // exchange padrão
		NomeFila, // routing key = nome da fila
		false,    // mandatory
		false,    // immediate
		amqp.Publishing{
			ContentType:  "application/json",
			DeliveryMode: amqp.Persistent, // sobrevive a restart do broker
			Body:         payload,
		},
	)
}

// Consumir retorna um canal de mensagens para o worker processar.
func (c *Conexao) Consumir() (<-chan amqp.Delivery, error) {
	return c.Canal.Consume(
		NomeFila,
		"",    // consumer tag gerado automaticamente
		false, // auto-ack desligado — confirmamos manualmente após persistir
		false, // exclusive
		false, // no-local
		false, // no-wait
		nil,
	)
}

// Fechar encerra a conexão com o broker
func (c *Conexao) Fechar() {
	if c.Canal != nil {
		c.Canal.Close()
	}
	if c.conn != nil {
		c.conn.Close()
	}
}

func getEnv(chave, padrao string) string {
	if v := os.Getenv(chave); v != "" {
		return v
	}
	return padrao
}
