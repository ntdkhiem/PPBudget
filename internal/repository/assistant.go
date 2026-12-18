package repository

import (
	"context"
	"errors"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
	"ntdkhiem/ppbudget-go/internal/ai"
	apperrors "ntdkhiem/ppbudget-go/internal/errors"
)

type Conversation struct {
	Provider  string    `json:"provider"`
	ID        string    `json:"id"`
	Title     string    `json:"title"`
	UpdatedAt time.Time `json:"updated_at"`
}

type AssistantUsage struct {
	ai.Selection
	Enabled bool `json:"enabled"`
	Usage
	ByProvider map[string]Usage `json:"by_provider"`
}

type Usage struct {
	Requests     int64 `json:"requests"`
	InputTokens  int64 `json:"input_tokens"`
	OutputTokens int64 `json:"output_tokens"`
	CostMicros   int64 `json:"cost_micros"`
}

const monthStart = `date_trunc('month', now() AT TIME ZONE 'UTC') AT TIME ZONE 'UTC'`

func (r *Repository) AssistantUsage(ctx context.Context, user string) (AssistantUsage, error) {
	usage := AssistantUsage{ByProvider: make(map[string]Usage)}
	rows, err := r.pool.Query(ctx, `
		SELECT u.assistant_enabled,u.assistant_provider,u.assistant_model,coalesce(a.provider,''),count(a.id), coalesce(sum(a.input_tokens),0),
		       coalesce(sum(a.output_tokens),0), coalesce(sum(a.cost_micros),0)
		FROM users u LEFT JOIN ai_usage a ON a.user_id=u.id AND a.created_at >= `+monthStart+`
		WHERE u.id=$1 GROUP BY u.id,a.provider`, user)
	if err != nil {
		return usage, err
	}
	defer rows.Close()
	for rows.Next() {
		var provider string
		var item Usage
		if err := rows.Scan(&usage.Enabled, &usage.Provider, &usage.Model, &provider, &item.Requests, &item.InputTokens, &item.OutputTokens, &item.CostMicros); err != nil {
			return usage, err
		}
		if provider != "" {
			usage.ByProvider[provider] = item
		}
		usage.Requests += item.Requests
		usage.InputTokens += item.InputTokens
		usage.OutputTokens += item.OutputTokens
		usage.CostMicros += item.CostMicros
	}
	return usage, rows.Err()
}

func (r *Repository) SetAssistant(ctx context.Context, user string, enabled bool, selection ai.Selection) error {
	tag, err := r.pool.Exec(ctx, `UPDATE users SET assistant_enabled=$2,
		assistant_provider=CASE WHEN $2 THEN $3 ELSE assistant_provider END,
		assistant_model=CASE WHEN $2 THEN $4 ELSE assistant_model END
		WHERE id=$1 AND is_admin`, user, enabled, selection.Provider, selection.Model)
	if err == nil && tag.RowsAffected() == 0 {
		return apperrors.ErrForbidden
	}
	return err
}

func (r *Repository) Conversations(ctx context.Context, user string) ([]Conversation, error) {
	rows, err := r.pool.Query(ctx, `SELECT provider,id,title,updated_at FROM ai_conversations WHERE user_id=$1 ORDER BY updated_at DESC`, user)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, pgx.RowToStructByPos[Conversation])
}

type ConversationMessage struct {
	Role    string `json:"role"`
	Content string `json:"content"`
	Source  string `json:"source,omitempty"`
}

