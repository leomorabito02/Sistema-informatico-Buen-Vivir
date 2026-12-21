import { User } from "../models/auth.model";
import { Campana } from "../models/campaign.model";
import {
  AreaFormativa,
  DashboardData,
  ReporteExportado,
} from "../models/dashboard.model";
import {
  Activity,
  CompletedCourseItem,
  Course,
  Enrollment,
  GeneralAttendance,
  HistorialCurso,
  Material,
  ParticipanteResumen,
  PersonalAttendanceReport,
  SubmissionStatusRow,
  TrainingArea,
} from "../models/education.model";
import {
  FichaDetalle,
  HitoDetalle,
  LineaDeTiempoPropia,
  ResultadoBusqueda,
} from "../models/human-promotion.model";
import { ParticipantSkill, Skill } from "../models/skills.model";
import { Evento, Invitado } from "../../services/calendar.service";
import {
  ContenidoDocente,
  ContenidoPublico,
  DescargaBiblioteca,
} from "../../services/contenidos.service";
import { JobApplication, JobOffer } from "../../services/job-offer.service";
import { NotificationItem } from "../../services/notifications.service";
import { MOCK_ROLES } from "./mock-auth.state";

export type MockDashboardUser = User & {
  role_approval_status?: string;
};

const EXTRA_MOCK_USERS: MockDashboardUser[] = [
  {
    user_id: "mock-user-part-2",
    first_name: "Tomás",
    last_name: "Aguirre",
    email: "tomas.aguirre@buenvivir.local",
    phone: "+54 9 351 555-0102",
    status: "active",
    twofa_enabled: false,
    is_email_verified: true,
    created_at: "2026-02-01T10:00:00Z",
    updated_at: "2026-03-01T10:00:00Z",
    role_id: "role_participant",
    role: { role_id: "role_participant", name: "Participante" },
    role_approval_status: "approved",
    role_data: {
      dni: "41888999",
      birthdate: "2000-09-21",
      address: "Bv. San Juan 450, Córdoba",
      gender: "Masculino",
    },
  },
  {
    user_id: "mock-user-part-3",
    first_name: "Camila",
    last_name: "Torres",
    email: "camila.torres@buenvivir.local",
    phone: "+54 9 351 555-0103",
    status: "blocked",
    twofa_enabled: false,
    is_email_verified: true,
    created_at: "2026-01-20T10:00:00Z",
    updated_at: "2026-04-02T10:00:00Z",
    role_id: "role_participant",
    role: { role_id: "role_participant", name: "Participante" },
    role_approval_status: "approved",
    role_data: {
      dni: "39555666",
      birthdate: "1996-11-03",
      address: "Av. Vélez Sarsfield 890, Córdoba",
      gender: "Femenino",
    },
  },
  {
    user_id: "mock-user-volunteer-pending",
    first_name: "Clara",
    last_name: "Benítez",
    email: "clara.benitez@buenvivir.local",
    phone: "+54 9 351 555-0144",
    status: "active",
    twofa_enabled: false,
    is_email_verified: true,
    created_at: "2026-04-06T14:20:00Z",
    updated_at: "2026-04-06T14:20:00Z",
    role_id: "role_volunteer",
    role: { role_id: "role_volunteer", name: "Voluntario" },
    role_approval_status: "pending",
    role_data: {
      approval_status: "pending",
    },
  },
  {
    user_id: "mock-user-company-pending",
    first_name: "Estudio",
    last_name: "Norte SRL",
    email: "contacto@estudionorte.local",
    phone: "+54 9 351 555-0188",
    status: "active",
    twofa_enabled: false,
    is_email_verified: true,
    created_at: "2026-04-08T10:00:00Z",
    updated_at: "2026-04-08T10:00:00Z",
    role_id: "role_company",
    role: { role_id: "role_company", name: "Empresa" },
    role_approval_status: "pending",
    role_data: {
      business_name: "Estudio Norte SRL",
      cuit: "30-71999888-4",
      approval_status: "pending",
    },
  },
];

export const MOCK_USERS: MockDashboardUser[] = [
  ...MOCK_ROLES.filter((r) => r.key !== "role_dev").map((r) => ({
    ...r.user,
    role_approval_status: "approved",
  })),
  ...EXTRA_MOCK_USERS,
];

