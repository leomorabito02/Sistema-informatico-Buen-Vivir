import { Injectable, inject } from "@angular/core";
import { catchError, firstValueFrom, of } from "rxjs";
import { ProfileResponse } from "../core/models/auth.model";
import { EducationService } from "./education.service";
import { JobOfferService } from "./job-offer.service";
import { RxResumeService } from "./rxresume.service";

interface ParticipantReportData {
  enrolledCourses: any[];
  jobApplications: any[];
  userResume: any;
}

@Injectable({ providedIn: "root" })
export class UserDataReportService {
  private readonly educationService = inject(EducationService);
  private readonly jobOfferService = inject(JobOfferService);
  private readonly rxResumeService = inject(RxResumeService);

  getRoleKeyLabel(key: string): string {
    const k = String(key);
    const labelMap: Record<string, string> = {
      volunteer_id: "ID de Voluntario",
      participant_id: "ID de Participante",
      teacher_id: "ID de Docente",
      company_id: "ID de Empresa",
      approval_status: "Estado de Aprobación",
      approval_date: "Fecha de Aprobación",
      approved_by: "Aprobado Por",
      created_at: "Fecha de Creación",
      updated_at: "Última Actualización",
      deleted_at: "Fecha de Eliminación",
      specialization: "Especialidad",
      is_external: "Docente externo",
      business_name: "Razón social",
      cuit: "CUIT",
      birthdate: "Fecha de nacimiento",
      dni: "DNI",
      address: "Dirección",
      gender: "Género",
      image_url: "Imagen de Perfil",
      emergency_contact_name: "Contacto de Emergencia",
      emergency_contact_phone: "Teléfono de Emergencia",
    };
    return (
      labelMap[k] ||
      k.replaceAll("_", " ").replace(/\b\w/g, (l) => l.toUpperCase())
    );
  }

  formatRoleValue(
    key: string,
    value: string | boolean | null | undefined,
  ): string {
    const k = key;
    if (value === null || value === undefined || value === "")
      return "No especificado";
    if (typeof value === "boolean") return value ? "Sí" : "No";

    if (k === "approval_status") {
      const statusMap: Record<string, string> = {
        approved: "Aprobado",
        pending: "Pendiente",
        rejected: "Rechazado",
      };
      return statusMap[value] || value;
    }

    if (k === "gender") {
      const genderMap: Record<string, string> = {
        male: "Masculino",
        female: "Femenino",
        other: "Otro",
      };
      return genderMap[value] || value;
    }

    if (
      (k.endsWith("_at") || k.endsWith("date")) &&
      typeof value === "string" &&
      !Number.isNaN(Date.parse(value))
    ) {
      try {
        return new Date(value).toLocaleDateString("es-AR", {
          year: "numeric",
          month: "long",
          day: "numeric",
        });
      } catch {
        return value;
      }
    }

    return String(value);
  }

  /**
   * Generates and downloads the personal data PDF report for the authenticated user.
   */
  async exportMyData(
    profileData: ProfileResponse,
    participantDocuments: any[] = [],
  ): Promise<void> {
    const user = profileData.user;
    const roleId = user?.role_id || "";
    const roleData = profileData.role_data || {};

    let enrolledCourses: any[] = [];
    let teacherCourses: any[] = [];
    let jobApplications: any[] = [];
    let companyOffers: any[] = [];
    let userResume: any = null;

    if (roleId === "role_participant") {
      const data = await this.fetchMyParticipantData();
      enrolledCourses = data.enrolledCourses;
      jobApplications = data.jobApplications;
      userResume = data.userResume;
    } else if (roleId === "role_teacher") {
      teacherCourses = await this.fetchMyTeacherData();
    } else if (roleId === "role_company") {
      const empresaId = (roleData["company_id"] as string) || user.user_id;
      companyOffers = await this.fetchCompanyData(empresaId, user.user_id);
    }

    const dni = (roleData["dni"] as string) || user.user_id;
    await this.generateAndSavePdf({
      user,
      roleData,
      roleId,
      enrolledCourses,
      teacherCourses,
      jobApplications,
      companyOffers,
      userResume,
      participantDocuments,
      fileName: `mis_datos_buen_vivir_${dni}.pdf`,
    });
  }

