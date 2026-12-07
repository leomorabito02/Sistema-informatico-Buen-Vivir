import { ComponentFixture, TestBed } from "@angular/core/testing";
import { PortadaInputComponent } from "./portada-input.component";
import { portadaUrl } from "../../core/models/education.model";

describe("PortadaInputComponent", () => {
  let fixture: ComponentFixture<PortadaInputComponent>;
  let component: PortadaInputComponent;

  const elegir = (f: File) =>
    component.elegir({ files: [f], value: "x" } as unknown as HTMLInputElement);
  const foto = new File(["x"], "foto.png", { type: "image/png" });

  beforeEach(() => {
    fixture = TestBed.createComponent(PortadaInputComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("emite una imagen válida y muestra la vista previa", () => {
    const emit = spyOn(component.archivoChange, "emit");
    elegir(foto);
    expect(emit).toHaveBeenCalledWith(foto);
    fixture.componentRef.setInput("archivo", foto);
    fixture.detectChanges();
    expect(fixture.nativeElement.querySelector("img").src).toContain("blob:");
  });

  it("rechaza otros formatos y más de 5 MB", () => {
    const emit = spyOn(component.archivoChange, "emit");
    elegir(new File(["x"], "a.pdf", { type: "application/pdf" }));
    expect(component.error).toContain("JPG, PNG o WEBP");
    elegir(
      new File([new Uint8Array(5 * 1024 * 1024 + 1)], "a.png", {
        type: "image/png",
      }),
    );
    expect(component.error).toContain("5 MB");
    expect(emit).not.toHaveBeenCalled();
  });

  it("quitar descarta primero la nueva y después la del curso", () => {
    const archivo = spyOn(component.archivoChange, "emit");
    const actual = spyOn(component.actualChange, "emit");
    component.actual = { id: "a1" };
    component.archivo = foto;
    component.quitar();
    expect(archivo).toHaveBeenCalledWith(null);
    expect(actual).not.toHaveBeenCalled();
    component.archivo = null;
    component.quitar();
    expect(actual).toHaveBeenCalledWith(undefined);
  });

  it("portadaUrl pide a Contentful la imagen achicada", () => {
    expect(portadaUrl(undefined, 640)).toBeNull();
    expect(portadaUrl({ id: "a1" }, 640)).toBeNull();
    expect(
      portadaUrl({ url: "https://images.ctfassets.net/s/a/f.jpg" }, 640),
    ).toBe("https://images.ctfassets.net/s/a/f.jpg?w=640&fm=webp");
    expect(portadaUrl({ url: "http://otro/f.jpg" }, 640)).toBe(
      "http://otro/f.jpg",
    );
  });
});