export const MOCK_USER_COURSES_MAP: Record<string, string[]> = {
  "mock-user-participant": [
    "Introducción al Desarrollo Web",
    "Herramientas de Oficina Digital",
  ],
  "mock-user-part-2": ["Introducción al Desarrollo Web"],
  "mock-user-part-3": ["Huerta Agroecológica Comunitaria"],
  "mock-user-teacher": [
    "Introducción al Desarrollo Web",
    "Huerta Agroecológica Comunitaria",
  ],
};

export const MOCK_PARTICIPANT_DOCUMENTS = [
  {
    id: "doc-1",
    name: "DNI frente y dorso",
    file_name: "dni-mock.pdf",
    content_type: "application/pdf",
    size: 142310,
    uploaded_at: "2026-02-18T11:30:00Z",
  },
];

export const MOCK_INVITABLES: Invitado[] = MOCK_USERS.filter(
  (u) => u.status === "active",
).map((u) => ({
  user_id: u.user_id,
  nombre: `${u.first_name} ${u.last_name}`,
  role_id: u.role_id,
}));

export const MOCK_TRAINING_AREAS: TrainingArea[] = [
  {
    id: "area-tech",
    name: "Tecnología",
    description: "Herramientas digitales, programación y alfabetización.",
  },
  {
    id: "area-oficio",
    name: "Oficios",
    description: "Capacitaciones prácticas para inserción laboral.",
  },
  {
    id: "area-nat",
    name: "Cuidado ambiental",
    description: "Huerta agroecológica, reciclaje y sostenibilidad.",
  },
];

export const MOCK_MATERIALS: Material[] = [
  {
    id: "mat-1",
    title: "Guía de inicio HTML y CSS",
    type: "PDF",
    url: "https://example.org/guia-html-css.pdf",
  },
  {
    id: "mat-2",
    title: "Clase grabada: Introducción a Excel",
    type: "Video",
    url: "https://example.org/video-excel",
  },
];

export const MOCK_COURSES: Course[] = [
  {
    id: "curso-web-1",
    title: "Introducción al Desarrollo Web",
    description: {
      nodeType: "document",
      content: [
        {
          nodeType: "paragraph",
          content: [
            {
              nodeType: "text",
              value:
                "Curso práctico de HTML, CSS y fundamentos de accesibilidad.",
            },
          ],
        },
      ],
    },
    responsibleTeacher: "mock-user-teacher",
    responsibleTeacherName: "Sofía Herrera",
    mode: "Mixta",
    duration: "8 semanas",
    trainingArea: MOCK_TRAINING_AREAS[0],
    material: MOCK_MATERIALS,
    estadoCurso: "en_curso",
    finalizado: false,
    createdAt: "2026-02-01T10:00:00Z",
    updatedAt: "2026-03-01T10:00:00Z",
  },
  {
    id: "curso-huerta-1",
    title: "Huerta Agroecológica Comunitaria",
    description: {
      nodeType: "document",
      content: [
        {
          nodeType: "paragraph",
          content: [
            {
              nodeType: "text",
              value:
                "Taller presencial de compostaje, siembra de estación y cuidado del suelo.",
            },
          ],
        },
      ],
    },
    responsibleTeacher: "mock-user-teacher",
    responsibleTeacherName: "Sofía Herrera",
    mode: "Presencial",
    duration: "6 semanas",
    trainingArea: MOCK_TRAINING_AREAS[2],
    material: [],
    estadoCurso: "en_curso",
    finalizado: false,
    createdAt: "2026-02-10T10:00:00Z",
    updatedAt: "2026-03-05T10:00:00Z",
  },
  {
    id: "curso-office-1",
    title: "Herramientas de Oficina Digital",
    description: {
      nodeType: "document",
      content: [
        {
          nodeType: "paragraph",
          content: [
            {
              nodeType: "text",
              value:
                "Planillas de cálculo, documentos colaborativos y correo profesional.",
            },
          ],
        },
      ],
    },
    responsibleTeacher: "mock-user-teacher",
    responsibleTeacherName: "Sofía Herrera",
    mode: "Virtual",
    duration: "4 semanas",
    trainingArea: MOCK_TRAINING_AREAS[1],
    material: [MOCK_MATERIALS[1]],
    estadoCurso: "finalizado",
    finalizado: true,
    fechaFinalizacion: "2026-01-30T00:00:00Z",
    createdAt: "2025-12-01T10:00:00Z",
    updatedAt: "2026-01-30T10:00:00Z",
  },
];

