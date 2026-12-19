import { ComponentFixture, TestBed } from "@angular/core/testing";
import { of } from "rxjs";
import { MessageService } from "primeng/api";

import { CourseMaterialsComponent } from "./course-materials.component";
import { EducationService } from "../../../services/education.service";
import { Course, Material } from "../../../core/models/education.model";

describe("CourseMaterialsComponent", () => {
  let fixture: ComponentFixture<CourseMaterialsComponent>;
  let component: CourseMaterialsComponent;
  let educationSpy: jasmine.SpyObj<EducationService>;

  const matPdf: Material = {
    id: "m1",
    title: "Guía PDF",
    type: "PDF",
    file: { url: "https://cdn.example.com/guia.pdf" },
  };
  const matVideo: Material = {
    id: "m2",
    title: "Video intro",
    type: "Video",
    url: "https://example.com/video",
  };
  const courseFixture: Course = {
    id: "c1",
    title: "Huerta",
    description: null,
    mode: "Presencial",
    trainingArea: { id: "a1", name: "Agro" },
    material: [matPdf],
  };

  beforeEach(async () => {
    educationSpy = jasmine.createSpyObj<EducationService>("EducationService", [
      "listMaterials",
      "createMaterial",
      "uploadMaterial",
      "updateCourse",
      "updateMyCourse",
    ]);
    educationSpy.listMaterials.and.returnValue(of([matPdf, matVideo]));
    educationSpy.updateMyCourse.and.returnValue(
      of({
        ...courseFixture,
        material: [
          { id: "m1", title: "" },
          { id: "m2", title: "" },
        ],
      }),
    );

    await TestBed.configureTestingModule({
      imports: [CourseMaterialsComponent],
      providers: [
        MessageService,
        { provide: EducationService, useValue: educationSpy },
      ],
    }).compileComponents();

    fixture = TestBed.createComponent(CourseMaterialsComponent);
    component = fixture.componentInstance;
    component.course = { ...courseFixture, material: [matPdf] };
    component.canManage = true;
    component.isTeacherMode = true;
    fixture.detectChanges();
  });

  it("renders direct links for course materials", () => {
    const link = fixture.nativeElement.querySelector(
      ".material-open-link",
    ) as HTMLAnchorElement | null;
    expect(link).toBeTruthy();
    expect(link?.href).toContain("https://cdn.example.com/guia.pdf");
  });

  it("preserves full material metadata when attaching an existing material as teacher", () => {
    // Arrange
    component.openAttachExisting();
    component.selectedExistingId = "m2";

    // Act
    component.attachSelected();

    // Assert
    expect(educationSpy.updateMyCourse).toHaveBeenCalled();
    expect(component.course.material).toEqual([matPdf, matVideo]);
    expect(component.course.material?.[1].title).toBe("Video intro");
  });

  it("unlinks a material without losing remaining items", () => {
    // Arrange
    component.course.material = [matPdf, matVideo];
    educationSpy.updateMyCourse.and.returnValue(of(courseFixture));

    // Act
    component.unlink(matVideo);

    // Assert
    expect(component.course.material).toEqual([matPdf]);
  });
});
