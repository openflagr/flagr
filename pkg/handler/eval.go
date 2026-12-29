package handler

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"math/rand/v2"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/openflagr/flagr/pkg/config"
	"github.com/openflagr/flagr/pkg/entity"
	"github.com/openflagr/flagr/pkg/util"
	"github.com/openflagr/flagr/swagger_gen/models"
	"github.com/openflagr/flagr/swagger_gen/restapi/operations/evaluation"
	"gorm.io/gorm"

	"github.com/bsm/ratelimit"
	"github.com/davecgh/go-spew/spew"
	"github.com/go-openapi/runtime/middleware"
	"github.com/go-openapi/strfmt"
	"github.com/go-openapi/validate"
	"github.com/zhouzhuojie/conditions"
)

// Eval is the Eval interface
type Eval interface {
	GetEvaluation(evaluation.GetEvaluationParams) middleware.Responder
	GetEvaluationBatch(evaluation.GetEvaluationBatchParams) middleware.Responder
	PostEvaluation(evaluation.PostEvaluationParams) middleware.Responder
	PostEvaluationBatch(evaluation.PostEvaluationBatchParams) middleware.Responder
}

// NewEval creates a new Eval instance
func NewEval() Eval {
	return &eval{}
}

type eval struct{}

func evalGetQueryTooLong(rawQueryLen int) *models.Error {
	max := config.Config.EvalGetMaxURLBytes
	if max <= 0 || rawQueryLen <= max {
		return nil
	}
	return ErrorMessage("GET evaluation query length %d exceeds maximum of %d; use POST", rawQueryLen, max)
}

func (e *eval) GetEvaluation(params evaluation.GetEvaluationParams) middleware.Responder {
	evalContext, errPayload := decodeEvalContextFromGet(
		params.HTTPRequest, len(params.HTTPRequest.URL.RawQuery), params.JSON)
	if errPayload != nil {
		return evaluation.NewGetEvaluationDefault(http.StatusBadRequest).WithPayload(errPayload)
	}
	evalContext.EntityContext = InjectBuiltInContext(evalContext.EntityContext, params.HTTPRequest)
	evalResult := EvalFlag(evalContext)
	resp := evaluation.NewGetEvaluationOK()
	resp.SetPayload(evalResult)
	return resp
}

func (e *eval) GetEvaluationBatch(params evaluation.GetEvaluationBatchParams) middleware.Responder {
	batchReq, errPayload := decodeEvaluationBatchFromGet(
		params.HTTPRequest, len(params.HTTPRequest.URL.RawQuery), params.JSON)
	if errPayload != nil {
		return evaluation.NewGetEvaluationBatchDefault(http.StatusBadRequest).WithPayload(errPayload)
	}
	results, errPayload := EvaluateBatch(&batchReq, nil)
	if errPayload != nil {
		return evaluation.NewGetEvaluationBatchDefault(http.StatusBadRequest).WithPayload(errPayload)
	}
	resp := evaluation.NewGetEvaluationBatchOK()
	resp.SetPayload(results)
	return resp
}

func (e *eval) PostEvaluation(params evaluation.PostEvaluationParams) middleware.Responder {
	evalContext := params.Body
	if evalContext == nil {
		return evaluation.NewPostEvaluationDefault(http.StatusBadRequest).WithPayload(
			ErrorMessage("empty body"))
	}

	// Inject built-in context keys (@ts_*, @http_*) into entityContext
	evalContext.EntityContext = InjectBuiltInContext(evalContext.EntityContext, params.HTTPRequest)

	evalResult := EvalFlag(*evalContext)
	resp := evaluation.NewPostEvaluationOK()
	resp.SetPayload(evalResult)
	return resp
}

func (e *eval) PostEvaluationBatch(params evaluation.PostEvaluationBatchParams) middleware.Responder {
	if params.Body == nil {
		return evaluation.NewPostEvaluationBatchDefault(http.StatusBadRequest).WithPayload(
			ErrorMessage("empty body"))
	}
	results, errPayload := EvaluateBatch(params.Body, params.HTTPRequest)
	if errPayload != nil {
		return evaluation.NewPostEvaluationBatchDefault(http.StatusBadRequest).WithPayload(errPayload)
	}

	resp := evaluation.NewPostEvaluationBatchOK()
	resp.SetPayload(results)
	return resp
}

// Batch evaluation (POST and GET /evaluation/batch)

func dedupeSlice[T comparable](in []T) []T {
	if len(in) <= 1 {
		return in
	}
	seen := make(map[T]struct{}, len(in))
	out := make([]T, 0, len(in))
	for _, v := range in {
		if _, exists := seen[v]; !exists {
			seen[v] = struct{}{}
			out = append(out, v)
		}
	}
	return out
}