export const MOCK_DRAFT_COURSES: Course[] = [
  {
    id: "curso-elec-borrador",
    title: "Taller de Electricidad Domiciliaria",
    description: {
      nodeType: "document",
      content: [
        {
          nodeType: "paragraph",
          content: [
            {
              nodeType: "text",
              value:
                "Propuesta en revisión sobre seguridad eléctrica y reparaciones básicas del hogar.",
            },
          ],
        },
      ],
    },
    responsibleTeacher: "mock-user-teacher",
    responsibleTeacherName: "Sofía Herrera",
    mode: "Presencial",
    duration: "6 semanas",
    trainingArea: MOCK_TRAINING_AREAS[1],
    material: [],
    estadoCurso: "en_curso",
    finalizado: false,
    createdAt: "2026-04-01T10:00:00Z",
    updatedAt: "2026-04-05T10:00:00Z",
  },
];

export const MOCK_ACTIVITIES: Activity[] = [
  {
    id: "act-1",
    cursoId: "curso-web-1",
    titulo: "Maquetado de página de presentación",
    consigna: "Crear una página HTML semántica con encabezado, lista y enlace.",
    fecha: "2026-04-10T00:00:00Z",
    createdAt: "2026-03-01T10:00:00Z",
  },
  {
    id: "act-2",
    cursoId: "curso-web-1",
    titulo: "Estilos responsivos con Flexbox",
    consigna: "Adaptar la página anterior para pantallas móviles.",
    fecha: "2026-04-17T00:00:00Z",
    createdAt: "2026-03-08T10:00:00Z",
  },
];

export const MOCK_ENROLLMENTS: Enrollment[] = [
  {
    id: "enr-1",
    participanteId: "mock-user-participant",
    cursoId: "curso-web-1",
    fechaInscripcion: "2026-02-15T10:00:00Z",
    estado: "activa",
    nombre: "Valentina",
    apellido: "Ríos",
    courseTitle: "Introducción al Desarrollo Web",
  },
  {
    id: "enr-2",
    participanteId: "mock-user-part-2",
    cursoId: "curso-huerta-1",
    fechaInscripcion: "2026-02-16T10:00:00Z",
    estado: "activa",
    nombre: "Tomás",
    apellido: "Aguirre",
    courseTitle: "Huerta Agroecológica Comunitaria",
  },
];

export const MOCK_PARTICIPANTES_RESUMEN: ParticipanteResumen[] = [
  {
    participanteId: "mock-user-participant",
    nombre: "Valentina",
    apellido: "Ríos",
  },
  {
    participanteId: "mock-user-part-2",
    nombre: "Tomás",
    apellido: "Aguirre",
  },
];

export const MOCK_SUBMISSIONS: SubmissionStatusRow[] = [
  {
    participanteId: "mock-user-participant",
    nombre: "Valentina",
    apellido: "Ríos",
    estado: "entregado",
    entrega: {
      id: "sub-1",
      participanteId: "mock-user-participant",
      actividadId: "act-1",
      texto: "Adjunto mi página HTML con estructura semántica completa.",
      archivos: [
        { nombre: "presentacion.html", tipo: "text/html", tamano: 4096 },
      ],
      fechaEntrega: "2026-04-09T18:30:00Z",
    },
  },
  {
    participanteId: "mock-user-part-2",
    nombre: "Tomás",
    apellido: "Aguirre",
    estado: "sin_entregar",
  },
];

