package main

import (
	"datastar-grocery/internal/server"
	"fmt"
	"net/http"

	"github.com/lpernett/godotenv"
)

func main() {
	err := godotenv.Load()
	if err != nil {
		fmt.Println("Error loading .env file")
	} else {
		fmt.Println("Loaded .env file")
	}

	router := server.NewRouter()
	handler := router.HttpHandler()
	fmt.Println("Listening on :3000")
	http.ListenAndServe(":3000", handler)
}
