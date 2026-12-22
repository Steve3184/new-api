package model

import (
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"
	"time"

	"github.com/QuantumNous/new-api/common"
	"github.com/QuantumNous/new-api/constant"
	"github.com/QuantumNous/new-api/logger"
	"github.com/QuantumNous/new-api/setting/console_setting"
	"github.com/QuantumNous/new-api/types"

	"github.com/gin-gonic/gin"

	"gorm.io/gorm"
)

func applyExplicitLogTextFilter(tx *gorm.DB, column string, value string) (*gorm.DB, error) {
	if value == "" {
		return tx, nil
	}
	if strings.Contains(value, "%") {
		condition, pattern, err := buildLogLikeCondition(column, value)
		if err != nil {
			return nil, err
		}
		return tx.Where(condition, pattern), nil
	}
	return tx.Where(column+" = ?", value), nil
}

func buildLogLikeCondition(column string, value string) (string, string, error) {
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		pattern, err := sanitizeClickHouseLikePattern(value)
		if err != nil {
			return "", "", err
		}
		return column + " LIKE ?", pattern, nil
	}

	pattern, err := sanitizeLikePattern(value)
	if err != nil {
		return "", "", err
	}
	return column + " LIKE ? ESCAPE '!'", pattern, nil
}

func sanitizeClickHouseLikePattern(input string) (string, error) {
	input = strings.ReplaceAll(input, `\`, `\\`)
	input = strings.ReplaceAll(input, `_`, `\_`)

	if err := validateLikePattern(input); err != nil {
		return "", err
	}
	return input, nil
}

type Log struct {
	Id                  int    `json:"id" gorm:"index:idx_created_at_id,priority:2;index:idx_user_id_id,priority:2"`
	UserId              int    `json:"user_id" gorm:"index;index:idx_user_id_id,priority:1"`
	CreatedAt           int64  `json:"created_at" gorm:"bigint;index:idx_created_at_id,priority:1;index:idx_created_at_type"`
	Type                int    `json:"type" gorm:"index:idx_created_at_type"`
	Content             string `json:"content"`
	Username            string `json:"username" gorm:"index;index:index_username_model_name,priority:2;default:''"`
	TokenName           string `json:"token_name" gorm:"index;default:''"`
	ModelName           string `json:"model_name" gorm:"index;index:index_username_model_name,priority:1;default:''"`
	Quota               int    `json:"quota" gorm:"default:0"`
	PromptTokens        int    `json:"prompt_tokens" gorm:"default:0"`
	CompletionTokens    int    `json:"completion_tokens" gorm:"default:0"`
	UseTime             int    `json:"use_time" gorm:"default:0"`
	IsStream            bool   `json:"is_stream"`
	ChannelId           int    `json:"channel" gorm:"index"`
	ChannelName         string `json:"channel_name" gorm:"->"`
	TokenId             int    `json:"token_id" gorm:"default:0;index"`
	Group               string `json:"group" gorm:"index"`
	Ip                  string `json:"ip" gorm:"index;default:''"`
	SubscriptionEventId string `json:"-" gorm:"size:64;index"`
	RequestId           string `json:"request_id,omitempty" gorm:"size:191;index:idx_logs_request_id"`
	UpstreamRequestId   string `json:"upstream_request_id,omitempty" gorm:"size:191;index:idx_logs_upstream_request_id"`
	UserAgent           string `json:"user_agent" gorm:"type:varchar(1024);default:''"`
	Other               string `json:"other"`
	ModelIcon           string `json:"model_icon,omitempty" gorm:"-"`
	ProviderIcon        string `json:"provider_icon,omitempty" gorm:"-"`
}

// GetLogMultiKeyIndex returns the submit-time multi-key index recorded in a
// task consumption log so async polling can recover the original credential.
func GetLogMultiKeyIndex(requestID string, channelID int) (int, bool, error) {
	if LOG_DB == nil || requestID == "" || channelID == 0 {
		return 0, false, nil
	}
	var entry Log
	err := LOG_DB.Select("other").
		Where("request_id = ? AND channel_id = ? AND type = ?", requestID, channelID, LogTypeConsume).
		Take(&entry).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, false, nil
	}
	if err != nil {
		return 0, false, err
	}
	var payload struct {
		AdminInfo struct {
			MultiKeyIndex *int `json:"multi_key_index"`
		} `json:"admin_info"`
	}
	if err := common.UnmarshalJsonStr(entry.Other, &payload); err != nil {
		return 0, false, err
	}
	if payload.AdminInfo.MultiKeyIndex == nil {
		return 0, false, nil
	}
	return *payload.AdminInfo.MultiKeyIndex, true, nil
}

// don't use iota, avoid change log type value
const (
	LogTypeUnknown = 0
	LogTypeTopup   = 1
	LogTypeConsume = 2
	LogTypeManage  = 3
	LogTypeSystem  = 4
	LogTypeError   = 5
	LogTypeRefund  = 6
	LogTypeLogin   = 7
)

func ensureLogRequestId(log *Log) {
	if log != nil && log.RequestId == "" {
		log.RequestId = common.NewRequestId()
	}
}

// NormalizeLogUserAgent preserves at most 1024 Unicode characters and replaces
// invalid UTF-8 before storing client-provided metadata.
func NormalizeLogUserAgent(value string) string {
	var result strings.Builder
	count := 0
	for _, char := range value {
		if count == 1024 {
			break
		}
		if char == 0 {
			char = '\uFFFD'
		}
		result.WriteRune(char)
		count++
	}
	return result.String()
}

func createLog(log *Log) error {
	log.UserAgent = NormalizeLogUserAgent(log.UserAgent)
	ensureLogRequestId(log)
	return LOG_DB.Create(log).Error
}

func clickHouseLogOrder(prefix string) string {
	return prefix + "created_at desc, " + prefix + "request_id desc"
}

func assignDisplayLogIds(logs []*Log, startIdx int) {
	for i := range logs {
		logs[i].Id = startIdx + i + 1
	}
}

func formatUserLogs(logs []*Log, startIdx int) {
	for i := range logs {
		logs[i].ChannelName = ""
		logs[i].formatForViewer(logOtherVisibilityUser)
	}
	assignDisplayLogIds(logs, startIdx)
}

// FormatAdminLogs removes root-only diagnostics while retaining operational
// admin_info. Root callers must not pass their results through this formatter.
func FormatAdminLogs(logs []*Log) {
	for i := range logs {
		restoreOriginalErrorContent(logs[i])
		logs[i].formatForViewer(logOtherVisibilityAdmin)
	}
}

// FormatRootLogs normalizes legacy metadata into the current scoped shape
// without removing root-only diagnostics.
func FormatRootLogs(logs []*Log) {
	for i := range logs {
		restoreOriginalErrorContent(logs[i])
		logs[i].formatForViewer(logOtherVisibilityRoot)
	}
}

// formatForViewer projects a stored log for its viewer: metadata by
// visibility, and network details in error text replaced.
func (log *Log) formatForViewer(visibility logOtherVisibility) {
	if log.Type == LogTypeError || log.Type == LogTypeRefund {
		log.Content = common.PublicErrorText(log.Content)
	}
	log.Other = common.PublicErrorFieldsJSON(formatLogOtherJSON(log.Other, visibility))
}

func restoreOriginalErrorContent(log *Log) {
	if log == nil || log.Type != LogTypeError || log.Other == "" {
		return
	}
	var metadata struct {
		AdminInfo struct {
			OriginalError      string `json:"original_error"`
			OriginalStatusCode *int   `json:"original_status_code"`
		} `json:"admin_info"`
	}
	if err := common.UnmarshalJsonStr(log.Other, &metadata); err == nil && metadata.AdminInfo.OriginalError != "" {
		log.Content = metadata.AdminInfo.OriginalError
		if metadata.AdminInfo.OriginalStatusCode != nil {
			if other, mapErr := common.StrToMap(log.Other); mapErr == nil {
				other["status_code"] = *metadata.AdminInfo.OriginalStatusCode
				log.Other = common.MapToJsonStr(other)
			}
		}
	}
}

func GetLogByTokenId(tokenId int) (logs []*Log, err error) {
	order := "id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("")
	}
	err = LOG_DB.Model(&Log{}).Where("token_id = ?", tokenId).Order(order).Limit(common.MaxRecentItems).Find(&logs).Error
	formatUserLogs(logs, 0)
	fillLogModelIcons(logs)
	return logs, err
}

func RecordLog(userId int, logType int, content *common.Message) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	other := NewLogOther()
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   other.setContent([]*common.Message{content}),
		Other:     other.JSONString(),
	}
	err := createLog(log)
	if err != nil {
		common.SysLog(common.LogText("failed to record log: %s", err.Error()))
	}
}

// RecordLogWithAdminInfo stores operator metadata under other.admin_info and
// an optional, user-visible operation descriptor under other.op for localization.
func RecordLogWithAdminInfo(userId int, logType int, content string, adminInfo *AuditAdminInfo, operation *AuditOperation, request ...*gin.Context) {
	if logType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(userId, false)
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      logType,
		Content:   content,
	}
	if logType == LogTypeManage {
		var c *gin.Context
		if len(request) > 0 {
			c = request[0]
		}
		actorRole := 0
		if c != nil {
			actorRole = c.GetInt("role")
		}
		RecordAuditLog(c, AuditLog{UserId: userId, Username: username, ActorRole: actorRole, Category: AuditCategoryOperation, Content: content, Other: AuditOther{AdminInfo: adminInfo, Op: operation}, Success: true})
		return
	}
	if len(request) > 0 && request[0] != nil {
		log.RequestId = request[0].GetString(common.RequestIdKey)
	}
	if adminInfo != nil || operation != nil {
		data, err := common.Marshal(AuditOther{AdminInfo: adminInfo, Op: operation})
		if err != nil {
			common.SysError(common.LogText("failed to encode log admin info: %s", err.Error()))
			return
		}
		log.Other = string(data)
	}
	if err := createLog(log); err != nil {
		common.SysLog(common.LogText("failed to record log: %s", err.Error()))
	}
}

// RecordLoginLog writes new login events to the independent audit table.
// username 由调用方传入（登录流程已持有用户对象），避免额外的数据库查询。
// content 为英文兜底文本（用于导出）；action+params 供前端本地化渲染。
// other 包含 login_method、user_agent 等结构化信息。
func RecordLoginLog(userId, actorRole int, username string, content string, ip string, action string, params map[string]any, other AuditOther, request ...*gin.Context) {
	other.Op = &AuditOperation{Action: action, Params: params}
	var c *gin.Context
	if len(request) > 0 {
		c = request[0]
	}
	RecordAuditLog(c, AuditLog{UserId: userId, Username: username, ActorRole: actorRole, Category: AuditCategoryLogin, Action: action, Content: content, Ip: ip, Other: other, Success: true})
}

// RecordOperationAuditLog writes new operation/security events to the audit table.
// logUserId 为日志归属者，管理审计日志应归属实际操作者；目标资源/用户放入
// action params。username 内部按 logUserId 查询。content 为英文兜底文本（供导出使用）。
// action+params 写入 Other.op，供前端本地化渲染（普通用户可见，不含敏感信息）。
// adminInfo 存放操作者身份（写入 Other.admin_info，普通用户查询时剥离）；
// auditInfo 存放路由/方法/结果等中间件兜底信息（写入 Other.audit_info，普通用户查询时剥离）。
func RecordOperationAuditLog(logUserId, actorRole int, content string, ip string, action string, params map[string]any, adminInfo *AuditAdminInfo, auditInfo *AuditRequestInfo, request ...*gin.Context) {
	username, _ := GetUsernameById(logUserId, false)
	other := AuditOther{
		Op:        &AuditOperation{Action: action, Params: params},
		AdminInfo: adminInfo,
		AuditInfo: auditInfo,
	}
	var c *gin.Context
	if len(request) > 0 {
		c = request[0]
	}
	category := AuditCategoryOperation
	if adminInfo == nil {
		category = AuditCategorySecurity
	}
	status, success := 200, true
	if auditInfo != nil {
		status = auditInfo.Status
		success = auditInfo.Success
	}
	RecordAuditLog(c, AuditLog{UserId: logUserId, Username: username, ActorRole: actorRole, Category: category, Action: action, Content: content, Ip: ip, Status: status, Success: success, Other: other})
}

func RecordTopupLog(userId int, content *common.Message, callerIp string, paymentMethod string, callbackPaymentMethod string) {
	username, _ := GetUsernameById(userId, false)
	other := NewLogOther()
	other.MergeAdmin(map[string]any{
		"server_ip":               common.GetIp(),
		"node_name":               common.NodeName,
		"caller_ip":               callerIp,
		"payment_method":          paymentMethod,
		"callback_payment_method": callbackPaymentMethod,
		"version":                 common.Version,
	})
	log := &Log{
		UserId:    userId,
		Username:  username,
		CreatedAt: common.GetTimestamp(),
		Type:      LogTypeTopup,
		Content:   other.setContent([]*common.Message{content}),
		Ip:        callerIp,
		Other:     other.JSONString(),
	}
	err := createLog(log)
	if err != nil {
		common.SysLog(common.LogText("failed to record topup log: %s", err.Error()))
	}
}

func RecordErrorLog(c *gin.Context, userId int, channelId int, modelName string, tokenName string, content string, tokenId int, useTimeSeconds int,
	isStream bool, group string, other *LogOther) {
	logger.LogInfo(c, common.LogText("record error log: userId=%d, channelId=%d, modelName=%s, tokenName=%s, content=%s", userId, channelId, modelName, tokenName, common.LocalLogPreview(content)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	otherStr := other.JSONString()
	// 判断是否需要记录 IP
	needRecordIp := false
	if settingMap, err := GetUserSetting(userId, false); err == nil {
		if settingMap.RecordIpLog {
			needRecordIp = true
		}
	}
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        common.GetTimestamp(),
		Type:             LogTypeError,
		Content:          content,
		PromptTokens:     0,
		CompletionTokens: 0,
		TokenName:        tokenName,
		ModelName:        modelName,
		Quota:            0,
		ChannelId:        channelId,
		TokenId:          tokenId,
		UseTime:          useTimeSeconds,
		IsStream:         isStream,
		Group:            group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		RequestId:         requestId,
		UpstreamRequestId: upstreamRequestId,
		Other:             otherStr,
	}
	if c.Request != nil {
		log.UserAgent = c.Request.UserAgent()
	}
	err := createLog(log)
	if err != nil {
		logger.LogError(c, common.LogText("failed to record log: %s", err.Error()))
	}
}

type RecordConsumeLogParams struct {
	ChannelId        int               `json:"channel_id"`
	PromptTokens     int               `json:"prompt_tokens"`
	CompletionTokens int               `json:"completion_tokens"`
	ModelName        string            `json:"model_name"`
	TokenName        string            `json:"token_name"`
	Quota            int               `json:"quota"`
	Content          []*common.Message `json:"content"`
	TokenId          int               `json:"token_id"`
	UseTimeSeconds   int               `json:"use_time_seconds"`
	IsStream         bool              `json:"is_stream"`
	Group            string            `json:"group"`
	Other            *LogOther         `json:"other"`
	// TokenUsed is the token count the dashboard and rankings aggregate. Zero
	// means PromptTokens + CompletionTokens. Claude usage reports cache reads
	// and writes outside PromptTokens, so its settlement passes the full total.
	TokenUsed int `json:"token_used,omitempty"`
}

func RecordConsumeLog(c *gin.Context, userId int, params RecordConsumeLogParams) {
	// Request plugin report hooks read what the request settled, whether or
	// not consume logs are kept.
	common.SetContextKey(c, constant.ContextKeyConsumeLog, &params)
	if !common.LogConsumeEnabled {
		return
	}
	logger.LogInfo(c, common.LogText("record consume log: userId=%d, params=%s", userId, common.GetJsonString(params)))
	username := c.GetString("username")
	requestId := c.GetString(common.RequestIdKey)
	upstreamRequestId := c.GetString(common.UpstreamRequestIdKey)
	createdAt := common.GetTimestamp()
	other := params.Other
	content := other.setContent(params.Content)
	otherStr := other.JSONString()
	// 判断是否需要记录 IP
	needRecordIp := false
	if settingMap, err := GetUserSetting(userId, false); err == nil {
		if settingMap.RecordIpLog {
			needRecordIp = true
		}
	}
	log := &Log{
		UserId:           userId,
		Username:         username,
		CreatedAt:        createdAt,
		Type:             LogTypeConsume,
		Content:          content,
		PromptTokens:     params.PromptTokens,
		CompletionTokens: params.CompletionTokens,
		TokenName:        params.TokenName,
		ModelName:        params.ModelName,
		Quota:            params.Quota,
		ChannelId:        params.ChannelId,
		TokenId:          params.TokenId,
		UseTime:          params.UseTimeSeconds,
		IsStream:         params.IsStream,
		Group:            params.Group,
		Ip: func() string {
			if needRecordIp {
				return c.ClientIP()
			}
			return ""
		}(),
		RequestId:         requestId,
		UpstreamRequestId: upstreamRequestId,
		Other:             otherStr,
	}
	if c.Request != nil {
		log.UserAgent = c.Request.UserAgent()
	}
	err := createLog(log)
	if err != nil {
		logger.LogError(c, common.LogText("failed to record log: %s", err.Error()))
	}
	if common.DataExportEnabled {
		var cacheReadTokens, cacheCreationTokens int
		if other != nil {
			cacheReadTokens, _ = other.public["cache_tokens"].(int)
			// The settlement path already normalizes the cache creation total.
			// Do not add the 5m/1h breakdown again or infer tokens from prices.
			cacheCreationTokens, _ = other.public["cache_write_tokens"].(int)
		}
		tokenUsed := params.TokenUsed
		if tokenUsed <= 0 {
			tokenUsed = params.PromptTokens + params.CompletionTokens
		}
		LogQuotaData(QuotaDataLogParams{
			UserID:              userId,
			Username:            username,
			ModelName:           params.ModelName,
			Quota:               params.Quota,
			CreatedAt:           createdAt,
			TokenUsed:           tokenUsed,
			CacheReadTokens:     int64(cacheReadTokens),
			CacheCreationTokens: int64(cacheCreationTokens),
			UseGroup:            params.Group,
			TokenID:             params.TokenId,
			ChannelID:           params.ChannelId,
			NodeName:            common.NodeName,
		})
	}
}

type RecordTaskBillingLogParams struct {
	RequestId         string
	UpstreamRequestId string
	Ip                string
	PromptTokens      int
	TokenName         string
	UserId            int
	LogType           int
	Content           []*common.Message
	ChannelId         int
	ModelName         string
	Quota             int
	TokenId           int
	Group             string
	Other             *LogOther
	Execution         *TaskExecutionSnapshot
	NodeName          string // 任务发起节点；为空时回退当前节点
}

func RecordTaskBillingLog(params RecordTaskBillingLogParams) {
	if params.LogType == LogTypeConsume && !common.LogConsumeEnabled {
		return
	}
	username, _ := GetUsernameById(params.UserId, false)
	tokenName := ""
	if params.TokenId > 0 {
		if token, err := GetTokenById(params.TokenId); err == nil {
			tokenName = token.Name
		}
	}
	createdAt := common.GetTimestamp()
	other := params.Other
	log := &Log{
		UserId:    params.UserId,
		Username:  username,
		CreatedAt: createdAt,
		Type:      params.LogType,
		Content:   other.setContent(params.Content),
		TokenName: tokenName,
		ModelName: params.ModelName,
		Quota:     params.Quota,
		ChannelId: params.ChannelId,
		TokenId:   params.TokenId,
		Group:     params.Group,
		Other:     other.JSONString(),
	}
	if params.Execution != nil {
		log.UserAgent = params.Execution.UserAgent
	}
	err := createLog(log)
	if err != nil {
		common.SysLog(common.LogText("failed to record task billing log: %s", err.Error()))
	}
	if params.LogType == LogTypeConsume && common.DataExportEnabled {
		nodeName := params.NodeName
		if nodeName == "" {
			nodeName = common.NodeName
		}
		LogQuotaData(QuotaDataLogParams{
			UserID:    params.UserId,
			Username:  username,
			ModelName: params.ModelName,
			Quota:     params.Quota,
			CreatedAt: createdAt,
			UseGroup:  params.Group,
			TokenID:   params.TokenId,
			ChannelID: params.ChannelId,
			NodeName:  nodeName,
		})
	}
}

func buildLogsQuery(userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, channel int, group string, requestId string, upstreamRequestId string, userAgent string) (*gorm.DB, error) {
	tx := LOG_DB.Model(&Log{})
	if userId > 0 {
		tx = tx.Where("logs.user_id = ?", userId)
	}
	if logType != LogTypeUnknown {
		tx = tx.Where("logs.type = ?", logType)
	}
	var err error
	if tx, err = applyExplicitLogTextFilter(tx, "logs.model_name", modelName); err != nil {
		return nil, err
	}
	if tx, err = applyExplicitLogTextFilter(tx, "logs.username", username); err != nil {
		return nil, err
	}
	if tokenName != "" {
		tx = tx.Where("logs.token_name = ?", tokenName)
	}
	if requestId != "" {
		tx = tx.Where("logs.request_id = ?", requestId)
	}
	if upstreamRequestId != "" {
		tx = tx.Where("logs.upstream_request_id = ?", upstreamRequestId)
	}
	if userAgent != "" {
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			tx = tx.Where("positionCaseInsensitiveUTF8(logs.user_agent, ?) > 0", userAgent)
		} else {
			pattern := strings.NewReplacer("!", "!!", "%", "!%", "_", "!_").Replace(strings.ToLower(userAgent))
			tx = tx.Where("LOWER(logs.user_agent) LIKE ? ESCAPE '!'", "%"+pattern+"%")
		}
	}
	if startTimestamp != 0 {
		tx = tx.Where("logs.created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("logs.created_at <= ?", endTimestamp)
	}
	if channel != 0 {
		tx = tx.Where("logs.channel_id = ?", channel)
	}
	if group != "" {
		tx = tx.Where("logs."+logGroupCol+" = ?", group)
	}
	return tx, nil
}

var logCSVHeader = []string{
	"id", "created_at", "type", "user_id", "username", "token_name", "model_name",
	"quota", "prompt_tokens", "completion_tokens", "use_time", "is_stream", "channel_id",
	"group", "ip", "request_id", "upstream_request_id", "content", "other", "user_agent",
}

var userLogCSVHeader = []string{
	"id", "created_at", "type", "user_id", "username", "token_name", "model_name",
	"quota", "prompt_tokens", "completion_tokens", "use_time", "is_stream", "group",
	"ip", "request_id", "content", "other", "user_agent",
}

// WriteLogsCSV streams matching usage logs without materializing the complete
// result set or requiring client-side pagination.
func WriteLogsCSV(writer io.Writer, userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, channel int, group string, requestId string, upstreamRequestId string, viewerRole int, selfView bool, userAgent string) error {
	if selfView {
		// Self exports are intentionally independent of administrator-only
		// channel and upstream-request filters as well as their hidden columns.
		username = ""
		channel = 0
		upstreamRequestId = ""
	}
	tx, err := buildLogsQuery(userId, logType, startTimestamp, endTimestamp, modelName, username, tokenName, channel, group, requestId, upstreamRequestId, userAgent)
	if err != nil {
		return err
	}
	order := "logs.created_at desc, logs.id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	rows, err := tx.Order(order).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()

	csvWriter := csv.NewWriter(writer)
	header := logCSVHeader
	if selfView {
		header = userLogCSVHeader
	}
	if err := csvWriter.Write(header); err != nil {
		return err
	}
	visibility := logOtherVisibilityUser
	if !selfView && viewerRole >= common.RoleRootUser {
		visibility = logOtherVisibilityRoot
	} else if !selfView && viewerRole >= common.RoleAdminUser {
		visibility = logOtherVisibilityAdmin
	}
	rowID := 0
	for rows.Next() {
		var entry Log
		if err := tx.ScanRows(rows, &entry); err != nil {
			return err
		}
		rowID++
		if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
			entry.Id = rowID
		}
		if !selfView && visibility != logOtherVisibilityUser {
			restoreOriginalErrorContent(&entry)
		}
		entry.formatForViewer(visibility)
		record := []string{
			strconv.Itoa(entry.Id), strconv.FormatInt(entry.CreatedAt, 10), strconv.Itoa(entry.Type),
			strconv.Itoa(entry.UserId), entry.Username, entry.TokenName, entry.ModelName,
			strconv.Itoa(entry.Quota), strconv.Itoa(entry.PromptTokens), strconv.Itoa(entry.CompletionTokens),
			strconv.Itoa(entry.UseTime), strconv.FormatBool(entry.IsStream),
		}
		if !selfView {
			record = append(record, strconv.Itoa(entry.ChannelId))
		}
		record = append(record, entry.Group, entry.Ip, entry.RequestId)
		if !selfView {
			record = append(record, entry.UpstreamRequestId)
		}
		userAgent := entry.UserAgent
		// Client-supplied metadata must remain text when opened in a spreadsheet.
		if strings.ContainsAny(userAgent[:min(1, len(userAgent))], "=+-@\t\r\n") {
			userAgent = "'" + userAgent
		}
		record = append(record, entry.Content, entry.Other, userAgent)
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

func GetAllLogs(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, startIdx int, num int, channel int, group string, requestId string, upstreamRequestId string, userAgent string) (logs []*Log, total int64, err error) {
	tx, err := buildLogsQuery(0, logType, startTimestamp, endTimestamp, modelName, username, tokenName, channel, group, requestId, upstreamRequestId, userAgent)
	if err != nil {
		return nil, 0, err
	}
	err = tx.Model(&Log{}).Count(&total).Error
	if err != nil {
		return nil, 0, err
	}
	order := "logs.created_at desc, logs.id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		return nil, 0, err
	}
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		assignDisplayLogIds(logs, startIdx)
	}

	channelIds := types.NewSet[int]()
	for _, log := range logs {
		if log.ChannelId != 0 {
			channelIds.Add(log.ChannelId)
		}
	}

	if channelIds.Len() > 0 {
		var channels []struct {
			Id   int    `gorm:"column:id"`
			Name string `gorm:"column:name"`
		}
		if common.MemoryCacheEnabled {
			// Cache get channel
			for _, channelId := range channelIds.Items() {
				if cacheChannel, err := CacheGetChannel(channelId); err == nil {
					channels = append(channels, struct {
						Id   int    `gorm:"column:id"`
						Name string `gorm:"column:name"`
					}{
						Id:   channelId,
						Name: cacheChannel.Name,
					})
				}
			}
		} else {
			// Bulk query channels from DB
			if err = DB.Table("channels").Select("id, name").Where("id IN ?", channelIds.Items()).Find(&channels).Error; err != nil {
				return logs, total, err
			}
		}
		channelMap := make(map[int]string, len(channels))
		for _, channel := range channels {
			channelMap[channel.Id] = channel.Name
		}
		for i := range logs {
			logs[i].ChannelName = channelMap[logs[i].ChannelId]
		}
	}

	fillLogModelIcons(logs)

	return logs, total, err
}

const logSearchCountLimit = 10000

// GetUserLogs returns one page of a user's logs. The total stops at
// logSearchCountLimit matching rows; totalCapped reports that more rows match.
func GetUserLogs(userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, tokenName string, startIdx int, num int, group string, requestId string, upstreamRequestId string, userAgent string) (logs []*Log, total int64, totalCapped bool, err error) {
	tx, err := buildLogsQuery(userId, logType, startTimestamp, endTimestamp, modelName, "", tokenName, 0, group, requestId, upstreamRequestId, userAgent)
	if err != nil {
		return nil, 0, false, err
	}
	// LIMIT on count(*) only caps its single result row, so count a capped
	// subquery to stop the scan; one extra row tells "exactly at the limit"
	// apart from "more than the limit".
	capped := tx.Session(&gorm.Session{}).Select("1").Limit(logSearchCountLimit + 1)
	err = LOG_DB.Table("(?) AS capped_logs", capped).Count(&total).Error
	if err != nil {
		common.SysError(common.LogText("failed to count user logs: %s", err.Error()))
		return nil, 0, false, common.NewMessage("Failed to query logs")
	}
	if total > logSearchCountLimit {
		total, totalCapped = logSearchCountLimit, true
	}
	order := "logs.id desc"
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	err = tx.Order(order).Limit(num).Offset(startIdx).Find(&logs).Error
	if err != nil {
		common.SysError(common.LogText("failed to search user logs: %s", err.Error()))
		return nil, 0, false, common.NewMessage("Failed to query logs")
	}

	formatUserLogs(logs, startIdx)
	fillLogModelIcons(logs)
	if console_setting.GetConsoleSetting().HideUpstreamRequestID {
		for _, entry := range logs {
			entry.UpstreamRequestId = ""
		}
	}
	return logs, total, totalCapped, err
}

// LogFilter is the usage-log search shared by the log list and the log export.
// Username and Channel are administrator filters.
type LogFilter struct {
	Type              int
	StartTimestamp    int64
	EndTimestamp      int64
	ModelName         string
	Username          string
	TokenName         string
	Channel           int
	Group             string
	RequestId         string
	UpstreamRequestId string
	UserAgent         string
}

func (f LogFilter) query(ctx context.Context, userID int) (*gorm.DB, error) {
	tx, err := buildLogsQuery(userID, f.Type, f.StartTimestamp, f.EndTimestamp, f.ModelName, f.Username, f.TokenName, f.Channel, f.Group, f.RequestId, f.UpstreamRequestId, f.UserAgent)
	if err != nil {
		return nil, err
	}
	return tx.WithContext(ctx), nil
}

// StreamAllLogs calls fn with each log matching filter, newest first, as an
// administrator with role sees it. Rows are read one at a time, so an export
// never holds the whole result in memory.
func StreamAllLogs(ctx context.Context, filter LogFilter, role int, fn func(*Log) error) error {
	tx, err := filter.query(ctx, 0)
	if err != nil {
		return err
	}
	visibility := logOtherVisibilityAdmin
	if role >= common.RoleRootUser {
		visibility = logOtherVisibilityRoot
	}
	channelNames := make(map[int]string)
	return streamLogs(tx, "logs.created_at desc, logs.id desc", func(log *Log) error {
		restoreOriginalErrorContent(log)
		if log.ChannelId != 0 {
			name, ok := channelNames[log.ChannelId]
			if !ok {
				if channel, err := CacheGetChannel(log.ChannelId); err == nil {
					name = channel.Name
				}
				channelNames[log.ChannelId] = name
			}
			log.ChannelName = name
		}
		log.formatForViewer(visibility)
		return fn(log)
	})
}

// StreamUserLogs is StreamAllLogs for one user's own logs, shaped like the
// user log list.
func StreamUserLogs(ctx context.Context, userId int, filter LogFilter, fn func(*Log) error) error {
	filter.Username, filter.Channel, filter.UpstreamRequestId = "", 0, ""
	tx, err := filter.query(ctx, userId)
	if err != nil {
		return err
	}
	count := 0
	return streamLogs(tx, "logs.id desc", func(log *Log) error {
		count++
		log.Id = count
		log.ChannelName = ""
		log.ChannelId = 0
		log.UpstreamRequestId = ""
		log.formatForViewer(logOtherVisibilityUser)
		return fn(log)
	})
}

func streamLogs(tx *gorm.DB, order string, fn func(*Log) error) error {
	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		order = clickHouseLogOrder("logs.")
	}
	rows, err := tx.Model(&Log{}).Order(order).Rows()
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var log Log
		if err := LOG_DB.ScanRows(rows, &log); err != nil {
			return err
		}
		if err := fn(&log); err != nil {
			return err
		}
	}
	if err := rows.Err(); err != nil {
		return reportDirectDatabaseError(tx, err)
	}
	return nil
}

type Stat struct {
	Quota       int   `json:"quota"`
	Rpm         int   `json:"rpm"`
	Tpm         int   `json:"tpm"`
	TotalTokens int64 `json:"total_tokens"`
	// RequestCount, InputTokens and CacheReadTokens cover the same consume
	// logs as TotalTokens. InputTokens includes cached input, so
	// CacheReadTokens / InputTokens is the cache hit rate.
	RequestCount    int64 `json:"request_count"`
	InputTokens     int64 `json:"input_tokens"`
	CacheReadTokens int64 `json:"cache_read_tokens"`
}

// fillLogModelIcons populates the transient model/provider icon fields on each
// log row from the model metadata tables so the log UI can render icons without
// an extra request. Icons are not persisted on the log table (gorm:"-").
func fillLogModelIcons(logs []*Log) {
	if len(logs) == 0 || DB == nil {
		return
	}
	names := make([]string, 0, len(logs))
	seen := make(map[string]struct{}, len(logs))
	for _, entry := range logs {
		if entry.ModelName == "" {
			continue
		}
		if _, ok := seen[entry.ModelName]; ok {
			continue
		}
		seen[entry.ModelName] = struct{}{}
		names = append(names, entry.ModelName)
	}
	if len(names) == 0 {
		return
	}
	var models []Model
	if err := DB.Select("model_name", "icon", "vendor_id").Where("model_name IN ?", names).Find(&models).Error; err != nil {
		return
	}
	icons := make(map[string]string, len(models))
	vendorIDs := make([]int, 0, len(models))
	seenVendors := make(map[int]struct{})
	for _, item := range models {
		icons[item.ModelName] = item.Icon
		if item.VendorID > 0 {
			if _, ok := seenVendors[item.VendorID]; !ok {
				seenVendors[item.VendorID] = struct{}{}
				vendorIDs = append(vendorIDs, item.VendorID)
			}
		}
	}
	vendorIcons := make(map[int]string, len(vendorIDs))
	if len(vendorIDs) > 0 {
		var vendors []Vendor
		if err := DB.Select("id", "icon").Where("id IN ?", vendorIDs).Find(&vendors).Error; err == nil {
			for _, vendor := range vendors {
				vendorIcons[vendor.Id] = vendor.Icon
			}
		}
	}
	for _, entry := range logs {
		entry.ModelIcon = icons[entry.ModelName]
		for _, item := range models {
			if item.ModelName == entry.ModelName {
				entry.ProviderIcon = vendorIcons[item.VendorID]
				break
			}
		}
	}
}

// GetTokenRPM returns consume-log counts for the last minute in one grouped query.
func GetTokenRPM(tokenIDs []int) (map[int]int, error) {
	result := make(map[int]int, len(tokenIDs))
	if len(tokenIDs) == 0 {
		return result, nil
	}
	for _, tokenID := range tokenIDs {
		result[tokenID] = 0
	}
	if LOG_DB == nil {
		return result, errors.New("日志数据库未初始化")
	}
	var rows []struct {
		TokenID int `gorm:"column:token_id"`
		RPM     int `gorm:"column:rpm"`
	}
	err := LOG_DB.Table("logs").
		Select("token_id, COUNT(*) AS rpm").
		Where("type = ? AND created_at >= ? AND token_id IN ?", LogTypeConsume, time.Now().Add(-60*time.Second).Unix(), tokenIDs).
		Group("token_id").
		Scan(&rows).Error
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		result[row.TokenID] = row.RPM
	}
	return result, nil
}

// GetUserTokenRPM limits token RPM results to tokens owned by the user.
func GetUserTokenRPM(userID int, tokenIDs []int) (map[int]int, error) {
	result := make(map[int]int, len(tokenIDs))
	if userID <= 0 || len(tokenIDs) == 0 {
		return result, nil
	}
	if DB == nil {
		return result, errors.New("主数据库未初始化")
	}
	ownedTokenIDs := make([]int, 0, len(tokenIDs))
	if err := DB.Model(&Token{}).
		Where("user_id = ? AND id IN ?", userID, tokenIDs).
		Pluck("id", &ownedTokenIDs).Error; err != nil {
		return nil, err
	}
	return GetTokenRPM(ownedTokenIDs)
}

// logStatSelect is the SELECT list SumUsedQuota aggregates the consume stat
// with, so the log database returns one row instead of shipping every log in
// the range to the application. initLogStatAggregation builds it once LOG_DB
// is ready; it stays empty for a log database type without a spelling here.
var logStatSelect string

// JSON keys inside the other column that carry per-protocol token semantics.
const (
	logOtherInputTotal   = "input_tokens_total"
	logOtherCacheRead    = "cache_tokens"
	logOtherCacheWrite   = "cache_creation_tokens"
	logOtherCacheWrite5m = "cache_creation_tokens_5m"
	logOtherCacheWrite1h = "cache_creation_tokens_1h"
	logOtherClaude       = "claude"
)

// logStatSQL is one log database's spelling of the consume-stat aggregation.
type logStatSQL struct {
	readable      string // condition: the key readers below can parse other
	intKeyFormat  string // %[1]s is the key; NULL or 0 when the key is absent
	trueKeyFormat string // %[1]s is the key; holds when the key is true
	greatest      string // two-argument maximum function
}

func (d logStatSQL) intKey(key string) string {
	return fmt.Sprintf(d.intKeyFormat, key)
}

func (d logStatSQL) nonNegative(expr string) string {
	return d.greatest + "(COALESCE(" + expr + ", 0), 0)"
}

// initLogStatAggregation picks the aggregation spelling for the log database.
// PostgreSQL 16 validates metadata exactly with pg_input_is_valid; older
// servers can only screen for an object-shaped value, and metadata that passes
// the screen but still fails to parse makes that SumUsedQuota call fall back
// to row streaming.
func initLogStatAggregation() {
	var d logStatSQL
	switch common.LogDatabaseType() {
	case common.DatabaseTypePostgreSQL:
		// PostgreSQL's JSON readers reject an escaped NUL anywhere in the
		// document. Rewriting it to an escaped space keeps the text valid JSON
		// (also when the backslash is itself escaped) and leaves every number
		// the aggregation reads untouched.
		doc := `replace(other, '\u0000', '\u0020')`
		d = logStatSQL{
			readable:      `other ~ '^\s*\{.*\}\s*$'`,
			intKeyFormat:  "CASE WHEN (" + doc + "::json->>'%[1]s') ~ '^-?[0-9]+$' THEN (" + doc + "::json->>'%[1]s')::bigint END",
			trueKeyFormat: "(" + doc + "::json->>'%[1]s') IN ('true', '1')",
			greatest:      "GREATEST",
		}
		var versionNum int
		if err := LOG_DB.Raw("SELECT current_setting('server_version_num')::integer").Scan(&versionNum).Error; err != nil {
			common.SysError("failed to read log database version, screening consume-stat metadata by shape: " + err.Error())
		} else if versionNum >= 160000 {
			d.readable = "pg_input_is_valid(" + doc + ", 'json')"
		}
	case common.DatabaseTypeMySQL:
		d = logStatSQL{
			readable:      "other IS NOT NULL AND JSON_VALID(other)",
			intKeyFormat:  "CAST(JSON_EXTRACT(other, '$.%[1]s') AS SIGNED)",
			trueKeyFormat: "CAST(JSON_EXTRACT(other, '$.%[1]s') AS SIGNED) = 1",
			greatest:      "GREATEST",
		}
	case common.DatabaseTypeSQLite:
		d = logStatSQL{
			readable:      "other IS NOT NULL AND json_valid(other)",
			intKeyFormat:  "CAST(json_extract(other, '$.%[1]s') AS INTEGER)",
			trueKeyFormat: "COALESCE(CAST(json_extract(other, '$.%[1]s') AS INTEGER), 0) = 1",
			greatest:      "MAX",
		}
	case common.DatabaseTypeClickHouse:
		d = logStatSQL{
			readable:      "isValidJSON(other)",
			intKeyFormat:  "JSONExtractInt(other, '%[1]s')",
			trueKeyFormat: "JSONExtractBool(other, '%[1]s') = 1",
			greatest:      "greatest",
		}
	default:
		logStatSelect = ""
		return
	}
	input := "COALESCE(SUM(" + normalizedInputExpr(d) + "), 0)"
	output := "COALESCE(SUM(" + d.nonNegative("completion_tokens") + "), 0)"
	cacheRead := "COALESCE(SUM(CASE WHEN " + d.readable + " THEN " + d.nonNegative(d.intKey(logOtherCacheRead)) + " ELSE 0 END), 0)"
	logStatSelect = "COALESCE(sum(quota), 0) AS quota, COUNT(*) AS request_count, " +
		input + " AS input_tokens, " + output + " AS output_tokens, " + cacheRead + " AS cache_read_tokens"
}

// normalizedInputExpr mirrors sumLogTokensStreamed's per-row normalization in
// SQL: the settled input total wins when present and positive; Claude rows add
// cache reads and writes on top of prompt_tokens; every other row already
// counts cache reads inside prompt_tokens. The metadata is only read inside
// the outer CASE branch, so unreadable values never reach a JSON reader.
func normalizedInputExpr(d logStatSQL) string {
	inputTotal := d.intKey(logOtherInputTotal)
	cacheRead := d.nonNegative(d.intKey(logOtherCacheRead))
	cacheWrite := d.nonNegative(d.intKey(logOtherCacheWrite))
	cacheWrite5m := d.nonNegative(d.intKey(logOtherCacheWrite5m))
	cacheWrite1h := d.nonNegative(d.intKey(logOtherCacheWrite1h))
	prompt := d.nonNegative("prompt_tokens")
	return "CASE WHEN " + d.readable + " THEN CASE" +
		" WHEN " + inputTotal + " > 0 THEN " + inputTotal +
		" WHEN " + fmt.Sprintf(d.trueKeyFormat, logOtherClaude) +
		" THEN " + prompt + " + " + cacheRead +
		" + CASE WHEN " + cacheWrite5m + " > 0 OR " + cacheWrite1h + " > 0" +
		" THEN " + cacheWrite5m + " + " + cacheWrite1h +
		" ELSE " + cacheWrite + " END" +
		" ELSE " + prompt + " END" +
		" ELSE " + prompt + " END"
}

// logTokenTotals is the request and token part of the consume stat. Input
// counts cached input too, so CacheRead / Input is the cache hit rate.
type logTokenTotals struct {
	Requests  int64
	Input     int64
	Output    int64
	CacheRead int64
}

// sumUsedQuotaAggregated computes the consume stat in a single server-side
// aggregation so the log database returns one row instead of streaming every
// consume log over the wire.
func sumUsedQuotaAggregated(tx *gorm.DB, selectList string) (quota int64, totals logTokenTotals, err error) {
	var result struct {
		Quota           sql.NullString
		RequestCount    sql.NullString
		InputTokens     sql.NullString
		OutputTokens    sql.NullString
		CacheReadTokens sql.NullString
	}
	if err := tx.Select(selectList).Scan(&result).Error; err != nil {
		return 0, totals, err
	}
	fields := []struct {
		value  sql.NullString
		target *int64
	}{
		{result.Quota, &quota},
		{result.RequestCount, &totals.Requests},
		{result.InputTokens, &totals.Input},
		{result.OutputTokens, &totals.Output},
		{result.CacheReadTokens, &totals.CacheRead},
	}
	for _, field := range fields {
		if *field.target, err = parseAggregatedInt(field.value); err != nil {
			return 0, logTokenTotals{}, err
		}
	}
	return quota, totals, nil
}

// parseAggregatedInt reads a SUM() result delivered as numeric text. Engines
// with numeric SUM stay exact past int64 and ParseInt applies the same upper
// bound as the streaming fallback's overflow guard.
func parseAggregatedInt(value sql.NullString) (int64, error) {
	text := strings.TrimSpace(value.String)
	if text == "" {
		return 0, nil
	}
	return strconv.ParseInt(text, 10, 64)
}

// addLogTokens adds a positive token count to a stat counter; zero and
// negative counts from historical rows are ignored.
func addLogTokens(sum *int64, value int64) error {
	if value <= 0 {
		return nil
	}
	if *sum > math.MaxInt64-value {
		return errors.New("log token total exceeds supported range")
	}
	*sum += value
	return nil
}

// sumLogTokensStreamed is the fallback when the server-side aggregation fails,
// for example on metadata that passes PostgreSQL's pre-16 shape screen but
// does not parse: it streams only token counts and metadata; decoding in Go
// keeps historical empty/malformed metadata safe across all supported log
// databases. prompt_tokens means something different per upstream protocol:
// OpenAI and Gemini report cache reads inside the prompt total, while Claude
// Messages logs input_tokens without them. Each row is normalized to one input
// total so a cached token is never counted twice.
func sumLogTokensStreamed(tx *gorm.DB) (logTokenTotals, error) {
	var totals logTokenTotals
	rows, err := tx.Select("COALESCE(prompt_tokens, 0), COALESCE(completion_tokens, 0), COALESCE(other, '')").Rows()
	if err != nil {
		return totals, err
	}
	defer rows.Close()
	for rows.Next() {
		var prompt, output int64
		var other string
		if err := rows.Scan(&prompt, &output, &other); err != nil {
			return logTokenTotals{}, err
		}
		var usage struct {
			CacheRead        int64 `json:"cache_tokens"`
			CacheWrite       int64 `json:"cache_creation_tokens"`
			CacheWrite5m     int64 `json:"cache_creation_tokens_5m"`
			CacheWrite1h     int64 `json:"cache_creation_tokens_1h"`
			InputTokensTotal int64 `json:"input_tokens_total"`
			Claude           bool  `json:"claude"`
		}
		decoded := common.UnmarshalJsonStr(other, &usage) == nil
		input := []int64{prompt}
		switch {
		case decoded && usage.InputTokensTotal > 0:
			// The settlement path already normalized the total input, cache
			// reads and writes included, so prompt_tokens must not be used.
			input = []int64{usage.InputTokensTotal}
		case decoded && usage.Claude:
			// Claude Messages logs input_tokens only; both caches are extra.
			input = append(input, usage.CacheRead)
			if usage.CacheWrite5m > 0 || usage.CacheWrite1h > 0 {
				input = append(input, usage.CacheWrite5m, usage.CacheWrite1h)
			} else {
				input = append(input, usage.CacheWrite)
			}
		}
		for _, value := range input {
			if err := addLogTokens(&totals.Input, value); err != nil {
				return logTokenTotals{}, err
			}
		}
		if err := addLogTokens(&totals.Output, output); err != nil {
			return logTokenTotals{}, err
		}
		if decoded {
			if err := addLogTokens(&totals.CacheRead, usage.CacheRead); err != nil {
				return logTokenTotals{}, err
			}
		}
		totals.Requests++
	}
	if err := rows.Err(); err != nil {
		return logTokenTotals{}, err
	}
	return totals, nil
}

func SumUsedQuota(userId int, logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string, channel int, group string, requestId string, upstreamRequestId string, userAgent string) (stat Stat, err error) {
	tx, err := buildLogsQuery(userId, logType, startTimestamp, endTimestamp, modelName, username, tokenName, channel, group, requestId, upstreamRequestId, userAgent)
	if err != nil {
		return stat, err
	}
	tx = tx.Where("logs.type = ?", LogTypeConsume).Session(&gorm.Session{})
	var totals logTokenTotals
	aggregated := false
	if logStatSelect != "" {
		quota, aggregatedTotals, aggErr := sumUsedQuotaAggregated(tx, logStatSelect)
		if aggErr == nil {
			stat.Quota = int(quota)
			totals = aggregatedTotals
			aggregated = true
		} else {
			common.SysError("failed to aggregate log stat server-side, falling back to row streaming: " + aggErr.Error())
		}
	}
	if !aggregated {
		if err := tx.Select("COALESCE(sum(quota), 0) quota").Scan(&stat).Error; err != nil {
			common.SysError("failed to query log stat: " + err.Error())
			return stat, errors.New("查询统计数据失败")
		}
		streamedTotals, streamErr := sumLogTokensStreamed(tx)
		if streamErr != nil {
			common.SysError("failed to query log token total: " + streamErr.Error())
			return stat, errors.New("查询统计数据失败")
		}
		totals = streamedTotals
	}
	stat.TotalTokens = totals.Input
	if err := addLogTokens(&stat.TotalTokens, totals.Output); err != nil {
		common.SysError("failed to query log token total: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}
	stat.RequestCount = totals.Requests
	stat.InputTokens = totals.Input
	stat.CacheReadTokens = totals.CacheRead

	// Rates continue to describe the last minute, independently of the chosen date range.
	rpmTpmQuery, err := buildLogsQuery(userId, LogTypeConsume, time.Now().Add(-60*time.Second).Unix(), 0, modelName, username, tokenName, channel, group, requestId, upstreamRequestId, userAgent)
	if err != nil {
		return stat, err
	}
	var rateStat struct {
		Rpm int
		Tpm int
	}
	if err := rpmTpmQuery.Select("count(*) rpm, COALESCE(sum(prompt_tokens), 0) + COALESCE(sum(completion_tokens), 0) tpm").Scan(&rateStat).Error; err != nil {
		common.SysError("failed to query rpm/tpm stat: " + err.Error())
		return stat, errors.New("查询统计数据失败")
	}
	stat.Rpm, stat.Tpm = rateStat.Rpm, rateStat.Tpm
	return stat, nil
}

func SumUsedToken(logType int, startTimestamp int64, endTimestamp int64, modelName string, username string, tokenName string) (token int) {
	tx := LOG_DB.Table("logs").Select("COALESCE(sum(prompt_tokens), 0) + COALESCE(sum(completion_tokens), 0)")
	if username != "" {
		tx = tx.Where("username = ?", username)
	}
	if tokenName != "" {
		tx = tx.Where("token_name = ?", tokenName)
	}
	if startTimestamp != 0 {
		tx = tx.Where("created_at >= ?", startTimestamp)
	}
	if endTimestamp != 0 {
		tx = tx.Where("created_at <= ?", endTimestamp)
	}
	if modelName != "" {
		tx = tx.Where("model_name = ?", modelName)
	}
	tx.Where("type = ?", LogTypeConsume).Scan(&token)
	return token
}

func CountOldLog(ctx context.Context, targetTimestamp int64) (int64, error) {
	var total int64
	if err := LOG_DB.WithContext(ctx).Model(&Log{}).Where("created_at < ?", targetTimestamp).Count(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

func DeleteOldLogBatch(ctx context.Context, targetTimestamp int64, limit int) (int64, error) {
	if limit <= 0 {
		limit = 100
	}
	if nil != ctx.Err() {
		return 0, ctx.Err()
	}

	if common.UsingLogDatabase(common.DatabaseTypeClickHouse) {
		// ClickHouse DELETE is a heavy mutation that rewrites data parts, so
		// per-batch mutations would be pathologically slow. Remove all matching
		// rows in a single synchronous mutation regardless of limit; the reported
		// count lets the caller's progress loop complete in one pass.
		total, err := CountOldLog(ctx, targetTimestamp)
		if err != nil {
			return 0, err
		}
		if total == 0 {
			return 0, nil
		}
		if err := LOG_DB.WithContext(ctx).Exec(
			"ALTER TABLE logs DELETE WHERE created_at < ? SETTINGS mutations_sync = 1",
			targetTimestamp,
		).Error; err != nil {
			return 0, err
		}
		return total, nil
	}

	result := LOG_DB.WithContext(ctx).Where("created_at < ?", targetTimestamp).Limit(limit).Delete(&Log{})
	if nil != result.Error {
		return 0, result.Error
	}
	return result.RowsAffected, nil
}
