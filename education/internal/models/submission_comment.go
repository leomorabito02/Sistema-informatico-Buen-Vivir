package models

import "time"

// SubmissionComment es un comentario del docente o del equipo del centro
// sobre la entrega de un participante. Se guarda en la subcolección
// entregas/{entregaId}/comentarios; una entrega puede tener varios.
type SubmissionComment struct {
	ID        string `json:"id" firestore:"-"`
	EntregaID string `json:"entregaId" firestore:"entrega_id"`
	AutorID   string `json:"autorId" firestore:"autor_id"`
	AutorRol  string `json:"autorRol" firestore:"autor_rol"`
	// AutorNombre se completa al responder (auth-service); no se guarda.
	AutorNombre string    `json:"autorNombre,omitempty" firestore:"-"`
	Texto       string    `json:"texto" firestore:"texto"`
	Fecha       time.Time `json:"fecha" firestore:"fecha"`
}

// SubmissionCommentInput es el body de POST /api/entregas/{entregaId}/comentarios.
type SubmissionCommentInput struct {
	Texto string `json:"texto"`
}
