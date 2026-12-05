package controllers

import (
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

type AuthController struct {
	DB *gorm.DB
}

type Credenziali struct {
	Email    string `json:"email"`
	Password string `json:"password"`
}

type RegistrazioneReq struct {
	Nome            string `json:"nome"`
	Cognome         string `json:"cognome"`
	Email           string `json:"email"`
	Password        string `json:"password"`
	AccettaPrivacy  bool   `json:"accetta_privacy"`
	AccettaSalute   bool   `json:"accetta_salute"`
	Maggiorenne     bool   `json:"maggiorenne"`
	VersioneTermini string `json:"versione_termini"`
}

type CambioPswReq struct {
	VecchiaPsw string `json:"vecchia_psw"`
	NuovaPsw   string `json:"nuova_psw"`
}

type Claims struct {
	UtenteID string `json:"utente_id"`
	Ruolo    string `json:"ruolo"`
	jwt.RegisteredClaims
}

func (c *AuthController) RegistrazioneSicura(w http.ResponseWriter, r *http.Request) {
	var req RegistrazioneReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Errore nella decodifica", http.StatusBadRequest)
		return
	}

	req.Email = strings.TrimSpace(strings.ToLower(req.Email))
	req.Nome = strings.TrimSpace(req.Nome)

	if req.Nome == "" || req.Email == "" || len(req.Password) < 8 {
		http.Error(w, "Nome, email e password (minimo 8 caratteri) sono obbligatori", http.StatusBadRequest)
		return
	}

	if !req.AccettaPrivacy || !req.AccettaSalute || !req.Maggiorenne {
		http.Error(w, "Devi confermare di essere maggiorenne e accettare Privacy e trattamento dati salute", http.StatusBadRequest)
		return
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(req.Password), 10)
	if err != nil {
		http.Error(w, "Errore nella crittografia della password", http.StatusInternalServerError)
		return
	}

	now := time.Now()
	versione := req.VersioneTermini
	if versione == "" {
		versione = "1.0"
	}

	nuovoUtente := models.Utente{
		ID:                uuid.New().String(),
		Nome:              req.Nome,
		Cognome:           strings.TrimSpace(req.Cognome),
		CF:                uuid.New().String(),
		Email:             req.Email,
		Psw:               string(hash),
		Ruolo:             "ATLETA", // Mai fidarsi del ruolo inviato dal client
		PuntiXP:           0,
		Livello:           1,
		ConsensoPrivacyAt: &now,
		ConsensoSaluteAt:  &now,
		VersioneTermini:   versione,
		Maggiorenne:       true,
	}

	if risultato := c.DB.Create(&nuovoUtente); risultato.Error != nil {
		http.Error(w, "Email già registrata o errore durante la creazione", http.StatusConflict)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovoUtente)
}

func (c *AuthController) Login(w http.ResponseWriter, r *http.Request) {
	var creds Credenziali
	if err := json.NewDecoder(r.Body).Decode(&creds); err != nil {
		http.Error(w, "Richiesta non valida", http.StatusBadRequest)
		return
	}

	creds.Email = strings.TrimSpace(strings.ToLower(creds.Email))
	if creds.Email == "" || creds.Password == "" {
		http.Error(w, "Email e password sono obbligatori", http.StatusBadRequest)
		return
	}

	var utente models.Utente
	if err := c.DB.Where("LOWER(email) = ?", creds.Email).First(&utente).Error; err != nil {
		http.Error(w, "Credenziali errate", http.StatusUnauthorized)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(utente.Psw), []byte(creds.Password)); err != nil {
		http.Error(w, "Credenziali errate", http.StatusUnauthorized)
		return
	}

	scadenza := time.Now().Add(7 * 24 * time.Hour)
	claims := &Claims{
		UtenteID: utente.ID,
		Ruolo:    strings.ToUpper(utente.Ruolo),
		RegisteredClaims: jwt.RegisteredClaims{
			ExpiresAt: jwt.NewNumericDate(scadenza),
		},
	}

	token := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	chiaveSegreta := os.Getenv("JWT_SECRET")
	tokenString, err := token.SignedString([]byte(chiaveSegreta))
	if err != nil {
		http.Error(w, "Errore nella generazione del token", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]interface{}{
		"token": tokenString,
		"utente": map[string]interface{}{
			"id":       utente.ID,
			"nome":     utente.Nome,
			"cognome":  utente.Cognome,
			"email":    utente.Email,
			"ruolo":    strings.ToUpper(utente.Ruolo),
			"livello":  utente.Livello,
			"punti_xp": utente.PuntiXP,
		},
	})
}

func (c *AuthController) CambiaPassword(w http.ResponseWriter, r *http.Request) {
	authID, _ := middleware.GetAuthUser(r)
	if authID == "" {
		http.Error(w, "Non autorizzato", http.StatusUnauthorized)
		return
	}

	var req CambioPswReq
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Richiesta non valida", http.StatusBadRequest)
		return
	}

	if len(req.NuovaPsw) < 8 {
		http.Error(w, "La nuova password deve avere almeno 8 caratteri", http.StatusBadRequest)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", authID).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	if err := bcrypt.CompareHashAndPassword([]byte(utente.Psw), []byte(req.VecchiaPsw)); err != nil {
		http.Error(w, "La vecchia password non è valida", http.StatusUnauthorized)
		return
	}

	nuovoHash, err := bcrypt.GenerateFromPassword([]byte(req.NuovaPsw), 10)
	if err != nil {
		http.Error(w, "Errore durante l'aggiornamento della password", http.StatusInternalServerError)
		return
	}

	utente.Psw = string(nuovoHash)
	if err := c.DB.Save(&utente).Error; err != nil {
		http.Error(w, "Errore durante l'aggiornamento della password", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Password aggiornata con successo"}`))
}

func (c *AuthController) GetMe(w http.ResponseWriter, r *http.Request) {
	authID, _ := middleware.GetAuthUser(r)
	if authID == "" {
		http.Error(w, "Non autorizzato", http.StatusUnauthorized)
		return
	}

	var utente models.Utente
	if err := c.DB.First(&utente, "id = ?", authID).Error; err != nil {
		http.Error(w, "Utente non trovato", http.StatusNotFound)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(utente)
}
