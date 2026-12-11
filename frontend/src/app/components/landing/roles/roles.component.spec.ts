import { ComponentFixture, TestBed } from "@angular/core/testing";

import { RolesComponent } from "./roles.component";

describe("RolesComponent", () => {
  let component: RolesComponent;
  let fixture: ComponentFixture<RolesComponent>;

  beforeEach(async () => {
    await TestBed.configureTestingModule({
      imports: [RolesComponent],
    }).compileComponents();

    fixture = TestBed.createComponent(RolesComponent);
    component = fixture.componentInstance;
    fixture.detectChanges();
  });

  it("should render all six platform roles", () => {
    // Arrange
    const expectedTitles = [
      "Participante",
      "Voluntario",
      "Empresa",
      "Responsable",
      "Docente interno",
      "Docente externo",
    ];

    // Act
    const renderedTitles = Array.from(
      fixture.nativeElement.querySelectorAll(".role-card h3"),
    ).map((el) => (el as HTMLElement).textContent?.trim());

    // Assert
    expect(component).toBeTruthy();
    expect(renderedTitles).toEqual(expectedTitles);
  });
});
