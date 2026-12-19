import { TestBed } from "@angular/core/testing";
import { of, throwError } from "rxjs";
import { UserDataReportService } from "./user-data-report.service";
import { EducationService } from "./education.service";
import { JobOfferService } from "./job-offer.service";
import { RxResumeService } from "./rxresume.service";
import { ProfileResponse } from "../core/models/auth.model";

describe("UserDataReportService", () => {
  let service: UserDataReportService;
  let educationSpy: jasmine.SpyObj<EducationService>;
  let jobOfferSpy: jasmine.SpyObj<JobOfferService>;
  let rxResumeSpy: jasmine.SpyObj<RxResumeService>;
  let saveSpy: jasmine.Spy;
  let fakeDoc: jasmine.SpyObj<any>;

  beforeEach(() => {
    educationSpy = jasmine.createSpyObj<EducationService>("EducationService", [
      "listMyEnrolledCourses",
      "getMyCourse",
      "listMyCourses",
      "listActivities",
      "getParticipantCoursesDetail",
      "getTeacherCourses",
      "listCourseActivities",
    ]);
    jobOfferSpy = jasmine.createSpyObj<JobOfferService>("JobOfferService", [
      "getMyApplications",
      "getApplicationsByParticipant",
      "getOffers",
    ]);
    rxResumeSpy = jasmine.createSpyObj<RxResumeService>("RxResumeService", [
      "getMyResume",
      "getUserResumeByAdmin",
    ]);

    educationSpy.listMyEnrolledCourses.and.returnValue(of([]));
    educationSpy.getMyCourse.and.returnValue(of(null as any));
    educationSpy.listMyCourses.and.returnValue(of([]));
    educationSpy.listActivities.and.returnValue(of([]));
    educationSpy.getParticipantCoursesDetail.and.returnValue(of([]));
    educationSpy.getTeacherCourses.and.returnValue(of([]));
    educationSpy.listCourseActivities.and.returnValue(of([]));
    jobOfferSpy.getMyApplications.and.returnValue(of([]));
    jobOfferSpy.getApplicationsByParticipant.and.returnValue(of([]));
    jobOfferSpy.getOffers.and.returnValue(of([]));
    rxResumeSpy.getMyResume.and.returnValue(of(null as any));
    rxResumeSpy.getUserResumeByAdmin.and.returnValue(of(null as any));

    fakeDoc = jasmine.createSpyObj("jsPDF", [
      "setFont",
      "setFontSize",
      "setTextColor",
      "setDrawColor",
      "text",
      "line",
      "addPage",
      "setPage",
      "getNumberOfPages",
      "save",
    ]);
    fakeDoc.getNumberOfPages.and.returnValue(1);
    saveSpy = fakeDoc.save;

    TestBed.configureTestingModule({
      providers: [
        UserDataReportService,
        { provide: EducationService, useValue: educationSpy },
        { provide: JobOfferService, useValue: jobOfferSpy },
        { provide: RxResumeService, useValue: rxResumeSpy },
      ],
    });
    service = TestBed.inject(UserDataReportService);
    spyOn<any>(service, "createPdfDoc").and.resolveTo(fakeDoc);
  });

  it("exports participant report via self endpoints", async () => {
    // Arrange
    const profile: ProfileResponse = {
      user: {
        user_id: "usr-1",
        first_name: "Ana",
        last_name: "Gómez",
        email: "ana@gmail.com",
        role_id: "role_participant",
        status: "active",
      } as any,
      role_data: { participant_id: "part-1", dni: "30111222" },
    };
    educationSpy.listMyEnrolledCourses.and.returnValue(
      of([{ id: "c-1", title: "Huerta" } as any]),
    );
    educationSpy.getMyCourse.and.returnValue(
      of({
        curso: { id: "c-1", title: "Huerta" },
        actividades: [
          {
            id: "a-1",
            titulo: "Siembra",
            entrega: { fechaEntrega: "2026-04-01T00:00:00Z" },
          },
        ],
        progreso: {
          porcentajeAsistencia: 100,
          actividadesAsistidas: 1,
          actividadesTotal: 1,
        },
      } as any),
    );
    jobOfferSpy.getMyApplications.and.returnValue(
      of([{ oferta_id: "off-1", estado: "Pendiente" } as any]),
    );

    // Act
    await service.exportMyData(profile, [{ name: "DNI.pdf" }]);

    // Assert
    expect(educationSpy.listMyEnrolledCourses).toHaveBeenCalled();
    expect(educationSpy.getMyCourse).toHaveBeenCalledWith("c-1");
    expect(jobOfferSpy.getMyApplications).toHaveBeenCalled();
    expect(rxResumeSpy.getMyResume).toHaveBeenCalled();
    expect(saveSpy).toHaveBeenCalledWith("mis_datos_buen_vivir_30111222.pdf");
  });

  it("exports participant report via staff endpoints and tolerates partial failures", async () => {
    // Arrange
    const profile: ProfileResponse = {
      user: {
        user_id: "usr-p",
        first_name: "Luis",
        last_name: "Pérez",
        email: "luis@gmail.com",
        role_id: "role_participant",
        status: "active",
      } as any,
      role_data: { participant_id: "part-9", dni: "33444555" },
    };
    educationSpy.getParticipantCoursesDetail.and.returnValue(
      throwError(() => new Error("education down")),
    );
    jobOfferSpy.getApplicationsByParticipant.and.returnValue(
      of([{ oferta_id: "off-2", estado: "Aprobada" } as any]),
    );
    rxResumeSpy.getUserResumeByAdmin.and.returnValue(
      of({
        data: {
          basics: { name: "Luis Pérez", headline: "Electricista" },
          work: [{}],
          education: [{}],
        },
      } as any),
    );

    // Act
    await service.exportUserDataByStaff(profile, [{ name: "Constancia.pdf" }]);

    // Assert
    expect(educationSpy.getParticipantCoursesDetail).toHaveBeenCalledWith(
      "part-9",
    );
    expect(jobOfferSpy.getApplicationsByParticipant).toHaveBeenCalledWith(
      "usr-p",
    );
    expect(rxResumeSpy.getUserResumeByAdmin).toHaveBeenCalledWith("usr-p");
    expect(saveSpy).toHaveBeenCalledWith(
      "datos_personales_buen_vivir_33444555.pdf",
    );
  });

  it("exports teacher report via staff endpoints", async () => {
    // Arrange
    const profile: ProfileResponse = {
      user: {
        user_id: "usr-t",
        first_name: "Marta",
        role_id: "role_teacher",
        status: "active",
      } as any,
      role_data: { teacher_id: "t-1", specialization: "Agroecología" },
    };
    educationSpy.getTeacherCourses.and.returnValue(
      of([{ id: "c-9", title: "Compost", mode: "Presencial" } as any]),
    );
    educationSpy.listCourseActivities.and.returnValue(
      of([{ id: "a-1" }, { id: "a-2" }] as any),
    );

    // Act
    await service.exportUserDataByStaff(profile);

    // Assert
    expect(educationSpy.getTeacherCourses).toHaveBeenCalledWith("usr-t");
    expect(educationSpy.listCourseActivities).toHaveBeenCalledWith("c-9");
    expect(saveSpy).toHaveBeenCalledWith(
      "datos_personales_buen_vivir_usr-t.pdf",
    );
  });

  it("exports company report filtered by company or user id", async () => {
    // Arrange
    const profile: ProfileResponse = {
      user: {
        user_id: "usr-c",
        role_id: "role_company",
        status: "active",
      } as any,
      role_data: { company_id: "comp-1", business_name: "Eco SA" },
    };
    jobOfferSpy.getOffers.and.returnValue(
      of([
        {
          id: "o-1",
          empresa_id: "comp-1",
          titulo: "Operario",
          modalidad: "Presencial",
          estado: "Activa",
        } as any,
        {
          id: "o-2",
          empresa_id: "other",
          titulo: "Otro",
          modalidad: "Remoto",
          estado: "Activa",
        } as any,
      ]),
    );

    // Act
    await service.exportUserDataByStaff(profile);

    // Assert
    expect(jobOfferSpy.getOffers).toHaveBeenCalled();
    expect(saveSpy).toHaveBeenCalledWith(
      "datos_personales_buen_vivir_usr-c.pdf",
    );
  });

  it("exports admin and volunteer reports without calling role-specific endpoints", async () => {
    // Arrange
    const adminProfile: ProfileResponse = {
      user: {
        user_id: "usr-a",
        role_id: "role_admin",
        status: "active",
      } as any,
    };

    // Act
    await service.exportUserDataByStaff(adminProfile);

    // Assert
    expect(educationSpy.getParticipantCoursesDetail).not.toHaveBeenCalled();
    expect(educationSpy.getTeacherCourses).not.toHaveBeenCalled();
    expect(jobOfferSpy.getApplicationsByParticipant).not.toHaveBeenCalled();
    expect(jobOfferSpy.getOffers).not.toHaveBeenCalled();
    expect(saveSpy).toHaveBeenCalledWith(
      "datos_personales_buen_vivir_usr-a.pdf",
    );
  });
});
