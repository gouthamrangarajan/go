package server

import (
	"bytes"
	"context"
	"datastar-grocery/components"
	"datastar-grocery/models"
	"datastar-grocery/services"
	openrouter "datastar-grocery/services/open-router"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/google/uuid"
	"github.com/starfederation/datastar-go/datastar"
	"golang.org/x/crypto/bcrypt"
)

type Router struct {
	changeSignalMap      sync.Map
	sort                 atomic.Value
	openRouterClient     *openrouter.Client
	dbClient             *services.DBService
	authorizationService *services.AuthorizationService
}

func NewRouter() *Router {
	return &Router{
		changeSignalMap:      sync.Map{},
		openRouterClient:     openrouter.NewClient(),
		dbClient:             services.NewDBService(),
		authorizationService: services.NewAuthorizationService(),
	}
}

func (r *Router) HttpHandler() http.Handler {
	router := chi.NewRouter()
	router.Use(middleware.Logger)
	router.Use(middleware.Recoverer)
	router.Use(middleware.Compress(5))
	router.Use(middleware.RealIP)
	router.Use(r.authorizationService.ChiMiddleware)
	router.Get("/", r.MainPageWithChi)
	router.Get("/items", r.GroceryItemList)
	router.Get("/sort", r.GroceryItemListChangeSort)
	router.Post("/login", r.Login)
	router.Post("/add", r.AddGroceryItem)
	router.Post("/delete", r.RemoveGroceryItem)
	router.Post("/increment", r.IncrementGroceryItemQuantity)
	router.Post("/decrement", r.DecrementGroceryItemQuantity)
	router.Post("/complete", r.ToggleCompleteGroceryItem)
	router.Get("/assets/*", func(responseWriter http.ResponseWriter, request *http.Request) {
		http.StripPrefix("/assets/", http.FileServer(http.Dir("assets/"))).ServeHTTP(responseWriter, request)
	})
	return router
}

func (r *Router) MainPageWithChi(writer http.ResponseWriter, request *http.Request) {
	sort := request.URL.Query().Get("sort")
	suggestions := request.URL.Query().Get("suggestions")
	model := models.MainElData{Location: os.Getenv("LOCATION"), Sort: sort, Suggestions: suggestions, SId: uuid.NewString()}
	components.MainEl(model).Render(request.Context(), writer)
}

