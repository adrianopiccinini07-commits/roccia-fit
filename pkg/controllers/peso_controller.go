package controllers

import (
	"encoding/json"
	"net/http"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type PesoController struct {
	DB *gorm.DB
}

func (c *PesoController) AggiungiPeso(w http.ResponseWriter, r *http.Request) {
	var nuovaPesata models.PesoCorporeo

	if err := json.NewDecoder(r.Body).Decode(&nuovaPesata); err != nil {
		http.Error(w, "Errore nella lettura dei dati", http.StatusBadRequest)
		return
	}

	if !puoAccedere(r, nuovaPesata.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	nuovaPesata.ID = uuid.New().String()
	if nuovaPesata.Data.IsZero() {
		nuovaPesata.Data = time.Now()
	}

	if risultato := c.DB.Create(&nuovaPesata); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio dei dati", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovaPesata)
}

func (c *PesoController) GetStoricoPeso(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var storico []models.PesoCorporeo
	if err := c.DB.Where("id_atleta = ?", idAtleta).Order("data desc").Find(&storico).Error; err != nil {
		http.Error(w, "Errore durante il recupero dello storico", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(storico)
}

func (c *PesoController) DeletePeso(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var pesata models.PesoCorporeo
	if err := c.DB.First(&pesata, "id = ?", id).Error; err != nil {
		http.Error(w, "Pesata non trovata", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, pesata.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	if err := c.DB.Delete(&pesata).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Pesata eliminata con successo"}`))
}

func (c *PesoController) UpdatePeso(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var pesata models.PesoCorporeo
	if err := c.DB.First(&pesata, "id = ?", id).Error; err != nil {
		http.Error(w, "Pesata non trovata", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, pesata.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var datiAggiornati models.PesoCorporeo
	if err := json.NewDecoder(r.Body).Decode(&datiAggiornati); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	// Impediamo di cambiare il proprietario della pesata
	datiAggiornati.ID = pesata.ID
	datiAggiornati.IDAtleta = pesata.IDAtleta

	c.DB.Model(&pesata).Updates(datiAggiornati)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(pesata)
}

func (c *PesoController) GetUltimoPeso(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var ultimaPesata models.PesoCorporeo
	if err := c.DB.Where("id_atleta = ?", idAtleta).Order("data desc").First(&ultimaPesata).Error; err != nil {
		http.Error(w, "Nessuna pesata trovata", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(ultimaPesata)
}

func (c *PesoController) AggiungiPesiMultipli(w http.ResponseWriter, r *http.Request) {
	authID, ruolo := middleware.GetAuthUser(r)

	var nuovePesate []models.PesoCorporeo
	if err := json.NewDecoder(r.Body).Decode(&nuovePesate); err != nil {
		http.Error(w, "Errore nella decodifica del JSON", http.StatusBadRequest)
		return
	}

	for i := range nuovePesate {
		if ruolo != "COACH" && nuovePesate[i].IDAtleta != authID {
			http.Error(w, "Accesso negato su uno o più record", http.StatusForbidden)
			return
		}
		nuovePesate[i].ID = uuid.New().String()
		if nuovePesate[i].Data.IsZero() {
			nuovePesate[i].Data = time.Now()
		}
	}

	if risultato := c.DB.Create(&nuovePesate); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio dei dati multiplo", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovePesate)
}

func (c *PesoController) GetPesoByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var pesata models.PesoCorporeo
	if err := c.DB.First(&pesata, "id = ?", id).Error; err != nil {
		http.Error(w, "Peso non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, pesata.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(pesata)
}
