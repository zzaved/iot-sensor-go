package database

import (
	"database/sql"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/lib/pq" // driver do postgres
)

// Conectar abre a conexão com o PostgreSQL usando as variáveis de ambiente.
// Tenta até 10 vezes com 2s de espera entre tentativas — necessário porque
// o Docker Compose sobe os containers em paralelo e o banco pode não estar
// pronto imediatamente.
func Conectar() (*sql.DB, error) {
	dsn := fmt.Sprintf(
		"host=%s port=%s user=%s password=%s dbname=%s sslmode=disable",
		getEnv("DB_HOST", "localhost"),
		getEnv("DB_PORT", "5432"),
		getEnv("DB_USER", "postgres"),
		getEnv("DB_PASSWORD", "postgres"),
		getEnv("DB_NAME", "telemetria_db"),
	)

	var db *sql.DB
	var err error

	for tentativa := 1; tentativa <= 10; tentativa++ {
		db, err = sql.Open("postgres", dsn)
		if err != nil {
			log.Printf("[db] erro ao abrir conexão (tentativa %d/10): %v", tentativa, err)
			time.Sleep(2 * time.Second)
			continue
		}

		// Ping para garantir que o banco está de fato respondendo
		if err = db.Ping(); err != nil {
			log.Printf("[db] banco ainda não respondendo (tentativa %d/10): %v", tentativa, err)
			time.Sleep(2 * time.Second)
			continue
		}

		log.Println("[db] conexão com PostgreSQL estabelecida")
		return db, nil
	}

	return nil, fmt.Errorf("não foi possível conectar ao banco após 10 tentativas: %w", err)
}

// getEnv retorna o valor de uma variável de ambiente ou um padrão
func getEnv(chave, padrao string) string {
	if v := os.Getenv(chave); v != "" {
		return v
	}
	return padrao
}
