package model

import (
	"bytes"
	"context"
	"database/sql/driver"
	"encoding/csv"
	"encoding/json"
	"io"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/pkg/billingexpr"
	"github.com/QuantumNous/new-api/pkg/jsplugin"
	commonRelay "github.com/QuantumNous/new-api/relay/common"
	"github.com/QuantumNous/new-api/relaykit/dto"
	"gorm.io/gorm"
)

type TaskStatus string

func (t TaskStatus) ToVideoStatus() string {
	var status string
	switch t {
	case TaskStatusNotStart, TaskStatusQueued, TaskStatusSubmitted:
		status = dto.VideoStatusQueued
	case TaskStatusInProgress:
		status = dto.VideoStatusInProgress
	case TaskStatusSuccess:
		status = dto.VideoStatusCompleted
	case TaskStatusFailure:
		status = dto.VideoStatusFailed
	default:
		status = dto.VideoStatusUnknown // Default fallback
	}
	return status
}

const (
	TaskStatusNotStart   TaskStatus = "NOT_START"
	TaskStatusSubmitted             = "SUBMITTED"
	TaskStatusQueued                = "QUEUED"
	TaskStatusInProgress            = "IN_PROGRESS"
	TaskStatusFailure               = "FAILURE"
	TaskStatusSuccess               = "SUCCESS"
	TaskStatusUnknown               = "UNKNOWN"
)

// TaskRefundLegacyCutoff separates tasks created before timeout refunds were
// introduced. Those legacy tasks are failed without an automatic refund.
const TaskRefundLegacyCutoff int64 = 1771718400 // 2026-02-22 00:00:00 UTC

type Task struct {
	ID                         int64                 `json:"id" gorm:"primary_key;AUTO_INCREMENT"`
	CreatedAt                  int64                 `json:"created_at" gorm:"index"`
	UpdatedAt                  int64                 `json:"updated_at"`
	TaskID                     string                `json:"task_id" gorm:"type:varchar(191);index"` // 第三方id，不一定有/ song id\ Task id
	Platform                   constant.TaskPlatform `json:"platform" gorm:"type:varchar(30);index"` // 平台
	UserId                     int                   `json:"user_id" gorm:"index"`
	Group                      string                `json:"group" gorm:"type:varchar(50)"` // 修正计费用
	ChannelId                  int                   `json:"channel_id" gorm:"index"`
	Quota                      int                   `json:"quota"`
	SubscriptionBillingPending bool                  `json:"-" gorm:"not null;default:false;index"`
	SubscriptionReportPending  bool                  `json:"-" gorm:"not null;default:false;index"`
	Action                     string                `json:"action" gorm:"type:varchar(40);index"` // 任务类型, song, lyrics, description-mode
	Status                     TaskStatus            `json:"status" gorm:"type:varchar(20);index"` // 任务状态
	FailReason                 string                `json:"fail_reason"`
	SubmitTime                 int64                 `json:"submit_time" gorm:"index"`
	StartTime                  int64                 `json:"start_time" gorm:"index"`
	FinishTime                 int64                 `json:"finish_time" gorm:"index"`
	Progress                   string                `json:"progress" gorm:"type:varchar(20);index"`
	Properties                 Properties            `json:"properties" gorm:"type:json"`
	Username                   string                `json:"username,omitempty" gorm:"-"`
	// 禁止返回给用户，内部可能包含key等隐私信息
	PrivateData TaskPrivateData `json:"-" gorm:"column:private_data;type:json"`
	Data        json.RawMessage `json:"data" gorm:"type:json"`
}

func (t *Task) SetData(data any) {
	b, _ := common.Marshal(data)
	t.Data = json.RawMessage(b)
}

func (t *Task) GetData(v any) error {
	return common.Unmarshal(t.Data, &v)
}

type Properties struct {
	Input             string `json:"input"`
	UpstreamModelName string `json:"upstream_model_name,omitempty"`
	OriginModelName   string `json:"origin_model_name,omitempty"`
}

func (m *Properties) Scan(val any) error {
	bytesValue := jsonScanBytes(val)
	if len(bytesValue) == 0 {
		*m = Properties{}
		return nil
	}
	return common.Unmarshal(bytesValue, m)
}