// EvaluateBatch runs the same logic as POST/GET /evaluation/batch for the given request body.
// When r is non-nil, built-in context keys (@ts_*, @http_*) are injected per entity (POST path).
func EvaluateBatch(batchReq *models.EvaluationBatchRequest, r *http.Request) (*models.EvaluationBatchResponse, *models.Error) {
	if batchReq == nil {
		return nil, ErrorMessage("empty batch request")
	}
	entities := batchReq.Entities
	flagIDs := dedupeSlice(batchReq.FlagIDs)
	flagKeys := dedupeSlice(batchReq.FlagKeys)
	flagTags := batchReq.FlagTags
	flagTagsOperator := batchReq.FlagTagsOperator

	if maxBatchSize := config.Config.EvalBatchSize; maxBatchSize > 0 {
		flagsPerEntity := len(flagIDs) + len(flagKeys)
		if len(flagTags) > 0 {
			flagsPerEntity++
		}
		if total := len(entities) * flagsPerEntity; total > maxBatchSize {
			return nil, ErrorMessage("batch evaluation size %d exceeds maximum allowed size of %d", total, maxBatchSize)
		}
	}

	var taggedFlags []*entity.Flag
	if len(flagTags) > 0 {
		taggedFlags = GetEvalCache().GetByTags(flagTags, flagTagsOperator)
	}

	est := len(entities) * (len(flagIDs) + len(flagKeys) + len(taggedFlags))
	results := &models.EvaluationBatchResponse{
		EvaluationResults: make([]*models.EvalResult, 0, est),
	}

	enableDebug := batchReq.EnableDebug
	for _, ent := range entities {
		if ent == nil {
			continue
		}
		ent.EntityContext = InjectBuiltInContext(ent.EntityContext, r)
		base := models.EvalContext{
			EnableDebug:   enableDebug,
			EntityContext: ent.EntityContext,
			EntityID:      ent.EntityID,
			EntityType:    ent.EntityType,
		}
		if len(taggedFlags) > 0 {
			evalContext := base
			evalContext.FlagTags = flagTags
			evalContext.FlagTagsOperator = flagTagsOperator
			for _, f := range taggedFlags {
				results.EvaluationResults = append(results.EvaluationResults, EvalFlagWithContext(f, evalContext))
			}
		}
		for _, flagID := range flagIDs {
			evalContext := base
			evalContext.FlagID = flagID
			results.EvaluationResults = append(results.EvaluationResults, EvalFlag(evalContext))
		}
		for _, flagKey := range flagKeys {
			evalContext := base
			evalContext.FlagKey = flagKey
			results.EvaluationResults = append(results.EvaluationResults, EvalFlag(evalContext))
		}
	}

	return results, nil
}

// GET evaluation: query decode and POST-parity validation

func evalGetMissingJSONParam() *models.Error {
	return ErrorMessage("missing required query parameter json")
}

// decodeFromGetQuery: raw query length (as received), json param, unmarshal, then schema validation.
func decodeFromGetQuery(req *http.Request, rawQueryLen int, jsonParam string, label string, dest any, validate func() *models.Error) *models.Error {
	if errPayload := evalGetQueryTooLong(rawQueryLen); errPayload != nil {
		return errPayload
	}
	if jsonParam == "" {
		return evalGetMissingJSONParam()
	}
	if err := json.Unmarshal([]byte(jsonParam), dest); err != nil {
		return ErrorMessage("json is not valid %s: %v", label, err)
	}
	return validate()
}

func decodeEvalContextFromGet(req *http.Request, rawQueryLen int, jsonParam string) (models.EvalContext, *models.Error) {
	var evalContext models.EvalContext
	if errPayload := decodeFromGetQuery(req, rawQueryLen, jsonParam, "evalContext", &evalContext, func() *models.Error {
		return validateEvalContextAfterJSON(req, &evalContext)
	}); errPayload != nil {
		return models.EvalContext{}, errPayload
	}
	return evalContext, nil
}

func decodeEvaluationBatchFromGet(req *http.Request, rawQueryLen int, jsonParam string) (models.EvaluationBatchRequest, *models.Error) {
	var batchReq models.EvaluationBatchRequest
	if errPayload := decodeFromGetQuery(req, rawQueryLen, jsonParam, "evaluationBatchRequest", &batchReq, func() *models.Error {
		return validateEvaluationBatchRequestAfterJSON(req, &batchReq)
	}); errPayload != nil {
		return models.EvaluationBatchRequest{}, errPayload
	}
	return batchReq, nil
}

type swaggerValidated interface {
	Validate(strfmt.Registry) error
	ContextValidate(context.Context, strfmt.Registry) error
}

