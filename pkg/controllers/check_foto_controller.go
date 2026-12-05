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

// Helper interno per generare un Signed URL da un path Supabase
func generaSignedURL(filePath string) string {
	if filePath == "" || strings.HasPrefix(filePath, "http") {
		return filePath
	}

	supabaseURL := os.Getenv("SUPABASE_URL")
	supabaseKey := os.Getenv("SUPABASE_SERVICE_KEY")
	bucketName := "checks"

	signEndpoint := fmt.Sprintf("%s/storage/v1/object/sign/%s/%s", supabaseURL, bucketName, filePath)
	reqBody := []byte(`{"expiresIn": 86400}`) // Valido 24 ore ad ogni lettura

	req, err := http.NewRequest("POST", signEndpoint, bytes.NewBuffer(reqBody))
	if err != nil {
		return ""
	}
	req.Header.Set("Authorization", "Bearer "+supabaseKey)
	req.Header.Set("Content-Type", "application/json")

	client := &http.Client{Timeout: 5 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return ""
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return ""
	}

	var signResult struct {
		SignedURL string `json:"signedURL"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&signResult); err != nil {
		return ""
	}

	return fmt.Sprintf("%s/storage/v1%s", supabaseURL, signResult.SignedURL)
}

func (c *CheckFotoController) UploadImmagine(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(10 << 20); err != nil {
		http.Error(w, "File troppo grande (max 10MB)", http.StatusBadRequest)
		return
	}

	file, handler, err := r.FormFile("foto")
	if err != nil {
		http.Error(w, "Campo 'foto' mancante", http.StatusBadRequest)
		return
	}
	defer file.Close()

	fileBytes, err := io.ReadAll(file)
	if err != nil {
		http.Error(w, "Errore lettura file", http.StatusInternalServerError)
		return
	}

	ext := filepath.Ext(handler.Filename)
	if ext == "" {
		ext = ".jpg"
	}
	fileName := fmt.Sprintf("check_%s%s", uuid.New().String(), ext)

	supabaseURL := os.Getenv("SUPABASE_URL")
	supabaseKey := os.Getenv("SUPABASE_SERVICE_KEY")
	bucketName := "check_foto"

	uploadEndpoint := fmt.Sprintf("%s/storage/v1/object/%s/%s", supabaseURL, bucketName, fileName)

	req, err := http.NewRequest("POST", uploadEndpoint, bytes.NewBuffer(fileBytes))
	if err != nil {
		http.Error(w, "Errore creazione richiesta storage", http.StatusInternalServerError)
		return
	}
	req.Header.Set("Authorization", "Bearer "+supabaseKey)
	req.Header.Set("Content-Type", handler.Header.Get("Content-Type"))

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(req)
	if err != nil || resp.StatusCode >= 400 {
		http.Error(w, "Errore upload su Supabase Storage", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	signedURL := generaSignedURL(fileName)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(map[string]string{
		"path":       fileName,  // Da salvare nel DB
		"url_foto":   fileName,  // Retrocompatibilità
		"signed_url": signedURL, // Per preview immediata
	})
}

func (c *CheckFotoController) AggiungiCheckFoto(w http.ResponseWriter, r *http.Request) {
	var check models.CheckFoto
	if err := json.NewDecoder(r.Body).Decode(&check); err != nil {
		http.Error(w, "Payload JSON non valido", http.StatusBadRequest)
		return
	}

	if !puoAccedere(r, check.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	check.ID = uuid.New().String()
	if check.Data.IsZero() {
		check.Data = time.Now()
	}

	if err := c.DB.Create(&check).Error; err != nil {
		http.Error(w, "Errore salvataggio check foto nel database", http.StatusInternalServerError)
		return
	}

	check.FotoFrontale = generaSignedURL(check.FotoFrontale)
	check.FotoLaterale = generaSignedURL(check.FotoLaterale)
	check.FotoPosteriore = generaSignedURL(check.FotoPosteriore)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusCreated)
	json.NewEncoder(w).Encode(check)
}

func (c *CheckFotoController) GetCheckAtleta(w http.ResponseWriter, r *http.Request) {
	idAtleta := chi.URLParam(r, "idAtleta")
	if !puoAccedere(r, idAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var checks []models.CheckFoto
	if err := c.DB.Where("id_atleta = ?", idAtleta).Order("data DESC").Find(&checks).Error; err != nil {
		http.Error(w, "Errore recupero foto check", http.StatusInternalServerError)
		return
	}

	for i := range checks {
		checks[i].FotoFrontale = generaSignedURL(checks[i].FotoFrontale)
		checks[i].FotoLaterale = generaSignedURL(checks[i].FotoLaterale)
		checks[i].FotoPosteriore = generaSignedURL(checks[i].FotoPosteriore)
		if checks[i].UrlFoto != "" {
			checks[i].UrlFoto = generaSignedURL(checks[i].UrlFoto)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(checks)
}

func (c *CheckFotoController) GetCheckFotoByID(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var check models.CheckFoto
	if err := c.DB.First(&check, "id = ?", id).Error; err != nil {
		http.Error(w, "Check foto non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, check.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	check.FotoFrontale = generaSignedURL(check.FotoFrontale)
	check.FotoLaterale = generaSignedURL(check.FotoLaterale)
	check.FotoPosteriore = generaSignedURL(check.FotoPosteriore)

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(check)
}

func (c *CheckFotoController) UpdateCheckFoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var esistente models.CheckFoto
	if err := c.DB.First(&esistente, "id = ?", id).Error; err != nil {
		http.Error(w, "Check foto non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, esistente.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var aggiornamento models.CheckFoto
	if err := json.NewDecoder(r.Body).Decode(&aggiornamento); err != nil {
		http.Error(w, "Payload non valido", http.StatusBadRequest)
		return
	}

	aggiornamento.ID = esistente.ID
	aggiornamento.IDAtleta = esistente.IDAtleta
	if err := c.DB.Save(&aggiornamento).Error; err != nil {
		http.Error(w, "Errore aggiornamento", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	json.NewEncoder(w).Encode(aggiornamento)
}

func (c *CheckFotoController) DeleteCheckFoto(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	var esistente models.CheckFoto
	if err := c.DB.First(&esistente, "id = ?", id).Error; err != nil {
		http.Error(w, "Check foto non trovato", http.StatusNotFound)
		return
	}

	if !puoAccedere(r, esistente.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	if err := c.DB.Delete(&esistente).Error; err != nil {
		http.Error(w, "Errore eliminazione", http.StatusInternalServerError)
		return
	}

	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(http.StatusOK)
	w.Write([]byte(`{"message": "Check foto eliminato"}`))
}