  /**
   * Generates and downloads a user's personal data PDF report using staff-scoped endpoints.
   */
  async exportUserDataByStaff(
    profileData: ProfileResponse,
    participantDocuments: any[] = [],
  ): Promise<void> {
    const user = profileData.user;
    const roleId = user?.role_id || "";
    const roleData = profileData.role_data || {};
    const userId = user?.user_id || "";

    let enrolledCourses: any[] = [];
    let teacherCourses: any[] = [];
    let jobApplications: any[] = [];
    let companyOffers: any[] = [];
    let userResume: any = null;

    if (roleId === "role_participant") {
      const participantId = (roleData["participant_id"] as string) || userId;
      const data = await this.fetchStaffParticipantData(userId, participantId);
      enrolledCourses = data.enrolledCourses;
      jobApplications = data.jobApplications;
      userResume = data.userResume;
    } else if (roleId === "role_teacher") {
      teacherCourses = await this.fetchStaffTeacherData(userId);
    } else if (roleId === "role_company") {
      const empresaId = (roleData["company_id"] as string) || userId;
      companyOffers = await this.fetchCompanyData(empresaId, userId);
    }

    const dni = (roleData["dni"] as string) || userId;
    await this.generateAndSavePdf({
      user,
      roleData,
      roleId,
      enrolledCourses,
      teacherCourses,
      jobApplications,
      companyOffers,
      userResume,
      participantDocuments,
      fileName: `datos_personales_buen_vivir_${dni}.pdf`,
    });
  }

  private async fetchMyParticipantData(): Promise<ParticipantReportData> {
    const [courses, jobApplications, userResume] = await Promise.all([
      firstValueFrom(
        this.educationService
          .listMyEnrolledCourses()
          .pipe(catchError(() => of([]))),
      ),
      firstValueFrom(
        this.jobOfferService.getMyApplications().pipe(catchError(() => of([]))),
      ),
      firstValueFrom(
        this.rxResumeService.getMyResume().pipe(catchError(() => of(null))),
      ),
    ]);

    let enrolledCourses: any[] = [];
    if (courses?.length) {
      enrolledCourses = await Promise.all(
        courses.map(async (c) => {
          try {
            const detail = await firstValueFrom(
              this.educationService
                .getMyCourse(c.id)
                .pipe(catchError(() => of(null))),
            );
            return detail || { curso: c, actividades: [], progreso: null };
          } catch {
            return { curso: c, actividades: [], progreso: null };
          }
        }),
      );
    }

    return {
      enrolledCourses,
      jobApplications: jobApplications || [],
      userResume,
    };
  }

  private async fetchStaffParticipantData(
    userId: string,
    participantId: string,
  ): Promise<ParticipantReportData> {
    const [enrolledCourses, jobApplications, userResume] = await Promise.all([
      firstValueFrom(
        this.educationService
          .getParticipantCoursesDetail(participantId)
          .pipe(catchError(() => of([]))),
      ),
      firstValueFrom(
        this.jobOfferService
          .getApplicationsByParticipant(userId)
          .pipe(catchError(() => of([]))),
      ),
      firstValueFrom(
        this.rxResumeService
          .getUserResumeByAdmin(userId)
          .pipe(catchError(() => of(null))),
      ),
    ]);

    return {
      enrolledCourses: enrolledCourses || [],
      jobApplications: jobApplications || [],
      userResume,
    };
  }

  private async fetchMyTeacherData(): Promise<any[]> {
    const courses = await firstValueFrom(
      this.educationService.listMyCourses().pipe(catchError(() => of([]))),
    );
    if (!courses?.length) return [];

    return Promise.all(
      courses.map(async (c) => {
        try {
          const acts = await firstValueFrom(
            this.educationService
              .listActivities(c.id)
              .pipe(catchError(() => of([]))),
          );
          return { curso: c, actividades: acts || [] };
        } catch {
          return { curso: c, actividades: [] };
        }
      }),
    );
  }

  private async fetchStaffTeacherData(teacherUserId: string): Promise<any[]> {
    const courses = await firstValueFrom(
      this.educationService
        .getTeacherCourses(teacherUserId)
        .pipe(catchError(() => of([]))),
    );
    if (!courses?.length) return [];

    return Promise.all(
      courses.map(async (c) => {
        try {
          const acts = await firstValueFrom(
            this.educationService
              .listCourseActivities(c.id)
              .pipe(catchError(() => of([]))),
          );
          return { curso: c, actividades: acts || [] };
        } catch {
          return { curso: c, actividades: [] };
        }
      }),
    );
  }

