package rules_test

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"buenvivir/notifications/internal/events"
	"buenvivir/notifications/internal/rules"
)

func TestCursoCompletadoRule_SendsEmailWithTitleAndCVLink(t *testing.T) {
	// Arrange
	raw, err := json.Marshal(events.CursoCompletadoPayload{
		CursoID:        "c1",
		ParticipanteID: "p1",
		Titulo:         "Huerta Orgánica",
		CompletadoEn:   time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
	})
	require.NoError(t, err)
	env := events.Envelope{
		EventID:   "evt-1",
		EventType: events.CursoCompletadoParticipante,
		Payload:   raw,
	}
	rule := &rules.CursoCompletadoRule{}

	// Act
	plans, err := rule.Build(context.Background(), env)

	// Assert
	require.NoError(t, err)
	require.Len(t, plans, 1)
	plan := plans[0]
	assert.True(t, plan.SendEmail)
	assert.True(t, plan.SendPush)
	assert.True(t, plan.SendInApp)
	assert.Contains(t, plan.Title, "Huerta Orgánica")
	assert.Contains(t, plan.Message, "currículum")
	require.NotNil(t, plan.ActionURL)
	assert.Equal(t, "/dashboard/cv", *plan.ActionURL)
}