export const MOCK_HISTORIAL_CURSO: HistorialCurso[] = [
  {
    cursoId: "curso-web-1",
    cursoTitulo: "Introducción al Desarrollo Web",
    estadoInscripcion: "activa",
    fechaInscripcion: "2026-02-15T10:00:00Z",
    actividadesTotal: 2,
    actividadesAsistidas: 2,
    porcentajeAsistencia: 100,
    actividades: [
      {
        actividadId: "act-1",
        titulo: "Maquetado de página de presentación",
        fecha: "2026-04-10T00:00:00Z",
        presente: true,
      },
      {
        actividadId: "act-2",
        titulo: "Estilos responsivos con Flexbox",
        fecha: "2026-04-17T00:00:00Z",
        presente: true,
      },
    ],
  },
];

export const MOCK_COMPLETED_COURSES: CompletedCourseItem[] = [
  {
    cursoId: "curso-office-1",
    titulo: "Herramientas de Oficina Digital",
    area: "Oficios",
    duracion: "4 semanas",
    fechaInscripcion: "2025-12-01T10:00:00Z",
    fechaFinalizacion: "2026-01-30T00:00:00Z",
  },
];

export const MOCK_SKILLS: Skill[] = [
  { id: "html-css", nombre: "HTML y CSS", categoria: "Tecnología" },
  {
    id: "trabajo-en-equipo",
    nombre: "Trabajo en equipo",
    categoria: "Socioemocional",
  },
  {
    id: "compostaje",
    nombre: "Compostaje",
    categoria: "Cuidado de la naturaleza",
  },
];

export const MOCK_PARTICIPANT_SKILLS: ParticipantSkill[] = [
  {
    id: "html-css",
    nombre: "HTML y CSS",
    categoria: "Tecnología",
    origen: "actividad",
    fecha: "2026-04-10T00:00:00Z",
  },
  {
    id: "trabajo-en-equipo",
    nombre: "Trabajo en equipo",
    categoria: "Socioemocional",
    origen: "curso",
    fecha: "2026-01-30T00:00:00Z",
  },
];

export const MOCK_GENERAL_ATTENDANCE: GeneralAttendance[] = [
  {
    participanteId: "mock-user-participant",
    nombre: "Valentina",
    apellido: "Ríos",
    presente: true,
    observacion: "Participó activamente del encuentro comunitario.",
  },
  {
    participanteId: "mock-user-part-2",
    nombre: "Tomás",
    apellido: "Aguirre",
    presente: null,
    observacion: "",
  },
];

export const MOCK_PERSONAL_ATTENDANCE_REPORT: PersonalAttendanceReport = {
  participanteId: "mock-user-participant",
  nombre: "Valentina",
  apellido: "Ríos",
  resumenCentro: {
    total: 4,
    presentes: 3,
    ausentes: 1,
    porcentaje: 75,
  },
  asistenciaCentro: [
    {
      id: "gen-1",
      participanteId: "mock-user-participant",
      fecha: "2026-04-10",
      presente: true,
      observacion: "Participó activamente del encuentro comunitario.",
    },
    {
      id: "gen-2",
      participanteId: "mock-user-participant",
      fecha: "2026-04-08",
      presente: true,
    },
    {
      id: "gen-3",
      participanteId: "mock-user-participant",
      fecha: "2026-04-06",
      presente: false,
      observacion: "Aviso previo por turno médico.",
    },
    {
      id: "gen-4",
      participanteId: "mock-user-participant",
      fecha: "2026-04-03",
      presente: true,
    },
  ],
  resumenCursos: {
    cursosTotal: 1,
    actividadesTotal: 2,
    actividadesEntregadas: 2,
    porcentaje: 100,
  },
  cursos: [
    {
      cursoId: "curso-web-1",
      cursoTitulo: "Introducción al Desarrollo Web",
      estadoInscripcion: "activa",
      fechaInscripcion: "2026-02-15T10:00:00Z",
      actividadesTotal: 2,
      actividadesEntregadas: 2,
      porcentajeEntrega: 100,
      actividades: [
        {
          actividadId: "act-1",
          titulo: "Maquetado de página de presentación",
          fechaActividad: "2026-04-10T00:00:00Z",
          entregado: true,
          fechaEntrega: "2026-04-09T18:30:00Z",
        },
        {
          actividadId: "act-2",
          titulo: "Estilos responsivos con Flexbox",
          fechaActividad: "2026-04-17T00:00:00Z",
          entregado: true,
          fechaEntrega: "2026-04-16T15:00:00Z",
        },
      ],
    },
  ],
};

