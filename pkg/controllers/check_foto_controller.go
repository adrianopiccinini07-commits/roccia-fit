package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"gorm.io/gorm"
)

type CheckFotoController struct {
	DB *gorm.DB
}

// caricaSuSupabase carica i byte nel bucket privato "checks" e restituisce un URL firmato
func caricaSuSupabase(fileBytes []byte, nomeFile string, contentType string) (string, error) {
	supabaseURL := strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	serviceKey := os.Getenv("SUPABASE_SERVICE_KEY")
	if supabaseURL == "" || serviceKey == "" {
		return "", fmt.Errorf("SUPABASE_URL o SUPABASE_SERVICE_KEY non configurati")
	}

	// 1. Upload nel bucket privato "checks"
	uploadURL := fmt.Sprintf("%s/storage/v1/object/checks/%s", supabaseURL, nomeFile)
	req, err := http.NewRequest("POST", uploadURL, bytes.NewReader(fileBytes))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+serviceKey)
	req.Header.Set("Content-Type", contentType)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	if resp.StatusCode >= 300 {
		body, _ := io.ReadAll(resp.Body)
		return "", fmt.Errorf("errore upload Supabase (%d): %s", resp.StatusCode, string(body))
	}

	// 2. Generazione Signed URL (valido 7 giorni = 604800 secondi)
	signURL := fmt.Sprintf("%s/storage/v1/object/sign/checks/%s", supabaseURL, nomeFile)
	signPayload := []byte(`{"expiresIn": 604800}`)
	signReq, err := http.NewRequest("POST", signURL, bytes.NewBuffer(signPayload))
	if err != nil {
		return "", err
	}
	signReq.Header.Set("Authorization", "Bearer "+serviceKey)
	signReq.Header.Set("Content-Type", "application/json")

	signResp, err := client.Do(signReq)
	if err != nil {
		return "", err
	}
	defer signResp.Body.Close()

	var signData struct {
		SignedURL string `json:"signedURL"`
	}
	if err := json.NewDecoder(signResp.Body).Decode(&signData); err != nil || signData.SignedURL == "" {
		return "", fmt.Errorf("impossibile generare signed URL")
	}

	return supabaseURL + "/storage/v1" + signData.SignedURL, nil
}

func (c *CheckFotoController) UploadImmagine(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "File troppo grande (max 10MB) o richiesta non valida", http.StatusBadRequest)
		return
	}

	file, handler, err := r.FormFile("foto")
	if err != nil {
		http.Error(w, "Errore nel recupero del file", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Errore nella lettura del file", http.StatusInternalServerError)
		return
	}

	// Controllo sicurezza: accetta solo immagini reali
	contentType := http.DetectContentType(fileBytes)
	if contentType != "image/jpeg" && contentType != "image/png" && contentType != "image/webp" {
		http.Error(w, "Formato non consentito: carica solo JPG, PNG o WEBP", http.StatusBadRequest)
		return
	}

	estensione := filepath.Ext(handler.Filename)
	if estensione == "" {
		estensione = ".jpg"
	}
	nuovoNome := uuid.New().String() + estensione

	urlFirmato, err := caricaSuSupabase(fileBytes, nuovoNome, contentType)
	if err != nil {
		http.Error(w, "Errore salvataggio cloud: "+err.Error(), http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(map[string]string{"url_foto": urlFirmato})
}

func (c *CheckFotoController) AggiungiCheckFoto(w http.ResponseWriter, r *http.Request) {
	var nuovoCheck models.CheckFoto
	if err := json.NewDecoder(r.Body).Decode(&nuovoCheck); err != nil {
		http.Error(w, "Errore nella decodifica del JSON", http.StatusBadRequest)
		return
	}

	if !puoAccedere(r, nuovoCheck.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	nuovoCheck.ID = uuid.New().String()
	if nuovoCheck.Data.IsZero() {
		nuovoCheck.Data = time.Now()
	}

	if risultato := c.DB.Create(&nuovoCheck); risultato.Error != nil {
		http.Error(w, "Errore durante il salvataggio del check", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(nuovoCheck)
}

func (c *CheckFotoController) GetCheckAtleta(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var checkFoto []models.CheckFoto
	if err := c.DB.Where("id_atleta = ?", idAtleta).Order("data desc").Find(&checkFoto).Error; err != nil {
		http.Error(w, "Errore durante il recupero dei check", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(checkFoto)
}

func (c *CheckFotoController) DeleteCheckFoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var check models.CheckFoto
	if err := c.DB.First(&check, "id = ?", id).Error; err != nil {
		http.Error(w, "Check non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, check.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	if err := c.DB.Delete(&check).Error; err != nil {
		http.Error(w, "Errore durante l'eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Foto di check eliminata con successo"}`))
}

func (c *CheckFotoController) GetCheckFotoByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var check models.CheckFoto
	if err := c.DB.First(&check, "id = ?", id).Error; err != nil {
		http.Error(w, "Check Fotografico non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, check.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(check)
}

func (c *CheckFotoController) UpdateCheckFoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var check models.CheckFoto
	if err := c.DB.First(&check, "id = ?", id).Error; err != nil {
		http.Error(w, "Check fotografico non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, check.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var datiAggiornati models.CheckFoto
	if err := json.NewDecoder(r.Body).Decode(&datiAggiornati); err != nil {
		http.Error(w, "Dati non validi", http.StatusBadRequest)
		return
	}

	c.DB.Model(&check).Updates(datiAggiornati)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(check)
}
