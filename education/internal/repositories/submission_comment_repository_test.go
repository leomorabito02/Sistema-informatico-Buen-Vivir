package repositories

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"buenvivir/education/internal/models"
)

func TestSubmissionCommentRepository_CreateAndListInOrder(t *testing.T) {
	subs, _, _, activity := newSubmissionTestEnv(t)
	sub, err := subs.CreateWithAttendance(t.Context(), activity, models.Submission{
		ParticipanteID: "p1", Texto: "mi respuesta", FechaEntrega: time.Now().UTC(),
	})
	require.NoError(t, err)

	repo := NewSubmissionCommentRepository(subs.(*submissionRepository).client, nil, nil)
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	for i, texto := range []string{"Primer comentario", "Segundo comentario"} {
		_, err := repo.Create(t.Context(), sub, activity, models.SubmissionComment{
			AutorID: "t1", AutorRol: "role_teacher", Texto: texto, Fecha: base.Add(time.Duration(i) * time.Hour),
		})
		require.NoError(t, err)
	}

	got, err := repo.ListBySubmission(t.Context(), sub.ID)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, "Primer comentario", got[0].Texto)
	assert.Equal(t, "Segundo comentario", got[1].Texto)
	assert.Equal(t, sub.ID, got[0].EntregaID)
	assert.NotEmpty(t, got[0].ID)
}

func TestActivityRepository_Delete_RemovesSubmissionComments(t *testing.T) {
	subs, activities, _, activity := newSubmissionTestEnv(t)
	sub, err := subs.CreateWithAttendance(t.Context(), activity, models.Submission{
		ParticipanteID: "p1", FechaEntrega: time.Now().UTC(),
	})
	require.NoError(t, err)
	client := subs.(*submissionRepository).client
	repo := NewSubmissionCommentRepository(client, nil, nil)
	_, err = repo.Create(t.Context(), sub, activity, models.SubmissionComment{AutorID: "t1", Texto: "hola", Fecha: time.Now().UTC()})
	require.NoError(t, err)

	require.NoError(t, activities.Delete(t.Context(), activity.ID))

	left, err := client.Collection(submissionsCollection).Doc(sub.ID).Collection(submissionCommentsSubcollection).Documents(t.Context()).GetAll()
	require.NoError(t, err)
	assert.Empty(t, left, "los comentarios se borran con la actividad")
}
