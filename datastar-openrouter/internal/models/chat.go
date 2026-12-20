package models

type ChatSession struct {
	Id              int
	Title           string
	TitleVector     []float32
	AllowWebSearch  bool
	ImageGeneration bool
}
type ChatConversation struct {
	Id          int
	SessionId   int
	Content     string
	Role        string
	ModelId     string
	Attachments []ChatAttachment
}

type UpdateChatConversation struct {
	Id       int
	Content  string
	ModelId  string
	FileData string
	FileName string
}

type AIModel struct {
	ModelId           string
	DisplayName       string
	IsDefault         bool
	IsVision          bool
	IsImageGeneration bool
}

type DeleteChatConversationsAfterAId struct {
	SessionId                      int
	ConversationIdAfterWhichDelete int
	UserId                         string
}

type GetConversationRequest struct {
	UserId         string
	ConversationId int
	SessionId      int
}

type ChatAttachment struct {
	AttachmentId   int
	ConversationId int
	FileName       string
	FileData       string
}
