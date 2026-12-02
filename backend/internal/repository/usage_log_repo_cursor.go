package repository

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/Wei-Shaw/sub2api/internal/pkg/pagination"
	"github.com/Wei-Shaw/sub2api/internal/pkg/usagestats"
	"github.com/Wei-Shaw/sub2api/internal/service"
)

const usageLogEffectiveModelExpr = "COALESCE(NULLIF(TRIM(requested_model), ''), model)"

func resolveUsageLogSort(params pagination.PaginationParams) (string, string) {
	sortBy := strings.ToLower(strings.TrimSpace(params.SortBy))
	sortOrder := params.NormalizedSortOrder(pagination.SortOrderDesc)
	switch sortBy {
	case "model", "created_at", "id":
		return sortBy, sortOrder
	default:
		return "id", sortOrder
	}
}

func encodeUsageLogCursorForRow(sortBy, sortOrder string, row service.UsageLog, effectiveModel string, maxID int64) string {
	cursor := usagestats.UsageLogCursor{
		SortBy:    sortBy,
		SortOrder: sortOrder,
		ID:        row.ID,
		MaxID:     maxID,
	}
	switch sortBy {
	case "created_at":
		t := row.CreatedAt.UTC()
		cursor.CreatedAt = &t
	case "model":
		m := effectiveModel
		cursor.Model = &m
	}
	return usagestats.EncodeUsageLogCursor(cursor)
}

func (r *usageLogRepository) listUsageLogsWithCursor(
	ctx context.Context,
	baseConditions []string,
	baseArgs []any,
	params pagination.PaginationParams,
	cursor *usagestats.UsageLogCursor,
) ([]service.UsageLog, *pagination.PaginationResult, error) {
	limit := params.Limit()
	sortBy, sortOrder := resolveUsageLogSort(params)

	var maxID int64
	if cursor == nil {
		if err := scanSingleRow(ctx, r.sql, "SELECT COALESCE(MAX(id), 0) FROM usage_logs", nil, &maxID); err != nil {
			return nil, nil, err
		}
		if maxID <= 0 {
			return []service.UsageLog{}, &pagination.PaginationResult{
				Page:     1,
				PageSize: limit,
				HasMore:  false,
			}, nil
		}
	} else {
		if cursor.ID <= 0 || cursor.MaxID < cursor.ID || cursor.SortBy != sortBy || cursor.SortOrder != sortOrder {
			return nil, nil, usagestats.ErrInvalidUsageLogCursor
		}
		maxID = cursor.MaxID
	}

	conditions := make([]string, len(baseConditions), len(baseConditions)+2)
	copy(conditions, baseConditions)
	args := make([]any, len(baseArgs), len(baseArgs)+4)
	copy(args, baseArgs)

	conditions = append(conditions, fmt.Sprintf("id <= $%d", len(args)+1))
	args = append(args, maxID)

	if cursor != nil {
		op, boundOp := "<", "<="
		if sortOrder == pagination.SortOrderAsc {
			op, boundOp = ">", ">="
		}
		switch sortBy {
		case "created_at":
			if cursor.CreatedAt == nil || cursor.CreatedAt.IsZero() {
				return nil, nil, usagestats.ErrInvalidUsageLogCursor
			}
			tPos := len(args) + 1
			idPos := len(args) + 2
			conditions = append(conditions, fmt.Sprintf("created_at %s $%d AND (created_at %s $%d OR id %s $%d)", boundOp, tPos, op, tPos, op, idPos))
			args = append(args, cursor.CreatedAt.UTC(), cursor.ID)
		case "model":
			if cursor.Model == nil {
				return nil, nil, usagestats.ErrInvalidUsageLogCursor
			}
			mPos := len(args) + 1
			idPos := len(args) + 2
			conditions = append(conditions, fmt.Sprintf("%s %s $%d AND (%s %s $%d OR id %s $%d)", usageLogEffectiveModelExpr, boundOp, mPos, usageLogEffectiveModelExpr, op, mPos, op, idPos))
			args = append(args, *cursor.Model, cursor.ID)
		case "id":
			idPos := len(args) + 1
			conditions = append(conditions, fmt.Sprintf("id %s $%d", op, idPos))
			args = append(args, cursor.ID)
		default:
			return nil, nil, usagestats.ErrInvalidUsageLogCursor
		}
	}

	whereClause := buildWhere(conditions)
	limitPos := len(args) + 1
	listArgs := append(args, limit+1)

	var (
		logs            []service.UsageLog
		effectiveModels []string
		err             error
	)
	if sortBy == "model" {
		// Select the exact DB-computed sort expression so the cursor matches PostgreSQL
		// TRIM/BTRIM and NULL fallback semantics bit-for-bit without Go-side recomputation.
		query := fmt.Sprintf("SELECT %s, %s FROM usage_logs %s ORDER BY %s LIMIT $%d", usageLogSelectColumns, usageLogEffectiveModelExpr, whereClause, usageLogOrderBy(params), limitPos)
		logs, effectiveModels, err = r.queryUsageLogsWithCursorModel(ctx, query, listArgs...)
	} else {
		query := fmt.Sprintf("SELECT %s FROM usage_logs %s ORDER BY %s LIMIT $%d", usageLogSelectColumns, whereClause, usageLogOrderBy(params), limitPos)
		logs, err = r.queryUsageLogs(ctx, query, listArgs...)
	}
	if err != nil {
		return nil, nil, err
	}

	hasMore := false
	nextCursor := ""
	if len(logs) > limit {
		hasMore = true
		logs = logs[:limit]
		cursorModel := ""
		if len(effectiveModels) >= limit {
			cursorModel = effectiveModels[limit-1]
		}
		nextCursor = encodeUsageLogCursorForRow(sortBy, sortOrder, logs[len(logs)-1], cursorModel, maxID)
	}

	return logs, &pagination.PaginationResult{
		Page:       1,
		PageSize:   limit,
		HasMore:    hasMore,
		NextCursor: nextCursor,
	}, nil
}

func (r *usageLogRepository) queryUsageLogsWithCursorModel(ctx context.Context, query string, args ...any) (logs []service.UsageLog, effectiveModels []string, err error) {
	rows, err := r.sql.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, nil, err
	}
	defer func() {
		if closeErr := rows.Close(); closeErr != nil && err == nil {
			err = closeErr
			logs = nil
			effectiveModels = nil
		}
	}()

	logs = make([]service.UsageLog, 0)
	effectiveModels = make([]string, 0)
	for rows.Next() {
		var (
			log            *service.UsageLog
			effectiveModel sql.NullString
		)
		log, err = scanUsageLogWithExtra(rows, &effectiveModel)
		if err != nil {
			return nil, nil, err
		}
		logs = append(logs, *log)
		if effectiveModel.Valid {
			effectiveModels = append(effectiveModels, effectiveModel.String)
		} else {
			effectiveModels = append(effectiveModels, log.Model)
		}
	}
	if err = rows.Err(); err != nil {
		return nil, nil, err
	}
	return logs, effectiveModels, nil
}