func validateSwaggerModelAfterJSON(r *http.Request, label string, v swaggerValidated) *models.Error {
	if v == nil {
		return ErrorMessage("json is not valid %s: empty object", label)
	}
	formats := strfmt.Default
	if err := v.Validate(formats); err != nil {
		return ErrorMessage("json is not valid %s: %v", label, err)
	}
	ctx := context.Background()
	if r != nil {
		ctx = validate.WithOperationRequest(r.Context())
	}
	if err := v.ContextValidate(ctx, formats); err != nil {
		return ErrorMessage("json is not valid %s: %v", label, err)
	}
	return nil
}

// validateEvalContextAfterJSON applies the same checks as POST /evaluation BindRequest
// (body.Validate + body.ContextValidate) after GET json has been unmarshaled.
func validateEvalContextAfterJSON(r *http.Request, evalContext *models.EvalContext) *models.Error {
	if evalContext == nil {
		return ErrorMessage("json is not valid evalContext: empty object")
	}
	return validateSwaggerModelAfterJSON(r, "evalContext", evalContext)
}

func validateEvaluationBatchRequestAfterJSON(r *http.Request, batchReq *models.EvaluationBatchRequest) *models.Error {
	if batchReq == nil {
		return ErrorMessage("json is not valid evaluationBatchRequest: empty object")
	}
	return validateSwaggerModelAfterJSON(r, "evaluationBatchRequest", batchReq)
}

// BlankResult creates a blank result
func BlankResult(f *entity.Flag, evalContext models.EvalContext, msg string) *models.EvalResult {
	flagID := uint(0)
	flagKey := ""
	flagSnapshotID := uint(0)
	var flagTags []string
	var dataRecordsEnabled bool
	if f != nil {
		flagID = f.ID
		flagSnapshotID = f.SnapshotID
		flagKey = f.Key
		flagTags = f.FlagEvaluation.TagValues
		dataRecordsEnabled = f.DataRecordsEnabled
	}
	ec := evalContext
	return &models.EvalResult{
		EvalContext: &ec,
		EvalDebugLog: &models.EvalDebugLog{
			Msg:              msg,
			SegmentDebugLogs: nil,
		},
		FlagID:             int64(flagID),
		FlagKey:            flagKey,
		FlagSnapshotID:     int64(flagSnapshotID),
		FlagTags:           flagTags,
		Timestamp:          util.TimeNow(),
		RecordSource:       models.EvalResultRecordSourceEvaluation,
		DataRecordsEnabled: dataRecordsEnabled,
	}
}

var LookupFlag = func(evalContext models.EvalContext) *entity.Flag {
	cache := GetEvalCache()
	if evalContext.FlagID > 0 {
		if f := cache.GetByFlagKeyOrID(evalContext.FlagID); f != nil {
			return f
		}
	}
	if evalContext.FlagKey != "" {
		return cache.GetByFlagKeyOrID(evalContext.FlagKey)
	}
	return nil
}

var EvalFlagsByTags = func(evalContext models.EvalContext) []*models.EvalResult {
	cache := GetEvalCache()
	fs := cache.GetByTags(evalContext.FlagTags, evalContext.FlagTagsOperator)
	results := make([]*models.EvalResult, 0, len(fs))
	for _, f := range fs {
		results = append(results, EvalFlagWithContext(f, evalContext))
	}
	return results
}

var EvalFlag = func(evalContext models.EvalContext) *models.EvalResult {
	flag := LookupFlag(evalContext)
	return EvalFlagWithContext(flag, evalContext)
}

var EvalFlagWithContext = func(flag *entity.Flag, evalContext models.EvalContext) *models.EvalResult {
	if flag == nil {
		flagID := util.SafeUint(evalContext.FlagID)
		emptyFlag := &entity.Flag{Model: gorm.Model{ID: flagID}, Key: evalContext.FlagKey}
		return BlankResult(emptyFlag, evalContext, fmt.Sprintf("flagID %v not found or deleted", flagID))
	}

	if !flag.Enabled {
		return BlankResult(flag, evalContext, fmt.Sprintf("flagID %v is not enabled", flag.ID))
	}

	if len(flag.Segments) == 0 {
		return BlankResult(flag, evalContext, fmt.Sprintf("flagID %v has no segments", flag.ID))
	}

	if evalContext.EntityID == "" {
		evalContext.EntityID = "randomly_generated_" + strconv.FormatInt(int64(rand.Int32()), 10)
	}

	if flag.EntityType != "" {
		evalContext.EntityType = flag.EntityType
	}

	debug := config.Config.EvalDebugEnabled && evalContext.EnableDebug
	var vID uint
	var sID int64
	var logs []*models.SegmentDebugLog
	if debug {
		logs = make([]*models.SegmentDebugLog, 0, len(flag.Segments))
	}
	for _, segment := range flag.Segments {
		variantID, log, evalNextSegment := evalSegment(evalContext, segment)
		if variantID != nil {
			vID = *variantID
			sID = int64(segment.ID)
		}
		if debug {
			logs = append(logs, log)
		}
		if !evalNextSegment {
			break
		}
	}
	evalResult := BlankResult(flag, evalContext, "")
	evalResult.EvalDebugLog.SegmentDebugLogs = logs
	evalResult.SegmentID = sID
	evalResult.VariantID = int64(vID)
	if v := flag.FlagEvaluation.VariantsMap[vID]; v != nil {
		evalResult.VariantAttachment = v.Attachment
		evalResult.VariantKey = v.Key
	}

	logEvalResult(evalResult, flag)
	return evalResult
}

