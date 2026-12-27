package handlers

import (
	"bytes"
	"context"
	"datastar-openrouter/internal/models"
	"datastar-openrouter/internal/views/components"
	"datastar-openrouter/services"
	openrouter "datastar-openrouter/services/open-router"
	"datastar-openrouter/services/voyage"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"

	"github.com/starfederation/datastar-go/datastar"
)

type PromptHandler struct {
	uisidMap         *sync.Map
	userIdKey        string
	imgRegex         *regexp.Regexp
	pdfRegex         *regexp.Regexp
	helperService    *services.HelperService
	dbService        *services.DBService
	openRouterClient *openrouter.Client
	voyageClient     *voyage.Client
}

func NewPromptHandler(uisidMap *sync.Map, helperService *services.HelperService, dbService *services.DBService,
	openRouterClient *openrouter.Client, voyageClient *voyage.Client) *PromptHandler {
	return &PromptHandler{
		uisidMap:         uisidMap,
		userIdKey:        os.Getenv("USER_ID_KEY"),
		imgRegex:         regexp.MustCompile(os.Getenv("IMG_REGEX")),
		pdfRegex:         regexp.MustCompile(os.Getenv("PDF_REGEX")),
		helperService:    helperService,
		dbService:        dbService,
		openRouterClient: openRouterClient,
		voyageClient:     voyageClient,
	}
}

