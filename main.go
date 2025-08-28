package main

import (
	"bytes"
	"encoding/json"
	"io/ioutil"
	"log"
	"net/http"
	"time"

	tgbotapi "github.com/go-telegram-bot-api/telegram-bot-api/v5"
)

const (
	LMStudioURL = "http://localhost:1234/v1/chat/completions"
	ModelName   = "gemma-3-12b"
)

type LMStudioRequest struct {
	Model    string    `json:"model"`
	Messages []Message `json:"messages"`
	Stream   bool      `json:"stream"`
}

type Message struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

type LMStudioResponse struct {
	Choices []Choice `json:"choices"`
}

type Choice struct {
	Message Message `json:"message"`
}

type Config struct {
	TelegramToken string `json:"telegram_token"`
}

func main() {
	config, err := loadConfig("config.json")
	if err != nil {
		log.Fatal("Error loading config:", err)
	}

	bot, err := tgbotapi.NewBotAPI(config.TelegramToken)
	if err != nil {
		log.Fatal("Error creating bot:", err)
	}

	u := tgbotapi.NewUpdate(0)
	u.Timeout = 60

	updates := bot.GetUpdatesChan(u)

	for update := range updates {
		if update.Message == nil {
			continue
		}

		if !update.Message.IsCommand() {
			go handleMessage(bot, update.Message)
		}
	}
}

func loadConfig(filename string) (*Config, error) {
	data, err := ioutil.ReadFile(filename)
	if err != nil {
		return nil, err
	}

	var config Config
	err = json.Unmarshal(data, &config)
	if err != nil {
		return nil, err
	}

	return &config, nil
}

func handleMessage(bot *tgbotapi.BotAPI, message *tgbotapi.Message) {
	msg := tgbotapi.NewMessage(message.Chat.ID, "🤔 Думаю...")
	msg.ReplyToMessageID = message.MessageID
	thinkingMsg, _ := bot.Send(msg)

	response, err := getLMStudioResponse(message.Text)
	if err != nil {
		log.Printf("Error getting response from LM Studio: %v", err)
		errorMsg := tgbotapi.NewEditMessageText(
			message.Chat.ID,
			thinkingMsg.MessageID,
			"❌ Ошибка при обращении к локальной модели",
		)
		bot.Send(errorMsg)
		return
	}

	editMsg := tgbotapi.NewEditMessageText(
		message.Chat.ID,
		thinkingMsg.MessageID,
		response,
	)
	bot.Send(editMsg)
}

func getLMStudioResponse(prompt string) (string, error) {
	request := LMStudioRequest{
		Model: ModelName,
		Messages: []Message{
			{
				Role:    "user",
				Content: prompt,
			},
		},
		Stream: false,
	}

	jsonData, err := json.Marshal(request)
	if err != nil {
		return "", err
	}

	client := &http.Client{Timeout: 120 * time.Second}
	req, err := http.NewRequest("POST", LMStudioURL, bytes.NewBuffer(jsonData))
	if err != nil {
		return "", err
	}

	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return "", err
	}

	var lmResponse LMStudioResponse
	err = json.Unmarshal(body, &lmResponse)
	if err != nil {
		return "", err
	}

	if len(lmResponse.Choices) == 0 {
		return "Не получилось сгенерировать ответ", nil
	}

	return lmResponse.Choices[0].Message.Content, nil
}

func checkLMStudioConnection() bool {
	client := &http.Client{Timeout: 5 * time.Second}
	_, err := client.Get("http://localhost:1234/v1/models")
	return err == nil
}
