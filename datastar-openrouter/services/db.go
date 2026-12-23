package services

import (
	"database/sql"
	"datastar-openrouter/internal/models"
	"encoding/json"
	"fmt"
	"log"
	"os"
	"time"

	_ "github.com/tursodatabase/libsql-client-go/libsql"
)

type DBService struct {
	dbPool *sql.DB
}

func NewDBService() *DBService {
	dbUrl := os.Getenv("TURSO_DATABASE_URL")
	authToken := os.Getenv("TURSO_AUTH_TOKEN")
	url := fmt.Sprintf("%v?authToken=%v", dbUrl, authToken)

	dbPool, err := sql.Open("libsql", url)
	if err != nil {
		log.Fatalf("Critical: Could not open DB connection: %v", err)
	}

	// Verify the connection is actually working
	err = dbPool.Ping()
	if err != nil {
		log.Fatalf("Critical: Could not connect to Turso (Ping failed): %v", err)
	}

	dbPool.SetMaxOpenConns(25)
	dbPool.SetMaxIdleConns(10)

	return &DBService{dbPool: dbPool}
}

func (d *DBService) CheckUserExistsInTable(userId string, channel chan<- bool) {
	defer close(channel)
	rows, err := d.dbPool.Query("select 1 from users where user_Id=? LIMIT 1", userId)
	if err != nil {
		fmt.Printf("Failed to execute check user query: %v\n", err.Error())
		channel <- false
		return
	}
	defer rows.Close()
	id := 0
	for rows.Next() {
		if err := rows.Scan(&id); err != nil {
			fmt.Printf("Error scanning row:%v\n", err.Error())
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration:%v\n", err.Error())
	}
	if id != 0 {
		channel <- true
	} else {
		channel <- false
	}

}
func (d *DBService) InsertUser(userId string, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("INSERT INTO users (user_id,created_at) VALUES (?,?)", userId, time.Now().Unix())
	if err != nil {
		fmt.Printf("Failed to execute user insert query: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errInsert := result.RowsAffected()
	if errInsert != nil {
		fmt.Printf("Error getting rows affected for user insert: %v\n", errInsert.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) GetAllChatSessionsForJob(channel chan<- []models.ChatSession) {
	defer close(channel)
	var data []models.ChatSession = []models.ChatSession{}

	rows, err := d.dbPool.Query("SELECT session_id,title FROM chat_sessions")
	if err != nil {
		fmt.Printf("Failed to execute query in GetAllChatSessionsForJob: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item models.ChatSession

		if err := rows.Scan(&item.Id, &item.Title); err != nil {
			fmt.Printf("Error scanning row in GetAllChatSessionsForJob:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) GetAllAiModels(channel chan<- []models.AIModel) {
	defer close(channel)
	var data []models.AIModel = []models.AIModel{}

	rows, err := d.dbPool.Query("SELECT model_id,model_display_name,is_default,is_vision,is_image_generation FROM models ORDER BY sort_order")
	if err != nil {
		fmt.Printf("Failed to execute query in GetAllAiModels: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item models.AIModel

		if err := rows.Scan(&item.ModelId, &item.DisplayName, &item.IsDefault, &item.IsVision, &item.IsImageGeneration); err != nil {
			fmt.Printf("Error scanning row in GetAllAiModels:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in GetAllAiModels:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) GetActiveAiModels(channel chan<- []models.AIModel) {
	defer close(channel)
	var data []models.AIModel = []models.AIModel{}

	rows, err := d.dbPool.Query("SELECT model_id,model_display_name,is_default,is_vision,is_image_generation FROM models WHERE is_active=1 ORDER BY sort_order")
	if err != nil {
		fmt.Printf("Failed to execute query in GetActiveAiModels: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item models.AIModel

		if err := rows.Scan(&item.ModelId, &item.DisplayName, &item.IsDefault, &item.IsVision, &item.IsImageGeneration); err != nil {
			fmt.Printf("Error scanning row in GetActiveAiModels:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in GetActiveAiModels:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) GetChatSessions(userId string, channel chan<- []models.ChatSession) {
	defer close(channel)
	var data []models.ChatSession = []models.ChatSession{}

	rows, err := d.dbPool.Query("SELECT session_id,title,allow_web_search,img_generation FROM chat_sessions WHERE user_id = ? ORDER BY updated_at desc", userId)
	if err != nil {
		fmt.Printf("Failed to execute query in GetChatSessions: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item models.ChatSession

		if err := rows.Scan(&item.Id, &item.Title, &item.AllowWebSearch, &item.ImageGeneration); err != nil {
			fmt.Printf("Error scanning row in GetChatSessions:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in GetChatSessions:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) SearchChatSessions(userId string, searchVector []float32, channel chan<- []models.ChatSession) {
	defer close(channel)
	var data []models.ChatSession = []models.ChatSession{}
	if len(searchVector) == 0 {
		fmt.Printf("Ignoring search title due to empty vector\n")
		channel <- data
		return
	}

	vectorStrBytes, err := json.Marshal(searchVector)
	if err != nil {
		fmt.Printf("Error marshalling search title query vector in SearchChatSessions: %v\n", err.Error())
		channel <- data
		return
	}
	vectorStr := string(vectorStrBytes)
	rows, err := d.dbPool.Query(`WITH search AS (
								SELECT vector32(?) as vec
							  )
							  SELECT cs.session_id,cs.title,cs.allow_web_search 
							  FROM chat_sessions cs
							  CROSS JOIN search
							  WHERE cs.user_id = ? 
							  AND vector_distance_cos(cs.title_vector, search.vec) < 0.8 
							  ORDER BY vector_distance_cos(cs.title_vector, search.vec) LIMIT 20`, vectorStr, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in SearchChatSessions: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()

	for rows.Next() {
		var item models.ChatSession

		if err := rows.Scan(&item.Id, &item.Title, &item.AllowWebSearch); err != nil {
			fmt.Printf("Error scanning row in SearchChatSessions:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in SearchChatSessions:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) InsertChatSession(userId string, data models.ChatSession, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("INSERT INTO chat_sessions (user_id,title,allow_web_search,img_generation,created_at) VALUES (?, ?,?,?,?)", userId, data.Title, data.AllowWebSearch, data.ImageGeneration, time.Now().Unix())
	if err != nil {
		fmt.Printf("Failed to execute query in InsertChatSession: %v\n", err.Error())
		channel <- 0
		return
	}
	newId, errInsertId := result.LastInsertId()
	if errInsertId != nil {
		fmt.Printf("Error getting last inserted id in InsertChatSession: %v\n", errInsertId.Error())
		channel <- 0
		return
	}
	channel <- int(newId)
}

func (d *DBService) UpdateChatSessionTitle(userId string, data models.ChatSession, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET title = ? WHERE session_id = ? AND  user_id = ?", data.Title, data.Id, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionTitle: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error updating title in UpdateChatSessionTitle: %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}

func (d *DBService) UpdateChatSessionTitleVector(sessionId int, titleVector []float32, channel chan<- int) {
	defer close(channel)
	if len(titleVector) == 0 {
		fmt.Printf("Ignoring title vector update for session id: %d due to empty vector\n", sessionId)
		channel <- 0
		return
	}

	vectorStrBytes, err := json.Marshal(titleVector)
	if err != nil {
		fmt.Printf("Error marshalling title vector: %v\n", err.Error())
		channel <- 0
		return
	}
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET title_vector = vector32(?) WHERE session_id = ?", string(vectorStrBytes), sessionId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionTitleVector: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error updating title vector in UpdateChatSessionTitleVector : %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	// fmt.Printf("Updated title vector for session id: %d\n", sessionId)
	channel <- int(rowsAffected)
}
func (d *DBService) UpdateChatSessionAllowWebSearch(userId string, sessionId int, webSearch bool, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET allow_web_search = ? WHERE session_id = ? AND  user_id = ?", webSearch, sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionAllowWebSearch: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error updating allow_web_search in UpdateChatSessionAllowWebSearch: %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) UpdateChatSessionImageGeneration(userId string, sessionId int, imageGeneration bool, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET img_generation = ? WHERE session_id = ? AND  user_id = ?", imageGeneration, sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionImageGeneration: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error updating image generation flag in UpdateChatSessionImageGeneration: %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) UpdateChatSessionUpdatedAt(userId string, sessionId int, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET updated_at = ? WHERE session_id = ? AND  user_id = ?", time.Now().Unix(), sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionUpdatedAt: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error updating updated_at in UpdateChatSessionUpdatedAt: %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) DeleteChatSession(userId string, sessionId int, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("DELETE FROM chat_sessions WHERE session_id = ? AND  user_id = ?", sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in DeleteChatSession: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	if errUpdate != nil {
		fmt.Printf("Error deleting Chat Session in DeleteChatSession : %v\n", errUpdate.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) UpdateChatSessionsUserId(fromUserId string, toUserId string, channel chan<- int) {
	defer close(channel)
	// fmt.Printf("Updating chat sessions from userId: %s to userId: %s\n", fromUserId, toUserId)
	result, err := d.dbPool.Exec("UPDATE chat_sessions SET user_id = ? WHERE user_id = ? ", toUserId, fromUserId)
	if err != nil {
		fmt.Printf("Failed to execute query in UpdateChatSessionsUserId: %v\n", err.Error())
		channel <- -1
		return
	}
	rowsAffected, errUpdate := result.RowsAffected()
	// fmt.Printf("Rows affected in UpdateChatSessionsUserId: %d\n", rowsAffected)
	if errUpdate != nil {
		// fmt.Printf("Error updating user ID in UpdateChatSessionsUserId: %v\n", errUpdate.Error())
		channel <- -1
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) GetChatConversationsWithoutContent(userId string, sessionId int, channel chan<- []models.ChatConversation) {
	defer close(channel)
	var data []models.ChatConversation = []models.ChatConversation{}
	rows, err := d.dbPool.Query(`SELECT DISTINCT chat_conversations.conversation_id,chat_conversations.session_id,role,model_id,
								COALESCE(chat_attachments.file_name,''),COALESCE(chat_attachments.attachment_id,0) 
								FROM chat_conversations 
								INNER JOIN chat_sessions 
								ON chat_sessions.session_id=chat_conversations.session_id 
								LEFT JOIN chat_attachments
								ON chat_attachments.conversation_id=chat_conversations.conversation_id
								WHERE chat_sessions.session_id = ? AND user_id=? ORDER BY timestamp`, sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in GetChatConversationsWithoutContent: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()
	conversationIdToDataIndexMap := make(map[int]int)
	for rows.Next() {
		var item struct {
			Id           int
			SessionId    int
			Role         string
			ModelId      string
			FileName     string
			AttachmentId int
		}

		if err := rows.Scan(&item.Id, &item.SessionId, &item.Role, &item.ModelId, &item.FileName, &item.AttachmentId); err != nil {
			fmt.Printf("Error scanning row in GetChatConversations:%v\n", err.Error())
		} else {
			if idx, ok := conversationIdToDataIndexMap[item.Id]; ok && item.FileName != "" && item.AttachmentId != 0 {
				if data[idx].Attachments == nil {
					data[idx].Attachments = []models.ChatAttachment{}
				}
				data[idx].Attachments = append(data[idx].Attachments, models.ChatAttachment{
					ConversationId: item.Id,
					FileName:       item.FileName,
					AttachmentId:   item.AttachmentId,
				})
			} else {
				chatConversationItem := models.ChatConversation{
					Id:        item.Id,
					SessionId: item.SessionId,
					Role:      item.Role,
					ModelId:   item.ModelId,
				}
				if item.FileName != "" && item.AttachmentId != 0 {
					chatConversationItem.Attachments = []models.ChatAttachment{
						{
							ConversationId: item.Id,
							FileName:       item.FileName,
							AttachmentId:   item.AttachmentId,
						},
					}
				}
				data = append(data, chatConversationItem)
				conversationIdToDataIndexMap[item.Id] = len(data) - 1
			}
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in GetChatConversationsWithoutContent:%v\n", err.Error())
	}
	channel <- data
}
func (d *DBService) GetChatConversations(userId string, sessionId int, channel chan<- []models.ChatConversation) {
	defer close(channel)
	var data []models.ChatConversation = []models.ChatConversation{}
	rows, err := d.dbPool.Query(`SELECT DISTINCT chat_conversations.conversation_id,chat_conversations.session_id,content,role,model_id,
								COALESCE(chat_attachments.file_name,''),COALESCE(chat_attachments.attachment_id,0) 
								FROM chat_conversations 
								INNER JOIN chat_sessions 
								ON chat_sessions.session_id=chat_conversations.session_id 
								LEFT JOIN chat_attachments
								ON chat_attachments.conversation_id=chat_conversations.conversation_id
								WHERE chat_sessions.session_id = ? AND user_id=? ORDER BY timestamp`, sessionId, userId)
	if err != nil {
		fmt.Printf("Failed to execute query in GetChatConversations: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()
	conversationIdToDataIndexMap := make(map[int]int)
	for rows.Next() {
		var item struct {
			Id           int
			SessionId    int
			Content      string
			Role         string
			ModelId      string
			FileName     string
			AttachmentId int
		}

		if err := rows.Scan(&item.Id, &item.SessionId, &item.Content, &item.Role, &item.ModelId, &item.FileName, &item.AttachmentId); err != nil {
			fmt.Printf("Error scanning row in GetChatConversations:%v\n", err.Error())
		} else {
			if idx, ok := conversationIdToDataIndexMap[item.Id]; ok && item.FileName != "" && item.AttachmentId != 0 {
				if data[idx].Attachments == nil {
					data[idx].Attachments = []models.ChatAttachment{}
				}
				data[idx].Attachments = append(data[idx].Attachments, models.ChatAttachment{
					ConversationId: item.Id,
					FileName:       item.FileName,
					AttachmentId:   item.AttachmentId,
				})
			} else {
				chatConversationItem := models.ChatConversation{
					Id:        item.Id,
					SessionId: item.SessionId,
					Content:   item.Content,
					Role:      item.Role,
					ModelId:   item.ModelId,
				}
				if item.FileName != "" && item.AttachmentId != 0 {
					chatConversationItem.Attachments = []models.ChatAttachment{
						{
							ConversationId: item.Id,
							FileName:       item.FileName,
							AttachmentId:   item.AttachmentId,
						},
					}
				}
				data = append(data, chatConversationItem)
				conversationIdToDataIndexMap[item.Id] = len(data) - 1
			}
		}
	}

	if err := rows.Err(); err != nil {
		fmt.Printf("Error during rows iteration in GetChatConversations:%v\n", err.Error())
	}
	channel <- data
}

func (d *DBService) InsertChatConversation(data models.ChatConversation, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("INSERT INTO chat_conversations (session_id,content,role,model_id,timestamp) VALUES (?, ?,?,?,?)", data.SessionId, data.Content, data.Role, data.ModelId, time.Now().Unix())
	if err != nil {
		fmt.Printf("Failed to execute query in InsertChatConversation: %v\n", err.Error())
		channel <- 0
		return
	}
	newId, errInsertId := result.LastInsertId()
	if errInsertId != nil {
		fmt.Printf("Error getting last inserted id in InsertChatConversation: %v\n", errInsertId.Error())
		channel <- 0
		return
	}
	channel <- int(newId)
}
func (d *DBService) UpdateMessageChatConversation(data models.UpdateChatConversation, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("UPDATE chat_conversations SET content= ?,model_id=? WHERE  conversation_id=?", data.Content, data.ModelId, data.Id)
	if err != nil {
		fmt.Printf("Failed to execute query in UpateMessageChatConversation: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		fmt.Printf("Error updating chat conversation in UpateMessageChatConversation: %v\n", err.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}

func (d *DBService) DeleteMessageChatConversation(conversationId int, channel chan<- int) {
	defer close(channel)
	result, err := d.dbPool.Exec("DELETE FROM chat_conversations WHERE  conversation_id=?", conversationId)
	if err != nil {
		fmt.Printf("Failed to execute query in DeleteMessageChatConversation: %v\n", err.Error())
		channel <- 0
		return
	}
	rowsAffected, err := result.RowsAffected()
	if err != nil {
		fmt.Printf("Error deleting chat conversation in DeleteMessageChatConversation: %v\n", err.Error())
		channel <- 0
		return
	}
	channel <- int(rowsAffected)
}
func (d *DBService) DeleteMessageChatConversationForRetry(data models.DeleteChatConversationsAfterAId, channel chan<- []int) {
	defer close(channel)
	returnIds := []int{}

	rows, err := d.dbPool.Query("SELECT conversation_id FROM chat_conversations WHERE session_id=? AND conversation_id>? ORDER BY conversation_id", data.SessionId, data.ConversationIdAfterWhichDelete)
	if err != nil {
		fmt.Printf("Failed to execute query in DeleteMessageChatConversationForRetry: %v\n", err.Error())
		channel <- returnIds
		return
	}
	defer rows.Close()
	for rows.Next() {
		var conversationId int
		if err := rows.Scan(&conversationId); err != nil {
			fmt.Printf("Error scanning row in DeleteMessageChatConversationForRetry:%v\n", err.Error())
		} else {
			returnIds = append(returnIds, conversationId)
		}
	}
	if err := rows.Err(); err != nil {
		fmt.Printf("Error iterating rows in DeleteMessageChatConversationForRetry: %v\n", err.Error())
		channel <- returnIds
		return
	}
	result, err := d.dbPool.Exec("DELETE FROM chat_conversations  WHERE session_id=? AND conversation_id>? ", data.SessionId, data.ConversationIdAfterWhichDelete)
	if err != nil {
		fmt.Printf("Failed to execute query in DeleteMessageChatConversationForRetry: %v\n", err.Error())
		channel <- []int{}
		return
	}
	_, err = result.RowsAffected()
	if err != nil {
		fmt.Printf("Error deleting chat conversations in DeleteMessageChatConversationForRetry: %v\n", err.Error())
		channel <- []int{}
		return
	}
	channel <- returnIds
}
func (d *DBService) InsertChatAttachments(data []models.ChatAttachment, channel chan<- map[int]int) {
	defer close(channel)
	attachmentIdxToNewIdMap := map[int]int{}
	for idx, attachment := range data {
		result, err := d.dbPool.Exec("INSERT INTO chat_attachments (conversation_id,file_name,file_data) VALUES (?, ?,?)", attachment.ConversationId, attachment.FileName, attachment.FileData)
		if err != nil {
			fmt.Printf("Failed to execute query in InsertChatAttachment: %v\n", err.Error())
		} else {
			newIdInLoop, errInsertId := result.LastInsertId()
			if errInsertId != nil {
				fmt.Printf("Error getting last inserted id in InsertChatAttachment: %v\n", errInsertId.Error())
			} else {
				attachmentIdxToNewIdMap[idx] = int(newIdInLoop)
			}
		}
	}
	channel <- attachmentIdxToNewIdMap
}
func (d *DBService) GetChatAttachmentsFileData(request models.ChatAttachmentDataRequest, channel chan<- []models.ChatAttachment) {
	defer close(channel)
	var data []models.ChatAttachment = []models.ChatAttachment{}
	var rows *sql.Rows
	var err error
	switch {
	case request.ConversationId != 0 && request.AttachmentId != 0:
		rows, err = d.dbPool.Query(`SELECT DISTINCT chat_attachments.file_name,chat_attachments.attachment_id,
								chat_attachments.file_data,chat_attachments.conversation_id 
								FROM chat_conversations 
								INNER JOIN chat_sessions 
								ON chat_sessions.session_id=chat_conversations.session_id 
								INNER JOIN chat_attachments
								ON chat_attachments.conversation_id=chat_conversations.conversation_id
								WHERE chat_attachments.attachment_id= ? AND chat_conversations.conversation_id= ? AND 
								chat_sessions.session_id = ? AND user_id=?`,
			request.AttachmentId, request.ConversationId, request.SessionId, request.UserId)
	case request.ConversationId != 0:
		rows, err = d.dbPool.Query(`SELECT DISTINCT chat_attachments.file_name,chat_attachments.attachment_id,
								chat_attachments.file_data,chat_attachments.conversation_id 
								FROM chat_conversations 
								INNER JOIN chat_sessions 
								ON chat_sessions.session_id=chat_conversations.session_id 
								INNER JOIN chat_attachments
								ON chat_attachments.conversation_id=chat_conversations.conversation_id
								WHERE chat_conversations.conversation_id= ? AND 
								chat_sessions.session_id = ? AND user_id=?`,
			request.ConversationId, request.SessionId, request.UserId)
	default:
		rows, err = d.dbPool.Query(`SELECT DISTINCT chat_attachments.file_name,chat_attachments.attachment_id,
								chat_attachments.file_data,chat_attachments.conversation_id 
								FROM chat_conversations 
								INNER JOIN chat_sessions 
								ON chat_sessions.session_id=chat_conversations.session_id 
								INNER JOIN chat_attachments
								ON chat_attachments.conversation_id=chat_conversations.conversation_id
								WHERE chat_sessions.session_id = ? AND user_id=?`,
			request.SessionId, request.UserId)

	}
	if err != nil {
		fmt.Printf("Failed to execute query in GetChatAttachmentsFileData: %v\n", err.Error())
		channel <- data
		return
	}
	defer rows.Close()
	for rows.Next() {
		var item models.ChatAttachment

		if err := rows.Scan(&item.FileName, &item.AttachmentId, &item.FileData, &item.ConversationId); err != nil {
			fmt.Printf("Error scanning row in GetChatAttachmentsFileData:%v\n", err.Error())
		} else {
			data = append(data, item)
		}
	}
	channel <- data
}
