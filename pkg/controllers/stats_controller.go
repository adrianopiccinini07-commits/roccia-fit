package controllers

import (
	"encoding/json"
	"net/http"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"gorm.io/gorm"
)

type StatsController struct {
	DB *gorm.DB
}

func (c *StatsController) GetTonnellaggio(w http.ResponseWriter, r *http.Request) {
	idAllenamento := chi.URLParam(r, "idAllenamento")

	var allenamento models.Allenamento
	if err := c.DB.First(&allenamento, "id = ?", idAllenamento).Error; err != nil {
		http.Error(w, "Allenamento non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, allenamento.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var serie []models.SerieEseguita
	if err := c.DB.Where("id_allenamento = ?", idAllenamento).Find(&serie).Error; err != nil {
		http.Error(w, "Errore nel recupero delle serie", http.StatusInternalServerError)
		return
	}

	var tonnellaggioTot float32
	for _, s := range serie {
		tonnellaggioTot += float32(s.Peso) * float32(s.Reps)
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"allenamento_id":  idAllenamento,
		"tonnellaggio_kg": tonnellaggioTot,
	})
}

func (c *StatsController) GetProiezione1RM(w http.ResponseWriter, r *http.Request) {
	idSerie := chi.URLParam(r, "idSerie")

	var serie models.SerieEseguita
	if err := c.DB.First(&serie, "id = ?", idSerie).Error; err != nil {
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

	var proiezione float32
	if serie.Reps <= 1 || serie.Reps >= 37 {
		proiezione = float32(serie.Peso)
	} else {
		proiezione = float32(serie.Peso) / (1.0278 - (0.0278 * float32(serie.Reps)))
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"serie_id":       idSerie,
		"esercizio_id":   serie.IDEsercizioScheda,
		"proiezione_1rm": proiezione,
	})
}

func (c *StatsController) GetVolumeSettimanale(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	type RisultatoVolume struct {
		GruppoMuscolare string `json:"gruppo_muscolare"`
		TotaleSerie     int    `json:"totale_serie"`
	}

	var volumi []RisultatoVolume

	err := c.DB.Table("serie_eseguitas").
		Select("esercizios.gruppo_muscolare, count(serie_eseguitas.id) as totale_serie").
		Joins("JOIN allenamentos ON allenamentos.id = serie_eseguitas.id_allenamento").
		Joins("JOIN esercizio_schedas ON esercizio_schedas.id = serie_eseguitas.id_esercizio_scheda").
		Joins("JOIN esercizios ON esercizios.id = esercizio_schedas.id_esercizio").
		Where("allenamentos.id_atleta = ? AND allenamentos.data >= current_date - interval '7 days'", idAtleta).
		Group("esercizios.gruppo_muscolare").
		Scan(&volumi).Error

	if err != nil {
		http.Error(w, "Errore nel calcolo dei volumi", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]interface{}{
		"atleta_id":       idAtleta,
		"volumi_7_giorni": volumi,
	})
}
