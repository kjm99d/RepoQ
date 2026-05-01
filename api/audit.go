package api

import (
	"context"
	"encoding/json"
	"fmt"
	"log"
)

// writeAudit appends a row to the audit_events table. Errors are logged but
// not returned because audit writes must never fail a user-visible request.
func writeAudit(ctx context.Context, store *Store, actor, action, targetType, targetID string, meta map[string]any) {
	if store == nil || store.gdb == nil {
		return
	}
	payload := ""
	if len(meta) > 0 {
		if data, err := json.Marshal(meta); err == nil {
			payload = string(data)
		} else {
			log.Printf("audit: marshal meta action=%s err=%v", action, err)
		}
	}
	row := DBAuditEvent{
		Actor:       actor,
		Action:      action,
		TargetType:  targetType,
		TargetID:    targetID,
		PayloadJSON: payload,
	}
	if err := store.gdb.WithContext(ctx).Create(&row).Error; err != nil {
		log.Printf("audit: write action=%s err=%v", action, err)
	}
}

func auditUserActor(user User) string {
	if user.Username != "" {
		return user.Username
	}
	if user.ID != 0 {
		return fmt.Sprintf("user:%d", user.ID)
	}
	return "anonymous"
}