  private async fetchCompanyData(
    empresaId: string,
    userId: string,
  ): Promise<any[]> {
    const allOffers = await firstValueFrom(
      this.jobOfferService.getOffers().pipe(catchError(() => of([]))),
    );
    return (allOffers || []).filter(
      (o) => o.empresa_id === empresaId || o.empresa_id === userId,
    );
  }

  /** Loads jsPDF lazily and creates a new A4 document instance. */
  protected async createPdfDoc(): Promise<any> {
    const { jsPDF } = await import("jspdf");
    return new jsPDF({ unit: "mm", format: "a4" });
  }

  private async generateAndSavePdf(params: {
    user: any;
    roleData: Record<string, any>;
    roleId: string;
    enrolledCourses: any[];
    teacherCourses: any[];
    jobApplications: any[];
    companyOffers: any[];
    userResume: any;
    participantDocuments: any[];
    fileName: string;
  }): Promise<void> {
    const doc = await this.createPdfDoc();
    const margen = 15;
    const anchoUtil = 210 - margen * 2;
    let y = margen;

    const checkPageBreak = (neededHeight: number) => {
      if (y + neededHeight > 280) {
        doc.addPage();
        y = margen;
      }
    };

    y = this.renderPdfHeader(doc, margen, anchoUtil, y);
    y = this.renderPdfAccountAndRole(
      doc,
      params.user,
      params.roleData,
      margen,
      y,
      checkPageBreak,
    );

    if (params.roleId === "role_participant") {
      y = this.renderParticipantCourses(
        doc,
        params.enrolledCourses,
        margen,
        y,
        checkPageBreak,
      );
      y = this.renderParticipantLabor(
        doc,
        params.jobApplications,
        params.userResume,
        margen,
        y,
        checkPageBreak,
      );
    } else if (params.roleId === "role_teacher") {
      y = this.renderTeacherCourses(
        doc,
        params.teacherCourses,
        margen,
        y,
        checkPageBreak,
      );
    } else if (params.roleId === "role_company") {
      y = this.renderCompanyOffers(
        doc,
        params.companyOffers,
        margen,
        y,
        checkPageBreak,
      );
    }

    this.renderParticipantDocumentsSection(
      doc,
      params.participantDocuments,
      margen,
      y,
      checkPageBreak,
    );

    const pageCount = doc.getNumberOfPages();
    for (let i = 1; i <= pageCount; i++) {
      doc.setPage(i);
      doc.setFont("helvetica", "normal");
      doc.setFontSize(8);
      doc.setTextColor("#66655b");
      doc.text(
        "Centro de Ecología Integral Buen Vivir - Documento generado en ejercicio del Derecho de Acceso (Ley 25.326)",
        margen,
        290,
      );
      doc.text(`Página ${i} de ${pageCount}`, 210 - margen - 20, 290);
    }

    doc.save(params.fileName);
  }

  private renderPdfHeader(
    doc: any,
    margen: number,
    anchoUtil: number,
    y: number,
  ): number {
    doc.setFont("helvetica", "bold");
    doc.setFontSize(16);
    doc.setTextColor("#485839");
    doc.text("Centro de Ecología Integral Buen Vivir", margen, y);
    y += 6;

    doc.setFontSize(11);
    doc.setTextColor("#1d1d1b");
    doc.text("INFORME DE DATOS PERSONALES - DERECHO DE ACCESO", margen, y);
    y += 5;

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    doc.setTextColor("#66655b");
    doc.text(
      "Conforme a los Arts. 14 y 15 de la Ley Nacional Nº 25.326 de Protección de los Datos Personales",
      margen,
      y,
    );
    y += 4;
    doc.text(
      `Fecha de emisión: ${new Date().toLocaleString("es-AR")}`,
      margen,
      y,
    );
    y += 4;

    doc.setDrawColor("#d6d4c6");
    doc.line(margen, y, margen + anchoUtil, y);
    return y + 6;
  }

