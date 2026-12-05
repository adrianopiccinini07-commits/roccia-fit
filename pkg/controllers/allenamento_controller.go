package controllers

import (
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type AllenamentoController struct {
	DB *gorm.DB
}

func (c *AllenamentoController) GetAllenamentiAtleta(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	pageStr := r.URL.Query().Get("page")
	limitStr := r.URL.Query().Get("limit")

	page := 1
	limit := 10

	if p, err := strconv.Atoi(pageStr); err == nil && p > 0 {
		page = p
	}
	if l, err := strconv.Atoi(limitStr); err == nil && l > 0 {
		limit = l
	}

	offset := (page - 1) * limit

	var allenamenti []models.Allenamento
	var totaleRecord int64

	c.DB.Model(&models.Allenamento{}).Where("id_atleta = ?", idAtleta).Count(&totaleRecord)

	risultato := c.DB.Preload("SerieEseguite").
		Where("id_atleta = ?", idAtleta).
		Order("data desc").
		Limit(limit).
		Offset(offset).
		Find(&allenamenti)

	if risultato.Error != nil {
		http.Error(w, "Errore durante il recupero degli allenamenti", http.StatusInternalServerError)
		return
	}

	risposta := map[string]interface{}{
		"dati":          allenamenti,
		"pagina":        page,
		"limite":        limit,
		"totale":        totaleRecord,
		"totale_pagine": (int(totaleRecord) + limit - 1) / limit,
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(risposta)
}

func (c *AllenamentoController) IniziaAllenamento(w http.ResponseWriter, r *http.Request) {
	var nuovoAllenamento models.Allenamento
	if err := json.NewDecoder(r.Body).Decode(&nuovoAllenamento); err != nil {
		http.Error(w, "Errore nella decodifica", http.StatusBadRequest)
		return
	}

	if !puoAccedere(r, nuovoAllenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	nuovoAllenamento.ID = uuid.New().String()
	if nuovoAllenamento.Data.IsZero() {
		nuovoAllenamento.Data = time.Now()
	}

	if risultato := c.DB.Create(&nuovoAllenamento); risultato.Error != nil {
		http.Error(w, "Errore durante la creazione dell'allenamento", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovoAllenamento)
}

func (c *AllenamentoController) AggiungiSerie(w http.ResponseWriter, r *http.Request) {
	var nuovaSerie models.SerieEseguita
	if err := json.NewDecoder(r.Body).Decode(&nuovaSerie); err != nil {
		http.Error(w, "Errore nella decodifica", http.StatusBadRequest)
		return
	}

	var allenamento models.Allenamento
	if err := c.DB.First(&allenamento, "id = ?", nuovaSerie.IDAllenamento).Error; err != nil {
		http.Error(w, "Allenamento non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	nuovaSerie.ID = uuid.New().String()

	if risultato := c.DB.Create(&nuovaSerie); risultato.Error != nil {
		http.Error(w, "Errore nel salvataggio della serie", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovaSerie)
}

func (c *AllenamentoController) GetAllenamentoById(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var allenamento models.Allenamento
	if err := c.DB.Preload("SerieEseguite").First(&allenamento, "id = ?", id).Error; err != nil {
		http.Error(w, "Allenamento non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(allenamento)
}

func (c *AllenamentoController) DeleteAllenamento(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var allenamento models.Allenamento
	if err := c.DB.First(&allenamento, "id = ?", id).Error; err != nil {
		http.Error(w, "Allenamento non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	if err := c.DB.Select(clause.Associations).Delete(&allenamento).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Allenamento eliminato con successo"}`))
}

func (c *AllenamentoController) UpdateSerie(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var serie models.SerieEseguita
	if err := c.DB.First(&serie, "id = ?", id).Error; err != nil {
		http.Error(w, "Serie non trovata", http.StatusNotFound)
		return
	}

	var allenamento models.Allenamento
	if err := c.DB.First(&allenamento, "id = ?", serie.IDAllenamento).Error; err != nil {
		http.Error(w, "Allenamento associato non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var datiAggiornati models.SerieEseguita
	if err := json.NewDecoder(r.Body).Decode(&datiAggiornati); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	datiAggiornati.ID = serie.ID
	datiAggiornati.IDAllenamento = serie.IDAllenamento

	c.DB.Model(&serie).Updates(datiAggiornati)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(serie)
}

func (c *AllenamentoController) DeleteSerie(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var serie models.SerieEseguita
	if err := c.DB.First(&serie, "id = ?", id).Error; err != nil {
		http.Error(w, "Serie non trovata", http.StatusNotFound)
		return
	}

	var allenamento models.Allenamento
	if err := c.DB.First(&allenamento, "id = ?", serie.IDAllenamento).Error; err != nil {
		http.Error(w, "Allenamento associato non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	if err := c.DB.Delete(&serie).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione della serie", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Serie eliminata con successo"}`))
}
