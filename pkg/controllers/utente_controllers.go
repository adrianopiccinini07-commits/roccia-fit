package controllers

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type UtenteController struct {
	DB *gorm.DB
}

type UpdateUtenteReq struct {
	Nome      string `json:"Nome"`
	Cognome   string `json:"Cognome"`
	Email     string `json:"Email"`
	Telefono  string `json:"Telefono"`
	Categoria string `json:"Categoria"`
}

func puoAccedere(r *http.Request, targetID string) bool {
	authID, ruolo := middleware.GetAuthUser(r)
	return authID == targetID || ruolo == "COACH"
}

func (c *UtenteController) CreaUtente(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo i Coach possono creare utenti manualmente", http.StatusForbidden)
		return
	}

	var nuovoUtente models.Utente
	if err := json.NewDecoder(r.Body).Decode(&nuovoUtente); err != nil {
		http.Error(w, "Errore nella lettura dei dati", http.StatusBadRequest)
		return
	}

	nuovoUtente.ID = uuid.New().String()
	if nuovoUtente.CF == "" {
		nuovoUtente.CF = uuid.New().String()
	}

	if risultato := c.DB.Create(&nuovoUtente); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio nel database", http.StatusBadRequest)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovoUtente)
}

func (c *UtenteController) CreaUtentiMultipli(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var nuoviUtenti []models.Utente
	if err := json.NewDecoder(r.Body).Decode(&nuoviUtenti); err != nil {
		http.Error(w, "Errore nella lettura dei dati multipli", http.StatusBadRequest)
		return
	}

	for i := range nuoviUtenti {
		nuoviUtenti[i].ID = uuid.New().String()
		if nuoviUtenti[i].CF == "" {
			nuoviUtenti[i].CF = uuid.New().String()
		}
	}

	if risultato := c.DB.Create(&nuoviUtenti); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio multiplo", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuoviUtenti)
}