export const MOCK_CONTENIDOS_DOCENTES: ContenidoDocente[] = [
  {
    id: "cont-1",
    docenteId: "mock-user-teacher-ext",
    titulo: "Cuadernillo de comunicación comunitaria",
    descripcion: "Actividades prácticas para talleres barriales.",
    archivoNombre: "comunicacion-comunitaria.pdf",
    archivoTipo: "application/pdf",
    archivoTamano: 245760,
    estadoModeracion: "aprobado",
    fechaSubida: "2026-03-10T12:00:00Z",
    fechaModeracion: "2026-03-12T09:00:00Z",
  },
  {
    id: "cont-2",
    docenteId: "mock-user-teacher-ext",
    titulo: "Guía de oratoria básica",
    descripcion: "Material pendiente de revisión por coordinación.",
    archivoNombre: "oratoria-basica.pdf",
    archivoTipo: "application/pdf",
    archivoTamano: 184320,
    estadoModeracion: "pendiente",
    fechaSubida: "2026-04-02T15:00:00Z",
  },
  {
    id: "cont-3",
    docenteId: "mock-user-teacher-ext",
    titulo: "Borrador de afiche vecinal",
    descripcion: "Versión preliminar enviada para revisión.",
    archivoNombre: "afiche-vecinal.pdf",
    archivoTipo: "application/pdf",
    archivoTamano: 98304,
    estadoModeracion: "rechazado",
    motivoRechazo: "Falta incluir los datos de contacto institucionales.",
    fechaSubida: "2026-03-28T11:00:00Z",
    fechaModeracion: "2026-03-29T16:30:00Z",
  },
];

export const MOCK_BIBLIOTECA: ContenidoPublico[] = [
  {
    id: "cont-1",
    titulo: "Cuadernillo de comunicación comunitaria",
    descripcion: "Actividades prácticas para talleres barriales.",
    archivoNombre: "comunicacion-comunitaria.pdf",
    archivoTipo: "application/pdf",
    archivoTamano: 245760,
    fechaSubida: "2026-03-10T12:00:00Z",
  },
];

export const MOCK_DESCARGAS: DescargaBiblioteca[] = [
  {
    id: "desc-1",
    contenidoId: "cont-1",
    nombre: "Carla",
    apellido: "Gómez",
    email: "carla.gomez@example.org",
    telefono: "+54 9 351 555-0144",
    fecha: "2026-04-05T11:20:00Z",
  },
];

export const MOCK_CAMPAIGNS: Campana[] = [
  {
    id: "camp-1",
    titulo: "Jornada de Huerta Abierta",
    texto: "Sumate al próximo encuentro de siembra comunitaria en el centro.",
    imagen_url: "",
    fecha: "2026-05-15",
    estado: "publicada",
    creado_por: "mock-user-admin",
  },
  {
    id: "camp-2",
    titulo: "Colecta de Útiles Escolares (Borrador)",
    texto: "Preparando la difusión para el próximo ciclo escolar.",
    imagen_url: "",
    fecha: "2026-06-01",
    estado: "borrador",
    creado_por: "mock-user-volunteer",
  },
];

export const MOCK_JOB_OFFERS: JobOffer[] = [
  {
    id: "offer-1",
    empresa_id: "mock-user-company",
    creador_nombre: "Solares SA",
    titulo: "Asistente Administrativo Junior",
    descripcion: "Gestión de planillas, atención a proveedores y archivo.",
    ubicacion: "Córdoba Capital",
    modalidad: "Híbrida",
    tipo_empleo: "Tiempo completo",
    salario: "A convenir",
    horario: "Lunes a viernes 9 a 17 hs",
    vacantes: 2,
    requisitos: ["Manejo de Excel", "Comunicación clara"],
    estado: "Activa",
    empresa_email: "rrhh@solares.local",
    created_at: "2026-03-20T10:00:00Z",
  },
  {
    id: "offer-2",
    empresa_id: "mock-user-company",
    creador_nombre: "Solares SA",
    titulo: "Soporte Técnico Nivel 1",
    descripcion: "Mesa de ayuda inicial y configuración básica de equipos.",
    ubicacion: "Córdoba Capital",
    modalidad: "Presencial",
    tipo_empleo: "Medio tiempo",
    salario: "A convenir",
    horario: "Lunes a viernes 9 a 13 hs",
    vacantes: 1,
    requisitos: ["Conocimientos básicos de hardware", "Vocación de servicio"],
    estado: "Pendiente",
    empresa_email: "rrhh@solares.local",
    created_at: "2026-04-01T10:00:00Z",
  },
];