  private renderPdfAccountAndRole(
    doc: any,
    user: any,
    roleData: any,
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("1. Información de la Cuenta y del Titular", margen, y);
    y += 6;

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    doc.setTextColor("#1d1d1b");

    const items = [
      `Nombre y apellido: ${user.first_name || ""} ${user.last_name || ""}`.trim(),
      `Correo electrónico: ${user.email || "No registrado"}`,
      `Teléfono: ${user.phone || "No registrado"}`,
      `Rol del Sistema: ${user.role?.name || user.role_id || "No especificado"}`,
      `Estado de Cuenta: ${user.status || "Activo"}`,
      `Fecha de Alta en el Sistema: ${user.created_at ? new Date(user.created_at).toLocaleDateString("es-AR") : "No disponible"}`,
    ];

    for (const item of items) {
      checkPageBreak(5);
      doc.text(`• ${item}`, margen + 2, y);
      y += 5;
    }
    y += 3;

    const roleKeys = Object.keys(roleData).filter(
      (k) =>
        !["approval_date", "approved_by", "deleted_at"].includes(k) &&
        roleData[k] !== undefined &&
        roleData[k] !== null &&
        roleData[k] !== "",
    );

    if (roleKeys.length > 0) {
      checkPageBreak(12);
      doc.setFont("helvetica", "bold");
      doc.setFontSize(12);
      doc.setTextColor("#485839");
      doc.text("2. Datos Específicos del Rol Registrado", margen, y);
      y += 6;

      doc.setFont("helvetica", "normal");
      doc.setFontSize(9);
      doc.setTextColor("#1d1d1b");

      for (const k of roleKeys) {
        checkPageBreak(5);
        doc.text(
          `• ${this.getRoleKeyLabel(k)}: ${this.formatRoleValue(k, roleData[k])}`,
          margen + 2,
          y,
        );
        y += 5;
      }
      y += 3;
    }

    return y;
  }

  private renderEnrolledCourseItem(
    doc: any,
    item: any,
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    checkPageBreak(12);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(10);
    doc.setTextColor("#1d1d1b");
    doc.text(`Curso: ${item.curso?.title || "Sin título"}`, margen + 2, y);
    y += 5;

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    if (item.progreso) {
      doc.text(
        `  Progreso formativo: ${item.progreso.porcentajeAsistencia || 0}% de asistencia (${item.progreso.actividadesAsistidas || 0} de ${item.progreso.actividadesTotal || 0} actividades entregadas)`,
        margen + 2,
        y,
      );
      y += 5;
    }

    if (item.actividades?.length) {
      doc.setFont("helvetica", "bold");
      doc.setFontSize(8.5);
      doc.setTextColor("#66655b");
      doc.text("  Actividades y Entregas:", margen + 2, y);
      y += 4;
      doc.setFont("helvetica", "normal");
      doc.setTextColor("#1d1d1b");

      for (const act of item.actividades) {
        checkPageBreak(6);
        const estado = act.entrega
          ? `Entregado el ${new Date(act.entrega.fechaEntrega).toLocaleDateString("es-AR")}`
          : "Sin entregar";
        doc.text(`    - ${act.titulo}: ${estado}`, margen + 4, y);
        y += 4;
      }
    }
    return y + 3;
  }

  private renderParticipantCourses(
    doc: any,
    courses: any[],
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("3. Cursos Inscriptos, Actividades y Progreso", margen, y);
    y += 6;

    if (!courses.length) {
      doc.setFont("helvetica", "italic");
      doc.setFontSize(9);
      doc.setTextColor("#66655b");
      doc.text(
        "No se registran inscripciones a cursos actualmente.",
        margen + 2,
        y,
      );
      return y + 6;
    }

    for (const item of courses) {
      y = this.renderEnrolledCourseItem(doc, item, margen, y, checkPageBreak);
    }
    return y;
  }

  private renderTeacherCourses(
    doc: any,
    courses: any[],
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("3. Cursos a Cargo y Actividades Docentes", margen, y);
    y += 6;

    if (!courses.length) {
      doc.setFont("helvetica", "italic");
      doc.setFontSize(9);
      doc.setTextColor("#66655b");
      doc.text("No se registran cursos dictados actualmente.", margen + 2, y);
      return y + 6;
    }

    for (const tc of courses) {
      checkPageBreak(10);
      doc.setFont("helvetica", "bold");
      doc.setFontSize(10);
      doc.setTextColor("#1d1d1b");
      doc.text(
        `Curso: ${tc.curso?.title || "Sin título"} (${tc.curso?.mode || "Modalidad general"})`,
        margen + 2,
        y,
      );
      y += 5;

      doc.setFont("helvetica", "normal");
      doc.setFontSize(9);
      doc.text(
        `  Total de actividades creadas: ${tc.actividades?.length || 0}`,
        margen + 2,
        y,
      );
      y += 6;
    }
    return y;
  }