func (r *Repository) ConversationMessages(ctx context.Context, user, id string) ([]ConversationMessage, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT m.role,m.content,m.source FROM ai_messages m
		JOIN ai_conversations c ON c.id=m.conversation_id
		WHERE c.user_id=$1 AND c.id=$2 ORDER BY m.id`, user, id)
	if err != nil {
		return nil, err
	}
	messages, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ConversationMessage])
	if err == nil && len(messages) == 0 {
		return nil, apperrors.ErrNotFound
	}
	return messages, err
}

func (r *Repository) DeleteConversation(ctx context.Context, user, id string) error {
	tag, err := r.pool.Exec(ctx, `DELETE FROM ai_conversations WHERE user_id=$1 AND id=$2`, user, id)
	if err == nil && tag.RowsAffected() == 0 {
		return apperrors.ErrNotFound
	}
	return err
}

var ErrAssistantLimit = errors.New("assistant monthly limit reached")

// Serialize admission per user across API instances. Commit the reservation
// before contacting the provider so the network call holds no database locks.
func (r *Repository) ReserveChat(ctx context.Context, user, id, question string, selection ai.Selection, provider ai.Provider, limit int64) (string, []ai.Message, error) {
	var request string
	var messages []ai.Message
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		var enabled bool
		var saved ai.Selection
		err := tx.QueryRow(ctx, `SELECT is_admin AND assistant_enabled,assistant_provider,assistant_model FROM users WHERE id=$1 FOR UPDATE`, user).Scan(&enabled, &saved.Provider, &saved.Model)
		if err != nil {
			return err
		}
		if !enabled || limit <= 0 {
			return apperrors.ErrForbidden
		}
		if saved != selection {
			return ai.ErrChanged
		}

		var spent int64
		var busy bool
		// Check the in-flight request's provider, even if the user switched
		// providers meanwhile. Allow time to save the result after generation.
		const grace = 30 * time.Second
		err = tx.QueryRow(ctx, `
			SELECT coalesce(sum(cost_micros) FILTER (WHERE created_at >= `+monthStart+`),0),
				count(*) FILTER (WHERE NOT finalized AND created_at > now() -
					CASE WHEN provider='ollama' THEN $2::interval ELSE $3::interval END) > 0
			FROM ai_usage WHERE user_id=$1 AND created_at >= `+monthStart+` - greatest($2::interval,$3::interval)`,
			user, ai.LocalChatTimeout+grace, ai.CloudChatTimeout+grace).Scan(&spent, &busy)
		if err != nil {
			return err
		}
		if busy {
			return apperrors.ErrConflict
		}
		if id != "" {
			var ownerProvider string
			err := tx.QueryRow(ctx, `SELECT provider FROM ai_conversations WHERE user_id=$1 AND id=$2`, user, id).Scan(&ownerProvider)
			if errors.Is(err, pgx.ErrNoRows) {
				return apperrors.ErrNotFound
			}
			if err != nil {
				return err
			}
			if ownerProvider != selection.Provider {
				return ai.ErrThread
			}
			rows, err := tx.Query(ctx, `
				SELECT m.role,m.content FROM ai_messages m JOIN ai_conversations c ON c.id=m.conversation_id
				WHERE c.user_id=$1 AND c.id=$2 ORDER BY m.id DESC LIMIT 10`, user, id)
			if err != nil {
				return err
			}
			messages, err = pgx.CollectRows(rows, pgx.RowToStructByPos[ai.Message])
			if err != nil {
				return err
			}
			if len(messages) == 0 {
				return apperrors.ErrNotFound
			}
			// Keep whole turns, newest first, within the history byte budget.
			remaining := 16000
			for i := 0; i < len(messages); i += 2 {
				remaining -= len(messages[i].Content) + len(messages[i+1].Content)
				if remaining < 0 {
					messages = messages[:i]
					break
				}
			}
			slices.Reverse(messages)
		}
		messages = append(messages, ai.Message{Role: "user", Content: question})
		reserved := provider.ReserveMicros(messages)
		if reserved > 0 && spent+reserved > limit {
			return ErrAssistantLimit
		}
		return tx.QueryRow(ctx, `
			INSERT INTO ai_usage (user_id,provider,model,cost_micros) VALUES ($1,$2,$3,$4) RETURNING id`,
			user, selection.Provider, provider.Model(), reserved).Scan(&request)
	})
	return request, messages, err
}

// Save both messages together. A deleted chat stays deleted. If a provider
// timeout leaves billing uncertain, keep the reservation as a conservative cost.
func (r *Repository) FinishChat(ctx context.Context, user, id, request, question string, result ai.Result) (string, error) {
	deleted := false
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			UPDATE ai_usage SET finalized=true,input_tokens=$3,output_tokens=$4,
				cost_micros=CASE WHEN $5 THEN $6 ELSE cost_micros END
			WHERE id=$1 AND user_id=$2 AND NOT finalized`, request, user, result.InputTokens, result.OutputTokens, result.UsageKnown, result.CostMicros)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return apperrors.ErrConflict
		}
		if result.Text == "" {
			return nil
		}
		if id == "" {
			err = tx.QueryRow(ctx, `INSERT INTO ai_conversations (user_id,title,provider)
				SELECT user_id,left($2,70),provider FROM ai_usage WHERE id=$1 AND user_id=$3 RETURNING id`, request, question, user).Scan(&id)
			if err != nil {
				return err
			}
		} else {
			tag, err = tx.Exec(ctx, `UPDATE ai_conversations SET updated_at=now() WHERE user_id=$1 AND id=$2`, user, id)
			if err != nil {
				return err
			}
			if tag.RowsAffected() == 0 {
				deleted = true
				return nil
			}
		}
		_, err = tx.Exec(ctx, `INSERT INTO ai_messages (conversation_id,role,content,source)
			VALUES ($1,'user',$2,''),($1,'assistant',$3,$4)`, id, question, result.Text, result.Source)
		return err
	})
	if err == nil && deleted {
		return "", apperrors.ErrNotFound
	}
	return id, err
}
