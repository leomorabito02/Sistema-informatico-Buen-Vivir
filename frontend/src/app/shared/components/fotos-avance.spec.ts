import { TestBed } from "@angular/core/testing";
import { NoopAnimationsModule } from "@angular/platform-browser/animations";
import { of, throwError } from "rxjs";
import { HumanPromotionService } from "../../services/human-promotion.service";
import { FotoAvanceComponent } from "./foto-avance.component";
import { FotosInputComponent } from "./fotos-input.component";

describe("Fotos de los avances", () => {
  let service: jasmine.SpyObj<HumanPromotionService>;

  beforeEach(() => {
    service = jasmine.createSpyObj<HumanPromotionService>(
      "HumanPromotionService",
      ["verFoto", "verMiFoto"],
    );
    service.verFoto.and.returnValue(of(new Blob(["x"])));
    service.verMiFoto.and.returnValue(of(new Blob(["x"])));
    TestBed.configureTestingModule({
      imports: [FotoAvanceComponent, FotosInputComponent, NoopAnimationsModule],
      providers: [{ provide: HumanPromotionService, useValue: service }],
    });
  });

  function foto(fichaId?: string) {
    const fixture = TestBed.createComponent(FotoAvanceComponent);
    fixture.componentRef.setInput("fichaId", fichaId);
    fixture.componentRef.setInput("hitoId", "h1");
    fixture.componentRef.setInput("fotoId", "a1");
    fixture.detectChanges();
    return fixture;
  }

  it("el equipo baja la foto por la ficha", () => {
    const el: HTMLElement = foto("f1").nativeElement;
    expect(service.verFoto).toHaveBeenCalledWith("f1", "h1", "a1");
    expect(el.querySelector("img")?.src).toContain("blob:");
  });

  it("el participante la baja por su propia línea de tiempo", () => {
    foto();
    expect(service.verMiFoto).toHaveBeenCalledWith("h1", "a1");
    expect(service.verFoto).not.toHaveBeenCalled();
  });

  it("avisa si la foto no se puede cargar", () => {
    service.verFoto.and.returnValue(throwError(() => new Error("caído")));
    expect(foto("f1").nativeElement.textContent).toContain("No se pudo cargar");
  });

  function selector(actuales: string[] = []) {
    const fixture = TestBed.createComponent(FotosInputComponent);
    fixture.componentRef.setInput("fichaId", "f1");
    fixture.componentRef.setInput("hitoId", "h1");
    fixture.componentRef.setInput("actuales", actuales);
    fixture.detectChanges();
    const emitidas: File[][] = [];
    fixture.componentInstance.nuevasChange.subscribe((f) => emitidas.push(f));
    return { fixture, c: fixture.componentInstance, emitidas };
  }

  const jpg = (bytes = 1) =>
    new File([new Uint8Array(bytes)], "a.jpg", { type: "image/jpeg" });

  it("agrega fotos válidas y muestra la vista previa", () => {
    const { fixture, c, emitidas } = selector();
    const archivo = jpg();
    c.agregar([archivo]);
    expect(emitidas).toEqual([[archivo]]);
    fixture.componentRef.setInput("nuevas", emitidas[0]);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector("li img").src).toContain(
      "blob:",
    );
  });

  it("rechaza otro formato, fotos pesadas y más de 5", () => {
    const { c, emitidas } = selector(["a1", "a2", "a3", "a4"]);
    c.agregar([new File(["x"], "a.pdf", { type: "application/pdf" })]);
    expect(c.error).toContain("JPG, PNG o WEBP");
    c.agregar([jpg(5 * 1024 * 1024 + 1)]);
    expect(c.error).toContain("5 MB");
    c.agregar([jpg(), jpg()]);
    expect(c.error).toContain("hasta 5 fotos");
    expect(emitidas).toEqual([]);
  });

  it("quita una foto ya cargada", () => {
    const { c } = selector(["a1", "a2"]);
    let quedan: string[] = [];
    c.actualesChange.subscribe((ids) => (quedan = ids));
    c.quitarActual("a1");
    expect(quedan).toEqual(["a2"]);
  });
});
