package main

import (
	"bytes"
	"testing"

	"buenvivir/education/internal/crypto"
)

func TestEducationBackfillTransforms_EncryptIdempotentAndVerify(t *testing.T) {
	kr, err := crypto.NewKeyRingFromSingleKey("k1", bytes.Repeat([]byte{0x51}, 32), true)
	if err != nil {
		t.Fatalf("NewKeyRingFromSingleKey: %v", err)
	}

	testDescargaTransform(t, kr)
	testAsistenciaTransform(t, kr)
	testEntregaTransform(t, kr)
	testComentarioAndAuditTransform(t, kr)
}

func testDescargaTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	desc := map[string]any{"nombre": "Ana", "apellido": "Lopez", "email": "ana@test.com", "telefono": "1155551234"}
	up, ch, err := transformDescargaDoc(kr, crypto.BackfillModeEncrypt, "d1", desc)
	if err != nil || !ch || len(up) != 4 {
		t.Fatalf("transformDescargaDoc: ch=%v len=%d err=%v", ch, len(up), err)
	}
	for k, v := range up {
		desc[k] = v
	}
	if _, ch, err := transformDescargaDoc(kr, crypto.BackfillModeEncrypt, "d1", desc); err != nil || ch {
		t.Fatalf("expected idempotent descarga, ch=%v err=%v", ch, err)
	}
	if _, _, err := transformDescargaDoc(kr, crypto.BackfillModeVerify, "d1", desc); err != nil {
		t.Fatalf("verify descarga failed: %v", err)
	}
}

func testAsistenciaTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	asis := map[string]any{"observacion": "Llego tarde por medico"}
	up, ch, err := transformAsistenciaDoc(kr, crypto.BackfillModeEncrypt, "a1", asis)
	if err != nil || !ch {
		t.Fatalf("transformAsistenciaDoc: ch=%v err=%v", ch, err)
	}
	asis["observacion"] = up["observacion"]
	if _, _, err := transformAsistenciaDoc(kr, crypto.BackfillModeVerify, "a1", asis); err != nil {
		t.Fatalf("verify asistencia failed: %v", err)
	}
}

func testEntregaTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	ent := map[string]any{
		"texto": "Mi entrega personal",
		"archivos": []any{
			map[string]any{"nombre": "tp1.pdf", "ruta": "entregas/a1/p1/tp1.pdf"},
		},
	}
	up, ch, err := transformEntregaDoc(kr, crypto.BackfillModeEncrypt, "e1", ent)
	if err != nil || !ch || up["texto"] == nil || up["archivos"] == nil {
		t.Fatalf("transformEntregaDoc: ch=%v up=%v err=%v", ch, up, err)
	}
	ent["texto"] = up["texto"]
	ent["archivos"] = up["archivos"]
	if _, _, err := transformEntregaDoc(kr, crypto.BackfillModeVerify, "e1", ent); err != nil {
		t.Fatalf("verify entrega failed: %v", err)
	}
}

func testComentarioAndAuditTransform(t *testing.T, kr *crypto.KeyRing) {
	t.Helper()
	com := map[string]any{"nombre_autor": "Juan", "apellido_autor": "Perez"}
	up, ch, err := transformComentarioDoc(kr, crypto.BackfillModeEncrypt, "c1", com)
	if err != nil || !ch || len(up) != 2 {
		t.Fatalf("transformComentarioDoc: ch=%v err=%v", ch, err)
	}
	com["nombre_autor"], com["apellido_autor"] = up["nombre_autor"], up["apellido_autor"]
	if _, _, err := transformComentarioDoc(kr, crypto.BackfillModeVerify, "c1", com); err != nil {
		t.Fatalf("verify comentario failed: %v", err)
	}

	aud := map[string]any{"accion": "curso.crear", "recurso": "cur-1", "ip": "200.1.2.3"}
	up, ch, err = transformAuditDoc(kr, crypto.BackfillModeEncrypt, "au1", aud)
	if err != nil || !ch {
		t.Fatalf("transformAuditDoc: ch=%v err=%v", ch, err)
	}
	aud["ip"] = up["ip"]
	if _, _, err := transformAuditDoc(kr, crypto.BackfillModeVerify, "au1", aud); err != nil {
		t.Fatalf("verify audit failed: %v", err)
	}

	if !isEducationAuditResource("curso") || !isEducationAuditResource("asistencia_general") {
		t.Fatal("expected curso and asistencia_general to be recognized as education audit resources")
	}
	if isEducationAuditResource("ficha") || isEducationAuditResource("hito") {
		t.Fatal("did not expect human-promotion resources to be treated as education audit resources")
	}

	migrated, err := prepareMigratedEducationAuditDoc(kr, map[string]any{
		"accion":  "baja",
		"recurso": "curso",
		"ip":      "190.10.20.30",
	})
	if err != nil {
		t.Fatalf("prepareMigratedEducationAuditDoc: %v", err)
	}
	if _, _, err := transformAuditDoc(kr, crypto.BackfillModeVerify, "mig1", migrated); err != nil {
		t.Fatalf("migrated audit doc failed verification: %v", err)
	}
}