var logEvalResult = func(r *models.EvalResult, flag *entity.Flag) {
	if r == nil {
		// this is just a safety check, r is from BlankResult,
		// and usually it cannot be nil
		return
	}

	if config.Config.EvalLoggingEnabled {
		rateLimitPerFlagConsoleLogging(r)
	}

	logEvalResultToDatadog(r)
	logEvalResultToPrometheus(r)

	if dataRecordEnabled(flag) {
		GetDataRecorder().AsyncRecord(*r)
	}
}

var logEvalResultToDatadog = func(r *models.EvalResult) {
	if config.Global.StatsdClient == nil {
		return
	}

	config.Global.StatsdClient.Incr(
		"evaluation",
		[]string{
			"FlagID:" + strconv.FormatInt(r.FlagID, 10),
			"VariantID:" + strconv.FormatInt(r.VariantID, 10),
			"VariantKey:" + cmp.Or(r.VariantKey, "null"),
		},
		1,
	)
}

var logEvalResultToPrometheus = func(r *models.EvalResult) {
	if config.Global.Prometheus.EvalCounter == nil {
		return
	}
	config.Global.Prometheus.EvalCounter.WithLabelValues(
		cmp.Or(r.EvalContext.EntityType, "null"),
		strconv.FormatInt(r.FlagID, 10),
		cmp.Or(r.FlagKey, "null"),
		strconv.FormatInt(r.VariantID, 10),
		cmp.Or(r.VariantKey, "null"),
	).Inc()
}

var evalSegment = func(
	evalContext models.EvalContext,
	segment entity.Segment,
) (
	vID *uint, // returns VariantID
	log *models.SegmentDebugLog,
	evalNextSegment bool,
) {
	debug := config.Config.EvalDebugEnabled && evalContext.EnableDebug

	if len(segment.Constraints) != 0 {
		m, ok := evalContext.EntityContext.(map[string]any)
		if !ok {
			if debug {
				log = &models.SegmentDebugLog{
					Msg:       fmt.Sprintf("constraints are present in the segment_id %v, but got invalid entity_context: %s.", segment.ID, spew.Sdump(evalContext.EntityContext)),
					SegmentID: int64(segment.ID),
				}
			}
			return nil, log, true
		}

		expr := segment.SegmentEvaluation.ConditionsExpr
		match, err := conditions.Evaluate(expr, m)
		if err != nil {
			if debug {
				log = &models.SegmentDebugLog{
					Msg:       err.Error(),
					SegmentID: int64(segment.ID),
				}
			}
			return nil, log, true
		}
		if !match {
			if debug {
				log = &models.SegmentDebugLog{
					Msg:       debugConstraintMsg(true, expr, m),
					SegmentID: int64(segment.ID),
				}
			}
			return nil, log, true
		}
	}

	var debugMsg string
	vID, debugMsg = segment.SegmentEvaluation.DistributionArray.Rollout(
		evalContext.EntityID,
		segment.SegmentEvaluation.FlagIDStr,
		segment.RolloutPercent,
		debug,
	)

	if debug {
		log = &models.SegmentDebugLog{
			Msg:       "matched all constraints. " + debugMsg,
			SegmentID: int64(segment.ID),
		}
	}

	return vID, log, false
}

func debugConstraintMsg(enableDebug bool, expr conditions.Expr, m map[string]any) string {
	if !enableDebug {
		return ""
	}
	return fmt.Sprintf("constraint not match. constraint: %s, entity_context: %+v.", expr, m)
}

var rateLimitMap = sync.Map{}

var rateLimitPerFlagConsoleLogging = func(r *models.EvalResult) {
	rl, ok := rateLimitMap.Load(r.FlagID)
	if !ok {
		rl, _ = rateLimitMap.LoadOrStore(r.FlagID, ratelimit.New(
			config.Config.RateLimiterPerFlagPerSecondConsoleLogging,
			time.Second,
		))
	}
	if !rl.(*ratelimit.RateLimiter).Limit() {
		jsonStr, _ := json.Marshal(struct{ FlagEvalResult *models.EvalResult }{FlagEvalResult: r})
		fmt.Println(string(jsonStr))
	}
}
