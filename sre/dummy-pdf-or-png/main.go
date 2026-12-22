package main

import (
	"log"
	"math/rand"
	"net/http"
)

func serveRandomFile(w http.ResponseWriter, r *http.Request) {
	log.Print("Handling request...")
	rnd := rand.Intn(10)
	if rnd < 5 {
		http.ServeFile(w, r, "./dummy.png")
		return
	}
	if rnd < 9 {
		http.ServeFile(w, r, "./dummy.pdf")
		return
	}
	http.ServeFile(w, r, "./corrupt-dummy.pdf")
}

func main() {
	http.HandleFunc("/", serveRandomFile)
	log.Print("Starting server...")
	err := http.ListenAndServe(":3000", nil)
	if err != nil {
		log.Fatal(err)
	}
}