func (c *UtenteController) GetUtenti(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	var utenti []models.Utente

	query := c.DB
	// Se non sei un COACH, puoi vedere solo i profili COACH (es. per aprire la chat)
	if ruolo != "COACH" {
		query = query.Where("UPPER(ruolo) = ?", "COACH")
	}

	if err := query.Find(&utenti).Error; err != nil {
		http.Error(w, "Errore durante il recupero degli utenti", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(utenti)
}

func (c *UtenteController) GetUtenteByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !puoAccedere(r, id) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", id).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(utente)
}

func (c *UtenteController) UpdateUtente(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !puoAccedere(r, id) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", id).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	var req UpdateUtenteReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	// Whitelist: impedisce di modificare Ruolo, PuntiXP, Livello o Password da questo endpoint
	if req.Nome != "" {
		utente.Nome = req.Nome
	}
	if req.Cognome != "" {
		utente.Cognome = req.Cognome
	}
	if req.Email != "" {
		utente.Email = req.Email
	}
	if req.Telefono != "" {
		utente.Telefono = req.Telefono
	}
	if req.Categoria != "" {
		utente.Categoria = req.Categoria
	}

	if err := c.DB.Save(&utente).Error; err != nil {
		http.Error(w, "Errore durante l'aggiornamento", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(utente)
}

// DeleteUtente esegue la cancellazione definitiva GDPR (Art. 17) di tutti i dati dell'utente
func (c *UtenteController) DeleteUtente(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if !puoAccedere(r, id) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	err := c.DB.Transaction(func(tx *gorm.DB) error {
		tx.Unscoped().Where("atleta_id = ?", id).Delete(&models.CheckIn{})
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.PesoCorporeo{})
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.CheckFoto{})
		tx.Unscoped().Where("id_mittente = ? OR id_destinatario = ?", id, id).Delete(&models.Messaggio{})
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.Feedback{})

		// Pulizia Cardio e Sessioni
		tx.Exec("DELETE FROM sessione_cardios WHERE id_protocollo IN (SELECT id FROM protocollo_cardios WHERE id_atleta = ?)", id)
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.ProtocolloCardio{})

		// Pulizia Dieta e gerarchia pasti/alimenti
		tx.Exec("DELETE FROM alternativa_alimentos WHERE id_alimento_pasto IN (SELECT id FROM alimento_pastos WHERE id_pasto IN (SELECT id FROM pastos WHERE id_giorno_dieta IN (SELECT id FROM giorno_dietas WHERE id_dieta IN (SELECT id FROM dieta WHERE id_atleta = ?))))", id)
		tx.Exec("DELETE FROM alimento_pastos WHERE id_pasto IN (SELECT id FROM pastos WHERE id_giorno_dieta IN (SELECT id FROM giorno_dietas WHERE id_dieta IN (SELECT id FROM dieta WHERE id_atleta = ?)))", id)
		tx.Exec("DELETE FROM pastos WHERE id_giorno_dieta IN (SELECT id FROM giorno_dietas WHERE id_dieta IN (SELECT id FROM dieta WHERE id_atleta = ?))", id)
		tx.Exec("DELETE FROM giorno_dietas WHERE id_dieta IN (SELECT id FROM dieta WHERE id_atleta = ?)", id)
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.Dieta{})

		// Pulizia Allenamenti e Schede
		tx.Exec("DELETE FROM serie_eseguitas WHERE id_allenamento IN (SELECT id FROM allenamentos WHERE id_atleta = ?)", id)
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.Allenamento{})

		tx.Exec("DELETE FROM esercizio_schedas WHERE id_giorno IN (SELECT id FROM giorno_allenamentos WHERE id_scheda IN (SELECT id FROM scheda_allenamentos WHERE id_atleta = ?))", id)
		tx.Exec("DELETE FROM giorno_allenamentos WHERE id_scheda IN (SELECT id FROM scheda_allenamentos WHERE id_atleta = ?)", id)
		tx.Unscoped().Where("id_atleta = ?", id).Delete(&models.SchedaAllenamento{})

		return tx.Unscoped().Delete(&models.Utente{}, "id = ?", id).Error
	})

	if err != nil {
		http.Error(w, "Errore durante l'eliminazione dell'account", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Account e tutti i dati associati eliminati definitivamente"}`))
}

func (c *UtenteController) AggiungiXP(w http.ResponseWriter, r *http.Request) {
	_, ruolo := middleware.GetAuthUser(r)
	if ruolo != "COACH" {
		http.Error(w, "Accesso negato: solo il Coach può assegnare XP manualmente", http.StatusForbidden)
		return
	}

	idAtleta := chi.URLParam(r, "id")

	var input struct {
		XP int `json:"xp"`
	}
	if err := json.NewDecoder(r.Body).Decode(&input); err != nil {
		http.Error(w, "JSON non valido", http.StatusBadRequest)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", idAtleta).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	utente.PuntiXP += input.XP
	if utente.PuntiXP < 0 {
		utente.PuntiXP = 0
	}
	utente.Livello = (utente.PuntiXP / 100) + 1

	c.DB.Save(&utente)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(utente)
}

func (c *UtenteController) GestisciCheckIn(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "id")
	authID, _ := middleware.GetAuthUser(r)
	if authID != idAtleta {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var payload struct {
		TipoTask string `json:"tipo_task"`
		XPGained int    `json:"xp_gained"`
		Data     string `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "JSON non valido", http.StatusBadRequest)
		return
	}

	dataTask, err := time.Parse("2006-01-02", payload.Data)
	if err != nil {
		dataTask = time.Now().Truncate(24 * time.Hour)
	}

	var checkin models.CheckIn
	c.DB.Where("atleta_id = ? AND data = ?", idAtleta, dataTask).FirstOrCreate(&checkin, models.CheckIn{
		AtletaID: idAtleta,
		Data:     dataTask,
	})

	var nuovoStato bool
	switch payload.TipoTask {
	case "allenamento":
		checkin.AllenamentoCompletato = !checkin.AllenamentoCompletato
		nuovoStato = checkin.AllenamentoCompletato
	case "dieta":
		checkin.DietaCompletata = !checkin.DietaCompletata
		nuovoStato = checkin.DietaCompletata
	case "cardio":
		checkin.CardioCompletato = !checkin.CardioCompletato
		nuovoStato = checkin.CardioCompletato
	default:
		http.Error(w, "Tipo task non valido", http.StatusBadRequest)
		return
	}

	deltaXP := payload.XPGained
	if !nuovoStato {
		deltaXP = -payload.XPGained
	}

	checkin.XPGained += deltaXP
	if checkin.XPGained < 0 {
		checkin.XPGained = 0
	}
	c.DB.Save(&checkin)

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", idAtleta).Error; err == nil {
		utente.PuntiXP += deltaXP
		if utente.PuntiXP < 0 {
			utente.PuntiXP = 0
		}
		utente.Livello = (utente.PuntiXP / 100) + 1
		c.DB.Save(&utente)
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(utente)
}

func (c *UtenteController) GestisciAcqua(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "id")
	authID, _ := middleware.GetAuthUser(r)
	if authID != idAtleta {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var payload struct {
		Litri float64 `json:"litri"`
		Data  string  `json:"data"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "JSON non valido", http.StatusBadRequest)
		return
	}

	dataTask, err := time.Parse("2006-01-02", payload.Data)
	if err != nil {
		dataTask = time.Now().Truncate(24 * time.Hour)
	}

	var checkin models.CheckIn
	c.DB.Where("atleta_id = ? AND data = ?", idAtleta, dataTask).FirstOrCreate(&checkin, models.CheckIn{
		AtletaID: idAtleta,
		Data:     dataTask,
	})

	checkin.LitriAcqua = payload.Litri
	c.DB.Save(&checkin)

	w.WriteHeader(http.StatusOK)
}

func (c *UtenteController) GetStoricoAtleta(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "id")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var checkins []models.CheckIn
	c.DB.Where("atleta_id = ?", idAtleta).Order("data desc").Find(&checkins)

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(checkins)
}

type AtletaRank struct {
	ID    string `json:"id"`
	Nome  string `json:"nome"`
	Punti int    `json:"punti"`
	Rank  int    `json:"rank"`
}

func (c *UtenteController) GetClassifica(w http.ResponseWriter, r *http.Request) {
	var utenti []models.Utente

	if err := c.DB.Where("LOWER(ruolo) = ?", "atleta").Order("punti_xp DESC").Limit(50).Find(&utenti).Error; err != nil {
		http.Error(w, "Errore nel recupero della classifica", http.StatusInternalServerError)
		return
	}

	classifica := make([]AtletaRank, 0, len(utenti))
	for i, u := range utenti {
		classifica = append(classifica, AtletaRank{
			ID:    fmt.Sprintf("%v", u.ID),
			Nome:  u.Nome,
			Punti: u.PuntiXP,
			Rank:  i + 1,
		})
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(classifica)
}

func (c *UtenteController) SalvaPushToken(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "id")
	authID, _ := middleware.GetAuthUser(r)
	if authID != idAtleta {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var payload struct {
		PushToken string `json:"push_token"`
	}
	if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
		http.Error(w, "JSON non valido", http.StatusBadRequest)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", idAtleta).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	utente.PushToken = payload.PushToken
	c.DB.Save(&utente)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Push token salvato con successo"}`))
}
