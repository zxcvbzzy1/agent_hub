// Package interfaces 是 infra 对外提供的统一接口层。业务只调用这里的接口，看不到具体实现。
//
// 接口和数据里不能出现 MongoDB、Redis 或 protobuf 的类型。除特别说明外，查不到数据时返回 fault.NotFound。
package interfaces

import (
	"context"
	"encoding/json"
	"time"

	"agenthub/internal/shared/clock"
	"agenthub/internal/shared/fault"
)

var (
	// ErrUsernameTaken 表示用户名已被注册。
	ErrUsernameTaken = fault.Invalid("用户名已存在")
	// ErrEmailTaken 表示邮箱已被注册。
	ErrEmailTaken = fault.Invalid("邮箱已存在")
)

// UserRecord 是保存的用户。
type UserRecord struct {
	ID           string
	Username     string
	Email        string
	DisplayName  string
	AvatarURL    string
	PasswordHash string
	CreatedAt    time.Time
	UpdatedAt    time.Time
}

// UserRepository 保存用户。用户名或邮箱重复时，Create 返回 ErrUsernameTaken 或 ErrEmailTaken。
type UserRepository interface {
	Create(ctx context.Context, user UserRecord) error
	FindByID(ctx context.Context, id string) (UserRecord, error)
	FindByLogin(ctx context.Context, login string) (UserRecord, error)
}

// SessionRecord 是一次登录。只保存令牌摘要，不保存令牌本身。
type SessionRecord struct {
	TokenHash string
	UserID    string
	ExpiresAt time.Time
	CreatedAt time.Time
}

// SessionRepository 按令牌摘要保存登录会话。
type SessionRepository interface {
	Create(ctx context.Context, session SessionRecord) error
	Find(ctx context.Context, tokenHash string) (SessionRecord, error)
	Delete(ctx context.Context, tokenHash string) error
}

// DirectoryRecord 是会话的工作目录。
type DirectoryRecord struct {
	// Path 是 agent_flow 所在机器上的已有目录，由用户指定。
	Path string
	// CustomID 是 Path 登记后的编号；ManagedID 是系统创建的目录，第一次使用时才创建。
	CustomID  string
	ManagedID string
}

// ConversationRecord 是保存的会话。
type ConversationRecord struct {
	ID             string
	Title          string
	OwnerID        string
	LeadAgentID    string
	MemberAgentIDs []string
	Mode           string
	Workspace      DirectoryRecord
	MemoryWrite    bool
	Knowledge      KnowledgeScope
	AvatarURL      string
	// OriginID 是通过对话创建这个会话的来源会话，用户自己新建的为空。
	OriginID string
	// Dispatched 表示由来源会话的主智能体派发，任务的结果要送回来源会话。
	Dispatched bool
	Pinned     bool
	PinnedAt   clock.Seconds
	Archived   bool
	ArchivedAt clock.Seconds
	Deleting   bool
	CreatedAt  clock.Seconds
	UpdatedAt  clock.Seconds
}

// ConversationRepository 保存会话。已经标记删除的会话，只有 GetDeleting 和 ListDeleting 能读到。
type ConversationRepository interface {
	Insert(ctx context.Context, record ConversationRecord) error
	FindOwned(ctx context.Context, id, ownerID string) (ConversationRecord, error)
	ListOwned(ctx context.Context, ownerID string) ([]ConversationRecord, error)
	// Update 保存用户可以修改的设置，不包括工作目录和活动时间。
	Update(ctx context.Context, record ConversationRecord) error
	SetDirectory(ctx context.Context, id, path, workspaceID string) error
	// SetManagedWorkspace 只在还没有目录时写入，返回最终使用的编号。
	SetManagedWorkspace(ctx context.Context, id, workspaceID string) (string, error)
	// Touch 更新最近活动时间，不会改成更早的时间。
	Touch(ctx context.Context, id string, at clock.Seconds) error
	// RemoveAgent 把智能体从用户的会话设置里去掉。
	RemoveAgent(ctx context.Context, ownerID, agentID string) error
	// Detach 让来源会话派发的子会话变成普通会话。
	Detach(ctx context.Context, ownerID, originID string) error
	// WorkspaceInUse 判断除 exceptID 以外，还有没有会话使用这个工作目录。
	WorkspaceInUse(ctx context.Context, ownerID, workspaceID, exceptID string) (bool, error)
	MarkDeleting(ctx context.Context, id string) error
	GetDeleting(ctx context.Context, id string) (ConversationRecord, error)
	ListDeleting(ctx context.Context, limit int) ([]ConversationRecord, error)
	Delete(ctx context.Context, id string) error
}

// PartRecord 是消息的一段内容。
type PartRecord struct {
	Type        string
	Text        string
	Language    string
	URL         string
	Name        string
	MimeType    string
	Size        int64
	ArtifactID  string
	FileID      string
	Diff        string
	Title       string
	Description string
	Metadata    map[string]any
}