// ALGO
// Handle unauthorized user - user does not exist in table or session id coming from client is not valid
// Handle bad request - more than 1 file uploaded, invalid file(non pdf and non image), file size > 6 MB
// Handle new session creation if session id from client is 0, failure return to UI with error message
// Insert user message chat conversation, failure return to UI with error message
// Insert model message chat conversation with empty content
// Call OpenRouter with streaming in a goroutine
// Update chat session title if it's the first message in the session
// Update chat session allow web search & image generation if applicable
// Stream response from OpenRouter to UI
// Wait for title update if called, call embedding and update title vector,
// wait for allow web search update if called
// If message is empty/error, return error message to UI and delete the model message chat conversation, return
// Update model message chat conversation with full content after streaming is done if message is not empty
func (p *PromptHandler) HandlePrompt(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(p.userIdKey).(string)
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)
	clientSignal.Prompt = strings.TrimSpace(clientSignal.Prompt)
	clientSignal.SearchMenu = strings.TrimSpace(clientSignal.SearchMenu)

	userExistsChannel := make(chan bool)
	go p.dbService.CheckUserExistsInTable(userId, userExistsChannel)
	if !<-userExistsChannel {
		http.Error(responseWriter, "Unauthorized", http.StatusUnauthorized)
		return
	}

	sessionsChannel := make(chan []models.ChatSession)
	go p.dbService.GetChatSessions(userId, sessionsChannel)
	sessions := <-sessionsChannel

	var selectedSession models.ChatSession
	for _, session := range sessions {
		if session.Id == clientSignal.SessionId {
			selectedSession = session
			break
		}
	}

	if clientSignal.SessionId != 0 && selectedSession.Id == 0 {
		http.Error(responseWriter, "UnAuthorized", http.StatusUnauthorized)
		return
	}

	if len(clientSignal.FileData) > 3 {
		http.Error(responseWriter, "Bad Request", http.StatusBadRequest)
		return
	}
	fileDatas := []string{}
	fileNames := []string{}
	for idx, file := range clientSignal.FileData {
		if idx > 2 {
			break
		}
		fileDatas = append(fileDatas, "data:"+file.Mime+";base64,"+file.Contents)
		fileNames = append(fileNames, file.Name)
		imgMatches := p.imgRegex.FindStringSubmatch(fileDatas[idx])
		pdfMatches := p.pdfRegex.FindStringSubmatch(fileDatas[idx])
		if (file.Mime == "application/pdf" && len(pdfMatches) != 2) ||
			(file.Mime != "application/pdf" && len(imgMatches) != 4) {
			http.Error(responseWriter, "Bad Request", http.StatusBadRequest)
			return
		}
		decodedBytes, err := base64.StdEncoding.DecodeString(file.Contents)
		if err != nil || len(decodedBytes) > 6*1024*1024 {
			http.Error(responseWriter, "Bad Request", http.StatusBadRequest)
			return
		}
	}

	userSessionKey := p.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)

	if clientSignal.Prompt != "" {
		if clientSignal.SessionId == 0 {
			insertChatSessionChannel := make(chan int)
			newSession := models.ChatSession{Title: clientSignal.Prompt}
			go p.dbService.InsertChatSession(userId, newSession, insertChatSessionChannel)
			newSession.Id = <-insertChatSessionChannel
			clientSignal.SessionId = newSession.Id
			if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
				if clientSignal.SessionId == 0 {
					userSession.(chan models.LongSSEData) <- models.LongSSEData{
						Content: `Failed to create new chat session. Please try again later.`,
						IsError: true,
					}
					return
				}
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content:  `window.history.replaceState({},'','/` + strconv.Itoa(clientSignal.SessionId) + `')`,
					IsScript: true,
				}
				menuItemBuffer := new(bytes.Buffer)
				components.MenuItem(newSession, clientSignal.SearchMenu).Render(context.Background(), menuItemBuffer)
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content:  menuItemBuffer.String(),
					Mode:     datastar.WithModeAppend(),
					Selector: "#menu",
				}
			}
		}

		insertUserConversationChannel := make(chan int)
		userMessageChat := models.ChatConversation{Role: "user", Content: clientSignal.Prompt, SessionId: clientSignal.SessionId}
		go p.dbService.InsertChatConversation(userMessageChat, insertUserConversationChannel)
		userMessageChat.Id = <-insertUserConversationChannel
		insertChatAttachmentsChannel := make(chan map[int]int)
		fileDatasIndexToFileIdMap := map[int]int{}
		if userMessageChat.Id > 0 && len(fileDatas) > 0 {
			chatAttachmentsRequest := []models.ChatAttachment{}
			for idx, file := range fileDatas {
				chatAttachmentsRequest = append(chatAttachmentsRequest, models.ChatAttachment{
					ConversationId: userMessageChat.Id,
					FileData:       file,
					FileName:       fileNames[idx],
				})
			}
			go p.dbService.InsertChatAttachments(chatAttachmentsRequest, insertChatAttachmentsChannel)
		}
		if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
			if userMessageChat.Id == 0 {
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content: `Failed to save chat conversation. Please try again later.`,
					IsError: true,
				}
				return
			} else if len(fileDatas) > 0 {
				fileDatasIndexToFileIdMap = <-insertChatAttachmentsChannel
				if len(fileDatasIndexToFileIdMap) != len(fileDatas) {
					userSession.(chan models.LongSSEData) <- models.LongSSEData{
						Content: `Some attachments couldn’t be saved. Please reattach them in your next message.`,
						IsError: true,
					}
				}
				userMessageChat.Attachments = []models.ChatAttachment{}
				for key, value := range fileDatasIndexToFileIdMap {
					userMessageChat.Attachments = append(userMessageChat.Attachments, models.ChatAttachment{
						AttachmentId:   value,
						ConversationId: userMessageChat.Id,
						FileName:       fileNames[key],
					})
				}
			}
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:  `document.getElementById('hint')?.remove();`,
				IsScript: true,
			}
			userMessageBuffer := new(bytes.Buffer)
			components.ChatMessage(userMessageChat, true).Render(context.Background(), userMessageBuffer)
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:           userMessageBuffer.String(),
				UseViewTransition: true,
				Mode:              datastar.WithModeAppend(),
				Selector:          "section",
			}
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:  `{prompt:"",sessionId:` + strconv.Itoa(clientSignal.SessionId) + `,fileData:''}`,
				IsSignal: true,
			}
			fileAttachmentBuffer := new(bytes.Buffer)
			components.FileAttachmentDisplay(make([]string, 0)).Render(context.Background(), fileAttachmentBuffer)
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:           fileAttachmentBuffer.String(),
				UseViewTransition: true,
			}
		}
		markdownToHtmlChannel := make(chan models.ChatConversationMarkdownToHtml)
		go p.helperService.ConvertConversationMarkdownsToHtml([]models.ChatConversation{userMessageChat}, markdownToHtmlChannel)
		if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
			element := <-markdownToHtmlChannel
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:           element.Html,
				UseViewTransition: true,
			}
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:  `window.mermaid.run()`,
				IsScript: true,
			}
		}
		p.createModelMessageChatCallOpenRouterUpdateSessionMetadataSendDataToUI(clientSignal, userId, selectedSession)
	}
}