func (r *Router) Login(writer http.ResponseWriter, request *http.Request) {
	hashedTokenFromConfig := os.Getenv("TOKEN")
	token := request.FormValue("token")
	sort := request.FormValue("sort")
	suggestions := request.FormValue("suggestions")
	compareErr := bcrypt.CompareHashAndPassword([]byte(hashedTokenFromConfig), []byte(token))
	if compareErr != nil {
		sse := datastar.NewSSE(writer, request)
		sse.PatchElementTempl(components.LoginFormErrMsg(), datastar.WithUseViewTransitions(true))
		return
	}
	cookie, err := r.authorizationService.GenerateUserIdCookie()
	if err == nil {
		http.SetCookie(writer, &cookie)
	}
	sse := datastar.NewSSE(writer, request)
	model := models.MainElData{Location: os.Getenv("LOCATION"), Sort: sort, Suggestions: suggestions, SId: uuid.NewString()}
	r.changeSignalMap.Store(model.SId, make(chan models.LongSSEChannelData))
	sse.PatchElementTempl(components.SectionEl(model), datastar.WithUseViewTransitions(true))
}
func (r *Router) GroceryItemList(writer http.ResponseWriter, request *http.Request) {
	var ClientSignals models.ClientSignals
	datastar.ReadSignals(request, &ClientSignals)
	// fmt.Printf("ClientSignals: %v\n", ClientSignals)

	writer.Header().Set("Content-Type", "text/event-stream")
	writer.Header().Set("Cache-Control", "no-cache")
	writer.Header().Set("Connection", "keep-alive")
	// This header tells Nginx/Railway Proxy not to buffer the stream
	writer.Header().Set("X-Accel-Buffering", "no")

	sse := datastar.NewSSE(writer, request)
	// sort := r.URL.Query().Get("sort")

	groceries := r.dbClient.GetGroceryList(r.getSort())
	items, _ := r.tranformGroceryList(groceries, false)
	sse.PatchElementTempl(components.ItemsUL(items), datastar.WithUseViewTransitions(true))
	sse.PatchSignals([]byte("{_loadingItems:false}"))
	sse.PatchSignals([]byte("{showErrorMessage:false}"))

	session := make(chan models.LongSSEChannelData)
	r.changeSignalMap.Store(ClientSignals.SId, session)
	defer r.changeSignalMap.CompareAndDelete(ClientSignals.SId, session)

	for {
		select {
		case <-request.Context().Done():
			return

		case data := <-session:
			if sessionInMap, ok := r.changeSignalMap.Load(ClientSignals.SId); !ok || sessionInMap != session {
				return
			}
			if data.IsSignal {
				sse.PatchSignals([]byte(data.Content))
			} else if data.FullRefresh {
				groceries := r.dbClient.GetGroceryList(data.SortVal)
				items, _ := r.tranformGroceryList(groceries, false)
				sse.PatchElementTempl(components.ItemsUL(items), datastar.WithUseViewTransitions(true))
			} else {
				sse.PatchElements(data.Content, datastar.WithUseViewTransitions(true))
			}
		}
	}
}
func (r *Router) GroceryItemListChangeSort(writer http.ResponseWriter, request *http.Request) {
	sortVal := request.URL.Query().Get("sort")
	r.setSort(sortVal)
	r.sendSignalToChangeChannels(models.LongSSEChannelData{FullRefresh: true, SortVal: sortVal})
}
func (r *Router) AddGroceryItem(writer http.ResponseWriter, request *http.Request) {
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	databaseUrl := os.Getenv("TURSO_DATABASE_URL")
	newItem := strings.Trim(request.FormValue("item"), " ")

	aiChannel := make(chan string)
	r.callOpenRouter(newItem, aiChannel)
	newItemChannel := make(chan int)
	go r.dbClient.InsertGroceryItemViaChannel(databaseUrl, authToken, newItem, 1, newItemChannel)
	rowsAffected := <-newItemChannel
	if rowsAffected != 0 {
		r.sendSignalToChangeChannels(models.LongSSEChannelData{FullRefresh: true, SortVal: r.getSort()})
	}
	if strings.Contains(newItem, " ") {
		newItem = strings.Split(newItem, " ")[0]
		r.sendSignalToChangeChannels(models.LongSSEChannelData{Content: "{_newItem:'" + newItem + "'}", IsSignal: true})
	} else {
		r.sendSignalToChangeChannels(models.LongSSEChannelData{Content: "{_newItem:''}", IsSignal: true})
	}

	aiResult := <-aiChannel
	aiSuggestionBuffer := new(bytes.Buffer)
	components.AiSuggestions(aiResult).Render(context.Background(), aiSuggestionBuffer)
	r.sendSignalToChangeChannels(models.LongSSEChannelData{Content: aiSuggestionBuffer.String()})

}
func (r *Router) RemoveGroceryItem(writer http.ResponseWriter, request *http.Request) {
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	databaseUrl := os.Getenv("TURSO_DATABASE_URL")
	id, err := strconv.Atoi(request.FormValue("id"))
	if err == nil {
		channel := make(chan int)
		go r.dbClient.DeleteGroceryItemViaChannel(databaseUrl, authToken, id, channel)
		rowsAffected := <-channel
		if rowsAffected != 0 {
			r.sendSignalToChangeChannels(models.LongSSEChannelData{FullRefresh: true, SortVal: r.getSort()})
		}
	}
	//handle errror
	writer.WriteHeader(http.StatusOK)
}
func (r *Router) IncrementGroceryItemQuantity(writer http.ResponseWriter, request *http.Request) {
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	databaseUrl := os.Getenv("TURSO_DATABASE_URL")
	id, IdErr := strconv.Atoi(request.FormValue("id"))
	currentQuantity, QuantityErr := strconv.Atoi(request.FormValue("currentQuantity"))
	if IdErr != nil || QuantityErr != nil {
		return
	}
	currentQuantity += 1
	channel := make(chan int)
	go r.dbClient.UpdateQuantityGroceryItemViaChannel(databaseUrl, authToken, id, currentQuantity, channel)
	rowsAffected := <-channel
	if rowsAffected != 0 {
		displayBuff := new(bytes.Buffer)
		components.ItemQuantityDisplay(id, currentQuantity).Render(context.Background(), displayBuff)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: displayBuff.String(),
		})
		inputBuff1 := new(bytes.Buffer)
		components.IncreaseQuantityFormInput(id, currentQuantity).Render(context.Background(), inputBuff1)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: inputBuff1.String(),
		})
		inputBuff2 := new(bytes.Buffer)
		components.DecreaseQuantityFormInput(id, currentQuantity).Render(context.Background(), inputBuff2)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: inputBuff2.String(),
		})
	}

}
func (r *Router) DecrementGroceryItemQuantity(writer http.ResponseWriter, request *http.Request) {
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	databaseUrl := os.Getenv("TURSO_DATABASE_URL")
	id, IdErr := strconv.Atoi(request.FormValue("id"))
	currentQuantity, QuantityErr := strconv.Atoi(request.FormValue("currentQuantity"))
	if IdErr != nil || QuantityErr != nil {
		return
	}
	currentQuantity -= 1
	if currentQuantity < 1 {
		currentQuantity = 1
	}
	channel := make(chan int)
	go r.dbClient.UpdateQuantityGroceryItemViaChannel(databaseUrl, authToken, id, currentQuantity, channel)
	rowsAffected := <-channel
	if rowsAffected != 0 {
		displayBuff := new(bytes.Buffer)
		components.ItemQuantityDisplay(id, currentQuantity).Render(context.Background(), displayBuff)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: displayBuff.String(),
			SortVal: r.getSort(),
		})
		inputBuff1 := new(bytes.Buffer)
		components.DecreaseQuantityFormInput(id, currentQuantity).Render(context.Background(), inputBuff1)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: inputBuff1.String(),
		})
		inputBuff2 := new(bytes.Buffer)
		components.IncreaseQuantityFormInput(id, currentQuantity).Render(context.Background(), inputBuff2)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: inputBuff2.String(),
		})
	}

}

