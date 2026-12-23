package handlers

import (
	"bytes"
	"context"
	"datastar-openrouter/internal/models"
	"datastar-openrouter/internal/views/components"
	"datastar-openrouter/internal/views/pages"
	"datastar-openrouter/services"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/go-chi/chi/v5"
	"github.com/starfederation/datastar-go/datastar"
)

type MainHandler struct {
	uisidMap      *sync.Map
	userIdKey     string
	helperService *services.HelperService
	dbService     *services.DBService
}

func NewMainHandler(uisidMap *sync.Map, helperService *services.HelperService, dbService *services.DBService) *MainHandler {
	return &MainHandler{
		uisidMap:      uisidMap,
		userIdKey:     os.Getenv("USER_ID_KEY"),
		helperService: helperService,
		dbService:     dbService,
	}
}

func (h *MainHandler) HandleMainPage(responseWriter http.ResponseWriter, request *http.Request) {
	// style := styles.Get("github") // Use the same style as in goldmark
	// formatter := html.New(html.WithClasses(true))
	// buf := bytes.Buffer{}
	// formatter.WriteCSS(&buf, style)
	// fmt.Println(buf.String())
	userId := request.Context().Value(h.userIdKey).(string)
	sessionId := 0
	sessionIdStr := chi.URLParam(request, "sessionId")
	searchMenuTxt := strings.TrimSpace(request.URL.Query().Get("search_menu"))
	sessionId, err := strconv.Atoi(sessionIdStr)
	if err != nil {
		sessionId = 0
	}
	sessionsChannel := make(chan []models.ChatSession)
	go h.dbService.GetChatSessions(userId, sessionsChannel)
	sessions := <-sessionsChannel
	var selectedSession models.ChatSession
	for _, session := range sessions {
		if session.Id == sessionId {
			selectedSession = session
			break
		}
	}
	if selectedSession.Id == 0 && sessionId != 0 {
		fmt.Printf("Unauthorized from main handlers userId:%v \n", userId)
		http.Error(responseWriter, "UnAuthorized", http.StatusUnauthorized)
		return
	}

	chatConversationChannel := make(chan []models.ChatConversation)
	go h.dbService.GetChatConversationsWithoutContent(userId, sessionId, chatConversationChannel)

	chatConversations := <-chatConversationChannel

	if request.Header.Get("Datastar-Request") == "true" {
		h.handleSessionChange(request, models.SessionChangeData{
			UserId:            userId,
			Session:           selectedSession,
			ChatConversations: chatConversations,
			SearchMenuText:    searchMenuTxt,
		})
		return
	}

	if searchMenuTxt != "" {
		sessions = h.helperService.SearchSessionsViaChannel(models.SearchSessionViaChannelRequest{
			UserId:     userId,
			SearchTerm: searchMenuTxt,
		})
	}
	aiModelsGroupedWithProvider := h.getAndTransformAIModels("")
	pages.Main(
		models.UIMainModel{
			Messages:             chatConversations,
			Sessions:             sessions,
			AIModelsWithProvider: aiModelsGroupedWithProvider,
			AllowWebSearch:       selectedSession.AllowWebSearch,
			ImageGeneration:      selectedSession.ImageGeneration,
			CurrentSessionId:     sessionId,
			MenuSearchTerm:       searchMenuTxt,
		}).Render(request.Context(), responseWriter)
}
func (h *MainHandler) getAndTransformAIModels(srchTxt string) []models.AIModelsProviderGrouped {
	srchTxt = strings.TrimSpace(strings.ToLower(srchTxt))
	aiModelsChannel := make(chan []models.AIModel)
	go h.dbService.GetActiveAiModels(aiModelsChannel)
	aiModels := <-aiModelsChannel
	aiModelsGroupedWithProvider := []models.AIModelsProviderGrouped{}
	aiModelsGroupedWithProviderIndexMap := map[string]int{}

	for _, model := range aiModels {
		if srchTxt == "" || strings.Contains(strings.ToLower(model.DisplayName), srchTxt) ||
			strings.Contains(strings.ToLower(model.ModelId), srchTxt) {
			provider := strings.ToTitle(strings.Split(model.ModelId, "/")[0])
			index, ok := aiModelsGroupedWithProviderIndexMap[provider]
			if ok {
				aiModelsGroupedWithProvider[index].Models = append(aiModelsGroupedWithProvider[index].Models, model)
			} else {
				aiModelsGroupedWithProvider = append(aiModelsGroupedWithProvider, models.AIModelsProviderGrouped{
					Provider: provider,
					Models:   []models.AIModel{model},
				})
				aiModelsGroupedWithProviderIndexMap[provider] = len(aiModelsGroupedWithProvider) - 1
			}
		}
	}
	return aiModelsGroupedWithProvider
}
func (h *MainHandler) handleSessionChange(request *http.Request, data models.SessionChangeData) {
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)
	clientSignal.SessionId = data.Session.Id
	userSessionKey := h.helperService.GenerateUserSessionKey(data.UserId, clientSignal.UiSid)
	if userSession, userSessionExists := h.uisidMap.Load(userSessionKey); userSessionExists {
		dataBuffer := new(bytes.Buffer)
		pages.MainSection(data.ChatConversations).Render(context.Background(), dataBuffer)
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:           dataBuffer.String(),
			UseViewTransition: false,
			Mode:              datastar.WithModeOuter(),
		}
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			IsSignal: true,
			Content: `{sessionId:` + strconv.Itoa(data.Session.Id) + `,webSearch:` + strconv.FormatBool(data.Session.AllowWebSearch) +
				`,imageGeneration:` + strconv.FormatBool(data.Session.ImageGeneration) +
				`,messageIdToFetchImage:0,showMenu:false,showErrorMessage:false,showDeleteModal:false
					,sessionIdToDelete:0}`,
			UseViewTransition: true,
		}

		urlToReplace := `/` + strconv.Itoa(data.Session.Id)
		if strings.TrimSpace(data.SearchMenuText) != "" {
			urlToReplace += "?search_menu=" + data.SearchMenuText
		}
		// fmt.Printf("Replacing URL with: %s\n", urlToReplace)
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:  `window.history.replaceState({},"","` + urlToReplace + `")`,
			IsScript: true,
		}

		//make sure all before data are flushed before sending the markdown to html data
		// userSession.(chan models.LongSSEData) <- models.LongSSEData{
		// 	SendHeartBeat: true,
		// }

	}
	go h.helperService.ConvertConversationMarkdownToHtmlAndSendToUserSessionChannel(h.uisidMap, clientSignal, data.UserId)
}
func (h *MainHandler) HandleModelsSearch(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(h.userIdKey).(string)
	userExistsChannel := make(chan bool)
	go h.dbService.CheckUserExistsInTable(userId, userExistsChannel)
	if !<-userExistsChannel {
		http.Error(responseWriter, "Unauthorized", http.StatusUnauthorized)
		return
	}

	clientHintUserAgentMobileHeader := request.Header.Get("Sec-CH-UA-Mobile")
	userAgentHeader := request.UserAgent()

	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)

	aiModelsGroupedWithProvider := h.getAndTransformAIModels(clientSignal.SearchAiModel)
	userSessionKey := h.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)
	if userSession, userSessionExists := h.uisidMap.Load(userSessionKey); userSessionExists {
		dataBuffer := new(bytes.Buffer)
		components.ModelList(aiModelsGroupedWithProvider).Render(context.Background(), dataBuffer)
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:           dataBuffer.String(),
			UseViewTransition: !h.helperService.IsMobile(clientHintUserAgentMobileHeader, userAgentHeader),
			Mode:              datastar.WithModeOuter(),
		}
	}
}
