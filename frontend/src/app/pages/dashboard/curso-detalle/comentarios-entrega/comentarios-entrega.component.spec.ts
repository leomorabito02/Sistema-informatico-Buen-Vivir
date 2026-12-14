import { ComponentFixture, TestBed } from "@angular/core/testing";
import { SimpleChange } from "@angular/core";
import { of, throwError } from "rxjs";

import { ComentariosEntregaComponent } from "./comentarios-entrega.component";
import { EducationService } from "../../../../services/education.service";
import { SubmissionComment } from "../../../../core/models/education.model";

describe("ComentariosEntregaComponent", () => {
  let fixture: ComponentFixture<ComentariosEntregaComponent>;
  let component: ComentariosEntregaComponent;
  let education: jasmine.SpyObj<EducationService>;

  const comentario: SubmissionComment = {
    id: "c1",
    entregaId: "a1_p1",
    autorId: "t1",
    autorRol: "role_teacher",
    autorNombre: "Laura Díaz",
    texto: "Muy buen trabajo",
    fecha: "2026-12-10T13:00:00Z",
  };

  function crear(puedeComentar: boolean) {
    fixture = TestBed.createComponent(ComentariosEntregaComponent);
    component = fixture.componentInstance;
    component.entregaId = "a1_p1";
    component.puedeComentar = puedeComentar;
    component.ngOnChanges({
      entregaId: new SimpleChange(undefined, "a1_p1", true),
    });
    fixture.detectChanges();
    return fixture.nativeElement as HTMLElement;
  }

  beforeEach(async () => {
    education = jasmine.createSpyObj("EducationService", [
      "listSubmissionComments",
      "createSubmissionComment",
    ]);
    education.listSubmissionComments.and.returnValue(of([comentario]));
    await TestBed.configureTestingModule({
      imports: [ComentariosEntregaComponent],
      providers: [{ provide: EducationService, useValue: education }],
    }).compileComponents();
  });

  it("muestra los comentarios con autor y rol", () => {
    const el = crear(false);
    expect(education.listSubmissionComments).toHaveBeenCalledWith("a1_p1");
    expect(el.textContent).toContain("Laura Díaz");
    expect(el.textContent).toContain("Docente");
    expect(el.textContent).toContain("Muy buen trabajo");
  });

  it("el participante no ve el formulario", () => {
    const el = crear(false);
    expect(el.querySelector("textarea")).toBeNull();
  });

  it("sin nombre, muestra el rol del autor", () => {
    education.listSubmissionComments.and.returnValue(
      of([{ ...comentario, autorNombre: "", autorRol: "role_volunteer" }]),
    );
    const el = crear(false);
    expect(el.querySelector(".ce-autor")?.textContent).toContain(
      "Equipo del centro",
    );
  });

  it("el docente comenta y el comentario se suma a la lista", () => {
    crear(true);
    const nuevo = { ...comentario, id: "c2", texto: "Revisá el punto 2" };
    education.createSubmissionComment.and.returnValue(of(nuevo));

    component.texto = "  Revisá el punto 2 ";
    component.enviar();

    expect(education.createSubmissionComment).toHaveBeenCalledWith(
      "a1_p1",
      "Revisá el punto 2",
    );
    expect(component.comentarios.map((c) => c.id)).toEqual(["c1", "c2"]);
    expect(component.texto).toBe("");
  });

  it("no manda un comentario vacío", () => {
    crear(true);
    component.texto = "   ";
    component.enviar();
    expect(education.createSubmissionComment).not.toHaveBeenCalled();
  });

  it("si falla al guardar, muestra el error y conserva el texto", () => {
    crear(true);
    education.createSubmissionComment.and.returnValue(
      throwError(() => new Error("no tenés acceso a esta entrega")),
    );
    component.texto = "hola";
    component.enviar();
    expect(component.errorForm).toBe("no tenés acceso a esta entrega");
    expect(component.texto).toBe("hola");
  });

  it("si no se pueden cargar, avisa", () => {
    education.listSubmissionComments.and.returnValue(
      throwError(() => new Error("caído")),
    );
    const el = crear(false);
    expect(el.textContent).toContain("No se pudieron cargar los comentarios.");
  });
});
