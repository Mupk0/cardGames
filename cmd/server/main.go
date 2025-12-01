package main

import (
	"log"
	"net/http"
	"time"

	"github.com/example/cardgame-backend/internal/db"
	"github.com/example/cardgame-backend/internal/util"
	"github.com/example/cardgame-backend/internal/ws"
)

func main() {
	cfg := util.LoadConfig()
	db.InitDB(cfg.DatabaseURL)

	mux := http.NewServeMux()
	mux.HandleFunc("/ws", ws.WsHandler)
	mux.HandleFunc("/new_game", ws.NewGameHandler)

	srv := &http.Server{
		Addr:         cfg.HTTPAddr,
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	log.Printf("Server listening on %s", cfg.HTTPAddr)
	if err := srv.ListenAndServe(); err != nil {
		log.Fatal(err)
	}
}
