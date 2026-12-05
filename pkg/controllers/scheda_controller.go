package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type SchedaController struct {
	DB *gorm.DB
}

func (c *SchedaController) CreaScheda(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può creare schede", http.StatusForbidden)
		return
	}

	var nuovaScheda models.SchedaAllenamento

	if err := json.NewDecoder(r.Body).Decode(&nuovaScheda); err != nil {
		fmt.Println("❌ ERRORE DECODIFICA JSON:", err.Error())
		http.Error(w, "Errore nella lettura dei dati: "+err.Error(), http.StatusBadRequest)
		return
	}

	nuovaScheda.ID = uuid.New().String()

	for i := range nuovaScheda.Giorni {
		nuovaScheda.Giorni[i].ID = uuid.New().String()
		nuovaScheda.Giorni[i].IDScheda = nuovaScheda.ID

		for j := range nuovaScheda.Giorni[i].Esercizi {
			if nuovaScheda.Giorni[i].Esercizi[j].IDEsercizio == "" {
				http.Error(w, "Errore: Nel giorno '"+nuovaScheda.Giorni[i].Giorno+"' c'è un esercizio senza ID.", http.StatusBadRequest)
				return
			}

			nuovaScheda.Giorni[i].Esercizi[j].ID = uuid.New().String()
			nuovaScheda.Giorni[i].Esercizi[j].IDGiorno = nuovaScheda.Giorni[i].ID

			idCercato := nuovaScheda.Giorni[i].Esercizi[j].IDEsercizio

			var count int64
			c.DB.Model(&models.Esercizio{}).Where("id = ?", idCercato).Count(&count)
			if count == 0 {
				http.Error(w, "Errore: L'esercizio con ID "+idCercato+" non esiste nella tabella esercizi del DB!", http.StatusBadRequest)
				return
			}
		}
	}

	if risultato := c.DB.Create(&nuovaScheda); risultato.Error != nil {
		http.Error(w, "Errore DB: "+risultato.Error.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovaScheda)
}

func (c *SchedaController) GetSchedeAtleta(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var schede []models.SchedaAllenamento
	risultato := c.DB.Preload("Giorni.Esercizi.Esercizio").
		Where("id_atleta = ?", idAtleta).
		Order("data_inizio desc").
		Find(&schede)

	if risultato.Error != nil {
		http.Error(w, "Errore durante il recupero delle schede", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(schede)
}

func (c *SchedaController) GetSchedaByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var scheda models.SchedaAllenamento
	if err := c.DB.Preload("Giorni.Esercizi.Esercizio").First(&scheda, "id = ?", id).Error; err != nil {
		http.Error(w, "Scheda non trovata", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, scheda.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(scheda)
}

func (c *SchedaController) UpdateScheda(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può modificare schede", http.StatusForbidden)
		return
	}

	id := chi.URLParam(r, "id")

	var scheda models.SchedaAllenamento
	if err := c.DB.First(&scheda, "id = ?", id).Error; err != nil {
		http.Error(w, "Scheda non trovata", http.StatusNotFound)
		return
	}

	var datiAggiornati models.SchedaAllenamento
	if err := json.NewDecoder(r.Body).Decode(&datiAggiornati); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	datiAggiornati.ID = scheda.ID
	c.DB.Model(&scheda).Updates(datiAggiornati)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(scheda)
}

func (c *SchedaController) DeleteScheda(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può eliminare schede", http.StatusForbidden)
		return
	}

	id := chi.URLParam(r, "id")

	var scheda models.SchedaAllenamento
	if err := c.DB.First(&scheda, "id = ?", id).Error; err != nil {
		http.Error(w, "Scheda non trovata", http.StatusNotFound)
		return
	}

	if err := c.DB.Select(clause.Associations).Delete(&scheda).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Scheda e relativi giorni eliminati con successo"}`))
}
