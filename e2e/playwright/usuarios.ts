// Usuarios que crea e2e/sembrar/sembrar.py y el menú lateral que cada uno
// tiene que ver (NAV_BY_ROLE en frontend/.../header.component.ts).

export const PASSWORD = "Prueba-E2e#Local";

export type Rol = "admin" | "voluntario" | "docente" | "docente_externo" | "participante" | "empresa";

export const USUARIOS: Record<Rol, { email: string; menu: string[] }> = {
  admin: {
    email: "e2e.admin@example.com",
    menu: [
      "Dashboard",
      "Usuarios",
      "Asistencia",
      "Cursos",
      "Promoción humana",
      "Inserción laboral",
      "Campañas",
      "Calendario",
      "Auditoría",
      "Roles y permisos",
    ],
  },
  voluntario: {
    email: "e2e.voluntario@example.com",
    menu: ["Usuarios", "Asistencia", "Cursos", "Promoción humana", "Inserción laboral", "Campañas", "Calendario"],
  },
  docente: {
    email: "e2e.docente@example.com",
    menu: ["Mis cursos", "Asistencia", "Seguimiento educativo", "Calendario"],
  },
  docente_externo: {
    email: "e2e.docente.externo@example.com",
    menu: ["Mis contenidos"],
  },
  participante: {
    email: "bv.e2e.participante@gmail.com",
    menu: ["Mi proceso", "Mis cursos", "Ofertas laborales", "Mi CV", "Calendario"],
  },
  empresa: {
    email: "e2e.empresa@example.com",
    menu: ["Ofertas laborales", "Calendario", "Contacto con el centro"],
  },
};

export const ROLES = Object.keys(USUARIOS) as Rol[];

export const sesion = (rol: Rol) => `.auth/${rol}.json`;