func (m Properties) Value() (driver.Value, error) {
	if m == (Properties{}) {
		return nil, nil
	}
	// 必须返回 string 而非 []byte:PG simple protocol 下 []byte 按 bytea 编码,
	// 写 json 列会触发 SQLSTATE 22P02。
	b, err := common.Marshal(m)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

type TaskPrivateData struct {
	Key            string `json:"key,omitempty"`
	UpstreamTaskID string `json:"upstream_task_id,omitempty"` // 上游真实 task ID
	ResultURL      string `json:"result_url,omitempty"`       // 任务成功后的结果 URL（视频地址等）
	// Execution records safe, immutable request provenance. It lives next to
	// other private task state so public task DTOs cannot expose it by accident.
	Execution *TaskExecutionSnapshot `json:"execution,omitempty"`
	// 计费上下文：用于异步退款/差额结算（轮询阶段读取）
	BillingSource                 string                        `json:"billing_source,omitempty"`  // "wallet" 或 "subscription"
	SubscriptionId                int                           `json:"subscription_id,omitempty"` // 订阅 ID，用于订阅退款
	SubscriptionFinancialComplete bool                          `json:"subscription_financial_complete,omitempty"`
	SubscriptionReceiptId         int                           `json:"subscription_receipt_id,omitempty"`
	SubscriptionLocalRefund       bool                          `json:"subscription_local_refund,omitempty"`
	SubscriptionRequestID         string                        `json:"subscription_request_id,omitempty"`
	SubscriptionFinalResult       json.RawMessage               `json:"subscription_final_result,omitempty"`
	SubscriptionInvalidUsage      bool                          `json:"subscription_invalid_usage,omitempty"`
	SubscriptionFinalBilling      *SubscriptionTaskFinalBilling `json:"subscription_final_billing,omitempty"`
	SubscriptionResultReported    bool                          `json:"subscription_result_reported,omitempty"`
	SubscriptionSubmitQuota       *int                          `json:"subscription_submit_quota,omitempty"`
	SubscriptionSubmitLog         *RecordTaskBillingLogParams   `json:"subscription_submit_log,omitempty"`
	TokenId                       int                           `json:"token_id,omitempty"`        // 令牌 ID，用于令牌额度退款
	NodeName                      string                        `json:"node_name,omitempty"`       // 发起任务的节点名，轮询结算阶段据此归属日志而非最后查询节点
	BillingContext                *TaskBillingContext           `json:"billing_context,omitempty"` // 计费参数快照（用于轮询阶段重新计算）
	// ResponsesBackground records that the openai_responses create request
	// asked for background:true. Every task is durable and survives client
	// disconnect regardless; this only echoes the protocol-level request
	// attribute back on retrieval snapshots.
	ResponsesBackground bool `json:"responses_background,omitempty"`
	// PluginState is plugin-owned cross-round data. Unlike Task.Data it is
	// only replaced when a hook explicitly returns state.
	PluginState json.RawMessage `json:"plugin_state,omitempty"`
	// PollFailures counts consecutive unrecognized or transient poll outcomes.
	PollFailures int `json:"poll_failures,omitempty"`
	// ResultDiscarded marks an immediate result delivered inline by openai_image
	// or a route with retainResult: false. Retrieval treats the task as missing.
	ResultDiscarded bool `json:"result_discarded,omitempty"`
	// CredentialAccount is the account of the plugin credential that
	// submitted the task, which polls the task and fetches its content.
	CredentialAccount string `json:"credential_account,omitempty"`
	// RequestPlugins is set when a request plugin instance may report the
	// task: the task reports once, at its final state.
	RequestPlugins *TaskRequestPlugins `json:"request_plugins,omitempty"`
}

// TaskRequestPlugins is what the report of a task needs from its
// submission. The request id and path are in Execution; the model, group,
// user, channel and token are on the task.
type TaskRequestPlugins struct {
	// Instances are the ids of the report instances that matched.
	Instances   []string `json:"instances"`
	Format      string   `json:"format"`
	ChannelType int      `json:"channel_type,omitempty"`
	Attempt     int      `json:"attempt,omitempty"`
	Username    string   `json:"username,omitempty"`
	TokenName   string   `json:"token_name,omitempty"`
	// StartedAt is when the submission started, in Unix milliseconds.
	StartedAt int64 `json:"started_at"`
	// Request is the client body as a report shows it, inline media
	// replaced by references; null when it is not JSON or too large.
	Request json.RawMessage           `json:"request,omitempty"`
	Media   []jsplugin.TransformMedia `json:"media,omitempty"`
	// Record is the submission's public record.
	Record []commonRelay.RequestPluginRecord `json:"record,omitempty"`
}

type TaskExecutionSnapshot struct {
	UserAgent   string              `json:"user_agent,omitempty"`
	RequestID   string              `json:"request_id,omitempty"`
	RequestPath string              `json:"request_path,omitempty"`
	TaskPlugin  *TaskPluginSnapshot `json:"task_plugin,omitempty"`
}

// TaskPluginSnapshot contains credential-free identity only. Plugin source,
// request/response payloads, and channel secrets must never be added here.
type TaskPluginSnapshot struct {
	Key        string                    `json:"key"`
	Name       string                    `json:"name"`
	Version    string                    `json:"version"`
	Author     *TaskPluginAuthorSnapshot `json:"author,omitempty"`
	APIVersion int                       `json:"api_version"`
	Generation uint64                    `json:"generation"`
}

type TaskPluginAuthorSnapshot struct {
	Name string `json:"name"`
	URL  string `json:"url,omitempty"`
}

// TaskBillingContext 记录任务提交时的计费参数，以便轮询阶段可以重新计算额度。
type TaskBillingContext struct {
	ModelPrice      float64                      `json:"model_price,omitempty"`       // 模型单价
	GroupRatio      float64                      `json:"group_ratio,omitempty"`       // 分组倍率
	ModelRatio      float64                      `json:"model_ratio,omitempty"`       // 模型倍率
	OtherRatios     map[string]float64           `json:"other_ratios,omitempty"`      // 附加倍率（时长、分辨率等）
	OriginModelName string                       `json:"origin_model_name,omitempty"` // 模型名称，必须为OriginModelName
	PerCallBilling  bool                         `json:"per_call_billing,omitempty"`  // 按次计费：跳过轮询阶段的差额结算
	BillingFree     bool                         `json:"billing_free,omitempty"`
	TieredSnapshot  *billingexpr.BillingSnapshot `json:"tiered_snapshot,omitempty"`

	// GroupModelRatio is the matched group model ratio rule, already
	// included in GroupRatio; kept for the settlement and refund logs.
	GroupModelRatio    float64 `json:"group_model_ratio,omitempty"`
	HasGroupModelRatio bool    `json:"has_group_model_ratio,omitempty"`
}

// ResultRetrievable reports whether retrieval surfaces (native query routes,
// protocol retrieve endpoints, artifact projection) may serve this task.
func (t *Task) ResultRetrievable() bool {
	return !t.PrivateData.ResultDiscarded
}

// GetUpstreamTaskID 获取上游真实 task ID（用于与 provider 通信）
// 旧数据没有 UpstreamTaskID 时，TaskID 本身就是上游 ID
func (t *Task) GetUpstreamTaskID() string {
	if t.PrivateData.UpstreamTaskID != "" {
		return t.PrivateData.UpstreamTaskID
	}
	return t.TaskID
}

// GetResultURL 获取任务结果 URL（视频地址等）
// 新数据存在 PrivateData.ResultURL 中；旧数据回退到 FailReason（历史兼容）
func (t *Task) GetResultURL() string {
	if t.PrivateData.ResultURL != "" {
		if t.Status == TaskStatusFailure && common.PublicErrorText(t.PrivateData.ResultURL) != t.PrivateData.ResultURL {
			return ""
		}
		return t.PrivateData.ResultURL
	}
	if t.HasLegacyResultURL() {
		return t.FailReason
	}
	return ""
}

func (t *Task) HasLegacyResultURL() bool {
	if t.Status == TaskStatusFailure {
		return false
	}
	scheme, rest, ok := strings.Cut(strings.TrimSpace(t.FailReason), ":")
	return ok && (strings.EqualFold(scheme, "data") || strings.HasPrefix(rest, "//") &&
		(strings.EqualFold(scheme, "https") || strings.EqualFold(scheme, "http")))
}

// Older successful tasks use FailReason for their result URL.
func (t *Task) PublicFailReason() string {
	if t.Status == TaskStatusSuccess && t.HasLegacyResultURL() {
		return t.FailReason
	}
	return common.PublicErrorText(t.FailReason)
}

func (t *Task) PublicData() json.RawMessage {
	if t.Status == TaskStatusFailure && len(t.Data) > 0 {
		return json.RawMessage(common.PublicErrorFieldsJSON(string(t.Data)))
	}
	return t.Data
}

// GenerateTaskID 生成对外暴露的 task_xxxx 格式 ID
func GenerateTaskID() string {
	key, _ := common.GenerateRandomCharsKey(32)
	return "task_" + key
}

func (p *TaskPrivateData) Scan(val any) error {
	bytesValue := jsonScanBytes(val)
	if len(bytesValue) == 0 {
		return nil
	}
	return common.Unmarshal(bytesValue, p)
}

func (p TaskPrivateData) Value() (driver.Value, error) {
	if p.ResultDiscarded {
		// A plugin can return the inline image itself as the result URL.
		// The submit presenter and report still have the in-memory result.
		p.ResultURL = ""
	}
	if p.Key == "" && p.UpstreamTaskID == "" && p.ResultURL == "" &&
		p.Execution == nil && p.BillingSource == "" && p.SubscriptionId == 0 &&
		p.TokenId == 0 && p.NodeName == "" && p.BillingContext == nil &&
		!p.ResponsesBackground && len(p.PluginState) == 0 && p.PollFailures == 0 &&
		!p.ResultDiscarded && p.RequestPlugins == nil {
		return nil, nil
	}
	// 同 Properties.Value:string 避免 PG simple protocol 的 bytea 编码。
	b, err := common.Marshal(p)
	if err != nil {
		return nil, err
	}
	return string(b), nil
}

// SyncTaskQueryParams 用于包含所有搜索条件的结构体，可以根据需求添加更多字段
type SyncTaskQueryParams struct {
	Platform       constant.TaskPlatform
	ChannelID      string
	TaskID         string
	UserID         string
	Action         string
	Status         string
	StartTimestamp int64
	EndTimestamp   int64
	UserIDs        []int
}

var taskCSVHeader = []string{
	"id", "created_at", "updated_at", "task_id", "platform", "user_id", "username",
	"group", "channel_id", "quota", "action", "status", "fail_reason", "result_url",
	"submit_time", "start_time", "finish_time", "progress", "properties", "data",
	"admin_request_id", "admin_request_path", "admin_plugin_key", "admin_plugin_name",
	"admin_plugin_version", "admin_plugin_author", "root_plugin_key", "root_plugin_version",
	"root_plugin_api_version", "root_plugin_generation", "upstream_task_id", "node_name",
}

var userTaskCSVHeader = []string{
	"id", "created_at", "updated_at", "task_id", "platform", "user_id", "username",
	"group", "quota", "action", "status", "fail_reason", "result_url", "submit_time",
	"start_time", "finish_time", "progress", "properties", "data",
}

func taskFailReasonIsLegacyResultURL(value string) bool {
	value = strings.TrimSpace(value)
	return strings.HasPrefix(strings.ToLower(value), "https://") ||
		strings.HasPrefix(strings.ToLower(value), "http://") ||
		strings.HasPrefix(strings.ToLower(value), "data:")
}

// WriteTaskCSV streams public task log fields and role-appropriate metadata.
// Private task data, including provider credentials, is intentionally omitted.
func WriteTaskCSV(writer io.Writer, userId int, queryParams SyncTaskQueryParams, viewerRole int, selfView bool) error {
	query := DB.Model(&Task{})
	if userId > 0 {
		query = query.Where("user_id = ?", userId)
	}
	if queryParams.ChannelID != "" && !selfView {
		query = query.Where("channel_id = ?", queryParams.ChannelID)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.UserID != "" && !selfView {
		query = query.Where("user_id = ?", queryParams.UserID)
	}
	if len(queryParams.UserIDs) > 0 && !selfView {
		query = query.Where("user_id in (?)", queryParams.UserIDs)
	}
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	usernames := make(map[int]string)
	var userIDs []int
	// The export below reuses query, so DISTINCT user_id must stay on a copy.
	if err := query.Session(&gorm.Session{}).Distinct("user_id").Pluck("user_id", &userIDs).Error; err != nil {
		return err
	}
	if len(userIDs) > 0 {
		var users []struct {
			ID       int    `gorm:"column:id"`
			Username string `gorm:"column:username"`
		}
		if err := DB.Table("users").Select("id, username").Where("id IN ?", userIDs).Find(&users).Error; err != nil {
			return err
		}
		for _, user := range users {
			usernames[user.ID] = user.Username
		}
	}

	rows, err := query.Order("id desc").Rows()
	if err != nil {
		return err
	}
	defer rows.Close()

	csvWriter := csv.NewWriter(writer)
	header := taskCSVHeader
	if selfView {
		header = userTaskCSVHeader
	}
	if err := csvWriter.Write(header); err != nil {
		return err
	}
	for rows.Next() {
		var entry Task
		if err := query.ScanRows(rows, &entry); err != nil {
			return err
		}
		entry.Username = usernames[entry.UserId]
		resultURL := entry.GetResultURL()
		failReason := entry.PublicFailReason()
		if entry.Status == TaskStatusSuccess && taskFailReasonIsLegacyResultURL(entry.FailReason) {
			failReason = ""
		}
		properties, err := common.Marshal(entry.Properties)
		if err != nil {
			return err
		}
		data := string(entry.PublicData())
		if selfView {
			data = sanitizeUserExportJSON(entry.PublicData())
		}
		adminRequestID, adminRequestPath, adminPluginKey, adminPluginName, adminPluginVersion, adminPluginAuthor := "", "", "", "", "", ""
		rootPluginKey, rootPluginVersion, rootPluginAPIVersion, rootPluginGeneration, upstreamTaskID, nodeName := "", "", "", "", "", ""
		if !selfView && viewerRole >= common.RoleAdminUser && entry.PrivateData.Execution != nil {
			execution := entry.PrivateData.Execution
			adminRequestID, adminRequestPath = execution.RequestID, execution.RequestPath
			if plugin := execution.TaskPlugin; plugin != nil {
				adminPluginKey, adminPluginName, adminPluginVersion = plugin.Key, plugin.Name, plugin.Version
				if plugin.Author != nil {
					adminPluginAuthor = plugin.Author.Name
				}
			}
		}
		if !selfView && viewerRole >= common.RoleRootUser {
			if plugin := entry.PrivateData.Execution; plugin != nil && plugin.TaskPlugin != nil {
				rootPluginKey = plugin.TaskPlugin.Key
				rootPluginVersion = plugin.TaskPlugin.Version
				rootPluginAPIVersion = strconv.Itoa(plugin.TaskPlugin.APIVersion)
				rootPluginGeneration = strconv.FormatUint(plugin.TaskPlugin.Generation, 10)
			}
			upstreamTaskID, nodeName = entry.PrivateData.UpstreamTaskID, entry.PrivateData.NodeName
		}

		record := []string{
			strconv.FormatInt(entry.ID, 10), strconv.FormatInt(entry.CreatedAt, 10), strconv.FormatInt(entry.UpdatedAt, 10),
			entry.TaskID, string(entry.Platform), strconv.Itoa(entry.UserId), entry.Username, entry.Group,
		}
		if selfView {
			record = append(record, strconv.Itoa(entry.Quota), entry.Action, string(entry.Status), failReason, resultURL,
				strconv.FormatInt(entry.SubmitTime, 10), strconv.FormatInt(entry.StartTime, 10), strconv.FormatInt(entry.FinishTime, 10),
				entry.Progress, string(properties), data,
			)
		} else {
			record = append(record, strconv.Itoa(entry.ChannelId), strconv.Itoa(entry.Quota), entry.Action, string(entry.Status), failReason, resultURL,
				strconv.FormatInt(entry.SubmitTime, 10), strconv.FormatInt(entry.StartTime, 10), strconv.FormatInt(entry.FinishTime, 10),
				entry.Progress, string(properties), data, adminRequestID, adminRequestPath, adminPluginKey, adminPluginName,
				adminPluginVersion, adminPluginAuthor, rootPluginKey, rootPluginVersion, rootPluginAPIVersion,
				rootPluginGeneration, upstreamTaskID, nodeName,
			)
		}
		if err := csvWriter.Write(record); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	csvWriter.Flush()
	return csvWriter.Error()
}

func InitTask(platform constant.TaskPlatform, relayInfo *commonRelay.RelayInfo) *Task {
	properties := Properties{}
	privateData := TaskPrivateData{}
	if relayInfo != nil && relayInfo.ChannelMeta != nil {
		// A New API channel may rotate between several gateway tokens, so the
		// task keeps the key that submitted it and polls with the same identity.
		if relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeGemini ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeVertexAi ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeNewAPI ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeMeshy2API ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeUnrealSpeech ||
			relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeAgnes {
			privateData.Key = relayInfo.ChannelMeta.ApiKey
		}
		if relayInfo.ChannelMeta.ChannelType == constant.ChannelTypeTaskPlugin {
			if credential, ok := jsplugin.ParseCredential(relayInfo.ChannelMeta.ApiKey); ok {
				privateData.CredentialAccount = credential.AccountID
			}
		}
		if relayInfo.UpstreamModelName != "" {
			properties.UpstreamModelName = relayInfo.UpstreamModelName
		}
		if relayInfo.OriginModelName != "" {
			properties.OriginModelName = relayInfo.OriginModelName
		}
	}

	// 使用预生成的公开 ID（如果有），否则新生成
	taskID := ""
	if relayInfo.TaskRelayInfo != nil && relayInfo.TaskRelayInfo.PublicTaskID != "" {
		taskID = relayInfo.TaskRelayInfo.PublicTaskID
	} else {
		taskID = GenerateTaskID()
	}

	t := &Task{
		TaskID:      taskID,
		UserId:      relayInfo.UserId,
		Group:       relayInfo.UsingGroup,
		SubmitTime:  time.Now().Unix(),
		Status:      TaskStatusNotStart,
		Progress:    "0%",
		ChannelId:   relayInfo.ChannelId,
		Platform:    platform,
		Properties:  properties,
		PrivateData: privateData,
	}
	return t
}

func TaskGetAllUserTask(userId int, startIdx int, num int, queryParams SyncTaskQueryParams) []*Task {
	var tasks []*Task
	var err error

	// 初始化查询构建器
	query := DB.Where("user_id = ?", userId)

	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.StartTimestamp != 0 {
		// 假设您已将前端传来的时间戳转换为数据库所需的时间格式，并处理了时间戳的验证和解析
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	// 获取数据
	// Task lists never render the persisted upstream snapshot; the dashboard
	// loads media through the artifacts endpoint instead.
	err = query.Omit("channel_id", "data").Order("id desc").Limit(num).Offset(startIdx).Find(&tasks).Error
	if err != nil {
		return nil
	}

	return tasks
}

func TaskGetAllTasks(startIdx int, num int, queryParams SyncTaskQueryParams) []*Task {
	var tasks []*Task
	var err error

	// 初始化查询构建器
	query := DB

	// 添加过滤条件
	if queryParams.ChannelID != "" {
		query = query.Where("channel_id = ?", queryParams.ChannelID)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.UserID != "" {
		query = query.Where("user_id = ?", queryParams.UserID)
	}
	if len(queryParams.UserIDs) != 0 {
		query = query.Where("user_id in (?)", queryParams.UserIDs)
	}
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}

	// 获取数据
	err = query.Omit("data").Order("id desc").Limit(num).Offset(startIdx).Find(&tasks).Error
	if err != nil {
		return nil
	}

	return tasks
}

// unfinishedTasks keeps tasks whose status is neither FAILURE nor SUCCESS.
// It writes the condition as the ranges around the two terminal statuses
// (FAILURE sorts before SUCCESS), so the database reads only unfinished rows
// from the status index instead of scanning every finished task.
func unfinishedTasks(tx *gorm.DB) *gorm.DB {
	return tx.Where("status < ? OR (status > ? AND status < ?) OR status > ?",
		TaskStatusFailure, TaskStatusFailure, TaskStatusSuccess, TaskStatusSuccess)
}

func GetTimedOutUnfinishedTasks(cutoffUnix int64, limit int) []*Task {
	var tasks []*Task
	err := DB.Scopes(unfinishedTasks).
		Where("submit_time < ?", cutoffUnix).
		Order("submit_time").
		Limit(limit).
		Find(&tasks).Error
	if err != nil {
		return nil
	}
	return tasks
}

func GetAllUnFinishSyncTasks(limit int) []*Task {
	var tasks []*Task
	var err error
	// Upstream progress can reach 100% before the task enters a terminal state,
	// and a nonterminal task with pending subscription billing is included too.
	err = DB.Scopes(unfinishedTasks).Limit(limit).Order("id").Find(&tasks).Error
	if err != nil {
		return nil
	}
	return tasks
}

// HasUnfinishedSyncTasks reports whether the async task poller has work: a task
// still in progress, a final task whose new-receipt settlement has not
// committed, or a committed settlement whose billing log is still undelivered.
// It is a cheap existence check (LIMIT 1) used to decide whether the
// async_task_poll system task needs to run; when there is no work the scheduler
// skips creating a row entirely. The receipt and log queries fail closed, so a
// database error postpones the work to the next scheduled pass.
func HasUnfinishedSyncTasks() bool {
	return taskRowExists(DB.Model(&Task{}).Scopes(unfinishedTasks)) ||
		taskRowExists(DB.Model(&Task{}).Where("subscription_billing_pending = ? OR subscription_report_pending = ?", true, true)) ||
		taskRowExists(DB.Model(&SubscriptionPreConsumeRecord{}).Where("billing_log_pending = ?", true))
}

func taskRowExists(query *gorm.DB) bool {
	var id int64
	if err := query.Limit(1).Pluck("id", &id).Error; err != nil {
		return false
	}
	return id != 0
}

func GetByOnlyTaskId(taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var task *Task
	var err error
	err = DB.Where("task_id = ?", taskId).First(&task).Error
	exist, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	return task, exist, err
}

// GetUniqueByOnlyTaskId resolves a public task identifier only when exactly one
// row owns it. Historical task identifiers were not globally unique, so
// capability-based reads must fail closed instead of selecting an arbitrary
// tenant's row.
func GetUniqueByOnlyTaskId(taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var tasks []*Task
	if err := DB.Where("task_id = ?", taskId).Order("id").Limit(2).Find(&tasks).Error; err != nil {
		return nil, false, err
	}
	if len(tasks) != 1 {
		return nil, false, nil
	}
	return tasks[0], true, nil
}

func GetByTaskId(userId int, taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var task *Task
	var err error
	err = DB.Where("user_id = ? and task_id = ?", userId, taskId).
		First(&task).Error
	exist, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	return task, exist, err
}

func GetByPublicTaskId(taskId string) (*Task, bool, error) {
	if taskId == "" {
		return nil, false, nil
	}
	var task *Task
	err := DB.Where("task_id = ?", taskId).First(&task).Error
	exist, err := RecordExist(err)
	if err != nil {
		return nil, false, err
	}
	return task, exist, nil
}

func GetByTaskIds(userId int, taskIds []any) ([]*Task, error) {
	if len(taskIds) == 0 {
		return nil, nil
	}
	var tasks []*Task
	err := DB.Where("user_id = ? and task_id in (?)", userId, taskIds).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

func GetByTaskIdsForPlatforms(userID int, platforms []constant.TaskPlatform, taskIDs []string) ([]*Task, error) {
	if len(platforms) == 0 || len(taskIDs) == 0 {
		return nil, nil
	}
	var tasks []*Task
	err := DB.
		Where("user_id = ? AND platform IN ? AND task_id IN ?", userID, platforms, taskIDs).
		Find(&tasks).Error
	if err != nil {
		return nil, err
	}
	return tasks, nil
}

// GetTaskForProtocolObservation reloads one public task through the ownership
// boundary used by long-lived plugin protocol observers. A missing task,
// foreign user, and wrong plugin platform are deliberately indistinguishable.
func GetTaskForProtocolObservation(ctx context.Context, userID int, platform constant.TaskPlatform, taskID string) (*Task, bool, error) {
	if taskID == "" {
		return nil, false, nil
	}
	var task Task
	err := DB.WithContext(ctx).
		Where("user_id = ? AND platform = ? AND task_id = ?", userID, platform, taskID).
		First(&task).Error
	exists, err := RecordExist(err)
	if err != nil || !exists {
		return nil, exists, err
	}
	return &task, true, nil
}

func (Task *Task) Insert() error {
	return Task.InsertWithContext(context.Background())
}

// InsertWithContext creates the row. omitColumns are left out of the INSERT
// (for example "data" when the submit route discards the upstream snapshot)
// while the in-memory task keeps its values for presentation.
func (Task *Task) InsertWithContext(ctx context.Context, omitColumns ...string) error {
	tx := DB.WithContext(ctx)
	if len(omitColumns) > 0 {
		tx = tx.Omit(omitColumns...)
	}
	return tx.Create(Task).Error
}

type taskSnapshot struct {
	Status       TaskStatus
	Progress     string
	StartTime    int64
	FinishTime   int64
	FailReason   string
	ResultURL    string
	Data         json.RawMessage
	PluginState  json.RawMessage
	PollFailures int
}

func (s taskSnapshot) Equal(other taskSnapshot) bool {
	return s.Status == other.Status &&
		s.Progress == other.Progress &&
		s.StartTime == other.StartTime &&
		s.FinishTime == other.FinishTime &&
		s.FailReason == other.FailReason &&
		s.ResultURL == other.ResultURL &&
		bytes.Equal(s.Data, other.Data) &&
		bytes.Equal(s.PluginState, other.PluginState) &&
		s.PollFailures == other.PollFailures
}

func (t *Task) Snapshot() taskSnapshot {
	return taskSnapshot{
		Status:       t.Status,
		Progress:     t.Progress,
		StartTime:    t.StartTime,
		FinishTime:   t.FinishTime,
		FailReason:   t.FailReason,
		ResultURL:    t.PrivateData.ResultURL,
		Data:         t.Data,
		PluginState:  t.PrivateData.PluginState,
		PollFailures: t.PrivateData.PollFailures,
	}
}

func (Task *Task) Update() error {
	var err error
	err = DB.Save(Task).Error
	return err
}

func (t *Task) UpdateQuota() error {
	return DB.Model(t).Update("quota", t.Quota).Error
}

// UpdateWithStatus performs a conditional UPDATE guarded by fromStatus (CAS).
// Returns (true, nil) if this caller won the update, (false, nil) if
// another process already moved the task out of fromStatus.
//
// Only the facts a polling pass owns are written (see taskPollingUpdates) and
// the private data is merged into the row as stored: a submit alignment may
// have committed after this caller read the task, and re-sending the older
// charge or a cleared submission target would make the settlement refund
// quota the user never reserved. On a win the receiver takes the authoritative
// row, so the caller settles with the stored charge and receipt.
func (t *Task) UpdateWithStatus(fromStatus TaskStatus) (bool, error) {
	return t.updateWithStatus(fromStatus, false)
}

// UpdateWithStatusRetiringQuota is UpdateWithStatus for a task whose charge
// must never be refunded. The transition and the cleared quota commit
// together, so no later reader can refund a task that is already final.
func (t *Task) UpdateWithStatusRetiringQuota(fromStatus TaskStatus) (bool, error) {
	return t.updateWithStatus(fromStatus, true)
}

func (t *Task) updateWithStatus(fromStatus TaskStatus, retireQuota bool) (bool, error) {
	won := false
	err := DB.Transaction(func(tx *gorm.DB) error {
		var stored Task
		if err := lockForUpdate(tx).First(&stored, t.ID).Error; err != nil {
			return err
		}
		if stored.Status != fromStatus {
			return nil
		}
		privateData := mergePolledTaskPrivateData(stored.PrivateData, t.PrivateData)
		updates := t.pollingUpdates(privateData, retireQuota)
		result := tx.Model(&Task{}).
			Where("id = ? AND status = ?", stored.ID, fromStatus).
			Updates(updates)
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected == 0 {
			// MySQL reports changed rows, so a same-value update affects none.
			// The guarded status still proves this caller won the transition.
			var statuses []TaskStatus
			if err := tx.Model(&Task{}).Where("id = ?", stored.ID).Limit(1).Pluck("status", &statuses).Error; err != nil {
				return err
			}
			if len(statuses) == 0 || statuses[0] != fromStatus {
				return nil
			}
		}
		won = true
		stored.Status = t.Status
		stored.Progress = t.Progress
		stored.StartTime = t.StartTime
		stored.FinishTime = t.FinishTime
		stored.FailReason = t.FailReason
		stored.SubmitTime = t.SubmitTime
		stored.Data = t.Data
		stored.PrivateData = privateData
		if retireQuota {
			stored.Quota = 0
		}
		*t = stored
		return nil
	})
	if err != nil {
		return false, err
	}
	return won, nil
}

// pollingUpdates are the columns one polling pass writes. Identity and billing
// columns stay as stored: quota and subscription_billing_pending belong to the
// submit and settlement transactions, not to a poller's snapshot.
func (t *Task) pollingUpdates(privateData TaskPrivateData, retireQuota bool) map[string]any {
	updates := map[string]any{
		"status":       t.Status,
		"progress":     t.Progress,
		"start_time":   t.StartTime,
		"finish_time":  t.FinishTime,
		"fail_reason":  t.FailReason,
		"submit_time":  t.SubmitTime,
		"data":         t.Data,
		"private_data": privateData,
		"updated_at":   common.GetTimestamp(),
	}
	if retireQuota {
		updates["quota"] = 0
	}
	return updates
}

// mergePolledTaskPrivateData keeps the billing facts of the stored row and
// takes the facts the poll produced: its result address, the plugin's
// cross-round state, the consecutive failure count and the final result a
// terminal settlement replays.
func mergePolledTaskPrivateData(stored, polled TaskPrivateData) TaskPrivateData {
	stored.ResultURL = polled.ResultURL
	stored.PluginState = polled.PluginState
	stored.PollFailures = polled.PollFailures
	if polled.SubscriptionLocalRefund {
		stored.SubscriptionLocalRefund = true
		stored.SubscriptionFinalBilling = &SubscriptionTaskFinalBilling{Quota: 0}
		if decision := polled.SubscriptionFinalBilling; decision != nil && decision.Quota == 0 {
			stored.SubscriptionFinalBilling.Log = decision.Log
		}
	}
	if len(polled.SubscriptionFinalResult) > 0 {
		stored.SubscriptionFinalResult = polled.SubscriptionFinalResult
		stored.SubscriptionInvalidUsage = polled.SubscriptionInvalidUsage
	}
	return stored
}

// TaskBulkUpdateByID performs an unconditional bulk UPDATE by primary key IDs.
// WARNING: This function has NO CAS (Compare-And-Swap) guard — it will overwrite
// any concurrent status changes. DO NOT use in billing/quota lifecycle flows
// (e.g., timeout, success, failure transitions that trigger refunds or settlements).
// For status transitions that involve billing, use Task.UpdateWithStatus() instead.
func TaskBulkUpdateByID(ids []int64, params map[string]any) error {
	if len(ids) == 0 {
		return nil
	}
	return DB.Model(&Task{}).
		Where("id in (?)", ids).
		Updates(params).Error
}

type TaskQuotaUsage struct {
	Mode  string  `json:"mode"`
	Count float64 `json:"count"`
}

// TaskCountAllTasks returns total tasks that match the given query params (admin usage)
func TaskCountAllTasks(queryParams SyncTaskQueryParams) int64 {
	var total int64
	query := DB.Model(&Task{})
	if queryParams.ChannelID != "" {
		query = query.Where("channel_id = ?", queryParams.ChannelID)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.UserID != "" {
		query = query.Where("user_id = ?", queryParams.UserID)
	}
	if len(queryParams.UserIDs) != 0 {
		query = query.Where("user_id in (?)", queryParams.UserIDs)
	}
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}
	_ = query.Count(&total).Error
	return total
}

// TaskCountAllUserTask returns total tasks for given user
func TaskCountAllUserTask(userId int, queryParams SyncTaskQueryParams) int64 {
	var total int64
	query := DB.Model(&Task{}).Where("user_id = ?", userId)
	if queryParams.TaskID != "" {
		query = query.Where("task_id = ?", queryParams.TaskID)
	}
	if queryParams.Action != "" {
		query = query.Where("action = ?", queryParams.Action)
	}
	if queryParams.Status != "" {
		query = query.Where("status = ?", queryParams.Status)
	}
	if queryParams.Platform != "" {
		query = query.Where("platform = ?", queryParams.Platform)
	}
	if queryParams.StartTimestamp != 0 {
		query = query.Where("submit_time >= ?", queryParams.StartTimestamp)
	}
	if queryParams.EndTimestamp != 0 {
		query = query.Where("submit_time <= ?", queryParams.EndTimestamp)
	}
	_ = query.Count(&total).Error
	return total
}
func (t *Task) ToOpenAIVideo() *dto.OpenAIVideo {
	openAIVideo := dto.NewOpenAIVideo()
	openAIVideo.ID = t.TaskID
	openAIVideo.Status = t.Status.ToVideoStatus()
	openAIVideo.Model = t.Properties.OriginModelName
	openAIVideo.SetProgressStr(t.Progress)
	openAIVideo.CreatedAt = t.CreatedAt
	if t.Status == TaskStatusSuccess {
		if t.FinishTime != 0 {
			openAIVideo.CompletedAt = t.FinishTime
		} else {
			openAIVideo.CompletedAt = t.UpdatedAt
		}
	}
	return openAIVideo
}
