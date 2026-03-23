package main

import (
	"iot-telemetria/internal/handler"
	"iot-telemetria/internal/queue"
	"log"
	"net/http"
	"os"
)

func main() {
	log.Println("[api] iniciando servidor de telemetria...")

	// Conecta ao RabbitMQ — sem isso não tem como receber dados
	fila, err := queue.Conectar()
	if err != nil {
		log.Fatalf("[api] não foi possível conectar ao broker: %v", err)
	}
	defer fila.Fechar()

	// Cria o handler injetando a conexão da fila
	telemetriaHandler := handler.NovoTelemetriaHandler(fila)

	// Registra as rotas usando o roteador padrão do Go
	// Mantemos simples: duas rotas, sem framework
	mux := http.NewServeMux()
	mux.HandleFunc("/telemetria", telemetriaHandler.ReceberTelemetria)
	mux.HandleFunc("/health", handler.HealthCheck)

	porta := getEnv("API_PORT", "8080")
	log.Printf("[api] servidor ouvindo na porta %s", porta)

	// ListenAndServe trava aqui e fica atendendo requisições
	if err := http.ListenAndServe(":"+porta, mux); err != nil {
		log.Fatalf("[api] erro fatal no servidor: %v", err)
	}
}

func getEnv(chave, padrao string) string {
	if v := os.Getenv(chave); v != "" {
		return v
	}
	return padrao
}