  private renderPdfResumeBlock(
    doc: any,
    userResume: any,
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    if (!userResume?.data?.basics) return y;

    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(10);
    doc.setTextColor("#1d1d1b");
    doc.text("Currículum Vitae Registrado:", margen + 2, y);
    y += 5;

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    doc.text(`• Titular: ${userResume.data.basics.name || ""}`, margen + 4, y);
    y += 4.5;
    if (userResume.data.basics.headline) {
      doc.text(
        `• Titular / Especialidad: ${userResume.data.basics.headline}`,
        margen + 4,
        y,
      );
      y += 4.5;
    }
    if (userResume.data.work?.length) {
      doc.text(
        `• Experiencias laborales registradas: ${userResume.data.work.length}`,
        margen + 4,
        y,
      );
      y += 4.5;
    }
    if (userResume.data.education?.length) {
      doc.text(
        `• Estudios y certificaciones: ${userResume.data.education.length}`,
        margen + 4,
        y,
      );
      y += 4.5;
    }
    return y + 3;
  }

  private renderParticipantLabor(
    doc: any,
    jobApplications: any[],
    userResume: any,
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("4. Inserción laboral y Postulaciones", margen, y);
    y += 6;

    if (!jobApplications.length) {
      doc.setFont("helvetica", "italic");
      doc.setFontSize(9);
      doc.setTextColor("#66655b");
      doc.text(
        "No se registran postulaciones a ofertas laborales.",
        margen + 2,
        y,
      );
      y += 6;
    } else {
      doc.setFont("helvetica", "normal");
      doc.setFontSize(9);
      doc.setTextColor("#1d1d1b");
      for (const app of jobApplications) {
        checkPageBreak(5);
        const fecha = app.fecha_postulacion
          ? new Date(app.fecha_postulacion).toLocaleDateString("es-AR")
          : "Fecha no registrada";
        doc.text(
          `• Postulación a Oferta ID ${app.oferta_id || ""}: Estado ${app.estado || "Pendiente"} (${fecha})`,
          margen + 2,
          y,
        );
        y += 5;
      }
      y += 3;
    }

    return this.renderPdfResumeBlock(
      doc,
      userResume,
      margen,
      y,
      checkPageBreak,
    );
  }

  private renderCompanyOffers(
    doc: any,
    companyOffers: any[],
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("4. Ofertas Laborales Publicadas", margen, y);
    y += 6;

    if (!companyOffers.length) {
      doc.setFont("helvetica", "italic");
      doc.setFontSize(9);
      doc.setTextColor("#66655b");
      doc.text("No se registran ofertas laborales publicadas.", margen + 2, y);
      return y + 6;
    }

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    doc.setTextColor("#1d1d1b");
    for (const off of companyOffers) {
      checkPageBreak(5);
      doc.text(
        `• ${off.titulo} - Modalidad: ${off.modalidad} | Estado: ${off.estado}`,
        margen + 2,
        y,
      );
      y += 5;
    }
    return y + 3;
  }

  private renderParticipantDocumentsSection(
    doc: any,
    participantDocuments: any[],
    margen: number,
    y: number,
    checkPageBreak: (h: number) => void,
  ): number {
    if (!participantDocuments?.length) return y;

    checkPageBreak(14);
    doc.setFont("helvetica", "bold");
    doc.setFontSize(12);
    doc.setTextColor("#485839");
    doc.text("5. Documentación de Legajo Registrada", margen, y);
    y += 6;

    doc.setFont("helvetica", "normal");
    doc.setFontSize(9);
    doc.setTextColor("#1d1d1b");
    for (const docItem of participantDocuments) {
      checkPageBreak(5);
      const docName =
        docItem.nombre || docItem.name || docItem.type || "Documento";
      const subido = docItem.uploaded_at
        ? new Date(docItem.uploaded_at).toLocaleDateString("es-AR")
        : "Registrado";
      doc.text(`• ${docName} (${subido})`, margen + 2, y);
      y += 5;
    }
    return y + 3;
  }
}
