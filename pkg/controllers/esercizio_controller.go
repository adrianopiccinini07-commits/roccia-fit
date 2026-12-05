package controllers

import (
	"encoding/json"
	"net/http"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type EsercizioController struct {
	DB *gorm.DB
}

func (c *EsercizioController) CreaEsercizio(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può creare esercizi", http.StatusForbidden)
		return
	}

	var nuovoEsercizio models.Esercizio
	if err := json.NewDecoder(r.Body).Decode(&nuovoEsercizio); err != nil {
		http.Error(w, "Errore nella decodifica del JSON", http.StatusBadRequest)
		return
	}

	nuovoEsercizio.ID = uuid.New().String()
	if risultato := c.DB.Create(&nuovoEsercizio); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovoEsercizio)
}

func (c *EsercizioController) CreaEserciziMultipli(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può creare esercizi", http.StatusForbidden)
		return
	}

	var nuoviEsercizi []models.Esercizio
	if err := json.NewDecoder(r.Body).Decode(&nuoviEsercizi); err != nil {
		http.Error(w, "Errore nella decodifica del JSON", http.StatusBadRequest)
		return
	}

	for i := range nuoviEsercizi {
		nuoviEsercizi[i].ID = uuid.New().String()
	}

	if risultato := c.DB.Create(&nuoviEsercizi); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio nel database", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuoviEsercizi)
}

func (c *EsercizioController) GetEsercizi(w http.ResponseWriter, r *http.Request) {
	var esercizi []models.Esercizio

	if err := c.DB.Find(&esercizi).Error; err != nil {
		http.Error(w, "Errore durante il recupero degli esercizi", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(esercizi)
}

func (c *EsercizioController) GetEsercizioByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var esercizio models.Esercizio
	if err := c.DB.First(&esercizio, "id = ?", id).Error; err != nil {
		http.Error(w, "Esercizio non trovato", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(esercizio)
}

func (c *EsercizioController) UpdateEsercizio(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può modificare esercizi", http.StatusForbidden)
		return
	}

	id := chi.URLParam(r, "id")

	var esercizio models.Esercizio
	if err := c.DB.First(&esercizio, "id = ?", id).Error; err != nil {
		http.Error(w, "Esercizio non trovato", http.StatusNotFound)
		return
	}

	var datiAggiornati models.Esercizio
	if err := json.NewDecoder(r.Body).Decode(&datiAggiornati); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	datiAggiornati.ID = esercizio.ID
	c.DB.Model(&esercizio).Updates(datiAggiornati)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(esercizio)
}

func (c *EsercizioController) DeleteEsercizio(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può eliminare esercizi", http.StatusForbidden)
		return
	}

	id := chi.URLParam(r, "id")

	if err := c.DB.Delete(&models.Esercizio{}, "id = ?", id).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Esercizio eliminato con successo"}`))
}
