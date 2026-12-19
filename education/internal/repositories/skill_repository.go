package repositories

import (
	"context"
	"fmt"

	"cloud.google.com/go/firestore"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"buenvivir/education/internal/events/producers"
	"buenvivir/education/internal/models"
)

// Colecciones de habilidades (HU-21 / HU-58).
const (
	skillsCollection            = "habilidades"
	activitySkillsCollection    = "actividad_habilidades"
	courseSkillsCollection      = "curso_habilidades"
	participantSkillsCollection = "participante_habilidades"
)

// ActivitySkillDocID arma el id del documento de Actividad_Habilidad.
// Clave compuesta del DER (actividad + habilidad) volcada al id: no puede
// haber dos documentos para el mismo par.
func ActivitySkillDocID(actividadID, habilidadID string) string {
	return actividadID + "_" + habilidadID
}

// CourseSkillDocID builds the document ID for "curso_habilidades".
func CourseSkillDocID(cursoID, habilidadID string) string {
	return cursoID + "_" + habilidadID
}

// ParticipantSkillDocID arma el id del documento de
// Participante_Habilidad (participante + habilidad), con el mismo
// criterio que ActivitySkillDocID.
func ParticipantSkillDocID(participanteID, habilidadID string) string {
	return participanteID + "_" + habilidadID
}

// SkillRepository encapsula el acceso a las tres colecciones de
// habilidades: el catálogo, las de cada actividad y las de cada
// participante.
type SkillRepository interface {
	ListCatalog(ctx context.Context) ([]models.Skill, error)
	// GetCatalog devuelve, indexadas por id, las habilidades pedidas que
	// existan en el catálogo (las que no existen no aparecen).
	GetCatalog(ctx context.Context, ids []string) (map[string]models.Skill, error)
	ListLinksByActivity(ctx context.Context, actividadID string) ([]models.ActivitySkill, error)
	ListLinksByCourse(ctx context.Context, cursoID string) ([]models.ActivitySkill, error)
	ListCourseLinks(ctx context.Context, cursoID string) ([]models.CourseSkill, error)
	// SetActivitySkills reemplaza las habilidades de una actividad en una transacción:
	// crea en el catálogo las que faltan, agrega los vínculos nuevos y borra los que ya no van.
	SetActivitySkills(ctx context.Context, activity *models.Activity, skills []models.Skill) ([]models.Skill, error)
	// SetCourseSkills replaces the course's own skills atomically.
	SetCourseSkills(ctx context.Context, cursoID string, skills []models.Skill) ([]models.Skill, error)
	// GrantToParticipants asigna las habilidades a cada participante. Si
	// un participante ya tenía una, no se toca (se conserva la primera
	// vez que la ganó). Es idempotente: se puede reintentar sin duplicar.
	GrantToParticipants(ctx context.Context, participanteIDs, habilidadIDs []string, grant models.SkillGrant) error
	ListByParticipant(ctx context.Context, participanteID string) ([]models.ParticipantSkill, error)
	// ListAllParticipantSkills devuelve todas las habilidades ganadas por
	// todos los participantes (para el Dashboard).
	ListAllParticipantSkills(ctx context.Context) ([]models.ParticipantSkill, error)
	// ListLinksBySkill devuelve las actividades que desarrollan la
	// habilidad.
	ListLinksBySkill(ctx context.Context, habilidadID string) ([]models.ActivitySkill, error)
}

type skillRepository struct {
	client *firestore.Client
	events *producers.Educacion
}

// NewSkillRepository recibe opcionalmente el productor de eventos
// (habilidad.otorgada en las asignaciones retroactivas).
func NewSkillRepository(client *firestore.Client, events ...*producers.Educacion) SkillRepository {
	return &skillRepository{client: client, events: firstProducer(events)}
}

func (r *skillRepository) ListCatalog(ctx context.Context) ([]models.Skill, error) {
	docs, err := r.client.Collection(skillsCollection).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando habilidades: %w", err)
	}
	skills := make([]models.Skill, 0, len(docs))
	for _, d := range docs {
		s, err := skillFromDoc(d)
		if err != nil {
			return nil, err
		}
		skills = append(skills, s)
	}
	return skills, nil
}