export const MOCK_JOB_APPLICATIONS: JobApplication[] = [
  {
    id: "app-1",
    participante_id: "mock-user-participant",
    usuario_id: "mock-user-participant",
    nombre: "Valentina Ríos",
    oferta_id: "offer-1",
    estado: "postulado",
    fecha_postulacion: "2026-04-03T14:00:00Z",
  },
];

export const MOCK_EVENTS: Evento[] = [
  {
    id: "evt-1",
    title: "Reunión mensual de coordinación",
    description: "Revisión de avances de cursos y próximas campañas.",
    location: "Sede Central - Sala 2",
    starts_at: "2026-12-22T14:00:00Z",
    ends_at: "2026-12-22T15:30:00Z",
    creator_name: "Lucía Mendoza",
    can_edit: true,
    recipients: [{ user_id: "mock-user-volunteer", name: "Martín Soria" }],
  },
  {
    id: "evt-2",
    title: "Taller práctico de CV",
    description: "Revisión guiada de currículums para entrevistas laborales.",
    location: "Modalidad virtual",
    starts_at: "2026-12-24T17:00:00Z",
    ends_at: "2026-12-24T18:30:00Z",
    creator_name: "Sofía Herrera",
    can_edit: false,
  },
];

export const MOCK_HP_BUSQUEDA: ResultadoBusqueda[] = [
  {
    participante_id: "mock-user-participant",
    nombre: "Valentina",
    apellido: "Ríos",
    ficha_id: "ficha-1",
  },
  {
    participante_id: "mock-user-part-2",
    nombre: "Tomás",
    apellido: "Aguirre",
    ficha_id: null,
  },
];

export const MOCK_FICHA_DETALLE: FichaDetalle = {
  id: "ficha-1",
  participante_id: "mock-user-participant",
  situacion_actual:
    "Participa activamente en formación web y preparación para su primer empleo.",
  avances: "Completó Herramientas de Oficina Digital y entregó TP1.",
  creado_por: "mock-user-volunteer",
  creado_por_nombre: "Martín Soria",
  updated_at: "2026-04-10T12:00:00Z",
  participante: {
    nombre: "Valentina",
    apellido: "Ríos",
    fecha_nacimiento: "1998-05-14",
    edad: 28,
  },
  habilidades: ["HTML y CSS", "Trabajo en equipo"],
};

export const MOCK_HITOS: HitoDetalle[] = [
  {
    id: "hito-1",
    ficha_id: "ficha-1",
    fecha: "2026-03-15",
    descripcion: "Entrevista inicial y definición de metas formativas.",
    responsable_id: "mock-user-volunteer",
    responsable_nombre: "Martín Soria",
    visible_participante: true,
    fotos: [],
  },
  {
    id: "hito-2",
    ficha_id: "ficha-1",
    fecha: "2026-04-10",
    descripcion: "Completó primera entrega práctica del curso web.",
    responsable_id: "mock-user-admin",
    responsable_nombre: "Lucía Mendoza",
    visible_participante: true,
    fotos: [],
  },
];

export const MOCK_MI_LINEA: LineaDeTiempoPropia = {
  hitos: MOCK_HITOS.map((h) => ({
    id: h.id,
    fecha: h.fecha,
    descripcion: h.descripcion,
    fotos: h.fotos,
  })),
  actividad: [
    {
      id: "actv-1",
      tipo: "inscripcion",
      fecha: "2026-02-15",
      descripcion: "Inscripción al curso Introducción al Desarrollo Web",
      curso_id: "curso-web-1",
      curso_titulo: "Introducción al Desarrollo Web",
    },
    {
      id: "actv-2",
      tipo: "curso_completado",
      fecha: "2026-01-30",
      descripcion: "Finalizó Herramientas de Oficina Digital",
      curso_id: "curso-office-1",
      curso_titulo: "Herramientas de Oficina Digital",
    },
  ],
};