func (r *Router) ToggleCompleteGroceryItem(writer http.ResponseWriter, request *http.Request) {
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	databaseUrl := os.Getenv("TURSO_DATABASE_URL")
	id, err := strconv.Atoi(request.FormValue("id"))
	if err != nil {
		return
	}

	groceryItemChannel := make(chan models.Grocery)
	go r.dbClient.GetGroceryListItemViaChannel(databaseUrl, authToken, id, groceryItemChannel)
	groceryModelItem := <-groceryItemChannel
	item := r.transformGrocery(groceryModelItem)
	updateChannel := make(chan int)
	go r.dbClient.UpdateCompletedFieldGroceryItemViaChannel(databaseUrl, authToken, id, !groceryModelItem.Completed, updateChannel)
	rowsAffected := <-updateChannel
	if rowsAffected != 0 {
		groceryModelItem.Completed = !groceryModelItem.Completed
		item.Completed = !item.Completed
		buff := new(bytes.Buffer)
		components.ItemNameDisplay(item).Render(context.Background(), buff)
		r.sendSignalToChangeChannels(models.LongSSEChannelData{
			Content: buff.String(),
			SortVal: r.getSort(),
		})
	}

}

func (r *Router) tranformGroceryList(list []models.Grocery, animateAllItems bool) ([]components.Item, map[int]int) {
	items := []components.Item{}
	itemIdToIndexMap := make(map[int]int)
	for _, grocery := range list {
		item := r.transformGrocery(grocery)
		if animateAllItems {
			item.AnimationClass = "animate-slide-down"
		}
		items = append(items, item)
		itemIdToIndexMap[grocery.Id] = len(items) - 1
	}
	return items, itemIdToIndexMap
}

func (r *Router) transformGrocery(grocery models.Grocery) components.Item {
	return components.Item{Id: grocery.Id, Name: grocery.Description, Quantity: grocery.Quantity, Completed: grocery.Completed, AnimationClass: ""}
}
func (r *Router) callOpenRouter(item string, channel chan<- string) {
	model := os.Getenv("OPENROUTER_API_MODEL")
	noOfItemsToSuggest := os.Getenv("OPENROUTER_API_NUMBER_OF_ITEMS_TO_SUGGEST")

	prompt := fmt.Sprintf("Give %v items for grocery similar to %v in the format: 'item 1, item 2, item 3'. Do not give me the same item in different variations.If the item provided is not grocery do not suggest any items.", noOfItemsToSuggest, item)

	request := openrouter.OpenRouterRequest{
		Model: model,
		Messages: append([]openrouter.OpenRouterRequestMessage{},
			openrouter.OpenRouterRequestMessage{Role: "user", Content: prompt}),
	}
	go r.openRouterClient.CallOpenRouter(request, channel)
}
func (r *Router) callOpenAI(item string, channel chan<- string) {
	url := os.Getenv("OPENAI_API_URL")
	key := os.Getenv("OPENAI_API_KEY")
	model := os.Getenv("OPENAI_API_MODEL")
	noOfItemsToSuggest := os.Getenv("OPENAI_API_NUMBER_OF_ITEMS_TO_SUGGEST")

	prompt := fmt.Sprintf("Give %v items for grocery similar to %v in the format: 'item 1, item 2, item 3'. Do not give me the same item in different variations.If the item provided is not grocery do not suggest any items.", noOfItemsToSuggest, item)

	request := services.OpenAIAPIRequest{
		Model: model,
		Messages: append([]services.OpenAIAPIRequestMessageField{},
			services.OpenAIAPIRequestMessageField{Role: "user", Content: prompt}),
	}
	go services.CallOpenAIViaChannel(url, key, request, channel)
}

func (r *Router) sendSignalToChangeChannels(data models.LongSSEChannelData) {
	r.changeSignalMap.Range(func(key, value any) bool {
		channel := value.(chan models.LongSSEChannelData)
		channel <- data
		return true
	})
}

func (r *Router) setSort(val string) {
	r.sort.Store(val)
}

func (r *Router) getSort() string {
	if r.sort.Load() == nil {
		return ""
	}
	return r.sort.Load().(string)
}