// ALGO
// Handle unauthorized user - user does not exist in table or session id coming from client is not valid
// Handle bad request - message id to retry is 0
// Delete all chat conversations after the message id to retry, remove html elements from UI
// Insert model message chat conversation with empty content
// Call OpenRouter with streaming in a goroutine
// Update chat session title if it's the first message in the session
// Update chat session allow web search & image generation if applicable
// Stream response from OpenRouter to UI
// Wait for title update if called, call embedding and update title vector,
// wait for allow web search update if called
// If message is empty/error, return error message to UI and delete the model message chat conversation, return
// Update model message chat conversation with full content after streaming is done if message is not empty
func (p *PromptHandler) HandleRetry(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(p.userIdKey).(string)
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)
	clientSignal.SearchMenu = strings.TrimSpace(clientSignal.SearchMenu)

	sessionsChannel := make(chan []models.ChatSession)
	go p.dbService.GetChatSessions(userId, sessionsChannel)
	sessions := <-sessionsChannel
	var selectedSession models.ChatSession
	for _, session := range sessions {
		if session.Id == clientSignal.SessionId {
			selectedSession = session
			break
		}
	}
	if selectedSession.Id == 0 {
		http.Error(responseWriter, "UnAuthorized", http.StatusUnauthorized)
		return
	}
	if clientSignal.MessageIdToRetry == 0 {
		http.Error(responseWriter, "Bad Request", http.StatusBadRequest)
		return
	}
	deleteChannel := make(chan []int)
	go p.dbService.DeleteMessageChatConversationForRetry(models.DeleteChatConversationsAfterAId{
		UserId:                         userId,
		SessionId:                      clientSignal.SessionId,
		ConversationIdAfterWhichDelete: clientSignal.MessageIdToRetry,
	}, deleteChannel)
	deletedIds := <-deleteChannel
	// if len(deletedIds) == 0 {
	// 	services.SendErrorMessageToUI(sse, "Failed to retry chat. Please try again later.")
	// 	return
	// }
	userSessionKey := p.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)
	if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
		for _, id := range deletedIds {
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				IsRemove:          true,
				Selector:          "#message-" + strconv.Itoa(id),
				UseViewTransition: true,
			}
		}
	}
	p.createModelMessageChatCallOpenRouterUpdateSessionMetadataSendDataToUI(clientSignal, userId, selectedSession)
}

