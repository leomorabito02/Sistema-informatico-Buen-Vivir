package models

// FechaLayout es el formato con que se guardan y viajan las fechas de
// los hitos (solo fecha, sin hora). El frontend las muestra DD/MM/AAAA.
const FechaLayout = "2006-01-02"

// MaxFotosHito es la cantidad máxima de fotos por avance.
const MaxFotosHito = 5

// Hito es un evento de avance del proceso de un participante (1:N con
// la ficha). Descripcion se guarda cifrada (ver HitoDocument).
type Hito struct {
	ID                  string `json:"id"`
	FichaID             string `json:"ficha_id"`
	Fecha               string `json:"fecha"`
	Descripcion         string `json:"descripcion"`
	ResponsableID       string `json:"responsable_id"`
	VisibleParticipante bool   `json:"visible_participante"`
	// Fotos son los ids de las fotos del avance.
	Fotos []string `json:"fotos,omitempty"`
}

// HitoDocument es la forma persistida en Firestore.
type HitoDocument struct {
	FichaID             string   `firestore:"ficha_id"`
	Fecha               string   `firestore:"fecha"`
	Descripcion         string   `firestore:"descripcion"`
	ResponsableID       string   `firestore:"responsable_id"`
	VisibleParticipante bool     `firestore:"visible_participante"`
	Fotos               []string `firestore:"fotos,omitempty"`
}

// Foto es el contenido ya descifrado de una foto de un avance.
type Foto struct {
	ContentType string
	Data        []byte
}

// HitoInput es el body de alta y edición de un hito. ResponsableID se
// ignora en el backend: siempre se asigna el usuario autenticado (admin o
// volunteer) que crea o edita el evento. VisibleParticipante en nil equivale
// a false al crear y a "sin cambios" al editar.
type HitoInput struct {
	Fecha               string `json:"fecha"`
	Descripcion         string `json:"descripcion"`
	ResponsableID       string `json:"responsable_id"`
	VisibleParticipante *bool  `json:"visible_participante"`
}