export const MOCK_DASHBOARD_AREAS: AreaFormativa[] = MOCK_TRAINING_AREAS.map(
  (a) => ({ id: a.id, nombre: a.name }),
);

export const MOCK_DASHBOARD_DATA: DashboardData = {
  indicadores: [
    {
      id: "participantesActivos",
      titulo: "Participantes activos",
      descripcion: "Personas con participación vigente en el período.",
      modulo: "usuarios",
      fuente: "autenticacion",
      valor: 128,
      disponible: true,
    },
    {
      id: "empresasActivas",
      titulo: "Empresas activas",
      descripcion: "Organizaciones vinculadas a la bolsa laboral.",
      modulo: "usuarios",
      fuente: "autenticacion",
      valor: 18,
      disponible: true,
    },
    {
      id: "docentesActivos",
      titulo: "Docentes activos",
      descripcion: "Docentes internos y externos habilitados.",
      modulo: "usuarios",
      fuente: "autenticacion",
      valor: 14,
      disponible: true,
    },
    {
      id: "voluntariosActivos",
      titulo: "Voluntariado activo",
      descripcion: "Integrantes del equipo de acompañamiento.",
      modulo: "usuarios",
      fuente: "autenticacion",
      valor: 22,
      disponible: true,
    },
    {
      id: "cursosEnDesarrollo",
      titulo: "Cursos en desarrollo",
      descripcion: "Propuestas formativas actualmente abiertas.",
      modulo: "educacion",
      fuente: "educacion",
      valor: 7,
      disponible: true,
    },
    {
      id: "cursosFinalizados",
      titulo: "Cursos finalizados",
      descripcion: "Cohorte cerrada dentro del período.",
      modulo: "educacion",
      fuente: "educacion",
      valor: 12,
      disponible: true,
    },
    {
      id: "habilidadesDesarrolladas",
      titulo: "Habilidades desarrolladas",
      descripcion: "Habilidades acreditadas en actividades y cursos.",
      modulo: "educacion",
      fuente: "educacion",
      valor: 245,
      disponible: true,
    },
    {
      id: "insercionesLaborales",
      titulo: "Inserciones laborales",
      descripcion: "Postulaciones concretadas en el período.",
      modulo: "insercion",
      fuente: "insercion",
      valor: 19,
      disponible: true,
    },
    {
      id: "fichasActivas",
      titulo: "Fichas activas",
      descripcion: "Fichas de promoción humana con seguimiento.",
      modulo: "promocion",
      fuente: "promocion",
      valor: 64,
      disponible: true,
    },
    {
      id: "participantesConSeguimiento",
      titulo: "Con seguimiento",
      descripcion: "Participantes con hitos registrados.",
      modulo: "promocion",
      fuente: "promocion",
      valor: 58,
      disponible: true,
    },
  ],
  graficas: [
    {
      id: "participantes",
      titulo: "Participación mensual",
      tipo: "line",
      modulo: "usuarios",
      indicadores: ["participantesActivos"],
      series: [
        {
          nombre: "Activos",
          puntos: [
            { mes: "2026-01", valor: 98 },
            { mes: "2026-02", valor: 109 },
            { mes: "2026-03", valor: 118 },
            { mes: "2026-04", valor: 128 },
          ],
        },
      ],
    },
    {
      id: "cursos",
      titulo: "Cursos por mes",
      tipo: "bar",
      modulo: "educacion",
      indicadores: ["cursosEnDesarrollo", "cursosFinalizados"],
      series: [
        {
          nombre: "En desarrollo",
          puntos: [
            { mes: "2026-01", valor: 4 },
            { mes: "2026-02", valor: 5 },
            { mes: "2026-03", valor: 6 },
            { mes: "2026-04", valor: 7 },
          ],
        },
        {
          nombre: "Finalizados",
          puntos: [
            { mes: "2026-01", valor: 2 },
            { mes: "2026-02", valor: 3 },
            { mes: "2026-03", valor: 3 },
            { mes: "2026-04", valor: 4 },
          ],
        },
      ],
    },
  ],
};