func (p *PromptHandler) createModelMessageChatCallOpenRouterUpdateSessionMetadataSendDataToUI(clientSignal models.ClientSignals, userId string, selectedSession models.ChatSession) {
	insertModelConversationChannel := make(chan int)
	modelMessageChat := models.ChatConversation{Role: "assistant", Content: "", SessionId: clientSignal.SessionId}
	conversationAttachment := models.ChatAttachment{}

	go p.dbService.InsertChatConversation(modelMessageChat, insertModelConversationChannel)
	modelMessageChat.Id = <-insertModelConversationChannel
	modelMessageChatBuffer := new(bytes.Buffer)
	components.ChatMessage(modelMessageChat, true).Render(context.Background(), modelMessageChatBuffer)

	userSessionKey := p.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)
	if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:           modelMessageChatBuffer.String(),
			UseViewTransition: true,
			Mode:              datastar.WithModeAppend(),
			Selector:          "section",
		}

		if modelMessageChat.Id == 0 {
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:  "Error storing chat conversation.",
				IsScript: true,
			}
		} else if clientSignal.ImageGeneration {
			conversationAttachment.ConversationId = modelMessageChat.Id
			conversationAttachment.FileName = "image.png"
		}

		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:  `document.querySelector("main").scrollTo(0, document.querySelector("main").scrollHeight);`,
			IsScript: true,
		}
	}
	openRouterChannel := make(chan models.OpenRouterModelIdAndDeltaString)
	lenOfMessages := 0

	if clientSignal.ImageGeneration && clientSignal.ModelId != "openrouter/auto" {
		openRouterImgGenerationRequest, _ := p.helperService.GenerateOpenRouterImageGenerationRequest(userId, clientSignal)
		lenOfMessages = len(openRouterImgGenerationRequest.InputReference)
		go p.openRouterClient.CreateImageGeneration(openRouterImgGenerationRequest, openRouterChannel)
	} else {
		openRouterRequest, _ := p.helperService.GenerateOpenRouterCompletionsRequest(userId, clientSignal)
		lenOfMessages = len(openRouterRequest.Messages)
		go p.openRouterClient.CreateChatCompletion(openRouterRequest, openRouterChannel)
	}

	updateTitleChannel := make(chan int)
	embeddingChannel := make(chan voyage.Response)
	updateTitleCalled := false
	titleToUpdate := clientSignal.Prompt

	if lenOfMessages <= 2 {
		if strings.TrimSpace(selectedSession.Title) != "New Chat" && strings.TrimSpace(selectedSession.Title) != "" {
			titleToUpdate = selectedSession.Title
		}
		titleToVectorize := titleToUpdate
		if len(titleToVectorize) > 500 {
			titleToVectorize = titleToUpdate[:500]
		}
		go p.dbService.UpdateChatSessionTitle(userId, models.ChatSession{Id: clientSignal.SessionId, Title: titleToUpdate}, updateTitleChannel)
		updateTitleCalled = true

		embeddingRequest := voyage.Request{
			Input: []string{titleToVectorize},
		}
		go p.voyageClient.CreateEmbedding(embeddingRequest, embeddingChannel)
	}

	updateWebSearchChannel := make(chan int)
	updateWebSearchCalled := false

	updateImageGenerationChannel := make(chan int)
	updateImageGeneratioCalled := false

	if selectedSession.AllowWebSearch != clientSignal.WebSearch {
		go p.dbService.UpdateChatSessionAllowWebSearch(userId, clientSignal.SessionId, clientSignal.WebSearch, updateWebSearchChannel)
		updateWebSearchCalled = true
	}
	if selectedSession.ImageGeneration != clientSignal.ImageGeneration {
		go p.dbService.UpdateChatSessionImageGeneration(userId, clientSignal.SessionId, clientSignal.ImageGeneration, updateImageGenerationChannel)
		updateImageGeneratioCalled = true
	}
	userSession, userSessionExists := p.uisidMap.Load(userSessionKey)

	aiModelsChannel := make(chan []models.AIModel)
	go p.dbService.GetAllAiModels(aiModelsChannel)
	allAiModels := <-aiModelsChannel
	errorMsgFromOpenRouter := ""
	for msg := range openRouterChannel {
		if msg.DeltaContent == "Error" {
			fmt.Printf("Error in getting response from OpenRouter\n")
			// handle error
			errorMsgFromOpenRouter = msg.ErrorMessage
			continue
		}
		modelMessageChat.Content += msg.DeltaContent
		conversationAttachment.FileData += msg.DeltaImage
		modelMessageChat.ModelId = msg.ModelId
		if !userSessionExists {
			continue
		}
		for _, model := range allAiModels {
			if model.ModelId == msg.ModelId {
				modelMessageChat.ModelId = model.DisplayName
			}
		}
		if strings.Contains(modelMessageChat.ModelId, "/") {
			modelMessageChat.ModelId = strings.Split(modelMessageChat.ModelId, "/")[1]
		}

		markdownToHtmlChannel := make(chan models.ChatConversationMarkdownToHtml)
		go p.helperService.ConvertConversationMarkdownsToHtml([]models.ChatConversation{modelMessageChat}, markdownToHtmlChannel)
		element := <-markdownToHtmlChannel
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content: element.Html,
		}
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:  "window.mermaid.run()",
			IsScript: true,
		}
		if conversationAttachment.FileData != "" {
			conversationAttachment.FileName = "generated_image.png"
			insertChatAttachmentChannel := make(chan map[int]int)
			go p.dbService.InsertChatAttachments([]models.ChatAttachment{conversationAttachment}, insertChatAttachmentChannel)
			attachmentInsertResult := <-insertChatAttachmentChannel
			if len(attachmentInsertResult) > 0 {
				conversationAttachment.AttachmentId = attachmentInsertResult[0]
				modelMessageChat.Attachments = []models.ChatAttachment{conversationAttachment}
			}
			fileDataBuffer := new(bytes.Buffer)
			components.ChatMessageFileData(modelMessageChat).Render(context.Background(), fileDataBuffer)
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content:           fileDataBuffer.String(),
				Mode:              datastar.WithModeOuter(),
				UseViewTransition: true,
			}
		}
	}
	if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			IsRemove: true,
			Selector: "#thinkingMesssage",
		}
		chatMessageModelIdBuffer := new(bytes.Buffer)
		components.ChatMessageModelIdDisplay(modelMessageChat).Render(context.Background(), chatMessageModelIdBuffer)
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:           chatMessageModelIdBuffer.String(),
			UseViewTransition: true,
		}
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			IsSignal: true,
			Content:  `{showErrorMessage:false}`,
		}
	}

	if updateTitleCalled {
		if <-updateTitleChannel != 0 {
			if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
				menuItemBuffer := new(bytes.Buffer)
				components.MenuItem(models.ChatSession{Id: clientSignal.SessionId, Title: titleToUpdate}, clientSignal.SearchMenu).Render(context.Background(), menuItemBuffer)
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content: menuItemBuffer.String(),
				}
			}
		}
		embeddingResponse := <-embeddingChannel
		if len(embeddingResponse.Data) > 0 {
			updateTitleVectorChannel := make(chan int)
			go p.dbService.UpdateChatSessionTitleVector(clientSignal.SessionId, embeddingResponse.Data[0].Embedding, updateTitleVectorChannel)
			<-updateTitleVectorChannel
		}
	}

	if updateWebSearchCalled {
		<-updateWebSearchChannel
	}
	if updateImageGeneratioCalled {
		<-updateImageGenerationChannel
	}
	if (modelMessageChat.Content == "" || strings.TrimSpace(modelMessageChat.Content) == "Error") &&
		len(modelMessageChat.Attachments) == 0 {
		deleteModelConversationChannel := make(chan int)
		go p.dbService.DeleteMessageChatConversation(modelMessageChat.Id, deleteModelConversationChannel)
		if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists {
			if <-deleteModelConversationChannel != 0 {
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					IsRemove: true,
					Selector: "#message-" + strconv.Itoa(modelMessageChat.Id),
				}
			}
			p.handleOpenRouterErrorMessage(errorMsgFromOpenRouter, userSession.(chan models.LongSSEData))
		}
	}

	updateModelConversationChannel := make(chan int)
	go p.dbService.UpdateMessageChatConversation(models.UpdateChatConversation{
		Id:      modelMessageChat.Id,
		Content: modelMessageChat.Content,
		ModelId: modelMessageChat.ModelId,
	}, updateModelConversationChannel)
	rowsAffected := <-updateModelConversationChannel
	if userSession, userSessionExists := p.uisidMap.Load(userSessionKey); userSessionExists && rowsAffected == 0 {
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content: "Failed to update chat conversation. Please try again later.",
			IsError: true,
		}
	}

	updateSessionUpdatedAtChannel := make(chan int)
	go p.dbService.UpdateChatSessionUpdatedAt(userId, clientSignal.SessionId, updateSessionUpdatedAtChannel)
	<-updateSessionUpdatedAtChannel
}

func (p *PromptHandler) handleOpenRouterErrorMessage(errorMsgFromOpenRouter string, userSession chan models.LongSSEData) {
	errNorm := strings.ToLower(strings.TrimSpace(errorMsgFromOpenRouter))
	switch {
	case errorMsgFromOpenRouter != "" && strings.Contains(errNorm, "prompt injection"):
		userSession <- models.LongSSEData{
			Content: "Blocked by provider\\'s safety filter. Try regenerating from an earlier message, or start a new session.",
			IsError: true,
		}
	case errorMsgFromOpenRouter != "" && strings.Contains(errNorm, "request an image or audio model directly"):
		userSession <- models.LongSSEData{
			Content: "This model can\\'t generate images. Switch to an image generation model and try again.",
			IsError: true,
		}
	default:
		userSession <- models.LongSSEData{
			Content: "Unable to get response from AI. Please try again, or switch to a different model.",
			IsError: true,
		}
	}
}