func (r *skillRepository) GetCatalog(ctx context.Context, ids []string) (map[string]models.Skill, error) {
	result := make(map[string]models.Skill, len(ids))
	if len(ids) == 0 {
		return result, nil
	}
	refs := make([]*firestore.DocumentRef, len(ids))
	for i, id := range ids {
		refs[i] = r.client.Collection(skillsCollection).Doc(id)
	}
	docs, err := r.client.GetAll(ctx, refs)
	if err != nil {
		return nil, fmt.Errorf("error obteniendo habilidades: %w", err)
	}
	for _, d := range docs {
		if !d.Exists() {
			continue
		}
		s, err := skillFromDoc(d)
		if err != nil {
			return nil, err
		}
		result[s.ID] = s
	}
	return result, nil
}

func (r *skillRepository) ListLinksByActivity(ctx context.Context, actividadID string) ([]models.ActivitySkill, error) {
	return r.listLinks(ctx, "actividad_id", actividadID)
}

func (r *skillRepository) ListLinksByCourse(ctx context.Context, cursoID string) ([]models.ActivitySkill, error) {
	return r.listLinks(ctx, "curso_id", cursoID)
}

func (r *skillRepository) ListLinksBySkill(ctx context.Context, habilidadID string) ([]models.ActivitySkill, error) {
	return r.listLinks(ctx, "habilidad_id", habilidadID)
}

func (r *skillRepository) ListCourseLinks(ctx context.Context, cursoID string) ([]models.CourseSkill, error) {
	docs, err := r.client.Collection(courseSkillsCollection).Where("curso_id", "==", cursoID).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando habilidades propias del curso: %w", err)
	}
	links := make([]models.CourseSkill, 0, len(docs))
	for _, d := range docs {
		var l models.CourseSkill
		if err := d.DataTo(&l); err != nil {
			return nil, fmt.Errorf("error leyendo habilidad propia del curso: %w", err)
		}
		links = append(links, l)
	}
	return links, nil
}

func (r *skillRepository) listLinks(ctx context.Context, field, value string) ([]models.ActivitySkill, error) {
	docs, err := r.client.Collection(activitySkillsCollection).Where(field, "==", value).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando habilidades de actividades: %w", err)
	}
	links := make([]models.ActivitySkill, 0, len(docs))
	for _, d := range docs {
		var l models.ActivitySkill
		if err := d.DataTo(&l); err != nil {
			return nil, fmt.Errorf("error leyendo habilidad de actividad: %w", err)
		}
		links = append(links, l)
	}
	return links, nil
}

func (r *skillRepository) SetActivitySkills(ctx context.Context, activity *models.Activity, skills []models.Skill) ([]models.Skill, error) {
	catalogRefs := make([]*firestore.DocumentRef, len(skills))
	for i, s := range skills {
		catalogRefs[i] = r.client.Collection(skillsCollection).Doc(s.ID)
	}
	var saved []models.Skill

	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		// Firestore exige hacer todas las lecturas de la transacción
		// antes de la primera escritura.
		catalogDocs, current, err := r.readActivitySkills(tx, catalogRefs, activity.ID)
		if err != nil {
			return err
		}
		saved, err = r.writeActivitySkills(tx, activity, skills, catalogRefs, catalogDocs)
		if err != nil {
			return err
		}
		return deleteStaleLinks(tx, current, skills)
	})
	if err != nil {
		return nil, fmt.Errorf("error guardando habilidades de la actividad: %w", err)
	}
	return saved, nil
}

func (r *skillRepository) SetCourseSkills(ctx context.Context, cursoID string, skills []models.Skill) ([]models.Skill, error) {
	catalogRefs := make([]*firestore.DocumentRef, len(skills))
	for i, s := range skills {
		catalogRefs[i] = r.client.Collection(skillsCollection).Doc(s.ID)
	}
	var saved []models.Skill

	err := r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		catalogDocs, current, err := r.readLinksAndCatalog(tx, catalogRefs, courseSkillsCollection, "curso_id", cursoID)
		if err != nil {
			return err
		}
		saved, err = r.writeCourseSkills(tx, cursoID, skills, catalogRefs, catalogDocs)
		if err != nil {
			return err
		}
		return deleteStaleLinks(tx, current, skills)
	})
	if err != nil {
		return nil, fmt.Errorf("error guardando habilidades del curso: %w", err)
	}
	return saved, nil
}

func (r *skillRepository) readLinksAndCatalog(
	tx *firestore.Transaction,
	catalogRefs []*firestore.DocumentRef,
	collection, field, value string,
) ([]*firestore.DocumentSnapshot, []*firestore.DocumentSnapshot, error) {
	var catalogDocs []*firestore.DocumentSnapshot
	if len(catalogRefs) > 0 {
		var err error
		catalogDocs, err = tx.GetAll(catalogRefs)
		if err != nil {
			return nil, nil, err
		}
	}
	current, err := tx.Documents(r.client.Collection(collection).Where(field, "==", value)).GetAll()
	if err != nil {
		return nil, nil, err
	}
	return catalogDocs, current, nil
}

