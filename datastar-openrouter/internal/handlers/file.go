package handlers

import (
	"bytes"
	"context"
	"datastar-openrouter/internal/models"
	"datastar-openrouter/internal/views/components"
	"datastar-openrouter/services"
	"encoding/base64"
	"fmt"
	"net/http"
	"os"
	"regexp"
	"strconv"

	"sync"

	"github.com/starfederation/datastar-go/datastar"
)

type FileHandler struct {
	uisidMap      *sync.Map
	helperService *services.HelperService
	dbService     *services.DBService
	userIdKey     string
	imgRegex      *regexp.Regexp
	pdfRegex      *regexp.Regexp
}

func NewFileHandler(uisidMap *sync.Map, helperService *services.HelperService, dbService *services.DBService) *FileHandler {
	imgRegex, err := regexp.Compile(os.Getenv("IMG_REGEX"))
	if err != nil {
		fmt.Printf("Error compiling IMG_REGEX: %v\n", err)
	}
	pdfRegex, err := regexp.Compile(os.Getenv("PDF_REGEX"))
	if err != nil {
		fmt.Printf("Error compiling PDF_REGEX: %v\n", err)
	}
	return &FileHandler{
		uisidMap:      uisidMap,
		helperService: helperService,
		dbService:     dbService,
		userIdKey:     os.Getenv("USER_ID_KEY"),
		imgRegex:      imgRegex,
		pdfRegex:      pdfRegex,
	}
}

func (h *FileHandler) HandleGetImage(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(h.userIdKey).(string)
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)
	userSessionKey := h.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)

	fileDataChannel := make(chan []models.ChatAttachment)
	go h.dbService.GetChatAttachmentsFileData(models.ChatAttachmentDataRequest{
		SessionId:      clientSignal.SessionId,
		ConversationId: clientSignal.ConversationIdToFetchImage,
		AttachmentId:   clientSignal.AttachmentIdToFetchImage,
		UserId:         userId,
	}, fileDataChannel)

	attachmentsWithFileData := <-fileDataChannel
	if len(attachmentsWithFileData) > 0 && attachmentsWithFileData[0].FileData != "" {
		imageDataBuffer := new(bytes.Buffer)
		components.ChatMessageImageDisplayOnHover(attachmentsWithFileData[0]).Render(context.Background(), imageDataBuffer)
		if userSession, userSessionExists := h.uisidMap.Load(userSessionKey); userSessionExists {
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				Content: imageDataBuffer.String(),
			}
			userSession.(chan models.LongSSEData) <- models.LongSSEData{
				IsSignal: true,
				Content: `{showImage_` + strconv.Itoa(clientSignal.AttachmentIdToFetchImage) + `:true,
							imageFetched_` + strconv.Itoa(clientSignal.AttachmentIdToFetchImage) + `:true}`,
			}
		}
	}
}

func (h *FileHandler) HandleFileUpload(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(h.userIdKey).(string)
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)
	if len(clientSignal.FileData) == 0 {
		http.Error(responseWriter, "Bad Request", http.StatusBadRequest)
		return
	}
	h.validateFileDataAndUpdateUI(userId, clientSignal)
}

func (h *FileHandler) HandleRemoveUploadedFile(responseWriter http.ResponseWriter, request *http.Request) {
	userId := request.Context().Value(h.userIdKey).(string)
	var clientSignal models.ClientSignals
	datastar.ReadSignals(request, &clientSignal)

	h.validateFileDataAndUpdateUI(userId, clientSignal)
}

func (h *FileHandler) validateFileDataAndUpdateUI(userId string, clientSignal models.ClientSignals) {
	userSessionKey := h.helperService.GenerateUserSessionKey(userId, clientSignal.UiSid)
	fileNames := []string{}
	if userSession, userSessionExists := h.uisidMap.Load(userSessionKey); userSessionExists {
		for idx, fileData := range clientSignal.FileData {
			if idx > 2 {
				break
			}

			fileDataForRegex := "data:" + fileData.Mime + ";base64," + fileData.Contents
			imgMatches := h.imgRegex.FindStringSubmatch(fileDataForRegex)
			pdfMatches := h.pdfRegex.FindStringSubmatch(fileDataForRegex)

			if (fileData.Mime == "application/pdf" && len(pdfMatches) != 2) ||
				(fileData.Mime != "application/pdf" && len(imgMatches) != 4) {
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content:  "{fileData:'',fileUploading:false}",
					IsSignal: true,
				}
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content: "Invalid file type. Please upload an file with type (JPG, PNG, WEBP, GIF, PDF)",
					IsError: true,
				}
				fileNames = []string{}
				return
			}

			decodedBytes, err := base64.StdEncoding.DecodeString(fileData.Contents)
			if err != nil || len(decodedBytes) > 6*1024*1024 {
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content:  "{fileData:'',fileUploading:false}",
					IsSignal: true,
				}
				userSession.(chan models.LongSSEData) <- models.LongSSEData{
					Content: "File too large. Please upload a file smaller than 6 MB.",
					IsError: true,
				}
				fileNames = []string{}
				return
			}
			fileNames = append(fileNames, fileData.Name)
		}
		fileNamesDisplayBuffer := new(bytes.Buffer)
		components.FileAttachmentDisplay(fileNames).Render(context.Background(), fileNamesDisplayBuffer)
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:           fileNamesDisplayBuffer.String(),
			Mode:              datastar.WithModeOuter(),
			UseViewTransition: true,
		}
		userSession.(chan models.LongSSEData) <- models.LongSSEData{
			Content:  "{fileUploading:false}",
			IsSignal: true,
		}
	}
}
