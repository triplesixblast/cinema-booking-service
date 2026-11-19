// проверка здоровья для docker compose: в distroless-образе нет ни curl, ни wget
package main

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"time"
)

// в compose бэкенд слушает порт по умолчанию, HTTP_ADDR там не задаётся
const readyURL = "http://127.0.0.1:8080/readyz"

func main() {
	if err := check(); err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck: %v\n", err)
		os.Exit(1)
	}
}

func check() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, readyURL, http.NoBody)
	if err != nil {
		return err
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz: %s", resp.Status)
	}
	return nil
}