func (r *skillRepository) writeCourseSkills(
	tx *firestore.Transaction,
	cursoID string,
	skills []models.Skill,
	catalogRefs []*firestore.DocumentRef,
	catalogDocs []*firestore.DocumentSnapshot,
) ([]models.Skill, error) {
	saved := make([]models.Skill, 0, len(skills))
	for i, s := range skills {
		skill, err := ensureInCatalog(tx, catalogRefs[i], catalogDocs[i], s)
		if err != nil {
			return nil, err
		}
		saved = append(saved, skill)
		link := models.CourseSkill{CursoID: cursoID, HabilidadID: s.ID}
		if err := tx.Set(r.client.Collection(courseSkillsCollection).Doc(CourseSkillDocID(cursoID, s.ID)), link); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

// readActivitySkills lee, dentro de la transacción, las habilidades
// pedidas del catálogo y los vínculos que la actividad ya tiene.
func (r *skillRepository) readActivitySkills(tx *firestore.Transaction, catalogRefs []*firestore.DocumentRef, actividadID string) ([]*firestore.DocumentSnapshot, []*firestore.DocumentSnapshot, error) {
	var catalogDocs []*firestore.DocumentSnapshot
	if len(catalogRefs) > 0 {
		var err error
		catalogDocs, err = tx.GetAll(catalogRefs)
		if err != nil {
			return nil, nil, err
		}
	}
	current, err := tx.Documents(r.client.Collection(activitySkillsCollection).Where("actividad_id", "==", actividadID)).GetAll()
	if err != nil {
		return nil, nil, err
	}
	return catalogDocs, current, nil
}

// writeActivitySkills asegura cada habilidad en el catálogo y la vincula
// a la actividad. Devuelve las habilidades tal como quedaron en el
// catálogo.
func (r *skillRepository) writeActivitySkills(tx *firestore.Transaction, activity *models.Activity, skills []models.Skill, catalogRefs []*firestore.DocumentRef, catalogDocs []*firestore.DocumentSnapshot) ([]models.Skill, error) {
	saved := make([]models.Skill, 0, len(skills))
	for i, s := range skills {
		skill, err := ensureInCatalog(tx, catalogRefs[i], catalogDocs[i], s)
		if err != nil {
			return nil, err
		}
		saved = append(saved, skill)
		link := models.ActivitySkill{ActividadID: activity.ID, HabilidadID: s.ID, CursoID: activity.CursoID}
		if err := tx.Set(r.client.Collection(activitySkillsCollection).Doc(ActivitySkillDocID(activity.ID, s.ID)), link); err != nil {
			return nil, err
		}
	}
	return saved, nil
}

// ensureInCatalog devuelve la habilidad del catálogo si ya existe (con su
// nombre y categoría originales) o la crea si todavía no está.
func ensureInCatalog(tx *firestore.Transaction, ref *firestore.DocumentRef, doc *firestore.DocumentSnapshot, s models.Skill) (models.Skill, error) {
	if doc.Exists() {
		return skillFromDoc(doc)
	}
	if err := tx.Create(ref, s); err != nil {
		return models.Skill{}, err
	}
	return s, nil
}

// deleteStaleLinks borra los vínculos de la actividad con habilidades que
// ya no están en la lista nueva.
func deleteStaleLinks(tx *firestore.Transaction, current []*firestore.DocumentSnapshot, skills []models.Skill) error {
	keep := make(map[string]bool, len(skills))
	for _, s := range skills {
		keep[s.ID] = true
	}
	for _, d := range current {
		var l models.ActivitySkill
		if err := d.DataTo(&l); err != nil {
			return err
		}
		if keep[l.HabilidadID] {
			continue
		}
		if err := tx.Delete(d.Ref); err != nil {
			return err
		}
	}
	return nil
}

func (r *skillRepository) GrantToParticipants(ctx context.Context, participanteIDs, habilidadIDs []string, grant models.SkillGrant) error {
	// Sin transacción a propósito: una actividad con muchas entregas y
	// varias habilidades puede superar el límite de 500 escrituras por
	// transacción de Firestore. Cada documento se crea con Create (falla
	// si ya existe), así que reintentar después de una falla a mitad de
	// camino completa lo que faltó sin duplicar ni pisar nada.
	col := r.client.Collection(participantSkillsCollection)
	names := r.skillNames(ctx, habilidadIDs)
	for _, p := range participanteIDs {
		for _, h := range habilidadIDs {
			ps := models.ParticipantSkill{
				ParticipanteID: p,
				HabilidadID:    h,
				Origen:         grant.Origen,
				Fecha:          grant.Fecha,
				ActividadID:    grant.ActividadID,
				CursoID:        grant.CursoID,
			}
			if err := r.grantOne(ctx, col.Doc(ParticipantSkillDocID(p, h)), ps, names[h]); err != nil {
				if status.Code(err) == codes.AlreadyExists {
					continue
				}
				return fmt.Errorf("error asignando habilidad al participante: %w", err)
			}
		}
	}
	r.events.Notify()
	return nil
}

// grantOne crea una asignación. Con eventos activos va en una transacción junto con
// su habilidad.otorgada; sin eventos es un Create simple.
func (r *skillRepository) grantOne(ctx context.Context, ref *firestore.DocumentRef, ps models.ParticipantSkill, nombre string) error {
	if !r.events.Enabled() {
		_, err := ref.Create(ctx, ps)
		return err
	}
	return r.client.RunTransaction(ctx, func(ctx context.Context, tx *firestore.Transaction) error {
		if err := tx.Create(ref, ps); err != nil {
			return err
		}
		return r.events.HabilidadOtorgada(ctx, tx, ps, nombre)
	})
}

// skillNames lee del catálogo el nombre de cada habilidad (best effort:
// si falla, el aviso sale sin nombre pero la asignación sigue).
func (r *skillRepository) skillNames(ctx context.Context, ids []string) map[string]string {
	names := make(map[string]string, len(ids))
	if len(ids) == 0 || !r.events.Enabled() {
		return names
	}
	refs := make([]*firestore.DocumentRef, len(ids))
	for i, id := range ids {
		refs[i] = r.client.Collection(skillsCollection).Doc(id)
	}
	docs, err := r.client.GetAll(ctx, refs)
	if err != nil {
		return names
	}
	return namesFromDocs(docs)
}

// skillNamesTx es lo mismo dentro de una transacción (Firestore pide
// hacer las lecturas antes de la primera escritura).
func skillNamesTx(tx *firestore.Transaction, client *firestore.Client, ids []string) map[string]string {
	if len(ids) == 0 {
		return map[string]string{}
	}
	refs := make([]*firestore.DocumentRef, len(ids))
	for i, id := range ids {
		refs[i] = client.Collection(skillsCollection).Doc(id)
	}
	docs, err := tx.GetAll(refs)
	if err != nil {
		return map[string]string{}
	}
	return namesFromDocs(docs)
}

func namesFromDocs(docs []*firestore.DocumentSnapshot) map[string]string {
	names := make(map[string]string, len(docs))
	for _, d := range docs {
		if d == nil || !d.Exists() {
			continue
		}
		var s models.Skill
		if err := d.DataTo(&s); err == nil {
			names[d.Ref.ID] = s.Nombre
		}
	}
	return names
}

func (r *skillRepository) ListByParticipant(ctx context.Context, participanteID string) ([]models.ParticipantSkill, error) {
	docs, err := r.client.Collection(participantSkillsCollection).Where("participante_id", "==", participanteID).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando habilidades del participante: %w", err)
	}
	return participantSkillsFromDocs(docs)
}

func (r *skillRepository) ListAllParticipantSkills(ctx context.Context) ([]models.ParticipantSkill, error) {
	docs, err := r.client.Collection(participantSkillsCollection).Documents(ctx).GetAll()
	if err != nil {
		return nil, fmt.Errorf("error listando habilidades ganadas: %w", err)
	}
	return participantSkillsFromDocs(docs)
}

func participantSkillsFromDocs(docs []*firestore.DocumentSnapshot) ([]models.ParticipantSkill, error) {
	result := make([]models.ParticipantSkill, 0, len(docs))
	for _, d := range docs {
		var ps models.ParticipantSkill
		if err := d.DataTo(&ps); err != nil {
			return nil, fmt.Errorf("error leyendo habilidad del participante: %w", err)
		}
		result = append(result, ps)
	}
	return result, nil
}

func skillFromDoc(doc *firestore.DocumentSnapshot) (models.Skill, error) {
	var s models.Skill
	if err := doc.DataTo(&s); err != nil {
		return s, fmt.Errorf("error leyendo habilidad: %w", err)
	}
	s.ID = doc.Ref.ID
	return s, nil
}