// MessageRecord 是保存的消息。
type MessageRecord struct {
	ID             string
	ConversationID string
	SenderType     string
	SenderID       string
	Parts          []PartRecord
	Mentions       []string
	ReplyTo        string
	QuoteOf        string
	RunID          string
	Status         string
	ClientID       string
	Metadata       map[string]any
	CreatedAt      clock.Seconds
	UpdatedAt      clock.Seconds
}

// ActionRecord 是用户对消息的操作，例如复制和展开。
type ActionRecord struct {
	ID        string
	MessageID string
	Type      string
	ActorID   string
	Payload   map[string]any
	CreatedAt clock.Seconds
}

// MessageQueued 是还在等智能体读取的消息的状态。
const MessageQueued = "queued"

// Placement 是消息属于哪个任务，以及它的状态。CreatedAt 是消息在会话里的时间，为 0 时不修改。
type Placement struct {
	RunID     string
	Status    string
	CreatedAt clock.Seconds
}

// MessageRepository 保存消息，操作记录跟随消息保存。
type MessageRepository interface {
	// Insert 保存消息。ID 或 ClientID 重复时返回 Conflict。
	Insert(ctx context.Context, record MessageRecord) error
	Get(ctx context.Context, id string) (MessageRecord, error)
	Exists(ctx context.Context, id string) (bool, error)
	FindByClientID(ctx context.Context, senderID, clientID string) (MessageRecord, error)
	// ListWindow 返回 beforeID 之前的一页，按时间升序，以及更早是否还有。
	ListWindow(ctx context.Context, conversationID, beforeID string, limit int) ([]MessageRecord, bool, error)
	ListBefore(ctx context.Context, record MessageRecord, limit int) ([]MessageRecord, error)
	// ListByRun 返回一个任务的全部消息，包括启动它的用户消息。
	ListByRun(ctx context.Context, runID string) ([]MessageRecord, error)
	// ListQueued 返回会话里排队的消息，按发送的顺序。
	ListQueued(ctx context.Context, conversationID string) ([]MessageRecord, error)
	// QueuedConversations 返回有消息在排队的会话。
	QueuedConversations(ctx context.Context) ([]string, error)
	Counts(ctx context.Context, conversationIDs []string) (map[string]int, error)
	Latest(ctx context.Context, conversationIDs []string) (map[string]MessageRecord, error)
	// AssignRun 只在 run_id 仍是 previous 时修改，返回是否修改。
	AssignRun(ctx context.Context, messageID, previous string, to Placement) (bool, error)
	// SetRunStatus 只在消息仍属于这个任务时修改。
	SetRunStatus(ctx context.Context, messageID, runID, status string) error
	SetMetadata(ctx context.Context, id string, metadata map[string]any) error
	InsertAction(ctx context.Context, conversationID string, action ActionRecord) error
	Delete(ctx context.Context, id string) error
	RemoveByConversation(ctx context.Context, conversationID string) error
}

// FavoriteRecord 是会话里的一条收藏。
type FavoriteRecord struct {
	ID              string
	ConversationID  string
	OwnerID         string
	Title           string
	Content         string
	SourceMessageID string
	Enabled         bool
	CreatedAt       clock.Seconds
	UpdatedAt       clock.Seconds
}

// FavoriteRepository 保存收藏。
type FavoriteRepository interface {
	Insert(ctx context.Context, record FavoriteRecord) error
	List(ctx context.Context, conversationID string) ([]FavoriteRecord, error)
	FindOwned(ctx context.Context, id, ownerID string) (FavoriteRecord, error)
	Update(ctx context.Context, record FavoriteRecord) error
	Delete(ctx context.Context, id string) error
	RemoveByConversation(ctx context.Context, conversationID string) error
}

// 任务的状态，后三种是结束状态。
const (
	RunPending   = "pending"
	RunRunning   = "running"
	RunFinished  = "finished"
	RunFailed    = "failed"
	RunCancelled = "cancelled"
)

// CardRecord 是一个智能体在任务里的状态，界面用它显示智能体卡片。
type CardRecord struct {
	AgentID       string
	Name          string
	Type          string
	ParentAgentID string
	Temporary     bool
	Lead          bool
	Status        string
	Step          string
	Error         string
	// Executions 是正在进行的执行。同一个智能体可能同时执行多个步骤。
	Executions []string
	// Confirmations 是等待用户处理的审批和提问。
	Confirmations []string
}