export const MOCK_REPORTES: ReporteExportado[] = [
  {
    id: "rep-1",
    tipo_reporte: "dashboard",
    periodo_desde: "2026-01-01",
    periodo_hasta: "2026-03-31",
    filtros_aplicados: { modulo: "todos", areaId: null, areaNombre: null },
    generado_por: "mock-user-admin",
    generado_por_nombre: "Lucía Mendoza",
    fecha_generacion: "2026-04-01T10:00:00Z",
    url_archivo: "https://example.org/reporte-q1.pdf",
  },
];

export const MOCK_AUDITORIA_API = [
  {
    id: "aud-1",
    usuario_id: "mock-user-admin",
    usuario_nombre: "Lucía Mendoza",
    rol: "role_admin",
    accion: "ACTUALIZAR",
    recurso: "usuario",
    recurso_id: "mock-user-participant",
    campos: "status,role_id",
    resultado: "ok",
    fecha: "2026-04-12T10:15:00Z",
    ip: "127.0.0.1",
  },
  {
    id: "aud-2",
    usuario_id: "mock-user-volunteer",
    usuario_nombre: "Martín Soria",
    rol: "role_volunteer",
    accion: "CREAR",
    recurso: "campana",
    recurso_id: "camp-2",
    campos: "titulo,estado",
    resultado: "ok",
    fecha: "2026-04-14T16:40:00Z",
    ip: "127.0.0.1",
  },
];

export const MOCK_NOTIFICATIONS: NotificationItem[] = [
  {
    recipient_id: "rec-1",
    notification_id: "notif-1",
    title: "Nueva entrega recibida",
    message: "Valentina Ríos entregó la actividad 1 de Desarrollo Web.",
    category: "education",
    priority: "normal",
    source_service: "education-mock",
    action_url: "/dashboard/cursos/curso-web-1",
    is_critical: false,
    is_read: false,
    created_at: "2026-04-18T14:20:00Z",
  },
  {
    recipient_id: "rec-2",
    notification_id: "notif-2",
    title: "Campaña publicada",
    message: "Jornada de Huerta Abierta ya está visible públicamente.",
    category: "campaigns",
    priority: "low",
    source_service: "campaigns-mock",
    action_url: "/dashboard/campanas",
    is_critical: false,
    is_read: true,
    read_at: "2026-04-17T09:00:00Z",
    created_at: "2026-04-16T12:00:00Z",
  },
];

export const MOCK_RESUME = {
  id: "mock-resume-1",
  user_id: "mock-user-participant",
  title: "CV Valentina Ríos",
  slug: "valentina-rios-mock",
  visibility: "public",
  data: {
    basics: {
      name: "Valentina Ríos",
      headline: "Estudiante de Desarrollo Web",
      email: "participante.mock@buenvivir.local",
      phone: "+54 9 351 555-0100",
      location: "Córdoba, Argentina",
      summary:
        "Perfil simulado para pruebas locales de interfaz y permisos por rol.",
    },
    sections: {},
  },
};

export function resolveMockNotificationsFetch(
  pathname: string,
  method: string,
): unknown {
  if (pathname.endsWith("/unread-count")) {
    return {
      unread_count: MOCK_NOTIFICATIONS.filter((n) => !n.is_read).length,
    };
  }
  if (pathname.endsWith("/preferences")) {
    return [];
  }
  if (method === "PATCH" || method === "POST" || method === "DELETE") {
    return { ok: true };
  }
  const detailMatch = /\/api\/v1\/notifications\/([^/]+)$/.exec(pathname);
  if (detailMatch) {
    const item =
      MOCK_NOTIFICATIONS.find((n) => n.notification_id === detailMatch[1]) ??
      MOCK_NOTIFICATIONS[0];
    return { ...item, sender_type: "system", sender_id: "mock-system" };
  }
  return MOCK_NOTIFICATIONS;
}
