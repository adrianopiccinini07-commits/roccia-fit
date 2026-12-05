package controllers

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"time"

	"github.com/adrianopiccinini/roccia-fit-api/pkg/middleware"
	"github.com/adrianopiccinini/roccia-fit-api/pkg/models"
	"gorm.io/gorm"
)

type ChatAIController struct {
	DB *gorm.DB
}

type AIRequest struct {
	IDAtleta  string `json:"id_atleta"`
	Messaggio string `json:"messaggio"`
}

type OpenAIMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type OpenAIRequest struct {
	Model    string          `json:"model"`
	Messages []OpenAIMessage `json:"messages"`
}

type OpenAIResponse struct {
	Choices []struct {
		Message OpenAIMessage `json:"message"`
	} `json:"choices"`
}

func (c *ChatAIController) GeneraRispostaAI(w http.ResponseWriter, r *http.Request) {
	var req AIRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "Richiesta JSON non valida", http.StatusBadRequest)
		return
	}

	if req.IDAtleta == "" {
		req.IDAtleta, _ = middleware.GetAuthUser(r)
	}

	if !puoAccedere(r, req.IDAtleta) {
		http.Error(w, "Accesso negato", http.StatusForbidden)
		return
	}

	var utente models.Utente
	c.DB.First(&utente, "id = ?", req.IDAtleta)

	var ultimaPesata models.PesoCorporeo
	c.DB.Where("id_atleta = ?", req.IDAtleta).Order("data desc").First(&ultimaPesata)

	var dietaAttiva models.Dieta
	c.DB.Preload("GiorniDieta").Where("id_atleta = ? AND attiva = true", req.IDAtleta).First(&dietaAttiva)

	kcal := 0
	if len(dietaAttiva.GiorniDieta) > 0 {
		kcal = dietaAttiva.GiorniDieta[0].TargetKcal
	}

	systemPrompt := fmt.Sprintf(`Sei il Coach virtuale AI dell'app RocciaFit. 
	Parli in modo diretto, motivante e tecnico (stile bodybuilding). 
	Ecco i dati attuali dell'atleta con cui stai parlando:
	- Nome: %s
	- Categoria: %s
	- Ultimo peso registrato: %.1f kg
	- Calorie giornaliere target: %d kcal.
	Rispondi alla sua domanda basandoti su questi dati in modo conciso, senza superare le 4-5 righe.`,
		utente.Nome, utente.Categoria, ultimaPesata.Peso, kcal)

	openAIReq := OpenAIRequest{
		Model: "gpt-4o-mini",
		Messages: []OpenAIMessage{
			{Role: "system", Content: systemPrompt},
			{Role: "user", Content: req.Messaggio},
		},
	}

	bodyBytes, _ := json.Marshal(openAIReq)

	apiKey := os.Getenv("OPENAI_API_KEY")
	if apiKey == "" {
		http.Error(w, "API Key mancante nel server", http.StatusInternalServerError)
		return
	}

	httpReq, err := http.NewRequest("POST", "https://api.openai.com/v1/chat/completions", bytes.NewBuffer(bodyBytes))
	if err != nil {
		http.Error(w, "Errore interno richiesta AI", http.StatusInternalServerError)
		return
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Authorization", "Bearer "+apiKey)

	client := &http.Client{Timeout: 15 * time.Second}
	resp, err := client.Do(httpReq)
	if err != nil || resp.StatusCode != 200 {
		http.Error(w, "Errore di comunicazione con l'intelligenza artificiale", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	bodyData, _ := io.ReadAll(resp.Body)
	var openAIResp OpenAIResponse
	json.Unmarshal(bodyData, &openAIResp)

	rispostaFinale := "Scusa Roccia, non sono riuscito a elaborare il pensiero."
	if len(openAIResp.Choices) > 0 {
		rispostaFinale = openAIResp.Choices[0].Message.Content
	}

	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(map[string]string{
		"risposta": rispostaFinale,
	})
}