// RunRecord 是保存的任务，对应 agent_flow 里的一次运行。
type RunRecord struct {
	ID              string
	ConversationID  string
	MessageID       string
	OwnerID         string
	Mode            string
	Prompt          string
	LeadAgentID     string
	AvailableAgents []string
	RequiredAgents  []string
	WorkspaceID     string
	MemoryWrite     bool
	Knowledge       KnowledgeScope
	Status          string
	CancelRequested bool
	Final           string
	Error           string
	ErrorCode       string
	Plan            map[string]any
	Health          map[string]any
	Agents          []CardRecord
	Launched        bool
	Cursor          string
	CreatedAt       clock.Seconds
	StartedAt       clock.Seconds
	FinishedAt      clock.Seconds
	UpdatedAt       clock.Seconds
}

// RunRepository 保存任务。
type RunRepository interface {
	Insert(ctx context.Context, record RunRecord) error
	Get(ctx context.Context, id string) (RunRecord, error)
	FindOwned(ctx context.Context, id, ownerID string) (RunRecord, error)
	ListByConversation(ctx context.Context, conversationID string, limit int) ([]RunRecord, error)
	// FindActive 返回会话里进行中的任务，有多个时返回最新的。
	FindActive(ctx context.Context, conversationID string) (RunRecord, error)
	ListByOwner(ctx context.Context, ownerID string, active bool, limit int) ([]RunRecord, error)
	ListUnfinished(ctx context.Context, limit int) ([]string, error)
	MarkLaunched(ctx context.Context, id, workspaceID string) error
	RequestCancel(ctx context.Context, id string) error
	// SaveProgress 保存状态、卡片和游标，不会清除取消标记。
	SaveProgress(ctx context.Context, record RunRecord) error
	Delete(ctx context.Context, id string) error
}

// 附件的状态。
const (
	FilePending  = "pending"
	FileAttached = "attached"
	FileDeleting = "deleting"
	FileDeleted  = "delete"
)

// FileRecord 是一个上传的附件。
type FileRecord struct {
	ID        string
	OwnerID   string
	Name      string
	MimeType  string
	Size      int64
	SHA256    string
	Status    string
	ExpiresAt clock.Seconds
	CreatedAt clock.Seconds
}

// FileRepository 保存附件记录。
type FileRepository interface {
	Create(ctx context.Context, record FileRecord) error
	Get(ctx context.Context, id string) (FileRecord, error)
	// GetMany 按 ids 的顺序返回，重复和不存在的编号会被忽略。
	GetMany(ctx context.Context, ids []string) ([]FileRecord, error)
	ListAttached(ctx context.Context, ownerID, before string, limit int) ([]FileRecord, error)
	// ListStale 返回过期的暂存附件，以及没有删除干净的附件。
	ListStale(ctx context.Context, now clock.Seconds, limit int) ([]FileRecord, error)
	// SetStatus 只在当前状态属于 from 时修改，返回是否修改。
	SetStatus(ctx context.Context, id string, from []string, to string, expiresAt clock.Seconds) (bool, error)
}

// LinkRecord 记录附件用在哪条消息里。
type LinkRecord struct {
	FileID         string
	MessageID      string
	ConversationID string
	CreatedAt      clock.Seconds
}

// LinkRepository 保存附件和消息的关系。
type LinkRepository interface {
	Add(ctx context.Context, links []LinkRecord) error
	ListByFile(ctx context.Context, fileID string) ([]LinkRecord, error)
	RemoveByMessage(ctx context.Context, messageID string) error
	RemoveByConversation(ctx context.Context, conversationID string) error
}

// ArtifactRecord 是用户上传的产物，例如头像。
type ArtifactRecord struct {
	ID          string
	OwnerID     string
	Name        string
	ContentType string
	Size        int64
	CreatedAt   clock.Seconds
}

// ArtifactRepository 保存产物记录。
type ArtifactRepository interface {
	Create(ctx context.Context, record ArtifactRecord) error
	FindOwned(ctx context.Context, id, ownerID string) (ArtifactRecord, error)
	ListOwned(ctx context.Context, ownerID string, limit int) ([]ArtifactRecord, error)
}

// EventRecord 是已经编码的业务事件，保存和推送时不再解析内容。
type EventRecord struct {
	ID             string
	Name           string
	ConversationID string
	RunID          string
	MessageID      string
	Body           json.RawMessage
	CreatedAt      clock.Seconds
}

// EventRepository 保存业务事件，是历史事件的来源。
type EventRepository interface {
	// Insert 保存事件，ID 重复时返回 false。
	Insert(ctx context.Context, record EventRecord) (bool, error)
	MarkPushed(ctx context.Context, ids []string) error
	ListUnpushed(ctx context.Context, before clock.Seconds, limit int) ([]EventRecord, error)
	ListRecent(ctx context.Context, conversationID string, limit int) ([]EventRecord, error)
	DeleteByRun(ctx context.Context, runID string) error
	DeleteByConversation(ctx context.Context, conversationID string) error
}
